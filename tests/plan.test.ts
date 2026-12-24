import { describe, expect, test } from "bun:test";
import { readPlan } from "../src/ai/arrange";
import { type Change, plan } from "../src/ai/changes";
import { benchLines, brief, homeLines } from "../src/ai/context";
import { toDay } from "../src/domain/dates";
import { STATES } from "../src/domain/lifecycle";
import { type Op, type Plan, type Workbench, MAX_BACKGROUND, MAX_NOTE, apply, ask, empty, tasksOf, turnOf, underwayOf, unseenOf } from "../src/domain/model";
import { diff, fromRows } from "../src/domain/rows";
import { homeOf, isFolded, meansOf, todayOf } from "../src/domain/view";

/** 项目的优先级、做完以后、状态的说明、AI 排的今天。时间都是给定的，从 2026-12-24 上午起 */
const day = (n: number) => new Date(new Date(2026, 11, 24, 10).getTime() + n * 86_400_000);
const act = (wb: Workbench, op: Op, n = 0) => { const r = apply(wb, op, day(n).toISOString()); if (r.refused) throw new Error(r.tell); return r.wb; };
const tell = (wb: Workbench, op: Op, n = 0) => apply(wb, op, day(n).toISOString()).tell;
const start = () => act(empty(), { do: "space", name: "个人" }, -30);
const task = (wb: Workbench, say: string) => Object.values(wb.tasks).find((t) => t.say === say)!;
const add = (wb: Workbench, say: string, n = 0, more: Partial<Extract<Op, { do: "task" }>["draft"]> = {}, projectId?: string, later = false) =>
  act(wb, { do: "task", spaceId: wb.activeSpaceId, projectId, draft: { say, ...more }, later }, n);
const project = (wb: Workbench, name: string, n = 0, kind: "other" | "app" = "other") => {
  const next = act(wb, { do: "project", spaceId: wb.activeSpaceId, name, kind, first: { say: `${name}第一件` } }, n);
  return { wb: next, id: Object.values(next.projects).find((p) => p.name === name)!.id };
};
const order = (wb: Workbench, n = 0) => turnOf(wb, wb.activeSpaceId, toDay(day(n))).map((t) => t.say);
const home = (wb: Workbench, n = 0) => homeOf(wb, wb.spaces[wb.activeSpaceId]!, day(n));

describe("项目的优先级", () => {
  const two = () => { const a = project(start(), "甲"); return { ...project(a.wb, "乙", 1), a: a.id }; };
  test("没定的任务跟着项目走，理由说清是项目标的", () => {
    const { wb, id } = two();
    expect(order(wb, 2)).toEqual(["甲第一件", "乙第一件"]);
    const up = act(wb, { do: "edit-project", id, patch: { priority: "high" } }, 2);
    expect(order(up, 2)).toEqual(["乙第一件", "甲第一件"]);
    expect(home(up, 2).why).toBe("项目标了高");
    expect(task(up, "乙第一件").priority).toBeUndefined();
    expect(order(act(up, { do: "edit-project", id, patch: { priority: undefined } }, 3), 3)).toEqual(["甲第一件", "乙第一件"]);
  });
  test("任务自己定了的，照自己的", () => {
    let { wb, id } = two();
    wb = act(wb, { do: "edit-project", id, patch: { priority: "high" } }, 2);
    wb = act(wb, { do: "edit-task", id: task(wb, "乙第一件").id, patch: { priority: "low" } }, 2);
    expect(order(wb, 2)).toEqual(["甲第一件", "乙第一件"]);
  });
  test("同一个项目里，自己标了高的那件，不说成“标高得早”", () => {
    let { wb, id } = two();
    wb = add(wb, "丙", 2, { priority: "high" }, id);
    wb = add(wb, "丁", 3, {}, id);
    wb = act(wb, { do: "edit-project", id, patch: { priority: "high" } }, 4);
    wb = act(wb, { do: "drop-task", id: task(wb, "乙第一件").id }, 4);
    expect(order(wb, 4).slice(0, 2)).toEqual(["丙", "丁"]);
    expect(home(wb, 4).why).toBe("你标了高");
  });
  test("说过先做的，后来别的项目标了高，就让给它；先标高再说先做的，不让", () => {
    const { wb, id, a } = two();
    const led = act(wb, { do: "lead", id: task(wb, "甲第一件").id }, 2);
    expect(order(act(led, { do: "edit-project", id, patch: { priority: "high" } }, 3), 3)[0]).toBe("乙第一件");
    const high = act(wb, { do: "edit-project", id, patch: { priority: "high" } }, 2);
    expect(order(act(high, { do: "lead", id: task(wb, "甲第一件").id }, 3), 3)[0]).toBe("甲第一件");
    expect(high.projects[a]!.priority).toBeUndefined();
  });
  test("能撤销，也存得下来", () => {
    const { wb, id } = two();
    const up = act(wb, { do: "edit-project", id, patch: { priority: "urgent" } }, 2);
    expect(fromRows(diff(null, up).put).projects[id]!.priority).toBe("urgent");
    expect(act(up, { do: "undo" }, 2).projects[id]!.priority).toBeUndefined();
  });
});

describe("做完以后", () => {
  const then = (wb: Workbench, say: string, next: string | undefined, n = 0) => act(wb, { do: "edit-task", id: task(wb, say).id, patch: { then: next } }, n);
  const finish = (wb: Workbench, say: string, n = 1) => act(wb, { do: "finish", id: task(wb, say).id }, n);
  test("独立任务做完，接着那件就开始", () => {
    const wb = finish(add(start(), "买木板", 0, { then: "钉架子" }), "买木板");
    expect(task(wb, "钉架子")).toMatchObject({ state: "open", from: task(wb, "买木板").id, projectId: undefined });
    expect(home(wb, 1).hero?.task?.say).toBe("钉架子");
  });
  test("项目手上没有别的就开始，不再另外提议；还有别的在做就先放候选", () => {
    const { wb, id } = project(start(), "甲", 0, "app");
    const one = finish(then(wb, "甲第一件", "接着的"), "甲第一件");
    expect(underwayOf(one, id, toDay(day(1))).map((t) => t.say)).toEqual(["接着的"]);
    expect(tasksOf(one, id).filter((t) => t.state === "proposed")).toEqual([]);
    const two = finish(then(add(wb, "另一件", 0, {}, id), "甲第一件", "接着的"), "甲第一件");
    expect(task(two, "接着的").state).toBe("candidate");
    expect(underwayOf(two, id, toDay(day(1))).map((t) => t.say)).toEqual(["另一件"]);
  });
  test("提示说得出接着哪件", () => {
    const wb = add(start(), "买木板", 0, { then: "钉架子" });
    expect(tell(wb, { do: "finish", id: task(wb, "买木板").id })).toContain("钉架子");
    expect(tell(wb, { do: "edit-task", id: task(wb, "买木板").id, patch: { then: undefined } })).toBe("已去掉做完以后的事");
  });
  test("没做完就放弃的、项目一起结束的，不会冒出来", () => {
    const wb = add(start(), "买木板", 0, { then: "钉架子" });
    expect(task(act(wb, { do: "drop-task", id: task(wb, "买木板").id }), "钉架子")).toBeUndefined();
    const p = project(start(), "甲");
    expect(task(act(then(p.wb, "甲第一件", "接着的"), { do: "set-state", id: p.id, state: "completed" }, 1), "接着的")).toBeUndefined();
  });
  test("点错了完成又恢复：没动过的那件一起收回，动过的留着，再做完也不会多出一件", () => {
    const wb = finish(add(start(), "买木板", 0, { then: "钉架子" }), "买木板");
    const back = act(wb, { do: "reopen", id: task(wb, "买木板").id, to: "open" }, 2);
    expect(task(back, "钉架子")).toBeUndefined();
    const used = act(wb, { do: "note", on: task(wb, "钉架子").id, text: "钉了一半" }, 1);
    const kept = act(used, { do: "reopen", id: task(wb, "买木板").id, to: "open" }, 2);
    expect(task(kept, "钉架子")).toBeDefined();
    expect(Object.values(finish(kept, "买木板", 3).tasks).filter((t) => t.say === "钉架子").length).toBe(1);
  });
  test("撤销做完，两件都回到原样", () => {
    const wb = add(start(), "买木板", 0, { then: "钉架子" });
    const back = act(finish(wb, "买木板"), { do: "undo" }, 1);
    expect(back.tasks).toEqual(wb.tasks);
  });
});

describe("状态的说明", () => {
  const care = STATES.site.find((s) => s.id === "care")!;
  const note = (text: string): Op => ({ do: "note-state", kind: "site", state: "care", text });
  test("每个状态都写着说明，也都放得下", () => {
    for (const s of Object.values(STATES).flat()) { expect(s.means).toBeTruthy(); expect(s.means.length).toBeLessThanOrEqual(MAX_NOTE); }
  });
  test("改写以后存得下来，AI 看到的是改写的；清空或写回一样的，就用原来的", () => {
    const base = act(start(), { do: "project", spaceId: Object.keys(start().spaces)[0]!, name: "小站", kind: "site" });
    const mine = act(base, note("只看有没有报错"));
    expect(meansOf(mine, "site", care)).toBe("只看有没有报错");
    expect(fromRows(diff(null, mine).put).notes).toEqual(mine.notes);
    const seen = brief(mine, mine.spaces[mine.activeSpaceId]!, undefined, day(0));
    expect(JSON.stringify(seen)).toContain("只看有没有报错");
    expect(JSON.stringify(seen)).not.toContain(care.means);
    for (const text of ["  ", care.means]) expect(act(mine, note(text)).notes).toEqual({});
    expect(meansOf(act(mine, { do: "undo" }), "site", care)).toBe(care.means);
  });
  test("太长的、没有的状态不收", () => {
    expect(apply(start(), note("长".repeat(MAX_NOTE + 1)), day(0).toISOString()).refused).toBe(true);
    expect(apply(start(), { do: "note-state", kind: "site", state: "没有" as never, text: "x" }, day(0).toISOString()).refused).toBe(true);
  });
  test("旧的数据里没有说明，照常打开", () => {
    const rows = diff(null, start()).put.filter((r) => r.id !== "notes");
    const old = fromRows(rows);
    expect(meansOf(old, "site", care)).toBe(care.means);
    expect(meansOf(act(old, note("我的")), "site", care)).toBe("我的");
  });
});

describe("AI 排的今天", () => {
  const four = () => ["甲", "乙", "丙", "丁"].reduce((w, say, i) => add(w, say, i - 5), start());
  const with_ = (wb: Workbench, picks: string[], n = 0): Workbench => ({
    ...wb, plans: { [wb.activeSpaceId]: { day: toDay(day(n)), at: day(n).toISOString(), picks: picks.map((say) => ({ id: task(wb, say).id, born: task(wb, say).at, why: `因为${say}` })) } satisfies Plan },
  });
  test("照它排的先后，理由用它写的；没挑的排在后面", () => {
    const wb = with_(four(), ["丙", "乙"]);
    expect(order(wb)).toEqual(["丙", "乙", "甲", "丁"]);
    expect(home(wb).why).toBe("因为丙");
  });
  test("你说过先做的、标了紧急的，不归它排；排好以后你再标高的，提到前面", () => {
    const wb = with_(four(), ["丙", "乙"]);
    const set = (say: string, priority: "high" | "urgent", w = wb) => act(w, { do: "edit-task", id: task(w, say).id, patch: { priority } }, 0.1);
    expect(order(act(wb, { do: "lead", id: task(wb, "丁").id }, 0.1))[0]).toBe("丁");
    expect(order(set("甲", "urgent"))[0]).toBe("甲");
    expect(order(set("甲", "high"))[0]).toBe("甲");
    // 排的时候就已经是高的，它看过了，照它的
    const seen = with_(act(four(), { do: "edit-task", id: task(four(), "甲").id, patch: { priority: "high" } }, -1), ["丙", "甲"]);
    expect(order(seen)[0]).toBe("丙");
  });
  test("排好以后才加、又标了高的，首页要说出来；说了先做的也是；没标的不说", () => {
    const say = (wb: Workbench) => { const t = todayOf(wb, wb.spaces[wb.activeSpaceId]!, day(0.1)); return [...t.first, ...t.then, ...t.spare].map((x) => x.say); };
    let { wb, id } = project(four(), "戊", 0.05);
    wb = with_(wb, ["丙", "乙"]);
    wb = add(add(wb, "消化问题", 0.05, {}, id), "随手记的", 0.05);
    expect(say(wb)).toEqual(["丙", "乙"]);
    // 项目标了高，名下没定的跟着高
    wb = act(wb, { do: "edit-project", id, patch: { priority: "high" } }, 0.06);
    expect(say(wb)).toEqual(["戊第一件", "消化问题", "丙", "乙"]);
    const lead = ["丁", "甲"].reduce((w, s, i) => act(w, { do: "lead", id: task(w, s).id }, 0.07 + i / 100), wb);
    expect(say(lead).slice(0, 2)).toEqual(["甲", "丁"]);
    const lines = homeLines(wb, wb.spaces[wb.activeSpaceId]!, day(0.1)).split("\n");
    expect(lines[0]).toContain(`[${task(wb, "消化问题").id}]`);
    expect(lines[1]).toContain(`[${task(wb, "随手记的").id}]`);
    expect(lines[2]).toContain("还没排进去");
  });
  test("排好以后手上多出来的，算没看过；排过一次就不算了，候选和做完的也不算", () => {
    const wb = with_(four(), ["丙", "甲"]);
    const at = (w: Workbench, h: number) => unseenOf(w, w.activeSpaceId, toDay(day(h))).map((t) => t.say);
    expect(at(wb, 0)).toEqual([]);
    const more = act(act(wb, { do: "task", spaceId: wb.activeSpaceId, draft: { say: "新来的" }, later: false }, 0.05), { do: "task", spaceId: wb.activeSpaceId, draft: { say: "以后再说" }, later: true }, 0.05);
    expect(at(more, 0.06)).toEqual(["新来的"]);
    const again = readPlan(JSON.stringify({ picks: [{ id: task(more, "甲").id, why: "先做" }], fold: [] }), more, more.spaces[more.activeSpaceId]!, day(0.06));
    const seen = { ...more, plans: { [more.activeSpaceId]: again } };
    expect(at(seen, 0.07)).toEqual([]);
    expect(at(act(seen, { do: "finish", id: task(more, "乙").id }, 0.08), 0.08)).toEqual([]);
    expect(at(act(seen, { do: "accept", id: task(more, "以后再说").id }, 0.08), 0.08)).toEqual(["以后再说"]);
  });
  test("过了今天就不算", () => expect(order(with_(four(), ["丙"]), 1)).toEqual(["甲", "乙", "丙", "丁"]));
  test("不进数据库，也不同步", () => {
    const wb = four();
    const put = diff(wb, with_(wb, ["丙"]));
    expect([put.put, put.del]).toEqual([[], []]);
  });
  test("排好以后接着用、撤销，安排都还在", () => {
    const wb = act(act(with_(four(), ["丙", "乙"]), { do: "finish", id: task(four(), "丙").id }, 0.1), { do: "undo" }, 0.1);
    expect(order(wb)[0]).toBe("丙");
  });
  test("能一起做的，第一件不标，只记后面标了的", () => {
    const wb = four();
    const picks = ["甲", "乙", "丙"].map((s, i) => ({ id: task(wb, s).id, why: s, with: i < 2 ? true : "乱写" }));
    expect(readPlan(JSON.stringify({ picks }), wb, wb.spaces[wb.activeSpaceId]!, day(0)).picks.map((p) => p.with)).toEqual([undefined, true, undefined]);
  });
  test("读它的回答：多写的字、方括号都认；编号不对的、别的空间的、重复的、没写理由的不要", () => {
    let wb = four();
    const mine = wb.activeSpaceId;
    wb = act(wb, { do: "space", name: "工作" });
    wb = act(wb, { do: "task", spaceId: wb.activeSpaceId, draft: { say: "公司的事" } });
    const id = (say: string) => task(wb, say).id;
    const read = (picks: object[], around = "") => readPlan(`${around}${JSON.stringify({ picks })}${around}`, wb, wb.spaces[mine]!, day(0)).picks.map((p) => [wb.tasks[p.id]!.say, p.why]);
    expect(read([{ id: `[${id("乙")}]`, why: "**先送审**。" }, { id: "x999", why: "没有" }, { id: id("公司的事"), why: "别处的" }, { id: id("乙"), why: "又一次" }, { id: id("甲"), why: " " }, { id: id("丙"), why: `挡着 [${id("甲")}]` }], "\n```\n")).toEqual([["乙", "先送审"], ["丙", "挡着"]]);
    expect(read([{ id: id("甲"), why: "长".repeat(200) }])[0]![1]!.length).toBeLessThanOrEqual(61);
    for (const bad of ["排不出来", "{\"picks\":[]}", "{\"picks\":[{\"id\":\"x999\",\"why\":\"猜的\"}]}", "{\"a\":1}"]) expect(() => readPlan(bad, wb, wb.spaces[mine]!, day(0))).toThrow();
  });
});

describe("空间的背景", () => {
  const set = (wb: Workbench, background: string, id = wb.activeSpaceId) => act(wb, { do: "set-background", id, background });
  const of = (wb: Workbench) => wb.spaces[wb.activeSpaceId]!.background;
  test("存得下来，能清空，也能撤销；太长的不收", () => {
    const wb = set(start(), "  晚上才有时间\n- 先做上架  ");
    expect(of(wb)).toBe("晚上才有时间\n- 先做上架");
    expect(fromRows(diff(null, wb).put).spaces).toEqual(wb.spaces);
    expect(of(set(wb, " "))).toBeUndefined();
    expect(of(act(set(wb, "换了"), { do: "undo" }))).toBe(of(wb));
    expect(apply(wb, { do: "set-background", id: wb.activeSpaceId, background: "长".repeat(MAX_BACKGROUND + 1) }, day(0).toISOString()).refused).toBe(true);
  });
  test("对话和排今天都看得到，只带当前空间的；没写就一个字不提", () => {
    const one = set(start(), "只有周末有空");
    const two = act(one, { do: "space", name: "工作" });
    const [mine, work] = Object.values(two.spaces);
    for (const see of [(s: typeof mine) => benchLines(two, s!, undefined, day(0)), (s: typeof mine) => brief(two, s!, undefined, day(0))]) {
      expect(see(mine)).toContain("这个空间的背景\n「只有周末有空」");
      expect(see(work)).not.toContain("只有周末有空");
    }
    expect(benchLines(two, work!, undefined, day(0))).not.toContain("背景");
  });
  test("合并空间，两边的背景都留着", () => {
    const one = set(start(), "甲的背景");
    const two = set(act(one, { do: "space", name: "工作" }), "乙的背景");
    const [mine, work] = Object.values(two.spaces);
    expect(act(two, { do: "merge-space", id: work!.id, into: mine!.id }).spaces[mine!.id]!.background).toBe("甲的背景\n乙的背景");
  });
});

describe("AI 定几件、收哪件", () => {
  const read = (wb: Workbench, say: object) => readPlan(JSON.stringify(say), wb, wb.spaces[wb.activeSpaceId]!, day(0));
  const picks = (wb: Workbench, ...says: string[]) => says.map((s) => ({ id: task(wb, s).id, why: s }));
  const shut = (wb: Workbench, say: string, n = 0) => isFolded(wb, task(wb, say), day(n));
  /** 旧的两件 25 天没动静，新的一件刚加 */
  const old = () => add(add(add(start(), "修台灯", -25), "学吉他", -25), "买牛奶", -1);
  const told = (wb: Workbench, plan: Plan): Workbench => ({ ...wb, plans: { [wb.activeSpaceId]: plan } });

  test("最多十件，少挑就照少的", () => {
    const names = Array.from({ length: 12 }, (_, i) => `事 ${i + 1}`);
    const wb = names.reduce((w, s) => add(w, s, -1), start());
    expect(read(wb, { picks: picks(wb, ...names) }).picks.length).toBe(10);
    expect(read(wb, { picks: picks(wb, "事 5", "事 2") }).picks.length).toBe(2);
  });
  test("没有 AI 的安排，满 20 天就收；它看过以后，照它的，没看过的先不收", () => {
    const wb = old();
    expect(["修台灯", "学吉他", "买牛奶"].map((s) => shut(wb, s))).toEqual([true, true, false]);
    const seen = told(wb, read(wb, { picks: picks(wb, "买牛奶"), fold: [`[${task(wb, "修台灯").id}]`] }));
    expect(["修台灯", "学吉他"].map((s) => shut(seen, s))).toEqual([true, false]);
    expect(order(seen).length).toBe(3);
    // 第二天还没排时照旧，后来才满 20 天的等它看过再说
    expect(["修台灯", "学吉他"].map((s) => shut(seen, s, 1))).toEqual([true, false]);
    expect(shut(seen, "买牛奶", 40)).toBe(false);
  });
  test("收着的再提到就回来", () => {
    const wb = old();
    const seen = told(wb, read(wb, { picks: picks(wb, "买牛奶"), fold: [task(wb, "修台灯").id] }));
    expect(shut(act(seen, { do: "note", on: task(wb, "修台灯").id, text: "灯泡买到了" }), "修台灯")).toBe(false);
  });
  test("不到天数的、标了高的、项目里的、今天挑中的，它说收也不收；写乱了就当没说", () => {
    let wb = act(old(), { do: "edit-task", id: task(old(), "学吉他").id, patch: { priority: "high" } }, -24);
    wb = project(wb, "甲", -25).wb;
    const all = Object.values(wb.tasks).map((t) => t.id);
    expect(read(wb, { picks: picks(wb, "买牛奶"), fold: all }).folded).toEqual([{ id: task(wb, "修台灯").id, born: task(wb, "修台灯").at }]);
    expect(read(wb, { picks: picks(wb, "修台灯"), fold: all }).folded).toEqual([]);
    expect(read(wb, { picks: picks(wb, "买牛奶"), fold: "乱写" }).folded).toEqual([]);
  });
  test("只剩旧的，全收了也算排成；还有别的却一件没挑，不算", () => {
    const wb = add(start(), "修台灯", -25);
    const fold = [task(wb, "修台灯").id];
    expect(read(wb, { picks: [], fold })).toMatchObject({ picks: [], folded: [{ id: fold[0] }] });
    expect(() => read(add(wb, "买牛奶", -1), { picks: [], fold })).toThrow();
  });
  test("以前存下的安排里没有收起这一栏，照天数收", () => {
    const wb = old();
    expect(shut(told(wb, { day: toDay(day(0)), at: day(0).toISOString(), picks: [] }), "修台灯")).toBe(true);
  });
  test("AI 看得到旧任务多少天没动静", () => {
    const wb = old();
    expect(benchLines(wb, wb.spaces[wb.activeSpaceId]!, undefined, day(0))).toContain("「修台灯」，25 天没动静，已收起");
  });
});

test("AI 能改项目的优先级，能写做完以后；它看到的内容里也有", () => {
  const { wb, id } = project(start(), "甲");
  const q = ask(wb, wb.activeSpaceId, "几件事", day(0).toISOString());
  const go = (...c: Change[]) => plan(q.wb, wb.activeSpaceId, q.id, c, day(0).toISOString());
  const r = go({ do: "edit_project", id, priority: "high" }, { do: "edit_task", id: task(wb, "甲第一件").id, then: "甲第二件" });
  if (!r.ok) throw new Error(r.why);
  expect(r.says.join()).toContain("优先级改为高");
  expect(r.says.join()).toContain("做完接着「甲第二件」");
  const seen = benchLines(r.wb, r.wb.spaces[r.wb.activeSpaceId]!, undefined, day(0));
  expect(seen).toContain("「甲」其他，优先级高");
  expect(seen).toContain("做完以后接着「甲第二件」");
  const off = plan(r.wb, r.wb.activeSpaceId, q.id, [{ do: "edit_project", id, priority: "none" }], day(0).toISOString());
  expect(off.ok && off.wb.projects[id]!.priority).toBeUndefined();
});
