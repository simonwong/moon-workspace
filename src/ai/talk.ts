import { chat, chatParamsFromRequestBody, maxIterations, toolDefinition } from "@tanstack/ai";
import { ChatClient, type ChatClientOptions, type UIMessage, stream } from "@tanstack/ai-client";
import { z } from "zod";
import { Change } from "./changes";
import type { Said } from "./context";
import type { adapter } from "./gemini";

export type Outcome = { ok: true; tell: string } | { ok: false; why: string };
const Outcome = z.object({ ok: z.boolean(), tell: z.string().optional(), why: z.string().optional() });

const one = toolDefinition({ name: "change", description: "改工作台里的一处，马上生效，用户可以撤销。", inputSchema: Change, outputSchema: Outcome });
const many = toolDefinition({
  name: "change_many",
  description: "一次改两处以上。先给用户看清单，用户点头才生效；要么都改，要么都不改。按先后写，后面的可以用名字指前面刚新建的。",
  inputSchema: z.object({ changes: z.array(Change).min(1).max(20) }),
  outputSchema: Outcome,
  needsApproval: true,
});

const DEFS = [one, many] as const;

/** 停在等点头那一步时的样子，重开后从这里接着，不用再问一遍 */
export interface Paused { messages: UIMessage[]; resume: NonNullable<ChatClientOptions["initialResumeSnapshot"]> }

export interface Job {
  adapter: ReturnType<typeof adapter>;
  threadId: string;
  system: string;
  history: Said[];
  text: string;
  /** 照着改。asked 表示用户看过清单点了头 */
  change: (changes: Change[], asked: boolean) => Outcome;
  /** 清单做得成就返回给用户看的几句话，做不成返回 null */
  preview: (changes: Change[]) => string[] | null;
  /** Google 说这句话带上的一共多少 token */
  counted?: (tokens: number) => void;
  /** 上次停在这里：有清单等着点头 */
  paused?: Paused;
  /** 这句话退出以前已经改过了，不能再直接改，只能列清单 */
  changed?: boolean;
  /** 退出以前已经说出来的，接着往下说 */
  said?: string;
}
export type Talk =
  | { state: "running"; text: string }
  /** 等用户点头 */
  | { state: "asking"; text: string; changes: string[] }
  | { state: "done"; text: string }
  | { state: "failed"; text: string; why: string };

/** 问一句，直到答完。每一句单独开一轮，前面的话由 history 带上 */
export class Conversation {
  private client: ChatClient<typeof DEFS>;
  private now: Talk = { state: "running", text: "" };
  private began = false;
  private stopped = false;
  private agreed = false;
  private changedOnce = false;
  /** 清单没被采纳时已经说了什么。之后没再说别的，就补一句没有改动 */
  private turnedDown: string | null = null;
  /** 已经答复过的清单，免得同一张答两次 */
  private answered = new Set<string>();

  constructor(private job: Job, private report: (t: Talk) => void) {
    this.changedOnce = !!job.changed;
    const tools = [
      one.server((c) => {
        // 一次只改一处是规矩，不靠模型自觉
        if (this.changedOnce) return { ok: false, why: "这一轮已经改过一处。其余的一次放进 change_many" };
        const r = job.change([c], false);
        this.changedOnce = r.ok;
        return r;
      }),
      many.server(({ changes }) => {
        const agreed = this.agreed;
        this.agreed = false;
        if (agreed) return job.change(changes, true);
        const single = changes.length === 1 && !this.changedOnce;
        return { ok: false, why: single ? "只有一处，用 change" : "清单里有做不成的，核对编号和当前状态后重新列一次" };
      }),
    ];
    let counted = false;
    const reply = async function* (input: unknown, signal: AbortSignal | undefined) {
      const { messages, threadId, runId, parentRunId, resume } = await chatParamsFromRequestBody(input);
      const abortController = new AbortController();
      if (signal?.aborted) abortController.abort();
      signal?.addEventListener("abort", () => abortController.abort());
      yield* chat({
        adapter: job.adapter, messages, threadId, runId, parentRunId, ...(resume ? { resume } : {}),
        systemPrompts: [job.system],
        tools,
        toolExecution: "sequential",
        agentLoopStrategy: maxIterations(6),
        modelOptions: { thinkingConfig: { thinkingLevel: "MEDIUM" } } as never,
        abortController,
        // 只数第一轮：后面几轮还带着工具的结果
        middleware: [{ name: "count", onUsage: (_, u) => { if (!counted && u.promptTokens) job.counted?.(u.promptTokens); counted = true; } }],
        debug: false,
      });
    };
    this.client = new ChatClient({
      threadId: job.threadId,
      connection: stream((_messages, _data, signal, input) => reply(input, signal)),
      tools: DEFS,
      initialResumeSnapshot: job.paused?.resume,
      initialMessages: job.paused ? (job.paused.messages as never) : job.history.map((m, i) => ({ id: `before-${i}`, role: m.role, parts: [{ type: "text" as const, content: m.text }] })),
    });
    this.client.subscribeSnapshot(() => this.look());
    const began = () => { this.began = true; this.look(); };
    if (job.paused) queueMicrotask(began);
    else void this.client.sendMessage(job.text).then(began);
  }

  /** 先给的字会一直留着，工具之后再说的另起一段 */
  private text(): string {
    const all = this.client.getSnapshot().messages;
    const now = all.slice(all.map((m) => m.role).lastIndexOf("user") + 1)
      .filter((m) => m.role === "assistant")
      .flatMap((m) => m.parts.flatMap((p) => (p.type === "text" ? [p.content.trim()] : [])));
    return [this.job.said ?? "", ...now]
      .filter(Boolean)
      .join("\n")
      .replaceAll("**", "");
  }

  private look() {
    if (this.now.state === "done" || this.now.state === "failed") return;
    const s = this.client.getSnapshot();
    const text = this.text();
    if (this.stopped) return this.say({ state: "done", text });
    if (s.error) return this.say({ state: "failed", text, why: plain(s.error) });
    if (s.isLoading || s.interruptState.resuming || !this.began) return this.say({ state: "running", text });
    const ask = s.interruptState.interrupts.find((i) => i.kind === "tool-approval");
    if (!ask) return this.say({ state: "done", text });
    if (!ask.canResolve || this.answered.has(ask.id)) return;
    const { changes } = z.object({ changes: z.array(Change) }).parse(ask.originalArgs);
    const lines = changes.length > 1 || this.changedOnce ? this.job.preview(changes) : null;
    // 做不成的清单不拿给用户看，直接退回去让它改
    if (lines) this.say({ state: "asking", text, changes: lines });
    else {
      this.answered.add(ask.id);
      ask.resolveInterrupt(true);
    }
  }

  private say(t: Talk) {
    if (t.state === "done" && this.turnedDown === t.text) t = { ...t, text: [t.text, "没有改动。"].filter(Boolean).join("\n") };
    if (JSON.stringify(t) === JSON.stringify(this.now)) return;
    this.now = t;
    this.report(t);
    if (t.state === "done" || t.state === "failed") queueMicrotask(() => this.client.dispose());
  }

  decide(yes: boolean) {
    const ask = this.client.getSnapshot().interruptState.interrupts.find((i) => i.kind === "tool-approval");
    if (this.now.state !== "asking" || !ask?.canResolve) return;
    this.agreed = yes;
    if (!yes) this.turnedDown = this.now.text;
    this.answered.add(ask.id);
    this.now = { state: "running", text: this.now.text };
    this.report(this.now);
    ask.resolveInterrupt(yes);
  }

  /** 正等着点头时，可以存下来的样子 */
  pause(): Paused | undefined {
    const at = this.client.getResumeState();
    const pendingInterrupts = [...this.client.getInterruptDescriptors()];
    if (!at || !pendingInterrupts.length) return;
    return { messages: this.client.getSnapshot().messages as UIMessage[], resume: { resumeState: at, pendingInterrupts } };
  }

  /** 页面要换掉了：放手，不算停止，存下的还在 */
  leave() {
    this.now = { state: "done", text: "" };
    this.client.stop();
    this.client.dispose();
  }

  stop() {
    if (this.now.state === "asking") this.turnedDown = this.now.text;
    this.stopped = true;
    this.client.stop();
    this.look();
  }
}

/** Go 那边已经换成能看懂的话，从报错里取出来 */
export function plain(e: Error): string {
  try {
    const m = (JSON.parse(e.message.slice(e.message.indexOf("{"))) as { error?: { message?: string } }).error?.message;
    if (m) return m;
  } catch {
    // 不是 JSON，落到下面
  }
  return /[一-龥]/.test(e.message) ? e.message : `没有答完：${e.message}`;
}
