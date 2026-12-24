import { chat, chatParamsFromRequestBody, maxIterations, toolDefinition } from "@tanstack/ai";
import { ChatClient, type ChatClientOptions, type UIMessage, stream } from "@tanstack/ai-client";
import { z } from "zod";
import { Change } from "./changes";
import type { Said } from "./context";
import type { adapter } from "./gemini";
import { FILTERED } from "./model";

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
  /** 清单做得成就返回给用户看的几句话，做不成说明为什么 */
  preview: (changes: Change[]) => { ok: true; says: string[] } | { ok: false; why: string };
  /** 只有一处，也要先给用户看 */
  isBig: (c: Change) => boolean;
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
  /** 点了头、还没去做的清单，记的是哪一次调用 */
  private agreed = new Set<string>();
  /** 没拿给用户看就退回去的清单，为什么做不成 */
  private bad = new Map<string, string>();
  /** 改过一处，或者看过清单以后，再改什么都得先列清单 */
  private listOnly: string | null = null;
  /** 点了头，可是那时已经做不成了 */
  private stale: string | null = null;
  /** Google 把后面的话拦下了 */
  private filtered = false;
  /** 清单没被采纳时已经说了什么。之后没再说别的，就补一句没有改动 */
  private turnedDown: string | null = null;
  /** 已经答复过的清单，免得同一张答两次 */
  private answered = new Set<string>();

  constructor(private job: Job, private report: (t: Talk) => void) {
    // 构造时就会先看一眼，这时和已经说出来的一样，不用报
    if (job.said) this.now = { state: "running", text: job.said };
    const did = "这一轮已经改过一处。其余的一次放进 change_many";
    if (job.changed) this.listOnly = did;
    const change = (changes: Change[], asked: boolean) => {
      const r = job.change(changes, asked);
      if (r.ok) { this.listOnly = did; this.turnedDown = this.stale = null; }
      return r;
    };
    const tools = [
      one.server((c) => {
        // 一次只改一处是规矩，不靠模型自觉
        if (this.listOnly) return { ok: false, why: this.listOnly };
        return job.isBig(c) ? { ok: false, why: "这会连带动到很多东西。放进 change_many，先给用户看" } : change([c], false);
      }),
      many.server(({ changes }, ctx) => {
        if (this.agreed.delete(ctx?.toolCallId ?? "")) {
          const r = change(changes, true);
          if (!r.ok) this.stale = r.why;
          return r;
        }
        const single = changes.length === 1 && !this.listOnly && !changes.some(job.isBig);
        return { ok: false, why: single ? "只有一处，用 change" : `${this.bad.get(ctx?.toolCallId ?? "") ?? "清单里有做不成的"}。都还没改，核对以后重新列一次` };
      }),
    ];
    let counted = false;
    const filtered = (yes: boolean) => void (this.filtered = yes);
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
        middleware: [{
          name: "watch",
          onUsage: (_, u) => { if (!counted && u.promptTokens) job.counted?.(u.promptTokens); counted = true; },
          // 被拦下的也算正常结束，不留神就当成答完了
          onFinish: (_, f) => filtered(f.finishReason === "content_filter"),
        }],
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
      // 没话说时模型会回一个句号
      .filter((s) => s && !/^[。.]$/.test(s))
      .join("\n")
      .replaceAll("**", "");
  }

  /** 等着答复的下一张清单。一次可能给好几张，一张一张来 */
  private pending() {
    return this.client.getSnapshot().interruptState.interrupts.find((i) => i.kind === "tool-approval" && !this.answered.has(i.id)) as
      | Extract<ReturnType<typeof this.client.getSnapshot>["interruptState"]["interrupts"][number], { kind: "tool-approval" }>
      | undefined;
  }

  private look() {
    if (this.now.state === "done" || this.now.state === "failed") return;
    const s = this.client.getSnapshot();
    const text = this.text();
    if (this.stopped) return this.say({ state: "done", text });
    if (s.error) return this.say({ state: "failed", text, why: plain(s.error) });
    if (s.isLoading || s.interruptState.resuming || !this.began) return this.say({ state: "running", text });
    if (!s.interruptState.interrupts.length) return this.say(this.filtered ? { state: "failed", text, why: FILTERED } : { state: "done", text });
    const ask = this.pending();
    if (!ask?.canResolve) return;
    const { changes } = z.object({ changes: z.array(Change) }).parse(ask.originalArgs);
    const lines = changes.length > 1 || this.listOnly || changes.some(this.job.isBig) ? this.job.preview(changes) : undefined;
    // 做不成的清单不拿给用户看，直接退回去让它改
    if (lines?.ok) this.say({ state: "asking", text, changes: lines.says });
    else {
      if (lines) this.bad.set(ask.toolCallId, lines.why);
      this.answered.add(ask.id);
      ask.resolveInterrupt(true);
    }
  }

  private say(t: Talk) {
    const none = this.stale ? `没有改动：${this.stale}` : this.turnedDown === t.text ? "没有改动。" : "";
    if (t.state === "done" && none) t = { ...t, text: [t.text, none].filter(Boolean).join("\n") };
    if (JSON.stringify(t) === JSON.stringify(this.now)) return;
    this.now = t;
    this.report(t);
    if (t.state === "done" || t.state === "failed") queueMicrotask(() => this.client.dispose());
  }

  decide(yes: boolean) {
    const ask = this.pending();
    if (this.now.state !== "asking" || !ask?.canResolve) return;
    if (yes) this.agreed.add(ask.toolCallId);
    else this.turnedDown = this.now.text;
    this.listOnly ??= "用户刚看过清单。再要改，放进 change_many，先给用户看";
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
  if (/[一-龥]/.test(e.message)) return e.message;
  // 原文留给查问题的人
  console.warn(e);
  return WHY.find(([re]) => re.test(e.message))?.[1] ?? "没有答完，再试一次";
}

/** 适配器自己报的错是英文 */
const WHY: [RegExp, string][] = [
  [/maximum token limit/i, "回答太长，后面的断了"],
  [/without a finishReason|network|fetch|load failed|terminated|socket|connection/i, "连接断了，没有答完"],
  [/blockReason/, "Google 的内容审核没有放行这句话"],
  [/function call/i, "没有改成，再试一次"],
];
