import { describe, expect, test } from "bun:test";
import { addDays, greet, toDay } from "../src/domain/dates";
import { type Op, type Plan, type Workbench, apply, empty } from "../src/domain/model";
import { todayOf } from "../src/domain/view";

/** 首页说的话：今天忙不忙，先做哪件，哪几件一起做，有时间再做什么。时间从 2026-12-24 上午起 */
const day = (n: number) => new Date(new Date(2026, 11, 24, 10).getTime() + n * 86_400_000);
const act = (wb: Workbench, op: Op, n = 0) => { const r = apply(wb, op, day(n).toISOString()); if (r.refused) throw new Error(r.tell); return r.wb; };
const start = (max = 3) => act(empty(), { do: "space", name: "个人", max, foldAfterDays: null }, -30);
type Draft = Partial<Extract<Op, { do: "task" }>["draft"]>;
let tick = 0;
const add = (wb: Workbench, say: string, more: Draft = {}, projectId?: string) => act(wb, { do: "task", spaceId: wb.activeSpaceId, projectId, draft: { say, ...more }, later: false }, -1 + ++tick / 1e5);
const task = (wb: Workbench, say: string) => Object.values(wb.tasks).find((t) => t.say === say)!;
const on = (n: number) => { const d = addDays(toDay(day(0)), n); return { when: { text: d, from: d, to: d } }; };
const now = (wb: Workbench, n = 0) => todayOf(wb, wb.spaces[wb.activeSpaceId]!, day(n));
const says = (wb: Workbench, n = 0) => { const t = now(wb, n); return { forced: t.forced, first: t.first.map((x) => x.say), then: t.then.map((x) => x.say), pressing: t.pressing, why: t.why, more: t.more }; };
const planned = (wb: Workbench, picks: [string, string, true?][]): Workbench => ({ ...wb, plans: { [wb.activeSpaceId]: { day: toDay(day(0)), at: day(0).toISOString(), picks: picks.map(([say, why, along]) => ({ id: task(wb, say).id, born: task(wb, say).at, why, ...(along && { with: true }) })) } satisfies Plan } });

test("照钟点打招呼：早上、下午、晚上", () => {
  expect([3, 7, 11, 12, 17, 18, 23].map((h) => greet(new Date(2026, 11, 24, h)))).toEqual(["夜深了", "早上好", "早上好", "下午好", "下午好", "晚上好", "晚上好"]);
});

describe("今天有多满", () => {
  const mood = (wb: Workbench, n = 0) => { const t = now(wb, n); return [t.mood, t.line]; };
  test("没有要做的；手上开着很多件，但没有赶着要的，还是悠闲", () => {
    expect(mood(start())).toEqual([0, "今天没有要做的，可以歇一歇。"]);
    let wb = start();
    for (let i = 0; i < 12; i++) wb = add(wb, `事 ${i}`);
    expect(mood(wb)).toEqual([1, "今天很悠闲，没有赶着要的事。"]);
  });
  test("标了高不算赶；明天到期的算半件，今天到期的、标了紧急的算一件", () => {
    let wb = add(add(start(), "甲", { priority: "high" }), "乙", on(1));
    expect(mood(wb)).toEqual([2, "今天不算忙，1 件明天到期。"]);
    wb = add(wb, "丙", on(0));
    wb = add(wb, "丁", { priority: "urgent" });
    expect(mood(wb)).toEqual([3, "今天有点忙，1 件今天到期、1 件标了紧急。"]);
    for (const s of ["戊", "己"]) wb = add(wb, s, on(0));
    expect(mood(wb)).toEqual([4, "今天很忙，3 件今天到期、1 件标了紧急。"]);
  });
  test("做完就松下来，并说做完了几件；到了明天从头算", () => {
    let wb = add(add(start(), "甲", on(0)), "乙");
    wb = act(wb, { do: "finish", id: task(wb, "甲").id });
    expect(mood(wb)).toEqual([1, "今天做完了 1 件，剩下的都不急。"]);
    expect(mood(wb, 1)[1]).toBe("今天很悠闲，没有赶着要的事。");
    expect(mood(act(wb, { do: "finish", id: task(wb, "乙").id }))).toEqual([0, "今天做完了 2 件，没有别的了。"]);
  });
  test("暂停的项目里到期的不算", () => {
    let wb = act(start(), { do: "project", spaceId: "x1", name: "项目", kind: "other", first: { say: "甲", ...on(0) } }, -1);
    expect(now(wb).mood).toBe(2);
    wb = act(wb, { do: "pause", id: Object.keys(wb.projects)[0]! });
    expect(now(wb).mood).toBe(0);
  });
});

describe("先做哪件，哪几件一起做", () => {
  test("没有 AI：平常的只说一件，其余是有时间再做；弱的理由不说", () => {
    const wb = add(add(add(add(start(), "甲"), "乙"), "丙"), "丁");
    expect(says(wb)).toEqual({ forced: false, first: ["甲"], then: ["乙", "丙"], pressing: false, why: "", more: 1 });
  });
  test("今天都得做的放在一起说，最多三件；放不下的说成做完再接着，不说有时间", () => {
    let wb = start();
    for (const s of ["甲", "乙", "丙", "丁"]) wb = add(wb, s, on(0));
    wb = add(wb, "闲事");
    expect(says(wb)).toMatchObject({ forced: true, first: ["甲", "乙", "丙"], then: ["丁"], pressing: true, why: "最晚今天", more: 1 });
  });
  test("没有 AI：同一个项目里你也标了高的，说可以一起做；只是跟着项目高的不说", () => {
    let wb = act(start(), { do: "project", spaceId: "x1", name: "项目", kind: "other", first: { say: "甲", priority: "high" } }, -2);
    const [id] = Object.keys(wb.projects);
    wb = add(add(wb, "乙", {}, id), "丙", { priority: "high" }, id);
    expect(says(wb).first).toEqual(["甲", "丙"]);
    wb = act(wb, { do: "edit-project", id: id!, patch: { priority: "high" } });
    expect(says(wb).first).toEqual(["甲", "丙"]);
  });
  test("AI 排了：照它说的一起做，理由用它的；第一件做完，后面的顶上来", () => {
    let wb = planned(add(add(add(add(start(), "甲"), "乙"), "丙"), "丁"), [["丙", "挡着别的"], ["丁", "顺路", true], ["甲", "不急"]]);
    expect(says(wb)).toEqual({ forced: false, first: ["丙", "丁"], then: ["甲", "乙"], pressing: false, why: "挡着别的", more: 0 });
    wb = act(wb, { do: "finish", id: task(wb, "丙").id });
    expect(says(wb)).toMatchObject({ first: ["丁"], why: "顺路" });
  });
  test("你说过先做它的，凭这句；标紧急的说标了紧急", () => {
    let wb = add(add(start(), "甲", { priority: "urgent" }), "乙", { priority: "urgent" });
    expect(says(wb).why).toBe("你标了紧急");
    wb = act(wb, { do: "lead", id: task(wb, "乙").id });
    expect(says(wb)).toMatchObject({ first: ["乙", "甲"], why: "你说过先做它" });
  });
  test("很忙的时候不劝你多做；件数不超过空间的设定", () => {
    let wb = start(6);
    for (const s of ["甲", "乙", "丙"]) wb = add(wb, s, on(0));
    for (const s of ["丁", "戊"]) wb = add(wb, s, { priority: "urgent" });
    wb = add(wb, "闲事");
    const t = says(wb);
    expect([...t.first, ...t.then]).not.toContain("闲事");
    expect(t.more).toBe(1);
    const small = says(add(add(add(start(1), "甲", on(0)), "乙", on(0)), "丙", on(0)));
    expect([small.first.length + small.then.length, small.more]).toEqual([2, 1]);
  });
  test("要你定的不混在句子里", () => {
    const wb = add(add(start(), "甲", on(-1)), "乙");
    const t = now(wb);
    expect([t.first.map((x) => x.say), t.asks.map((l) => l.task!.say)]).toEqual([["乙"], ["甲"]]);
    const only = now(add(start(), "甲", on(-1)));
    expect([only.ask!.task!.say, only.first.length]).toEqual(["甲", 0]);
  });
});
