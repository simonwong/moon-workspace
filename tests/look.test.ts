import { describe, expect, test } from "bun:test";
import { type Answer, look } from "../src/ai/look";
import { type Op, type Workbench, apply, empty, turnOf } from "../src/domain/model";

const NOW = "2026-12-22T10:00:00.000Z";
const now = new Date(NOW);
const run = (wb: Workbench, ...ops: Op[]) => ops.reduce((w, op) => { const r = apply(w, op, NOW); if (r.refused) throw new Error(r.tell); return r.wb; }, wb);
const find = <T extends { id: string }>(rows: Record<string, T>, is: (x: T) => boolean) => Object.values(rows).find(is)!.id;

/** 两个空间，各有一套领域、项目、任务、记忆。工作那个里的每段字都带“机密” */
function bench() {
  let wb = run(empty(), { do: "space", name: "机密工作" });
  const work = wb.activeSpaceId;
  wb = run(wb, { do: "area", spaceId: work, name: "机密领域" });
  const workArea = find(wb.areas, () => true);
  wb = run(wb,
    { do: "set-background", id: work, background: "机密背景" },
    { do: "project", spaceId: work, areaId: workArea, name: "机密项目", kind: "app", first: { say: "机密第一步" } },
    { do: "task", spaceId: work, draft: { say: "机密周报" } },
    { do: "remember", spaceId: work, text: "机密记忆" },
    { do: "space", name: "个人" });
  const mine = wb.activeSpaceId;
  wb = run(wb, { do: "area", spaceId: mine, name: "应用" });
  const area = find(wb.areas, (a) => a.spaceId === mine);
  wb = run(wb,
    { do: "set-background", id: mine, background: "今年先做完一个" },
    { do: "project", spaceId: mine, areaId: area, name: "甲应用", kind: "app", first: { say: "补上邮箱" } },
    { do: "project", spaceId: mine, name: "乙站", kind: "site", first: { say: "买域名" } },
    { do: "task", spaceId: mine, draft: { say: "剪头发" } },
    { do: "remember", spaceId: mine, text: "周末不排事" });
  const app = find(wb.projects, (p) => p.name === "甲应用"), site = find(wb.projects, (p) => p.name === "乙站");
  return { wb, work, workArea, workProject: find(wb.projects, (p) => p.spaceId === work), mine, area, app, site, hair: find(wb.tasks, (t) => t.say === "剪头发") };
}
type Item = Record<string, unknown> & { id: string };
const go = (wb: Workbench, tool: string, args: unknown): Answer => look(wb, tool, typeof args === "string" ? args : JSON.stringify(args), now);
function seen(wb: Workbench, tool: string, args: unknown) {
  const r = go(wb, tool, args);
  if (!r.ok) throw new Error(r.why);
  return r.body as { total: number; items: Item[] };
}
const why = (r: Answer) => { if (r.ok) throw new Error("不该答成"); return r.why; };
const names = (items: Item[]) => items.map((x) => x.title ?? x.name ?? x.text);
const TYPES = ["space", "area", "project", "task", "memory"];

describe("看哪些空间", () => {
  const b = bench();

  test("不写就是全部，写了只看那一个", () => {
    expect(names(seen(b.wb, "list", { type: "space" }).items)).toEqual(["机密工作", "个人"]);
    for (const type of TYPES) {
      const every = seen(b.wb, "list", { type }), mine = seen(b.wb, "list", { type, space_id: b.mine });
      expect(mine.items.length).toBeGreaterThan(0);
      expect(every.total).toBeGreaterThan(mine.total);
      expect(JSON.stringify(mine)).not.toContain("机密");
    }
    expect(names(seen(b.wb, "list", { type: "task", space_id: b.work }).items)).toEqual(["机密第一步", "机密周报"]);
    expect(why(go(b.wb, "list", { type: "task", space_id: "x999" }))).toBe("没有 x999 这个空间");
  });
  test("按编号看，哪个空间的都行；没有的说没有", () => {
    expect(names(seen(b.wb, "get", { ids: [b.work, b.workProject, b.workArea, b.app] }).items)).toEqual(["机密工作", "机密项目", "机密领域", "甲应用"]);
    for (const id of ["x999", "", "__proto__", "constructor", "toString"]) expect(seen(b.wb, "get", { ids: [id] }).items).toEqual([{ id, why: "没有这个编号" }]);
  });
});

describe("列出来", () => {
  const b = bench();
  const list = (args: object, wb = b.wb) => seen(wb, "list", { space_id: b.mine, ...args });

  test("按领域、项目、名字筛选", () => {
    expect(names(list({ type: "project", area_id: b.area }).items)).toEqual(["甲应用"]);
    expect(names(list({ type: "task", area_id: b.area }).items)).toEqual(["补上邮箱"]);
    expect(names(list({ type: "task", project_id: b.site }).items)).toEqual(["买域名"]);
    expect(names(list({ type: "task", query: " 头发 " }).items)).toEqual(["剪头发"]);
    expect(names(list({ type: "memory", query: "周末" }).items)).toEqual(["周末不排事"]);
    // 空的等于没写
    expect(seen(b.wb, "list", { type: "task", state: [], space_id: "", query: "" })).toEqual(seen(b.wb, "list", { type: "task" }));
  });
  test("结束的默认不列，写了状态才列", () => {
    const wb = run(b.wb, { do: "finish", id: b.hair }, { do: "set-state", id: b.site, state: "dropped" });
    expect(names(list({ type: "project" }, wb).items)).toEqual(["甲应用"]);
    expect(names(list({ type: "project", state: ["dropped"] }, wb).items)).toEqual(["乙站"]);
    expect(names(list({ type: "task" }, wb).items)).not.toContain("剪头发");
    expect(names(list({ type: "task", state: ["done"] }, wb).items)).toEqual(["剪头发"]);
    // 跳过的提议也是放弃
    const skipped = { ...wb, tasks: { ...wb.tasks, [b.hair]: { ...wb.tasks[b.hair]!, state: "declined" as const } } };
    expect(list({ type: "task", state: ["dropped"], query: "剪" }, skipped).items).toMatchObject([{ id: b.hair, state: "dropped" }]);
  });
  test("在做的照应用的先后，再是候选，要紧的在前，结束的最后", () => {
    const wb = run(b.wb,
      { do: "task", spaceId: b.mine, projectId: b.app, draft: { say: "截图" }, later: true },
      { do: "task", spaceId: b.mine, projectId: b.app, draft: { say: "改图标", priority: "high" }, later: true },
      { do: "task", spaceId: b.mine, draft: { say: "已经做完" } },
      { do: "lead", id: b.hair });
    const done = run(wb, { do: "finish", id: find(wb.tasks, (t) => t.say === "已经做完") });
    const got = names(list({ type: "task", state: ["open", "candidate", "done"] }, done).items);
    const turn = turnOf(done, b.mine, "2026-12-22").map((t) => t.say);
    expect(turn[0]).toBe("剪头发");
    expect(got).toEqual([...turn, "改图标", "截图", "已经做完"]);
  });
  test("最多 50 件，另外说一共几件", () => {
    const wb = run(b.wb, ...Array.from({ length: 60 }, (_, i): Op => ({ do: "task", spaceId: b.mine, draft: { say: `杂事 ${i}` } })));
    const r = list({ type: "task" }, wb);
    expect([r.total, r.items.length]).toEqual([63, 50]);
  });
  test("长的说明不在里面，按编号看才有", () => {
    const wb = run(b.wb, { do: "edit-project", id: b.app, patch: { memo: "很长的说明", goal: "上架", links: [{ url: "https://a.example.com" }] } }, { do: "wait", id: b.hair, on: "理发师回话", days: 2 });
    expect(JSON.stringify(list({ type: "project" }, wb))).not.toContain("很长的说明");
    expect(JSON.stringify(list({ type: "space" }, wb))).not.toContain("今年先做完一个");
    const got = seen(wb, "get", { ids: [b.mine, b.app, b.hair, b.area] }).items;
    expect(got).toMatchObject([
      { type: "space", name: "个人", background: "今年先做完一个" },
      { type: "project", name: "甲应用", kind: "app", state: "build", area_id: b.area, goal: "上架", memo: "很长的说明", links: [{ url: "https://a.example.com/", name: "a.example.com" }] },
      { type: "task", title: "剪头发", state: "waiting", wait_for: "理发师回话", wait_until: "2026-12-24" },
      { type: "area", name: "应用", space_id: b.mine },
    ]);
  });
});

test("参数错了，说清楚错在哪", () => {
  const b = bench();
  const no = (tool: string, args: unknown) => why(go(b.wb, tool, args));
  expect(no("list", "{")).toBe("参数不是 JSON");
  expect(no("change", {})).toBe("没有 change 这个工具");
  expect(no("list", {})).toContain("type");
  expect(no("list", { type: "note" })).toContain("type");
  expect(no("list", { type: "task", status: "open" })).toContain("status");
  expect(no("get", { ids: [] })).toContain("ids");
  expect(no("get", { ids: Array(11).fill(b.app) })).toContain("ids");
  // 用不上的条件不能悄悄不管
  expect(no("list", { type: "project", state: ["open"] })).toBe("project 没有 open 这个状态，有的是：build、iterate、care、paused、completed、dropped");
  expect(no("list", { type: "project", project_id: b.app })).toBe("列 project 时不能写 project_id");
  expect(no("list", { type: "memory", area_id: b.area, state: ["open"] })).toBe("列 memory 时不能写 state、area_id");
});
