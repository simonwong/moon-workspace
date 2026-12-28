import { test as run, expect } from "bun:test";
import * as fc from "fast-check";
import { addDays, toDay } from "../src/domain/dates";
import { type Draft, type Kind, AWAITS, KINDS, STATES, type State, isEnd } from "../src/domain/lifecycle";
import { listen } from "../src/domain/listen";
import { type Op, MAX_CHANGES, type Workbench, MAX_MEMORIES, activityOf, apply, empty, isEnded, isLive, isPaused, memoriesOf, inTurn, isOverdue, nextOf, tasksOf, turnOf, underwayOf, heft } from "../src/domain/model";
import { diff, fromRows } from "../src/domain/rows";
import { seed } from "../src/domain/seed";
import { homeOf, isFolded, reviewOf, taskGroups, todayOf } from "../src/domain/view";

const RUNS = Number(process.env.RUNS ?? 500);
/** 分成几份同时跑：PART=1/3。每条都会跑到，只是在不同的进程里 */
const [part, parts] = (process.env.PART ?? "1/1").split("/").map(Number) as [number, number];
let nth = 0;
const test = (name: string, fn: () => void, ms?: number) => { if (nth++ % parts === part - 1) run(name, fn, ms); };
const kinds = Object.keys(KINDS) as Kind[];
const all = STATES.app.map((s) => s.id);
const text = fc.string({ minLength: 1, maxLength: 12 });
const n = fc.nat(40);
const draft: fc.Arbitrary<Draft> = fc.record({ say: text, done: text, awaits: fc.option(fc.constantFrom(...(Object.keys(AWAITS) as (keyof typeof AWAITS)[])), { nil: undefined }), ships: fc.option(fc.constant(true as const), { nil: undefined }) });
const phrases = ["做完了", "先停一停", "不做了", "等小王回复", "提交了", "被拒了", "上线了", "恢复", "接下来做首页", "审核过了", "加一个学习空间", "归到自媒体", "买机票", "想学画画", "做一个记账 APP", "持续练字", "闪退了"];

/** 随机操作只带序号，执行时才落到当时存在的对象上，这样大多数操作真的会生效 */
type Raw = { k: string; a: number; b: number; t: string; d: Draft; to: State; kind: Kind };
const KS = [
  "space", "rename-space", "set-background", "space-up", "merge-space", "remove-space", "area", "rename-area", "drop-area", "project", "project", "edit-project", "set-links", "set-kind", "rank-project", "note-state", "then", "then",
  "task", "task", "sent", "loose", "later", "force", "edit-task", "assign", "note", "accept", "accept", "decline", "defer", "drop-task", "arrived", "finish", "finish", "finish",
  "wait", "set-state", "set-state", "set-state", "pause", "keep", "reopen", "move-space", "lead", "remember", "remember", "edit-memory", "forget", "speak", "speak", "undo", "undo",
];
const raw: fc.Arbitrary<Raw> = fc.record({ k: fc.constantFrom(...KS), a: n, b: n, t: text, d: draft, to: fc.constantFrom(...all), kind: fc.constantFrom(...kinds) });
const level = (i: number) => ([undefined, "high", "low", "urgent", "medium"] as const)[i % 5];
const pick = <T extends { id: string }>(rows: T[], i: number) => rows[i % Math.max(rows.length, 1)]?.id ?? "none";

/** 一半有日子：过了的、今天、几天后 */
const due = (n: number, now: string) => { const to = addDays(toDay(new Date(now)), (n % 9) - 3); return n % 2 ? { text: "那天", from: to, to } : undefined; };
function toOp(wb: Workbench, r: Raw, now: string): Op {
  const spaces = Object.values(wb.spaces);
  const spaceId = pick(spaces, r.a);
  const p = pick(Object.values(wb.projects), r.a);
  const q = wb.projects[p];
  const want: Record<string, string[]> = { accept: ["proposed", "candidate"], decline: ["proposed"], defer: ["open", "waiting", "proposed"], arrived: ["waiting"] };
  const t = pick(Object.values(wb.tasks).filter((x) => (want[r.k] ? want[r.k]!.includes(x.state) : isLive(x))), r.b);
  switch (r.k) {
    case "space": return { do: "space", name: r.t, text: r.t };
    case "rename-space": return { do: "rename-space", id: spaceId, name: r.t };
    case "set-background": return { do: "set-background", id: spaceId, background: r.b % 4 ? r.t : "" };
    case "space-up": return { do: "space-up", id: spaceId };
    case "merge-space": return { do: "merge-space", id: spaceId, into: pick(spaces, r.b) };
    case "remove-space": return { do: "remove-space", id: r.b % 4 ? "none" : spaceId };
    case "area": return { do: "area", spaceId, name: r.t, projectId: p };
    case "rename-area": return { do: "rename-area", id: pick(Object.values(wb.areas), r.a), name: r.t };
    case "drop-area": return { do: "drop-area", id: pick(Object.values(wb.areas), r.a) };
    case "project": return { do: "project", spaceId, name: r.t, kind: r.kind, state: all[r.b % all.length], text: r.t, first: r.b % 2 ? r.d : undefined, areaId: r.b % 3 ? undefined : Object.values(wb.areas).find((x) => x.spaceId === spaceId)?.id };
    case "edit-project": return { do: "edit-project", id: p, patch: { goal: r.t, stop: r.t } };
    case "set-links": return { do: "edit-project", id: p, patch: { links: [{ url: `example.com/${encodeURIComponent(r.t)}` }], memo: `- **${r.t}**` } };
    case "set-kind": return { do: "edit-project", id: p, patch: { kind: r.kind } };
    case "rank-project": return { do: "edit-project", id: p, patch: { priority: level(r.b) } };
    case "note-state": return { do: "note-state", kind: r.kind, state: r.to, text: r.b % 4 ? r.t : "" };
    case "then": return { do: "edit-task", id: t, patch: { then: r.t } };
    case "loose": return { do: "task", spaceId, draft: { ...r.d, when: due(r.b, now) }, text: r.t };
    case "task": case "later": case "force": return { do: "task", spaceId: q?.spaceId ?? spaceId, projectId: p, draft: { ...r.d, priority: level(r.b), when: due(r.a + r.b, now) }, text: r.t, later: r.k === "task" ? undefined : r.k === "later" };
    case "sent": return { do: "task", spaceId: q?.spaceId ?? spaceId, projectId: p, draft: r.d, text: r.t, wait: { on: r.d.awaits ? AWAITS[r.d.awaits].on : r.t, days: r.b } };
    case "edit-task": return { do: "edit-task", id: t, patch: r.a % 5 === 4 ? { when: due(r.b, now) } : r.a % 2 ? { priority: level(r.a) } : { done: r.t, owner: "ai" } };
    case "assign": return { do: "assign", id: t, projectId: r.b % 4 ? p : undefined };
    case "note": return { do: "note", on: r.b % 2 ? p : t, text: r.t };
    case "accept": case "decline": case "arrived": return { do: r.k, id: t };
    case "defer": case "drop-task": case "finish": return { do: r.k, id: t, text: r.t };
    case "wait": return { do: "wait", id: t, on: r.t, days: r.b, text: r.t };
    case "set-state": return { do: "set-state", id: p, state: r.to, text: r.t };
    case "pause": return { do: "set-state", id: p, state: "paused", text: r.t };
    case "keep": return { do: "keep", id: t };
    case "reopen": return { do: "reopen", id: pick(Object.values(wb.tasks).filter((x) => !isLive(x)), r.a), to: ([undefined, "candidate", "open"] as const)[r.a % 3] };
    case "move-space": return { do: "move-space", id: r.b % 2 ? p : t, spaceId };
    case "lead": return { do: "lead", id: r.b % 2 ? p : t, from: r.a % 3 ? undefined : addDays(toDay(new Date(now)), r.a % 5), high: r.a % 2 > 0 };
    case "remember": return { do: "remember", spaceId, text: r.t };
    case "edit-memory": return { do: "edit-memory", id: pick(Object.values(wb.memories), r.b), text: r.t };
    case "forget": return { do: "forget", id: pick(Object.values(wb.memories), r.b) };
    case "speak": return listen(wb, phrases[r.b % phrases.length]!, new Date(now), r.a % 3 ? (r.a % 2 ? p : t) : undefined).op;
    default: return { do: "undo" };
  }
}
const start = () => {
  let wb = ["工作", "个人"].reduce((w, name) => apply(w, { do: "space", name }, new Date(0).toISOString()).wb, empty());
  const [a, b] = Object.keys(wb.spaces) as [string, string];
  for (const [i, kind] of kinds.entries()) wb = apply(wb, { do: "project", spaceId: i ? b : a, name: kind, kind, text: kind }, new Date(0).toISOString()).wb;
  return wb;
};
const clock = (i: number) => new Date(Date.UTC(2027, 0, 1 + i, 4)).toISOString();
const shape = ({ spaces, areas, projects, tasks, memories, notes }: Workbench) => ({ spaces, areas, projects, tasks, memories, notes });
const stats: Record<string, number> = {};
const count = (k: string) => { stats[k] = (stats[k] ?? 0) + 1; };

function walk(raws: Raw[], check: (prev: Workbench, next: Workbench, op: Op, now: string, refused?: true) => void) {
  // 一半从空白开始，一半从真实数据开始
  let wb = raws.length % 2 ? start() : seed();
  raws.forEach((r, i) => {
    const now = clock(i);
    const op = toOp(wb, r, now);
    const { wb: next, refused } = apply(wb, op, now);
    if (!refused) count(`做成 ${op.do === "edit-project" && op.patch.kind && op.patch.kind !== wb.projects[op.id]!.kind ? "set-kind" : op.do === "edit-project" && op.patch.links ? "set-links" : op.do === "edit-project" && "priority" in op.patch ? "rank-project" : op.do === "edit-task" && op.patch.then ? "then" : op.do}`);
    for (const p of Object.values(next.projects)) if (next.projects[p.id] !== wb.projects[p.id]) count(`走到 ${p.kind}/${p.state}`);
    check(wb, next, op, now, refused);
    wb = next;
  });
}
const prop = (check: Parameters<typeof walk>[1]) =>
  fc.assert(fc.property(fc.array(raw, { minLength: 30, maxLength: 80, size: "max" }), (rs) => walk(rs, check)), { numRuns: RUNS });
const LONG = 300_000;

test("原话不丢：说过的每一句都在，内容和时间不变", () =>
  prop((prev, next, op, now, refused) => {
    for (const [i, e] of prev.entries.entries()) expect(next.entries[i]).toMatchObject({ id: e.id, at: e.at, text: e.text });
    const spoken = "text" in op && op.do !== "remember" && op.do !== "edit-memory" && op.do !== "note-state" && op.text;
    if (!refused && spoken) expect(next.entries.at(-1)).toMatchObject({ text: spoken, at: now });
  }), LONG);

test("按项目分好的任务，和现扫一遍的一样", () =>
  prop((_p, wb) => {
    for (const p of Object.values(wb.projects)) expect(tasksOf(wb, p.id)).toEqual(Object.values(wb.tasks).filter((t) => t.projectId === p.id));
  }), LONG);

test("推进中的项目总有一个下一步，手上有事就没有提议；提议最多一个；待决定的一定会问到你", () =>
  prop((_p, wb, _op, now) => {
    const shown = new Set(Object.values(wb.spaces).flatMap((s) => {
      const h = homeOf(wb, s, new Date(now), 999);
      return [h.hero, ...h.rest].flatMap((l) => l?.project?.id ?? []);
    }));
    for (const p of Object.values(wb.projects)) {
      const mine = tasksOf(wb, p.id);
      const act = activityOf(wb, p);
      const underway = underwayOf(wb, p.id, toDay(new Date(now)));
      if (act !== "paused") expect(underway.length > 0).toBe(act === "doing");
      expect(mine.filter((t) => t.state === "proposed").length).toBeLessThanOrEqual(underway.length ? 0 : 1);
      // 排最前的那件，没有谁的优先级比它高，除非你说了先做它
      if (!underway[0]?.first) for (const t of underway) expect(heft(wb, t)).toBeLessThanOrEqual(heft(wb, underway[0]));
      if (act === "doing" || act === "deciding") expect(shown.has(p.id)).toBe(true);
      if (act === "paused" || act === "ended") expect(shown.has(p.id)).toBe(false);
    }
  }), LONG);

test("手上的事只会因为你动了它才离开：开始别的、别的有了结果，都不挤走它", () =>
  prop((prev, next, op) => {
    if (op.do === "undo") return;
    const gone = Object.values(prev.tasks).filter((t) => t.state === "open" && next.tasks[t.id] && next.tasks[t.id]!.state !== "open");
    if (!gone.length) return;
    // 结束项目、第一版出来，会一起收走；别的操作只动它自己
    if (["set-state", "finish"].includes(op.do)) return;
    // 归入暂停着的项目，就跟着停下
    if (op.do === "assign") expect(isPaused(next.projects[op.projectId!])).toBe(true);
    else expect(["defer", "drop-task", "wait"]).toContain(op.do);
    expect(gone.map((t) => t.id)).toEqual(["id" in op ? op.id : ""]);
  }), LONG);

test("先后只看数据：表里次序打乱也一样，任意两件都说得出凭什么", () =>
  prop((_p, wb, _op, now) => {
    const today = toDay(new Date(now));
    const flipped = { ...wb, tasks: Object.fromEntries(Object.entries(wb.tasks).reverse()) };
    for (const s of Object.values(wb.spaces)) {
      const turn = turnOf(wb, s.id, today);
      expect(turnOf(flipped, s.id, today).map((t) => t.id)).toEqual(turn.map((t) => t.id));
      const { why } = inTurn(wb, s.id, today);
      turn.slice(1).forEach((t, i) => expect(why(turn[i]!, t)).toBeDefined());
    }
  }), LONG);

test("首页最前面的，优先级一定最高，除非你说了先做它", () =>
  prop((_p, wb, _op, now) => {
    for (const s of Object.values(wb.spaces)) {
      const { hero, rest } = homeOf(wb, s, new Date(now), 999);
      // 手上在做的，不管这一格写的是任务还是一句提问，都算
      const doable = [hero, ...rest].filter((l) => l?.task?.state === "open");
      if (!hero?.task?.first && doable.some((l) => !l!.ask)) expect(heft(wb, hero!.task)).toBe(Math.max(...doable.map((l) => heft(wb, l!.task))));
      // 优先级高的，除非正要问你这件事本身，否则一定露出来
      for (const p of Object.values(wb.projects)) {
        const top = p.spaceId === s.id && activityOf(wb, p) === "doing" && underwayOf(wb, p.id, toDay(new Date(now)))[0];
        if (top && heft(wb, top) > 0) expect([hero, ...rest].some((l) => l?.task?.id === top.id)).toBe(true);
      }
    }
  }), LONG);

test("记忆都有空间，同一个空间里不重复；没有合并就不超过上限", () =>
  prop((prev, next, op) => {
    for (const m of Object.values(next.memories)) expect(next.spaces[m.spaceId]).toBeDefined();
    if (op.do !== "remember" && op.do !== "edit-memory") return;
    for (const s of Object.values(next.spaces)) {
      const mine = memoriesOf(next, s.id);
      if (mine.length > memoriesOf(prev, s.id).length) {
        expect(mine.length).toBeLessThanOrEqual(MAX_MEMORIES);
        expect(mine.filter((m) => m.text === mine.at(-1)!.text).length).toBe(1);
      }
    }
  }), LONG);

test("结束的项目不再生成任务，也没有任务挂着", () =>
  prop((prev, next, op) => {
    for (const p of Object.values(next.projects)) {
      if (!isEnded(p)) continue;
      expect(tasksOf(next, p.id).filter(isLive)).toEqual([]);
      const was = prev.projects[p.id];
      if (was && isEnded(was) && op.do !== "undo") expect(tasksOf(next, p.id).length).toBeLessThanOrEqual(tasksOf(prev, p.id).length);
    }
  }), LONG);

test("维护和暂停时，不凭空冒出提议", () =>
  prop((prev, next, op) => {
    if (op.do === "undo") return;
    for (const p of Object.values(next.projects)) {
      if (p.state !== "care" && p.state !== "paused") continue;
      const fresh = tasksOf(next, p.id).filter((t) => t.state === "proposed" && prev.tasks[t.id]?.state !== "proposed");
      expect(fresh).toEqual([]);
    }
  }), LONG);

test("换了状态，原来的提议就作废", () =>
  prop((prev, next, op) => {
    if (op.do === "undo") return;
    for (const p of Object.values(next.projects)) {
      const was = prev.projects[p.id];
      if (!was || was.state === p.state) continue;
      for (const t of tasksOf(prev, p.id)) if (t.state === "proposed" && !t.pooled) expect(next.tasks[t.id]?.state).not.toBe("proposed");
    }
  }), LONG);

test("结束时一起放弃的，重新开始就回到候选；换来换去不多不少", () =>
  prop((prev, next, op) => {
    if (op.do !== "set-state") return;
    const [was, p] = [prev.projects[op.id], next.projects[op.id]];
    if (!was || !p || isEnd(p.state) || !isEnded(was)) return;
    const lost = tasksOf(prev, p.id).filter((t) => t.state === "dropped" && t.closedAt === was.since);
    // 第一条可能马上又被提议
    for (const t of lost) expect(["candidate", "proposed"]).toContain(next.tasks[t.id]!.state);
  }), LONG);

test("提议要你点头：下一步只来自你的操作，不会自己冒出来", () =>
  prop((prev, next, op) => {
    if (op.do === "undo") return;
    const fresh = Object.values(next.tasks).filter((t) => t.state === "open" && prev.tasks[t.id]?.state !== "open");
    if (!fresh.length) return;
    const byYou = ["accept", "task", "project", "arrived", "reopen", "assign", "lead"].includes(op.do) || fresh.every((t) => prev.tasks[t.from ?? ""]?.then === t.say);
    expect(byYou).toBe(true);
    expect(fresh.length).toBe(1);
  }), LONG);

test("每次改动都能撤销，一路撤回最开始", () =>
  fc.assert(fc.property(fc.array(raw, { minLength: 20, maxLength: 60, size: "max" }), (rs) => {
    let wb = rs.length % 2 ? start() : seed();
    const states = [shape(wb)];
    const base = wb.changes.length;
    rs.forEach((r, i) => {
      const op = toOp(wb, r, clock(i));
      if (op.do === "undo") return;
      const res = apply(wb, op, clock(i));
      if (res.refused) return expect(res.wb).toBe(wb);
      wb = res.wb;
      states.push(shape(wb));
    });
    while (wb.changes.length > base) {
      states.pop();
      wb = apply(wb, { do: "undo" }, clock(99)).wb;
      expect(shape(wb)).toEqual(states.at(-1)!);
      expect(wb.spaces[wb.activeSpaceId]).toBeDefined();
    }
  }), { numRuns: RUNS }), LONG);

/** 项目停着，或者正到了回访、等人的日子，先不问任务 */
const asksNow = (wb: Workbench, t: Workbench["tasks"][string], now: string) => {
  const p = wb.projects[t.projectId ?? ""];
  return p ? !isPaused(p) && !reviewOf(p, new Date(now)) && !tasksOf(wb, p.id).some((x) => x.state === "waiting" && x.wait!.until <= toDay(new Date(now))) : !isFolded(wb, t, new Date(now));
};
test("首页每个项目最多一格（有事要问你时，手上要紧的那件可以另占一格），最前面那件之外最多三格", () =>
  prop((_p, wb, _op, now) => {
    for (const s of Object.values(wb.spaces)) {
      const h = homeOf(wb, s, new Date(now));
      const ids = [h.hero, ...h.rest].flatMap((l) => l?.id ?? []);
      expect(new Set(ids).size).toBe(ids.length);
      for (const asks of [true, false]) {
        const projects = [h.hero, ...h.rest].flatMap((l) => (l?.project && !!l.ask === asks ? [l.project.id] : []));
        expect(new Set(projects).size).toBe(projects.length);
      }
      // “另有几件”加上露出来的，正好是手上的件数
      for (const id of new Set([h.hero, ...h.rest].flatMap((l) => l?.project?.id ?? []))) {
        const mine = [h.hero, ...h.rest].filter((l) => l?.project?.id === id);
        const seen = mine.filter((l) => l!.task?.state === "open").length + mine.reduce((n, l) => n + l!.others!, 0);
        expect(seen).toBe(underwayOf(wb, id, toDay(new Date(now))).length);
      }
      expect(h.rest.length).toBeLessThanOrEqual(3);
      const all = homeOf(wb, s, new Date(now), 999);
      // 过了日子的，一次只问一件
      expect([all.hero, ...all.rest].filter((l) => l?.ask?.answers.some((a) => a.choices)).length).toBe(Object.values(wb.tasks).some((t) => t.spaceId === s.id && isOverdue(t, toDay(new Date(now))) && asksNow(wb, t, now)) ? 1 : 0);
      // 有到日子的回访，前两格里一定看得到一个
      if ([all.hero, ...all.rest].some((l) => l?.urgent)) expect([h.hero, ...h.rest.slice(0, 2)].some((l) => l?.urgent)).toBe(true);
    }
  }), LONG);

test("首页的话不说两遍，最多四件；没说到的都在全部任务里：没结束的任务恰好一次", () =>
  prop((_p, wb, _op, now) => {
    const at = new Date(now);
    for (const s of Object.values(wb.spaces)) {
      const h = homeOf(wb, s, at);
      const t = todayOf(wb, s, at);
      const lines = [h.hero, ...h.rest, ...h.out].flatMap((l) => l ?? []);
      const said = [...t.first, ...t.then, ...t.spare];
      expect(new Set(said.map((x) => x.id)).size).toBe(said.length);
      expect(said.length).toBeLessThanOrEqual(4);
      for (const x of said) expect(x.state).toBe("open");
      const listed = taskGroups(wb, s, at);
      const live = Object.values(wb.tasks).filter((x) => x.spaceId === s.id && isLive(x));
      expect(listed.flatMap((g) => g.tasks.map((x) => x.id)).sort()).toEqual(live.map((x) => x.id).sort());
      // 组名说的就是组里每一件的样子
      for (const g of listed) for (const x of g.tasks) expect(g.id).toBe(isPaused(wb.projects[x.projectId ?? ""]) ? "paused" : isFolded(wb, x, at) ? "folded" : x.state);
      for (const x of said) expect(listed[0]!.tasks).toContain(x);
      // 正在问你的，不再劝你去做
      for (const l of lines) if (l.ask && l.task) expect(said).not.toContain(l.task);
      expect(t.mood === 0).toBe(!h.hero);
      expect(!!t.ask || t.first.length > 0).toBe(!!h.hero);
      // 今天到期、又能动手的，要么说到，要么已经说满了
      const due = Object.values(wb.tasks).filter((x) => x.spaceId === s.id && x.state === "open" && x.when?.to === toDay(at) && !isPaused(wb.projects[x.projectId ?? ""]) && !lines.some((l) => l.ask && l.task === x));
      if (due.length) expect(said.some((x) => due.includes(x)) || said.filter((x) => heft(wb, x) > 1).length > 0).toBe(true);
    }
  }), LONG);

test("任务归属始终成立：同一个空间、指向存在的项目，存一遍读回来不变", () =>
  prop((_p, wb) => {
    for (const t of Object.values(wb.tasks)) {
      expect(wb.spaces[t.spaceId]).toBeDefined();
      if (t.projectId) expect(wb.projects[t.projectId]?.spaceId).toBe(t.spaceId);
      expect(t.state === "waiting").toBe(!!t.wait);
    }
    for (const p of Object.values(wb.projects)) if (p.areaId) expect(wb.areas[p.areaId]?.spaceId).toBe(p.spaceId);
    expect(nextOf(JSON.parse(JSON.stringify(wb)), "none")).toBeUndefined();
  }), LONG);

test("只写变化的行，读回来和写之前一样，撤销以后也一样", () =>
  fc.assert(fc.property(fc.array(raw, { minLength: 20, maxLength: 50, size: "max" }), (rs) => {
    // 和 Go 那边一样：已有的行原地改，新的行接在后面
    const db = new Map<string, { table: string; id: string; body: string }>();
    const write = ({ put, del }: ReturnType<typeof diff>) => {
      for (const k of del) expect(db.delete(`${k.table}/${k.id}`)).toBe(true);
      for (const r of put) db.set(`${r.table}/${r.id}`, r);
    };
    let wb = rs.length % 2 ? start() : seed();
    write(diff(null, wb));
    let saved = wb;
    rs.forEach((r, i) => {
      // 接近上限时最早的改动会被丢掉，也要跟着删
      if (i === 0) wb = { ...wb, changes: [...Array(MAX_CHANGES - 5)].map(() => ({ at: clock(0), before: [], entries: [] })) };
      wb = apply(wb, toOp(wb, r, clock(i)), clock(i)).wb;
      // 有时攒几步一起存
      if (r.a % 3 === 0) return;
      write(diff(saved, wb));
      saved = wb;
      expect(fromRows([...db.values()])).toEqual(JSON.parse(JSON.stringify(wb)));
      // 重新打开以后接着改，不会撞上旧的编号
      if (r.a % 7 === 0) wb = saved = fromRows([...db.values()]);
    });
    expect(diff(wb, wb)).toEqual({ put: [], del: [] });
  }), { numRuns: Math.ceil(RUNS / 10) }), LONG);

// 每一份都查：这一份自己有没有走遍
run("随机操作走到了每个状态、每种操作，不是空转", () => {
  if (process.env.SHOW) console.log(Object.entries(stats).sort().map(([k, v]) => `${k} ${v}`).join("\n"));
  for (const kind of kinds) for (const s of all) expect(stats[`走到 ${kind}/${s}`] ?? 0).toBeGreaterThan(20);
  const ops = KS.map((k) => (["loose", "later", "force", "sent"].includes(k) ? "task" : k === "pause" ? "set-state" : k)).filter((k) => k !== "speak");
  for (const k of ops) expect([k, (stats[`做成 ${k}`] ?? 0) > 10]).toEqual([k, true]);
});
