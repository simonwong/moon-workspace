import { describe, expect, test } from "bun:test";
import { type Change, plan } from "../src/ai/changes";
import { brief, historyOf } from "../src/ai/context";
import { addDays, daysBetween, toDay } from "../src/domain/dates";
import { listen } from "../src/domain/listen";
import { type Op, type Task, type Workbench, ASK_AGAIN, answer, apply, ask, empty, turnOf } from "../src/domain/model";
import { homeOf, lineOf, reasons } from "../src/domain/view";

/** 先后和日子。时间都是给定的，从 2026-12-24（周四）上午起 */
const day = (n: number, h = 10) => new Date(2026, 11, 24 + n, h);
/** 收不收起不在这里测：当作 AI 看过，都不收 */
const start = (): Workbench => { const { wb } = apply(empty(), { do: "space", name: "个人" }, day(-30).toISOString()); return { ...wb, plans: { [wb.activeSpaceId]: { day: "", at: "", picks: [], folded: [] } } }; };
const act = (wb: Workbench, op: Op, n = 0) => { const r = apply(wb, op, day(n).toISOString()); if (r.refused) throw new Error(r.tell); return r.wb; };
const id = (wb: Workbench, say: string) => Object.values(wb.tasks).find((t) => t.say === say)!.id;
const add = (wb: Workbench, say: string, n = 0, more: Partial<Extract<Op, { do: "task" }>["draft"]> = {}, projectId?: string) =>
  act(wb, { do: "task", spaceId: wb.activeSpaceId, projectId, draft: { say, ...more }, later: false }, n);
const project = (wb: Workbench, name: string, n = 0) => { const next = act(wb, { do: "project", spaceId: wb.activeSpaceId, name, kind: "other", first: { say: `${name}第一件` } }, n); return { wb: next, id: Object.values(next.projects).find((p) => p.name === name)!.id }; };
const on = (n: number) => ({ text: `${n} 天后`, from: toDay(day(n)), to: toDay(day(n)) });
const home = (wb: Workbench, n = 0) => homeOf(wb, wb.spaces[wb.activeSpaceId]!, day(n));
const top = (wb: Workbench, n = 0) => { const h = home(wb, n); return [h.hero?.task?.say, h.why]; };
const order = (wb: Workbench, n = 0) => turnOf(wb, wb.activeSpaceId, toDay(day(n))).map((t) => t.say);
const level = (wb: Workbench, say: string, priority: Task["priority"], n = 0) => act(wb, { do: "edit-task", id: id(wb, say), patch: { priority } }, n);

describe("谁在前，凭什么", () => {
  test("只有一件时不用说理由", () => expect(top(add(start(), "甲"))).toEqual(["甲", ""]));
  test("都一样时，先开始的在前；新来的不挤旧的", () => {
    let wb = add(start(), "甲");
    for (const n of [1, 2, 3, 4]) wb = add(wb, `新 ${n}`, n);
    expect(top(wb, 5)).toEqual(["甲", "开始得早"]);
  });
  test("同一句里说了几件，照说的次序", () => {
    const wb = ["甲", "乙", "丙"].reduce((w, say) => add(w, say), start());
    expect(order(wb)).toEqual(["甲", "乙", "丙"]);
    expect(top(wb)).toEqual(["甲", "先记下的"]);
  });
  test("优先级压过日子；同一档里今天到期的在前，再是前后三天内的，早的在前", () => {
    let wb = add(add(add(add(start(), "没日子"), "后天", 0, { when: on(2) }), "今天", 0, { when: on(0) }), "十天后", 0, { when: on(10) });
    expect(order(wb)).toEqual(["今天", "后天", "没日子", "十天后"]);
    expect(top(wb)).toEqual(["今天", "今天到期"]);
    wb = level(wb, "没日子", "high");
    expect(top(wb)).toEqual(["没日子", "你标了高"]);
  });
  test("别的都标了低，也说得出为什么", () => expect(top(add(add(start(), "乙", 0, { priority: "low" }), "甲", 1))).toEqual(["甲", "别的都不急"]));
  test("都标了高，先标的在前；重复标不重新排", () => {
    let wb = level(level(add(add(start(), "甲"), "乙"), "乙", "high", 1), "甲", "high", 2);
    expect(top(wb, 3)).toEqual(["乙", "标高得早"]);
    wb = level(wb, "乙", "high", 3);
    expect(order(wb, 3)).toEqual(["乙", "甲"]);
  });
  test("等到回复的，回到原来的位置", () => {
    let wb = add(add(start(), "甲"), "乙", 1);
    wb = act(act(wb, { do: "wait", id: id(wb, "甲"), on: "小王", days: 3 }, 2), { do: "arrived", id: id(wb, "甲") }, 4);
    expect(order(wb, 4)).toEqual(["甲", "乙"]);
  });
  test("早先排过的先后还照着用，在今天到期之后、三天内到期之前；标高的不受它管", () => {
    let wb = add(add(add(start(), "甲"), "乙"), "后天", 0, { when: on(2) });
    const s = wb.spaces[wb.activeSpaceId]!;
    wb = { ...wb, spaces: { ...wb.spaces, [s.id]: { ...s, order: [id(wb, "乙"), id(wb, "甲")] } } };
    expect(order(wb)).toEqual(["乙", "甲", "后天"]);
    expect(top(wb)).toEqual(["乙", "你早先把它排在前面"]);
    expect(order(level(level(wb, "甲", "high", 1), "乙", "high", 2), 2)).toEqual(["甲", "乙", "后天"]);
  });
  test("理由和日子不说两遍", () => {
    const wb = add(add(start(), "甲"), "今天", 0, { when: on(0) });
    const h = home(wb);
    expect(reasons(h.why, h.hero!.task!, day(0))).toBe("最晚今天");
    expect(reasons("你说过先做它", h.hero!.task!, day(0))).toBe("你说过先做它。最晚今天");
  });
  test("行的先后、表里的次序都不影响结果", () => {
    let wb = add(add(add(add(start(), "甲", 0, { when: on(1) }), "乙", 1, { priority: "high" }), "丙"), "丁", 0, { priority: "low" });
    wb = act(wb, { do: "lead", id: id(wb, "丙") }, 2);
    const flipped = { ...wb, tasks: Object.fromEntries(Object.entries(wb.tasks).reverse()) };
    expect(order(flipped, 2)).toEqual(order(wb, 2));
  });
});

describe("先做这件", () => {
  test("排到所有事前面，做完就回到原来的先后", () => {
    let wb = level(add(add(start(), "甲"), "乙", 1), "甲", "high", 1);
    wb = act(wb, { do: "lead", id: id(wb, "乙") }, 2);
    expect(top(wb, 2)).toEqual(["乙", "你说过先做它"]);
    expect(wb.tasks[id(wb, "乙")]!.priority).toBeUndefined();
    expect(top(act(wb, { do: "finish", id: id(wb, "乙") }, 2), 2)[0]).toBe("甲");
    expect(top(act(wb, { do: "undo" }, 2), 2)[0]).toBe("甲");
  });
  test("又说了先做别的，听后说的；那件做完，前一句还算数", () => {
    let wb = add(add(add(start(), "甲"), "乙"), "丙");
    wb = act(act(wb, { do: "lead", id: id(wb, "丙") }, 1), { do: "lead", id: id(wb, "乙") }, 2);
    expect(order(wb, 2)).toEqual(["乙", "丙", "甲"]);
    expect(top(act(wb, { do: "finish", id: id(wb, "乙") }, 3), 3)).toEqual(["丙", "你说过先做它"]);
  });
  test("普通的先做，后来有别的标了高，让给标高的；它本身也是高就不让", () => {
    const base = act(add(add(start(), "甲"), "乙"), { do: "lead", id: id(add(add(start(), "甲"), "乙"), "乙") }, 1);
    expect(top(level(base, "甲", "high", 2), 2)).toEqual(["甲", "你标了高"]);
    const top2 = act(base, { do: "lead", id: id(base, "乙"), high: true }, 1);
    const r = apply(top2, { do: "edit-task", id: id(top2, "甲"), patch: { priority: "high" } }, day(2).toISOString());
    expect(r.tell).toBe("优先级已改为高，排在「乙」后面");
    expect(top(r.wb, 2)[0]).toBe("乙");
    // 那件高的做完，先做的又回到最前
    const beaten = level(base, "甲", "high", 2);
    expect(top(act(add(beaten, "丙"), { do: "finish", id: id(beaten, "甲") }, 3), 3)).toEqual(["乙", "你说过先做它"]);
  });
  test("明天先做：今天还照原来的，明天起排到最前", () => {
    let wb = add(add(start(), "甲"), "乙");
    const r = apply(wb, { do: "lead", id: id(wb, "乙"), from: toDay(day(1)) }, day(0).toISOString());
    expect(r.tell).toBe("12 月 25 日起先做「乙」");
    wb = r.wb;
    expect([0, 1, 5].map((n) => top(wb, n)[0])).toEqual(["甲", "乙", "乙"]);
    expect(homeOf(wb, wb.spaces[wb.activeSpaceId]!, day(0, 23)).hero!.task!.say).toBe("甲");
    expect(homeOf(wb, wb.spaces[wb.activeSpaceId]!, day(1, 0)).hero!.task!.say).toBe("乙");
  });
  test("说的是项目，就先做它的下一步；没有在做的，说清楚", () => {
    let { wb, id: p } = project(add(start(), "甲"), "网站", 1);
    expect(top(act(wb, { do: "lead", id: p }, 1), 1)[0]).toBe("网站第一件");
    wb = act(wb, { do: "finish", id: id(wb, "网站第一件") }, 1);
    expect(apply(wb, { do: "lead", id: p }, day(1).toISOString())).toMatchObject({ refused: true, tell: "「网站」手上没有在做的任务，先说下一步" });
  });
  test("候选的、在等的，说了先做就是开始做；放回候选、标成低就不算了", () => {
    let wb = add(start(), "甲");
    wb = act(wb, { do: "task", spaceId: wb.activeSpaceId, draft: { say: "想法" }, later: true });
    wb = act(wb, { do: "lead", id: id(wb, "想法") }, 1);
    expect(top(wb, 1)[0]).toBe("想法");
    expect(top(level(wb, "想法", "low", 2), 2)[0]).toBe("甲");
    const back = act(act(wb, { do: "defer", id: id(wb, "想法") }, 2), { do: "accept", id: id(wb, "想法") }, 3);
    expect(top(back, 3)[0]).toBe("甲");
  });
  test("急事是“紧急”：说闪退了、AI 记的急事都直接开始，排在高前面；都紧急，先来的在前", () => {
    let wb = act(start(), { do: "project", spaceId: start().activeSpaceId, name: "雨声", kind: "app", stage: "review" });
    const p = Object.values(wb.projects)[0]!.id;
    wb = level(add(wb, "甲"), "甲", "high");
    wb = act(act(wb, { do: "happen", id: p, on: "approved" }, 1), { do: "happen", id: p, on: "broken" }, 2);
    expect(home(wb, 2).hero!.project?.name).toBe("雨声");
    const q = ask(wb, wb.activeSpaceId, "服务器挂了", day(3).toISOString());
    const r = plan(q.wb, wb.activeSpaceId, q.id, [{ do: "add_task", say: "把服务器救回来", priority: "urgent" }] as Change[], day(3).toISOString());
    if (!r.ok) throw new Error(r.why);
    expect(r.says).toEqual(["加独立任务「把服务器救回来」，优先级紧急"]);
    expect(order(r.wb, 3)).toEqual(["修复 雨声 的问题并重新提交", "把服务器救回来", "甲"]);
    expect(top(r.wb, 3)[1]).toBe("标紧急得早");
  });
  test("五档：紧急、高、中、低；没定的和中一样重，两个互相换，先后不动", () => {
    let wb = ["低的", "没定的", "中的", "高的", "急的"].reduce((w, say, i) => add(w, say, i), start());
    for (const [say, p] of [["低的", "low"], ["中的", "medium"], ["高的", "high"], ["急的", "urgent"]] as const) wb = level(wb, say, p, 5);
    expect(order(wb, 6)).toEqual(["急的", "高的", "没定的", "中的", "低的"]);
    expect(top(wb, 6)).toEqual(["急的", "你标了紧急"]);
    expect(order(level(level(wb, "没定的", "medium", 6), "中的", undefined, 7), 8)).toEqual(order(wb, 6));
    expect(apply(wb, { do: "edit-task", id: id(wb, "高的"), patch: { priority: undefined } }, day(6).toISOString()).tell).toBe("已去掉优先级");
  });
  test("先做的本身是高，后来有别的标了紧急，也让给它", () => {
    const base = add(add(start(), "甲", 0, { priority: "high" }), "乙");
    const wb = act(base, { do: "lead", id: id(base, "甲") }, 1);
    expect(top(level(wb, "乙", "high", 2), 2)[0]).toBe("甲");
    expect(top(level(wb, "乙", "urgent", 2), 2)).toEqual(["乙", "你标了紧急"]);
  });
  test("怎么说算哪一档", () => {
    const wb = add(start(), "买机票");
    const heard = (said: string) => { const { op } = listen(wb, said, day(0)); return op.do === "edit-task" ? ["priority" in op.patch, op.patch.priority] : op.do; };
    for (const [said, want] of [["买机票很急", "urgent"], ["买机票优先级紧急", "urgent"], ["买机票优先级高", "high"], ["买机票优先级中", "medium"], ["买机票不急", "low"], ["买机票去掉优先级", undefined]] as const)
      expect([said, heard(said)]).toEqual([said, [true, want]]);
  });
  test("状态想换哪个就换哪个：在等的、提议的能放回候选；做完的能恢复成候选或进行中", () => {
    const { wb: base, id: p } = project(start(), "网站");
    const t = id(base, "网站第一件");
    const waiting = act(base, { do: "wait", id: t, on: "对方", days: 7 }, 1);
    expect(act(waiting, { do: "defer", id: t }, 2).tasks[t]).toMatchObject({ state: "candidate", wait: undefined });
    const asked = act(waiting, { do: "defer", id: t }, 2);
    const proposed = { ...asked, tasks: { ...asked.tasks, [t]: { ...asked.tasks[t]!, state: "proposed" as const, pooled: true } } };
    expect(act(proposed, { do: "defer", id: t }, 2).tasks[t]).toMatchObject({ state: "candidate", pooled: undefined });
    const done = act(base, { do: "finish", id: t }, 1);
    expect(act(done, { do: "reopen", id: t, to: "candidate" }, 2).tasks[t]!.state).toBe("candidate");
    expect(act(done, { do: "reopen", id: t, to: "open" }, 2).tasks[t]!.state).toBe("open");
    // 手上有别的事时，放弃过的不填就回候选，说了进行中就开始
    const busy = add(act(base, { do: "drop-task", id: t }, 1), "另一件", 1, {}, p);
    expect(act(busy, { do: "reopen", id: t }, 2).tasks[t]!.state).toBe("candidate");
    expect(act(busy, { do: "reopen", id: t, to: "open" }, 2).tasks[t]!.state).toBe("open");
  });
});

describe("过了日子", () => {
  const late = (more = {}) => add(add(start(), "甲"), "交表", 0, { when: on(1), ...more });
  test("第二天问一次，不耽误先做别的；日子没有自己变", () => {
    const wb = late();
    expect(home(wb, 1).rest.some((l) => l.ask)).toBe(false);
    const h = home(wb, 2);
    expect(h.hero!.task!.say).toBe("甲");
    const asked = h.rest.find((l) => l.task?.say === "交表")!.ask!;
    expect([asked.say, asked.note]).toEqual(["交表：做完了吗？", "原定 12 月 25 日，已过 1 天"]);
    expect(asked.answers.map((a) => a.label)).toEqual(["做完了", "改日子", "不做了", "还在做"]);
    expect(wb.tasks[id(wb, "交表")]!.when!.to).toBe("2026-12-25");
  });
  test("标了高的过了日子，就在最前面问", () => expect(home(late({ priority: "high" }), 2).hero!.ask!.say).toBe("交表：做完了吗？"));
  test("四个回答都有用，都能撤销", () => {
    const wb = late();
    const { answers } = home(wb, 2).rest.find((l) => l.ask)!.ask!;
    const tap = (op: Op) => act(wb, op, 2);
    expect(tap(answers[0]!.op!).tasks[id(wb, "交表")]!.state).toBe("done");
    expect(tap(answers[2]!.op!).tasks[id(wb, "交表")]!.state).toBe("dropped");
    expect(answers[1]!.choices!.map((c) => c.label)).toEqual(["今天", "明天", "下周一", "去掉日期"]);
    for (const c of answers[1]!.choices!) expect(home(tap(c.op), 2).rest.some((l) => l.ask)).toBe(false);
    for (const op of [answers[0]!.op!, answers[1]!.choices![1]!.op, answers[2]!.op!, answers[3]!.op!]) expect(act(tap(op), { do: "undo" }, 2).tasks).toEqual(wb.tasks);
  });
  test("说还在做，隔几天再问", () => {
    const wb = act(late(), { do: "keep", id: id(late(), "交表") }, 2);
    const asks = [2, 3, 4, 5, 6].map((n) => home(wb, n).rest.some((l) => l.ask));
    expect(asks).toEqual([2, 3, 4, 5, 6].map((n) => n >= 2 + ASK_AGAIN));
    // 又定了新日子，过了还是第二天就问
    const again = act(wb, { do: "edit-task", id: id(wb, "交表"), patch: { when: on(3) } }, 2);
    expect(home(again, 4).rest.some((l) => l.ask)).toBe(true);
  });
  test("过了三天以上的，不再因为日子压着同档的", () => {
    let wb = add(add(start(), "甲"), "交表", 1, { when: on(2) });
    wb = act(wb, { do: "keep", id: id(wb, "交表") }, 4);
    expect(order(wb, 4)).toEqual(["交表", "甲"]);
    expect(order(wb, 6)).toEqual(["甲", "交表"]);
  });
  test("过了好几件，一次只问一件，先问要紧的，再问过得久的", () => {
    let wb = start();
    for (const n of [1, 2, 3]) wb = add(wb, `第 ${n} 件`, -10, { when: on(-n), priority: n === 1 ? "high" : undefined });
    const asks = () => [home(wb).hero!, ...home(wb).rest].filter((l) => l.ask);
    expect(asks().map((l) => [l.task!.say, l.ask!.note])).toEqual([["第 1 件", "原定 12 月 23 日，已过 1 天。另有 2 件也过了日子"]]);
    wb = act(wb, { do: "finish", id: id(wb, "第 1 件") });
    expect(asks().map((l) => l.task!.say)).toEqual(["第 3 件"]);
  });
  test("候选里过了日子的，问还做不做；暂停的项目不问；项目页也问", () => {
    const { wb: base, id: p } = project(start(), "网站");
    const wb = act(base, { do: "task", spaceId: base.activeSpaceId, projectId: p, draft: { say: "续域名", when: on(5) }, later: true });
    const line = lineOf(wb, wb.projects[p]!, day(7))!;
    expect([line.ask!.say, line.ask!.answers.map((a) => a.label)]).toEqual(["续域名：还做吗？", ["开始", "改日子", "不做了", "做完了"]]);
    expect(home(wb, 7).hero!.task!.say).toBe("网站第一件");
    expect(home(act(wb, { do: "pause", id: p }, 7), 7).hero).toBeNull();
  });
  test("标高的占满了，要问的和今天到期的也各有一格", () => {
    let wb = late();
    for (const n of [1, 2, 3, 4, 5]) wb = add(wb, `急 ${n}`, 0, { priority: "high" });
    wb = add(wb, "今天寄", 0, { when: on(2) });
    expect(home(wb, 2).rest.map((l) => l.task!.say)).toEqual(["急 2", "交表", "今天寄"]);
  });
});

describe("日子从今天走到 30 天后", () => {
  /** 说的话 → 该是哪天。12-24 是周四，后面跨周、跨月、跨年 */
  const WORDS: [string, string][] = [["明天交表", "2026-12-25"], ["明天前交表", "2026-12-25"], ["周五前交表", "2026-12-25"], ["下周三交表", "2026-12-30"], ["1 月 5 日交表", "2027-01-05"], ["月底交表", "2026-12-31"]];
  for (const [text, to] of WORDS)
    test(`“${text}”`, () => {
      let wb = add(start(), "甲");
      wb = act(wb, listen(wb, text, day(0)).op);
      const t = wb.tasks[id(wb, "交表")]!;
      expect(t.when!.to).toBe(to);
      // 聊天里也说过这句，隔天再发出去要看得出是哪天说的
      const q = ask(wb, wb.activeSpaceId, text, day(0).toISOString());
      wb = answer(q.wb, q.id, "记下了");
      for (let n = 0; n <= 30; n++) {
        const now = day(n);
        const left = daysBetween(toDay(now), to);
        const h = home(wb, n);
        const line = [h.hero!, ...h.rest].find((l) => l.task?.say === "交表")!;
        const shown = line.ask?.note ?? reasons("", line.task!, now);
        if (left < 0) {
          expect(line.ask?.say).toBe("交表：做完了吗？");
          expect(shown).toContain(`已过 ${-left} 天`);
        } else {
          expect(line.ask).toBeUndefined();
          if (left === 0) expect(shown).toBe("最晚今天");
          else if (left === 1) expect(shown).toBe("最晚明天");
          else expect(shown).not.toContain("天");
        }
        // 界面上不出现存下来的“明天”，除非真是明天
        if (left !== 1) expect(`${h.hero!.task!.say}${shown}`).not.toContain("明天");
        const sent = brief(wb, wb.spaces[wb.activeSpaceId]!, undefined, now);
        const row = sent.split("\n").find((x) => x.includes("「交表」") && x.startsWith("- ["))!;
        expect(row).toContain(to);
        expect(row).not.toMatch(/明天|周五|下周/);
        expect(row).toContain(left < 0 ? `已过 ${-left} 天` : left === 0 ? "今天到期" : `还有 ${left} 天`);
        expect(sent).toContain(`今天是 ${toDay(now)}`);
        const [spoke] = historyOf(wb, wb.activeSpaceId, now);
        expect(spoke!.text).toBe(n ? `（12 月 24 日说的）${text}` : text);
        // 日子一直是说的那天，谁也没有改它
        expect(wb.tasks[t.id]!.when!.to).toBe(to);
      }
    });
  test("到了 1 月，去年底的日子也说得清", () => {
    const wb = add(start(), "交表", 0, { when: on(1) });
    expect(home(wb, 20).hero!.ask!.note).toBe("原定 12 月 25 日，已过 19 天");
    expect(addDays("2026-12-31", 1)).toBe("2027-01-01");
  });
});
