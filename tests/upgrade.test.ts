import { describe, expect, test } from "bun:test";
import type { Kind } from "../src/domain/lifecycle";
import { apply, empty, isLive, tasksOf } from "../src/domain/model";
import { catchUp, fromRows, isOld } from "../src/domain/rows";
import { openWith } from "../src/domain/store";
import { type Bench4, type Project4, type Task4, STAGES, upgrade } from "../src/domain/upgrade";
import { homeOf, lineOf } from "../src/domain/view";
import type { Key, Row } from "../src/mygo";

/** 第 4 版的数据换成现在的 */
const AT = new Date(2026, 11, 20, 10).toISOString();
const NOW = new Date(2026, 11, 24, 10);
const old = (projects: Partial<Project4>[], tasks: Partial<Task4>[] = [], more: Partial<Bench4> = {}): Bench4 => ({
  ...(empty() as unknown as Bench4), version: 4, activeSpaceId: "x1", seq: 100,
  spaces: { x1: { id: "x1", name: "个人", pos: 0, order: [] } },
  projects: Object.fromEntries(projects.map((p, i) => { const id = `x${i + 10}`; return [id, { id, spaceId: "x1", name: `甲${i}`, kind: "app", stage: "build", since: AT, visits: [{ stage: p.stage ?? "build", at: AT }], ...p } as Project4]; })),
  tasks: Object.fromEntries(tasks.map((t, i) => { const id = `x${i + 50}`; return [id, { id, spaceId: "x1", say: `事${i}`, owner: "me", state: "open", at: AT, ...t } as Task4]; })),
  ...more,
});
const only = (p: Partial<Project4>, tasks?: Partial<Task4>[]) => { const wb = upgrade(old([p], tasks)); return { wb, p: wb.projects.x10!, tasks: tasksOf(wb, "x10") }; };

describe("旧阶段换成状态", () => {
  test("每种类型的每个阶段，都换得过去，而且首页照常打开", () => {
    const rows = (Object.keys(STAGES) as Kind[]).flatMap((kind) => STAGES[kind].map((stage) => ({ kind, stage })));
    const wb = upgrade(old(rows));
    expect(rows.map(({ kind, stage }, i) => `${kind} ${stage} ${wb.projects[`x${i + 10}`]!.state}`)).toEqual([
      "app build build", "app review build", "app live iterate", "app care care", "app completed completed", "app dropped dropped",
      "site build build", "site index iterate", "site grow iterate", "site watch iterate", "site care care", "site completed completed", "site dropped dropped",
      "tool build build", "tool trial iterate", "tool care care", "tool completed completed", "tool dropped dropped",
      "ongoing active iterate", "ongoing care care", "ongoing completed completed", "ongoing dropped dropped",
      "other active build", "other completed completed", "other dropped dropped",
    ]);
    homeOf(wb, wb.spaces.x1!, NOW);
    expect(JSON.stringify(wb)).not.toContain('"stage"');
  });
  test("等审核的：没上架过算开发，上架过算迭代，都补一件在等的任务，回访日子不变", () => {
    const first = only({ stage: "review" });
    expect([first.p.state, first.tasks]).toMatchObject(["build", [{ say: "提交 甲0 到商店审核", state: "waiting", wait: { on: "商店审核", until: "2026-12-22" } }]]);
    expect(lineOf(first.wb, first.p, NOW)!.ask!.answers[0]!.label).toBe("通过了");
    const passed = apply(first.wb, { do: "finish", id: first.tasks[0]!.id }, NOW.toISOString()).wb;
    expect(passed.projects.x10!.state).toBe("iterate");
    const again = only({ stage: "review", visits: [{ stage: "build", at: AT }, { stage: "live", at: AT }, { stage: "review", at: AT }] });
    expect([again.p.state, again.tasks.length]).toEqual(["iterate", 1]);
  });
  test("原来在等回访的，变成等待的任务", () => {
    for (const [kind, stage, on, until] of [["app", "live", "用户反馈", "2027-01-03"], ["site", "index", "搜索引擎收录", "2027-01-17"], ["site", "watch", "搜索表现", "2027-01-17"], ["tool", "trial", "实际使用", "2027-01-03"]] as const)
      expect(only({ kind, stage }).tasks).toMatchObject([{ state: "waiting", wait: { on, until } }]);
    expect(only({ kind: "site", stage: "grow" }).tasks).toEqual([]);
  });
  test("暂停就是暂停，恢复时回到换算出来的那个；结束了的不会变成暂停", () => {
    const { wb, p } = only({ kind: "site", stage: "grow", paused: true });
    expect([p.state, p.visits.map((v) => v.state)]).toEqual(["paused", ["iterate", "paused"]]);
    expect("paused" in p).toBe(false);
    wb.tasks.x50 = { id: "x50", spaceId: "x1", projectId: "x10", say: "接着改", owner: "me", state: "candidate", at: AT };
    expect(apply({ ...wb, tasks: { ...wb.tasks } }, { do: "accept", id: "x50" }, NOW.toISOString()).wb.projects.x10!.state).toBe("iterate");
    expect(only({ stage: "dropped", paused: true }).p.state).toBe("dropped");
  });
  test("手上带着阶段事件的任务，做完还是一样的结果；做完了的不留旧栏", () => {
    const { wb, tasks } = only({}, [{ projectId: "x10", fires: "submitted" }, { projectId: "x10", fires: "submitted", state: "done", closedAt: AT }]);
    expect(tasks[0]).toMatchObject({ awaits: "review", ships: true });
    expect(JSON.stringify(wb)).not.toContain("fires");
  });
  test("任务、原话、说明一样不少；你改写过的阶段说明跟着过来", () => {
    const from = old([{ kind: "site", stage: "grow", memo: "约定", goal: "稳", links: [{ url: "https://a.example" }] }], [{ projectId: "x10" }, {}, { state: "done", closedAt: AT }], {
      notes: { "site.grow": "一次改一页", "site.care": "别管", "ongoing.active": "慢慢来", "other.active": "做完为止" },
      entries: [{ id: "x90", at: AT, text: "说过的", on: "x10" }],
      changes: [{ at: AT, before: [], entries: [] }],
    });
    const copy = JSON.stringify(from);
    const wb = upgrade(from);
    expect(JSON.stringify(from)).toBe(copy);
    expect([wb.entries, Object.keys(wb.tasks), wb.changes]).toEqual([from.entries, ["x50", "x51", "x52"], []]);
    expect(wb.projects.x10).toMatchObject({ memo: "约定", goal: "稳", links: [{ url: "https://a.example" }] });
    expect(wb.notes).toEqual({ "site.iterate": "一次改一页", "site.care": "别管", "ongoing.iterate": "慢慢来", "other.build": "做完为止" });
  });
});

describe("打开旧数据", () => {
  const from = old([{ stage: "review" }, { stage: "care" }], [{ projectId: "x11", fires: "submitted" }], { changes: [{ at: AT, before: [], entries: [] }] });
  const rows: Row[] = [
    ...(["version", "activeSpaceId", "seq", "digests", "notes"] as const).map((k) => ({ table: "meta", id: k, body: JSON.stringify(from[k]) })),
    ...(["spaces", "projects", "tasks"] as const).flatMap((t) => Object.entries(from[t]).map(([id, x]) => ({ table: t, id, body: JSON.stringify(x) }))),
    { table: "changes", id: "c1", body: JSON.stringify(from.changes[0]) },
  ];
  /** 和 Go 那边一样按行存 */
  const db = (start: Row[]) => {
    const kept = new Map(start.map((r) => [`${r.table}/${r.id}`, r]));
    let rev = 7;
    let saves = 0;
    return {
      kept, saves: () => saves,
      load: async () => ({ rev, rows: [...kept.values()], waiting: "" }),
      save: async (at: number, put: Row[], del: Key[]) => {
        if (at !== rev) return { rev, conflict: true };
        saves++;
        for (const k of del) expect(kept.delete(`${k.table}/${k.id}`)).toBe(true);
        for (const r of put) kept.set(`${r.table}/${r.id}`, r);
        return { rev: ++rev, conflict: false };
      },
      seeded: async () => {},
    };
  };
  const never = { old: () => null, fresh: () => { throw new Error("不该用自带的内容"); } };
  test("换好马上存回去，再打开就是新的，不再换；接着改也存得上", async () => {
    expect(isOld(rows)).toBe(true);
    const d = db(rows);
    const bench = await openWith(d as never, never, () => {});
    expect(d.saves()).toBe(1);
    expect(d.kept.get("spaces/x1")!.body).toBe(rows.find((r) => r.table === "spaces")!.body);
    const stored = [...d.kept.values()];
    expect([isOld(stored), fromRows(stored), stored.some((r) => r.table === "changes")]).toEqual([false, JSON.parse(JSON.stringify(bench.initial)), false]);
    const again = await openWith(d as never, never, () => {});
    expect([d.saves(), again.initial]).toEqual([1, fromRows(stored)]);
    const next = apply(again.initial, { do: "set-state", id: "x11", state: "paused" }, NOW.toISOString()).wb;
    again.save(next);
    await again.settled();
    expect(fromRows([...d.kept.values()]).projects.x11!.state).toBe("paused");
  });
  test("两台 Mac 各自换，结果一模一样，不会变成“两边都改过”", () => {
    const one = catchUp(rows, fromRows(rows));
    expect(catchUp(rows, fromRows(rows))).toEqual(one);
  });
  test("更新的版本不打开", () => expect(() => fromRows([{ table: "meta", id: "version", body: "6" }])).toThrow("不认识的数据版本"));
  test("换完以后没有一件手上的事丢了", () => expect(Object.values(fromRows(rows).tasks).filter(isLive).length).toBe(2));
});
