/** 给 Go 版的 AI 层出题：同样的工作台，发给模型的话、照它说的改成什么、排出来的先后，两边要一样。由 internal/assistant 的 TestParity 照做一遍再比 */
import * as fc from "fast-check";
import { writeFileSync } from "node:fs";

// 有几处直接问现在几点，出题时钉住
const Real = Date;
let clock = Real.UTC(2027, 0, 5, 4);
globalThis.Date = class extends Real {
  constructor(...a: [] | [number | string]) { if (a.length) super(...a); else super(clock); }
  static override now() { return clock; }
} as DateConstructor;
const { plan, seenOf, isBig } = await import("../../src/ai/changes");
const { brief, foldable, historyOf, isFull, script, weigh, TOOLS } = await import("../../src/ai/context");
const { arrange } = await import("../../src/ai/arrange");
const { look } = await import("../../src/ai/look");
const { adapter } = await import("../../src/ai/gemini");
const { addDays, toDay } = await import("../../src/domain/dates");
const { KINDS, STATES } = await import("../../src/domain/lifecycle");
const { answer, apply, ask, digest, isLive, turnOf } = await import("../../src/domain/model");
const { diff } = await import("../../src/domain/rows");
const { seed } = await import("../../src/domain/seed");
const { sample } = await import("../../src/domain/sample");
type Op = import("../../src/domain/model").Op;
type Workbench = import("../../src/domain/model").Workbench;
type Change = import("../../src/ai/changes").Change;

const [out = "ai.jsonl", runs = "40", seedNo = "1"] = process.argv.slice(2);
const lines: string[] = [];
const emit = (x: unknown) => lines.push(JSON.stringify(x));

let sent = "", back = "";
const server = Bun.serve({ port: 0, async fetch(req) {
  sent = ((await req.json()) as { contents: { parts: { text: string }[] }[] }).contents[0]!.parts[0]!.text;
  return new Response(`data: ${JSON.stringify({ candidates: [{ content: { role: "model", parts: [{ text: back }] }, finishReason: "STOP" }] })}\n\n`, { headers: { "content-type": "text/event-stream" } });
} });

const word = fc.oneof(fc.constantFrom("修闪退", "写首页", " 两头空 ", "", "分行\n\n- 一\n- 二", "长".repeat(130)), fc.string({ minLength: 1, maxLength: 14 }).map((s) => s.replaceAll("$", "钱")));
const opt = <T>(a: fc.Arbitrary<T>, freq = 3) => fc.option(a, { nil: undefined, freq });
const DO = ["add_task", "add_task", "edit_task", "edit_task", "finish", "start", "decline", "defer", "drop_task", "wait", "arrived", "assign", "add_project", "add_project", "edit_project", "edit_project", "add_link", "drop_link", "add_memo", "set_state", "keep", "reopen", "move_space", "lead", "add_area", "rename_area", "drop_area", "note", "remember", "edit_memory", "forget", "set_background", "note_state", "add_space", "rename_space", "space_up", "merge_space", "remove_space", "rearrange", "undo"] as const;
const raw = fc.record({
  do: fc.constantFrom(...DO), a: fc.nat(60), how: fc.nat(9), b: fc.nat(60), say: opt(word), done: opt(word), later: opt(fc.boolean(), 1), priority: opt(fc.constantFrom("urgent", "high", "normal", "low", "none"), 1), then: opt(word, 1), day: opt(fc.integer({ min: -3, max: 9 }), 1), owner: opt(fc.constantFrom("me", "ai"), 1), undated: opt(fc.boolean(), 1),
  name: opt(word), kind: opt(fc.constantFrom(...Object.keys(KINDS)), 2), area: opt(fc.nat(9), 1), goal: opt(word, 1), stop: opt(word, 1), memo: opt(word, 1), url: opt(fc.constantFrom("a.example.com", "https://b.example.com/", "不是网址", "github.com/a/b"), 1), background: opt(word, 2),
  clear: opt(fc.uniqueArray(fc.constantFrom("goal", "stop", "area", "memo", "done", "then", "background"), { maxLength: 3 }), 1), state: opt(fc.constantFrom(...STATES.app.map((s) => s.id), "暂停", "开发", "没有的"), 4), on: opt(word, 1), days: opt(fc.integer({ min: 1, max: 40 }), 1), from: opt(fc.nat(4), 1), text: opt(word),
});
type Raw = typeof raw extends fc.Arbitrary<infer T> ? T : never;

function toChange(wb: Workbench, space: string, r: Raw): Change {
  const nth = <T>(xs: T[], i: number) => xs[i % Math.max(1, xs.length)];
  const mine = <T extends { spaceId: string }>(all: Record<string, T>) => Object.values(all).filter((x) => r.how === 9 || x.spaceId === space);
  const p = nth(mine(wb.projects), r.a), q = nth(mine(wb.projects), r.b), m = nth(mine(wb.memories), r.a), area = (i: number) => nth(mine(wb.areas), i);
  const want: Record<string, string[]> = { start: ["proposed", "candidate"], decline: ["proposed"], defer: ["open", "waiting"], arrived: ["waiting"], reopen: ["done", "dropped", "declined"] };
  const t = nth(mine(wb.tasks).filter((x) => (want[r.do] ? want[r.do]!.includes(x.state) : isLive(x))), r.a);
  const s = nth(Object.values(wb.spaces), r.a), into = nth(Object.values(wb.spaces), r.b);
  const ref = (x: { id: string } | undefined, name?: string) => (!x || r.how === 0 ? undefined : r.how < 3 ? name ?? x.id : r.how === 3 ? `[${x.id}]` : r.how === 4 ? "没有这个" : x.id);
  const project = /project|link|memo$|state$/.test(r.do) || ((r.do === "move_space" || r.do === "lead" || r.do === "note") && r.b % 2);
  const id = /memory|forget/.test(r.do) ? ref(m, m?.text) : /_area/.test(r.do) ? area(r.a)?.name : /space$|space_up|background/.test(r.do) && r.do !== "move_space" ? ref(s, s?.name) : project ? ref(p, p?.name) : ref(t, t?.say);
  const day = (n: number) => addDays(toDay(new Date()), n);
  const { a, b, how, day: d, area: ar, from, ...rest } = r;
  const c = { ...rest, id, project: r.b % 3 ? ref(q, q?.name) : undefined, when: d === undefined ? undefined : { text: "那天", from: day(r.b % 2 ? d - 1 : d), to: day(d) }, area: ar === undefined ? undefined : area(ar)?.name ?? "没有的领域", from: from === undefined ? undefined : day(from), space: into?.name };
  return Object.fromEntries(Object.entries(c).filter(([, v]) => v !== undefined)) as Change;
}
const step = (wb: Workbench, op: Op) => apply(wb, op, new Date().toISOString()).wb;

const all = await fc.sample(fc.record({ from: fc.boolean(), space: fc.nat(5), steps: fc.array(fc.record({ cs: fc.array(raw, { minLength: 1, maxLength: 3 }), about: fc.nat(40), text: word, back: fc.nat(99) }), { minLength: 20, maxLength: 40, size: "max" }) }), { numRuns: Number(runs), seed: Number(seedNo) });
let n = 0;
for (const run of all) {
  clock = Real.UTC(2027, 0, 5, 4);
  let wb = run.from ? seed() : sample(new Date());
  const names = Object.values(wb.spaces);
  let space = names[run.space % names.length]!.id;
  const p0 = Object.values(wb.projects).filter((p) => p.spaceId === space);
  p0.forEach((p, i) => { if (i % 2) wb = step(wb, { do: "edit-project", id: p.id, patch: { memo: `说明${"写".repeat(i * 900)}`, links: [{ url: "https://a.example.com/" }] } }); });
  wb = step(step(wb, { do: "set-background", id: space, background: "晚上才有空" }), { do: "remember", spaceId: space, text: "只用 bun" });
  let was: Workbench | null = null;
  for (const s of run.steps) {
    clock += 11 * 3600_000;
    const now = new Date();
    if (!wb.spaces[space]) space = Object.keys(wb.spaces)[0] ?? "";
    if (!space) break;
    const here = [...Object.values(wb.projects), ...Object.values(wb.tasks)].filter((x) => x.spaceId === space);
    const about = s.about % 3 ? undefined : here[s.about % Math.max(1, here.length)]?.id;
    const q = ask(wb, space, s.text, now.toISOString(), about);
    const d = diff(was, q.wb);
    const cs = s.cs.map((r) => toChange(q.wb, space, r));
    const r = plan(q.wb, space, q.id, cs, now.toISOString());
    const sp = q.wb.spaces[space]!;
    const load = weigh(q.wb, sp, about, now);
    const can = turnOf(q.wb, space, toDay(now));
    back = s.back % 13 === 0 ? "说不清" : `好的 ${JSON.stringify({ picks: can.filter((_, i) => (i + s.back) % 3).reverse().map((t, i) => ({ id: i % 2 ? `[${t.id}]` : t.id, why: i % 5 === 4 ? "" : `因为  ${s.text} [x12]。`, ...(i % 2 && { with: true }) })), fold: can.filter((_, i) => i % 2).map((t) => t.id) })}`;
    const a = await arrange(q.wb, sp, now, adapter(undefined, server.url.href), s.back % 7 === 0).then((p) => ({ plan: p, why: "" }), (e: Error) => ({ plan: null, why: e.message }));
    const asks = [{ type: "task" }, { type: "project", state: ["paused", "build"] }, { type: "task", state: ["done", "dropped"], space_id: space }, { type: "memory", query: "BUN" }, { type: "area" }, { type: "space", state: ["open"] }, { type: "task", project_id: here[0]?.id ?? "x" }, { type: "project", query: s.text.trim().slice(0, 1) }][s.back % 8]!;
    const ids = [...cs.flatMap((c) => c.id ?? []), ...here.slice(0, 3).map((x) => x.id), space].slice(0, 10);
    emit({
      put: d.put, del: d.del, fresh: !was, plans: q.wb.plans ?? {}, now: now.toISOString(), space, about: about ?? "", entry: q.id, changes: cs, big: cs.map((c) => isBig(q.wb, space, c)),
      ok: r.ok, why: r.ok ? "" : r.why, says: r.ok ? r.says : [], tell: r.ok ? r.tell : "", seen: r.ok ? r.seen : null, after: r.ok ? diff(q.wb, r.wb) : null, afterPlans: r.ok ? r.wb.plans ?? {} : null,
      brief: brief(q.wb, sp, about, now), history: historyOf(q.wb, space, now, q.id), script: script(foldable(q.wb, space), now), load: [load.bench, load.memory, load.chat], full: isFull(q.wb, sp, now, 1),
      fresh2: s.back % 7 === 0, sent, back, plan: a.plan, planWhy: a.why,
      list: JSON.stringify(asks), listed: look(q.wb, "list", JSON.stringify(asks), now), get: JSON.stringify({ ids }), got: look(q.wb, "get", JSON.stringify({ ids }), now),
    });
    n++;
    was = q.wb;
    wb = answer(r.ok ? r.wb : q.wb, q.id, s.back % 4 ? `回答 ${s.text}` : undefined, s.back % 6 ? undefined : "断了");
    if (a.plan && s.back % 2) wb = { ...wb, plans: { ...wb.plans, [space]: a.plan } };
    if (s.back % 17 === 0) { const old = foldable(wb, space); if (old.length) wb = digest(wb, space, { text: "摘要", upto: old.at(-1)!.id, count: old.length }); }
    if (s.back % 11 === 0) wb = step(wb, { do: "undo" });
  }
}
writeFileSync(out, lines.join("\n") + "\n");
console.log(`${n} 步，工具约 ${TOOLS} token`);
process.exit(0);
