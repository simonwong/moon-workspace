import { afterAll, beforeEach, describe, expect, test } from "bun:test";
import { type Change, isBig, plan, seenOf } from "../src/ai/changes";
import { compress } from "../src/ai/compress";
import { KEEP, MOST, brief, foldable, historyOf, isFull, tokens, total, weigh } from "../src/ai/context";
import { adapter } from "../src/ai/gemini";
import { Conversation, type Job, type Talk } from "../src/ai/talk";
import { type Op, type Workbench, answer, apply, ask, digest, empty, isEnded, isLive, memoriesOf, nextOf, underwayOf, tasksOf } from "../src/domain/model";
import { saidIn, threadOf } from "../src/domain/view";

const NOW = "2026-12-22T10:00:00.000Z";
const now = new Date(NOW);
const run = (wb: Workbench, ...ops: Op[]) => ops.reduce((w, op) => { const r = apply(w, op, NOW); if (r.refused) throw new Error(r.tell); return r.wb; }, wb);

/** 工作：x1；个人：x2，里面一个 APP 和一个独立任务 */
function bench() {
  let wb = run(empty(), { do: "space", name: "工作" });
  const work = wb.activeSpaceId;
  wb = run(wb, { do: "task", spaceId: work, draft: { say: "公司机密周报" }, text: "公司机密周报要写" });
  wb = run(wb, { do: "space", name: "个人" });
  const mine = wb.activeSpaceId;
  wb = run(wb, { do: "project", spaceId: mine, name: "甲应用", kind: "app", first: { say: "补上邮箱" }, text: "做甲应用" });
  const app = Object.values(wb.projects)[0]!.id;
  wb = run(wb, { do: "task", spaceId: mine, draft: { say: "剪头发" } });
  return { wb, work, mine, app, hair: Object.values(wb.tasks).find((t) => t.say === "剪头发")!.id };
}

describe("照 AI 说的改", () => {
  const b = bench();
  const q = ask(b.wb, b.mine, "几件事", NOW);
  const go = (...c: Change[]) => plan(q.wb, b.mine, q.id, c, NOW);

  test("一句话做的几处算一步，一起撤销，原话只留一条", () => {
    const r = go({ do: "add_task", project: "甲应用", say: "截三张图" }, { do: "finish", id: b.hair });
    if (!r.ok) throw new Error(r.why);
    expect(r.says).toEqual(["甲应用：加候选任务「截三张图」", "完成「剪头发」"]);
    expect(r.wb.changes.length).toBe(b.wb.changes.length + 1);
    expect(r.wb.entries.length).toBe(b.wb.entries.length + 1);
    expect(r.wb.entries.at(-1)).toMatchObject({ text: "几件事", tell: "甲应用：加候选任务「截三张图」\n完成「剪头发」" });
    const back = run(r.wb, { do: "undo" });
    expect(back.tasks).toEqual(b.wb.tasks);
    expect(back.projects).toEqual(b.wb.projects);
    expect(back.entries.at(-1)!.undone).toBe(true);
  });
  test("同一句话先后改两次，还是一步", () => {
    const first = go({ do: "finish", id: b.hair });
    if (!first.ok) throw new Error();
    const second = plan(first.wb, b.mine, q.id, [{ do: "add_task", say: "买牛奶" }], NOW);
    if (!second.ok) throw new Error();
    expect(second.wb.changes.length).toBe(b.wb.changes.length + 1);
    expect(run(second.wb, { do: "undo" }).tasks).toEqual(b.wb.tasks);
  });
  test("刚新建的可以用名字指", () => {
    const r = go({ do: "add_project", name: "乙站", kind: "site" }, { do: "add_task", project: "乙站", say: "买域名", later: false });
    if (!r.ok) throw new Error(r.why);
    const p = Object.values(r.wb.projects).find((x) => x.name === "乙站")!;
    expect(nextOf(r.wb, p.id)?.say).toBe("买域名");
  });
  test("改优先级、并着开始，清单里说清楚", () => {
    const r = go({ do: "add_task", project: "甲应用", say: "修闪退", later: false, priority: "high" }, { do: "edit_task", id: "补上邮箱", priority: "low" }, { do: "edit_task", id: b.hair, priority: "high" }, { do: "edit_task", id: b.hair, priority: "normal" }, { do: "edit_task", id: "补上邮箱", priority: "none" });
    if (!r.ok) throw new Error(r.why);
    expect(r.says).toEqual(["甲应用：开始「修闪退」，优先级高", "任务「补上邮箱」：优先级改为低", "任务「剪头发」：优先级改为高", "任务「剪头发」：优先级改为中", "任务「补上邮箱」：去掉优先级"]);
    expect(underwayOf(r.wb, b.app, "2026-12-22").map((t) => [t.say, t.priority])).toEqual([["修闪退", "high"], ["补上邮箱", undefined]]);
    expect(r.wb.tasks[b.hair]!.priority).toBe("medium");
  });
  test("新加的写了高、没写放哪，就直接开始", () => {
    const r = go({ do: "add_task", project: "甲应用", say: "修闪退", priority: "high" });
    if (!r.ok) throw new Error(r.why);
    expect(r.says).toEqual(["甲应用：开始「修闪退」，优先级高"]);
    expect(nextOf(r.wb, b.app)?.say).toBe("修闪退");
  });
  test("有一处做不成就都不做，并说明原因", () => {
    expect(go({ do: "finish", id: b.hair }, { do: "set_state", id: b.app, state: "submitted" as never })).toEqual({ ok: false, why: "没有「submitted」这个状态，有的是：build=开发、iterate=迭代、care=维护、paused=暂停、completed=完结、dropped=终止" });
    expect(go({ do: "add_task" })).toEqual({ ok: false, why: "缺少 say" });
  });
  test("别的空间的东西碰不到", () => {
    const secret = Object.values(b.wb.tasks).find((t) => t.spaceId === b.work)!;
    expect(go({ do: "finish", id: secret.id }).ok).toBe(false);
    expect(go({ do: "finish", id: secret.say }).ok).toBe(false);
  });
  test("只是进展就归到项目名下", () => {
    const r = go({ do: "note", id: b.app });
    if (!r.ok) throw new Error();
    expect(r.wb.entries.at(-1)).toMatchObject({ on: b.app, tell: "记到「甲应用」" });
  });
});

test("空的名字当没写，不会把原来的清掉", () => {
  const b = bench();
  const q = ask(b.wb, b.mine, "改一下", NOW);
  const go = (c: Change) => plan(q.wb, b.mine, q.id, [c], NOW);
  const r = go({ do: "edit_project", id: b.app, name: " ", goal: "上架" });
  if (!r.ok) throw new Error(r.why);
  expect(r.wb.projects[b.app]).toMatchObject({ name: "甲应用", goal: "上架" });
  expect(go({ do: "edit_task", id: b.hair, say: "" })).toMatchObject({ ok: false });
  expect(go({ do: "add_task", say: "  " })).toEqual({ ok: false, why: "缺少 say" });
});
test("做成了但和想的不完全一样，照实说", () => {
  const b = bench();
  const urgent = run(b.wb, { do: "edit-task", id: nextOf(b.wb, b.app)!.id, patch: { priority: "high" } });
  const q = ask(urgent, b.mine, "改一下", NOW);
  const says = (wb: Workbench, c: Change) => { const r = plan(wb, b.mine, q.id, [c], NOW); return r.ok ? r.says[0] : r.why; };
  expect(says(q.wb, { do: "lead", id: b.hair })).toBe("接下来先做「剪头发」");
  expect(says(q.wb, { do: "lead", id: b.app, from: "2026-12-23" })).toBe("12 月 23 日起先做「补上邮箱」");
  expect(says(q.wb, { do: "edit_task", id: b.hair, priority: "high" })).toBe("任务「剪头发」：优先级改为高，排在「补上邮箱」后面");
  expect(says(run(q.wb, { do: "set-state", id: b.app, state: "paused" }), { do: "add_task", project: "甲应用", say: "截图", later: true })).toBe("甲应用：加候选任务「截图」，项目还暂停着");
  expect(says(q.wb, { do: "add_task", project: "甲应用", say: "截图", later: false })).toBe("甲应用：开始「截图」，排在「补上邮箱」后面");
});

describe("你能改的，AI 都能改", () => {
  const b = bench();
  /** 说一句、做几处，返回做完的样子和写明的改动 */
  const did = (wb: Workbench, ...c: Change[]) => {
    const q = ask(wb, b.mine, "照这样改", NOW, undefined);
    const r = plan(q.wb, b.mine, q.id, c, NOW);
    if (!r.ok) throw new Error(r.why);
    return { wb: r.wb, says: r.says, id: q.id };
  };
  const why = (wb: Workbench, ...c: Change[]) => { const q = ask(wb, b.mine, "照这样改", NOW); const r = plan(q.wb, b.mine, q.id, c, NOW); return r.ok ? "做成了" : r.why; };
  /** 除了话和看着哪个空间，撤销以后和原来一样 */
  const same = (after: Workbench, before: Workbench) => {
    const back = run(after, { do: "undo" });
    for (const k of ["spaces", "areas", "projects", "tasks", "memories"] as const) expect(back[k]).toEqual(before[k]);
    expect(back.notes ?? {}).toEqual(before.notes ?? {});
    expect(back.digests ?? {}).toEqual(before.digests ?? {});
    return back;
  };

  // 每个操作都有对应的一种，由 changes.ts 的 COVERS 在编译时查，漏了过不了 tsc
  test("几个项目的网址，一次加到各自的链接里", () => {
    const wb = run(b.wb, { do: "project", spaceId: b.mine, name: "乙站", kind: "site" });
    const r = did(wb, { do: "add_link", id: "甲应用", url: "a.example.com" }, { do: "add_link", id: "乙站", url: "https://b.example.com/", name: "官网" });
    const links = (name: string, at = r.wb) => Object.values(at.projects).find((p) => p.name === name)!.links;
    expect(links("甲应用")!.map((l) => l.url)).toEqual(["https://a.example.com/"]);
    expect(links("乙站")).toEqual([{ url: "https://b.example.com/", name: "官网" }]);
    expect(brief(r.wb, r.wb.spaces[b.mine]!, undefined, now)).toContain("「官网」https://b.example.com/");
    same(r.wb, wb);
    expect(why(r.wb, { do: "add_link", id: "乙站", url: "b.example.com" })).toContain("已经有这个链接");
    expect(why(r.wb, { do: "add_link", id: "乙站", url: "不是网址" })).toContain("不是网址");
    expect(links("乙站", did(r.wb, { do: "add_link", id: "乙站", url: "b.example.com", name: "首页" }).wb)).toEqual([{ url: "https://b.example.com/", name: "首页" }]);
    expect(links("乙站", did(r.wb, { do: "drop_link", id: "乙站", name: "官网" }).wb) ?? []).toEqual([]);
    expect(why(r.wb, { do: "drop_link", id: "乙站", url: "c.example.com" })).toContain("没有");
  });
  test("没说现在做不做的新任务，和界面上加的一个结果", () => {
    const when = (d: string) => ({ text: d, from: d, to: d });
    const idle = run(b.wb, { do: "finish", id: nextOf(b.wb, b.app)!.id });
    const cases: [string, Workbench, Partial<Change>, string][] = [
      ["手上有事", b.wb, {}, "candidate"],
      ["手上没事", idle, {}, "open"],
      ["三天内到日子", b.wb, { when: when("2026-12-23") }, "open"],
      ["还早", b.wb, { when: when("2027-01-20") }, "candidate"],
      ["要紧", b.wb, { priority: "high" }, "open"],
      ["暂停着", run(idle, { do: "set-state", id: b.app, state: "paused" }), {}, "candidate"],
      ["暂停着又要紧", run(idle, { do: "set-state", id: b.app, state: "paused" }), { priority: "urgent" }, "candidate"],
    ];
    for (const [name, wb, more, state] of cases) {
      const r = did(wb, { do: "add_task", project: "甲应用", say: "截图", ...more });
      const mine = run(wb, { do: "task", spaceId: b.mine, projectId: b.app, draft: { say: "截图", when: more.when, priority: more.priority as never } });
      for (const x of [r.wb, mine]) {
        expect([name, Object.values(x.tasks).find((t) => t.say === "截图")!.state]).toEqual([name, state]);
        expect([name, x.projects[b.app]!.state === "paused"]).toEqual([name, name.startsWith("暂停")]);
      }
      expect(r.says[0]).toContain(state === "open" ? "开始「截图」" : "加候选任务「截图」");
    }
    // 说了现在就做，才恢复
    expect(did(cases[5]![1], { do: "add_task", project: "甲应用", say: "截图", later: false }).wb.projects[b.app]!.state).toBe("build");
  });
  test("AI 答到一半，你改了说明或背景，它的旧稿盖不掉", () => {
    const wb = run(b.wb, { do: "edit-project", id: b.app, patch: { memo: "旧的" } }, { do: "set-background", id: b.mine, background: "旧背景" });
    const q = ask(wb, b.mine, "改写一下", NOW);
    const eyes = seenOf(q.wb, b.mine);
    const go = (w: Workbench, seen: typeof eyes, ...c: Change[]) => plan(w, b.mine, q.id, c, NOW, seen);
    const memo = { do: "edit_project", id: b.app, memo: "AI 写的" } as const;
    const back = { do: "set_background", background: "AI 写的" } as const;
    expect(go(q.wb, eyes, memo, back).ok).toBe(true);
    const mid = run(q.wb, { do: "edit-project", id: b.app, patch: { memo: "旧的\n我刚补的" } }, { do: "set-background", id: b.mine, background: "我刚改的" });
    expect(go(mid, eyes, memo)).toMatchObject({ ok: false, why: expect.stringContaining("刚被改过") });
    expect(go(mid, eyes, back)).toMatchObject({ ok: false, why: expect.stringContaining("刚被改过") });
    // 原来空着，你中途写上了，也不能盖
    const blank = ask(b.wb, b.mine, "写一下", NOW);
    expect(plan(run(blank.wb, { do: "edit-project", id: b.app, patch: { memo: "我写的" } }), b.mine, blank.id, [memo], NOW, seenOf(blank.wb, b.mine)).ok).toBe(false);
    // 接在后面的不会丢东西，照做；可是没因此看全
    const more = go(mid, eyes, { do: "add_memo", id: b.app, memo: "补一句" });
    if (!more.ok) throw new Error(more.why);
    expect(more.wb.projects[b.app]!.memo).toBe("旧的\n我刚补的\n补一句");
    expect(go(more.wb, more.seen, memo).ok).toBe(false);
    // AI 自己刚写的，它接着改没问题
    const own = go(q.wb, eyes, memo, back);
    if (!own.ok) throw new Error(own.why);
    expect(go(own.wb, JSON.parse(JSON.stringify(own.seen)), { ...memo, memo: "再改" }, { ...back, background: "再改" }).ok).toBe(true);
  });
  test("说明：能写、能补、能清空；没看全的不许整段换掉", () => {
    const wb = did(b.wb, { do: "edit_project", id: b.app, memo: "先做安卓" }, { do: "add_memo", id: b.app, memo: "- 图标找人画" }).wb;
    expect(wb.projects[b.app]!.memo).toBe("先做安卓\n- 图标找人画");
    expect(brief(wb, wb.spaces[b.mine]!, undefined, now)).toContain("先做安卓");
    // 清单里一处只占一行
    expect(did(b.wb, { do: "edit_project", id: b.app, memo: "先做安卓\n- 图标找人画" }).says).toEqual(["甲应用：说明改为「先做安卓 - 图标找人画」"]);
    expect(did(wb, { do: "edit_project", id: b.app, clear: ["memo"] }).wb.projects[b.app]!.memo ?? "").toBe("");
    const long = run(b.wb, { do: "edit-project", id: b.app, patch: { memo: `${"长".repeat(1500)}结尾` } });
    expect(brief(long, long.spaces[b.mine]!, undefined, now)).not.toContain("结尾");
    expect(why(long, { do: "edit_project", id: b.app, memo: "短的" })).toContain("没看全");
    expect(did(long, { do: "add_memo", id: b.app, memo: "补一句" }).wb.projects[b.app]!.memo).toEndWith("结尾\n补一句");
    // 正看着它，就全看得到，也能改写
    expect(brief(long, long.spaces[b.mine]!, b.app, now)).toContain("结尾");
    const q = ask(long, b.mine, "改短", NOW, b.app);
    expect(plan(q.wb, b.mine, q.id, [{ do: "edit_project", id: b.app, memo: "短的" }], NOW).ok).toBe(true);
  });
  test("新建项目时一起说的目标、说明、网址都写上", () => {
    const r = did(b.wb, { do: "add_project", name: "丙站", kind: "site", goal: "有人用", memo: "只做中文", url: "c.example.com", priority: "high" });
    expect(Object.values(r.wb.projects).find((p) => p.name === "丙站")).toMatchObject({ goal: "有人用", memo: "只做中文", priority: "high", links: [{ url: "https://c.example.com/" }] });
    same(r.wb, b.wb);
  });
  test("类型和别的一起改，两样都算", () => {
    const p = did(b.wb, { do: "edit_project", id: b.app, kind: "site", priority: "high", goal: "上线" }).wb.projects[b.app]!;
    expect(p).toMatchObject({ kind: "site", priority: "high", goal: "上线" });
  });
  test("执行者、清空几栏、领域改名和解散", () => {
    const wb = did(b.wb, { do: "add_area", name: "独立开发" }, { do: "edit_project", id: b.app, area: "独立开发", goal: "上架", stop: "没人用" }, { do: "edit_task", id: b.hair, owner: "ai", done: "剪短", then: "买发蜡" }).wb;
    expect(wb.tasks[b.hair]).toMatchObject({ owner: "ai", done: "剪短", then: "买发蜡" });
    const r = did(wb, { do: "edit_project", id: b.app, clear: ["goal", "stop", "area"] }, { do: "edit_task", id: b.hair, owner: "me", clear: ["done", "then"] });
    const { goal, stop, areaId } = r.wb.projects[b.app]!;
    expect([goal, stop, areaId, r.wb.tasks[b.hair]!.done, r.wb.tasks[b.hair]!.then]).toEqual([undefined, undefined, undefined, undefined, undefined]);
    same(r.wb, wb);
    expect(Object.values(did(wb, { do: "rename_area", id: "独立开发", name: "做应用" }).wb.areas).map((a) => a.name)).toEqual(["做应用"]);
    const gone = did(wb, { do: "drop_area", id: "独立开发" }).wb;
    expect(Object.keys(gone.areas)).toEqual([]);
    expect(gone.projects[b.app]!.areaId).toBeUndefined();
  });
  test("背景：当前空间的能写能清；别的空间写过的看不到，不许盖掉", () => {
    const r = did(b.wb, { do: "set_background", background: "晚上才有空" });
    expect(r.wb.spaces[b.mine]!.background).toBe("晚上才有空");
    same(r.wb, b.wb);
    expect(did(r.wb, { do: "set_background", clear: ["background"] }).wb.spaces[b.mine]!.background ?? "").toBe("");
    const wb = run(b.wb, { do: "set-background", id: b.work, background: "内部代号白鲸" });
    const no = why(wb, { do: "set_background", id: "工作", background: "换掉" });
    expect(no).toContain("不能整段换掉");
    expect(no).not.toContain("白鲸");
  });
  test("状态的说明能改写，也能换回原来的；按名字指", () => {
    const r = did(b.wb, { do: "note_state", kind: "app", state: "开发" as never, text: "写到能给朋友装上" });
    expect(Object.values(r.wb.notes ?? {})).toEqual(["写到能给朋友装上"]);
    expect(Object.values(did(r.wb, { do: "note_state", kind: "app", state: "开发" as never }).wb.notes ?? {})).toEqual([]);
    expect(why(b.wb, { do: "note_state", kind: "app", state: "没有的" as never })).toContain("有的是");
  });
  test("空间：新建、改名、前移，人还留在说话的地方", () => {
    const r = did(b.wb, { do: "add_space", name: "副业" }, { do: "rename_space", name: "生活" }, { do: "space_up" });
    expect(r.wb.activeSpaceId).toBe(b.mine);
    expect(Object.values(r.wb.spaces).sort((x, y) => x.pos - y.pos).map((s) => s.name)).toEqual(["生活", "工作", "副业"]);
    same(r.wb, b.wb);
    expect(why(b.wb, { do: "add_space", name: "名字实在是太长了放不下的空间" })).toContain("最多");
  });
  test("把说话的空间并走、删掉：话跟到看得见的地方，撤销全回来，也不能再往里加", () => {
    const wb = digest(b.wb, b.mine, { text: "以前聊过的", upto: b.wb.entries.at(-1)!.id, count: 1 });
    for (const c of [{ do: "merge_space", id: "个人", space: "工作" }, { do: "remove_space", id: "个人" }] as Change[]) {
      const r = did(wb, c);
      expect(r.wb.spaces[b.mine]).toBeUndefined();
      expect(r.wb.activeSpaceId).toBe(b.work);
      expect(threadOf(r.wb, b.work).map((e) => e.id)).toContain(r.id);
      expect(plan(r.wb, b.mine, r.id, [{ do: "add_task", say: "买牛奶" }], NOW)).toMatchObject({ ok: false });
      const back = same(r.wb, wb);
      expect(back.activeSpaceId).toBe(b.mine);
      expect(threadOf(back, b.mine).map((e) => e.id)).toContain(r.id);
    }
    expect(why(wb, { do: "remove_space", id: "个人" }, { do: "add_task", say: "买牛奶" })).toContain("已经没有了");
  });
  test("恢复到候选", () => {
    const wb = run(b.wb, { do: "finish", id: b.hair });
    expect(did(wb, { do: "reopen", id: b.hair, later: true }).wb.tasks[b.hair]!.state).toBe("candidate");
  });
  test("撤销上一步：只撤这个空间里的，不和别的混在一起", () => {
    const wb = run(b.wb, { do: "finish", id: b.hair });
    const r = did(wb, { do: "undo" });
    expect(r.wb.tasks).toEqual(b.wb.tasks);
    expect(r.says[0]).toContain("剪头发");
    expect(why(wb, { do: "undo" }, { do: "add_task", say: "买牛奶" })).toContain("单独");
    const secret = run(b.wb, { do: "task", spaceId: b.work, draft: { say: "并购方案" } });
    expect(why(secret, { do: "undo" })).toContain("别的空间");
    expect(why(secret, { do: "undo" })).not.toContain("并购");
    const own = did(b.wb, { do: "finish", id: b.hair });
    expect(plan(own.wb, b.mine, own.id, [{ do: "undo" }], NOW)).toMatchObject({ ok: false });
  });
  test("重新排：不算一步改动，只标记要再排", () => {
    const r = did(run(b.wb, { do: "lead", id: b.hair }), { do: "rearrange" });
    expect(r.wb.changes.length).toBe(b.wb.changes.length + 1);
    expect(r.wb.plans![b.mine]!.again).toBe(NOW);
    expect(r.wb.entries.at(-1)!.tell).toBe("重新排今天的先后");
  });
});

describe("发给模型的内容", () => {
  const b = bench();
  test("贴进来的一篇长文不会把别的话全挤掉", () => {
    const wb = chatter(chatter(chatter(b.wb, b.mine, 3), b.mine, 1, "长".repeat(300_000)), b.mine, 3);
    const h = historyOf(wb, b.mine, now);
    expect(h.filter((m) => m.text.startsWith("随便聊聊")).length).toBe(6);
    expect(h.find((m) => m.text.startsWith("长"))!.text).toContain("没有带上");
    // 刚说的那句多带些
    const last = historyOf(chatter(b.wb, b.mine, 1, "长".repeat(9000)), b.mine, now);
    expect(last.at(-2)!.text.length).toBeGreaterThan(9000);
  });
  test("只有当前空间的", () => {
    const text = brief(b.wb, b.wb.spaces[b.mine]!, b.app, now);
    expect(text).toContain("甲应用");
    expect(text).toContain("状态「开发」");
    expect(text).toContain("补上邮箱");
    expect(text).not.toContain("机密");
    expect(text).not.toContain("「工作」");
    expect(brief(b.wb, b.wb.spaces[b.work]!, undefined, now)).not.toContain("甲应用");
  });
  test("前面聊过的也只带当前空间的，撤销过的会说明", () => {
    const q = ask(b.wb, b.mine, "剪完了", NOW);
    const done = plan(q.wb, b.mine, q.id, [{ do: "finish", id: b.hair }], NOW);
    if (!done.ok) throw new Error();
    const next = ask(run(done.wb, { do: "undo" }), b.mine, "还没", NOW);
    const h = historyOf(next.wb, b.mine, now, next.id);
    expect(h.slice(-2)).toEqual([{ role: "user", text: "剪完了" }, { role: "assistant", text: "（做了又被用户撤销：完成「剪头发」）" }]);
    expect(JSON.stringify(h)).not.toContain("机密");
  });
});

/** 在一个空间里聊几句 */
const chatter = (wb: Workbench, spaceId: string, n: number, words = "随便聊聊") => {
  for (let i = 0; i < n; i++) { const q = ask(wb, spaceId, `${words}${i}`, NOW); wb = answer(q.wb, q.id, `回答${i}`); }
  return wb;
};

describe("记忆", () => {
  const b = bench();
  const wb = run(b.wb, { do: "remember", spaceId: b.mine, text: "只用 bun，不用 npm" }, { do: "remember", spaceId: b.work, text: "机密：周报发给老板" });
  const m = memoriesOf(wb, b.mine)[0]!;
  const q = ask(wb, b.mine, "记一下", NOW);
  const go = (...c: Change[]) => plan(q.wb, b.mine, q.id, c, NOW);

  test("只带当前空间的，换了空间就看不到", () => {
    const text = brief(wb, wb.spaces[b.mine]!, undefined, now);
    expect(text).toContain(`[${m.id}]「只用 bun，不用 npm」`);
    expect(text).not.toContain("机密");
    expect(brief(wb, wb.spaces[b.work]!, undefined, now)).not.toContain("bun");
  });
  test("记、改、忘，都能撤销", () => {
    for (const [c, says, left] of [
      [{ do: "remember", text: "晚上不排会" }, "记住「晚上不排会」", ["只用 bun，不用 npm", "晚上不排会"]],
      [{ do: "edit_memory", id: m.id, text: "只用 pnpm" }, "记忆「只用 bun，不用 npm」改为「只用 pnpm」", ["只用 pnpm"]],
      [{ do: "forget", id: `[${m.id}]` }, "忘掉「只用 bun，不用 npm」", []],
    ] as [Change, string, string[]][]) {
      const r = go(c);
      if (!r.ok) throw new Error(r.why);
      expect(r.says).toEqual([says]);
      expect(memoriesOf(r.wb, b.mine).map((x) => x.text)).toEqual(left);
      expect(run(r.wb, { do: "undo" }).memories).toEqual(wb.memories);
    }
  });
  test("记过的不重复记，别的空间的碰不到", () => {
    expect(go({ do: "remember", text: "只用 bun，不用 npm" })).toMatchObject({ ok: false });
    expect(go({ do: "forget", id: memoriesOf(wb, b.work)[0]!.id }).ok).toBe(false);
  });
});

describe("上下文的用量和历史", () => {
  const b = bench();
  test("各类加起来就是全部；对话多了，只有对话那类变多", () => {
    const [a, z] = [b.wb, chatter(b.wb, b.mine, 6)].map((w) => weigh(w, w.spaces[b.mine]!, undefined, now)) as [ReturnType<typeof weigh>, ReturnType<typeof weigh>];
    expect(z.chat).toBeGreaterThan(a.chat);
    expect({ ...z, chat: 0 }).toEqual({ ...a, chat: 0 });
    expect(total(z)).toBe(z.guide + z.bench + z.memory + z.chat);
  });
  test("摘要之前的不再带原文；去掉摘要就全回来", () => {
    const wb = chatter(b.wb, b.mine, 8);
    const old = foldable(wb, b.mine);
    const folded = digest(wb, b.mine, { text: "定了先补邮箱", upto: old.at(-1)!.id, count: old.length });
    expect(historyOf(folded, b.mine, now).length).toBe(KEEP * 2);
    expect(foldable(folded, b.mine)).toEqual([]);
    expect(brief(folded, folded.spaces[b.mine]!, undefined, now)).toContain("定了先补邮箱");
    expect(brief(folded, folded.spaces[b.work]!, undefined, now)).not.toContain("定了先补邮箱");
    expect(folded.entries).toEqual(wb.entries);
    const back = digest(folded, b.mine, null);
    expect(historyOf(back, b.mine, now)).toEqual(historyOf(wb, b.mine, now));
  });
  test("聊多了一定会到该压的时候，哪怕估得偏高；压完就不满了", () => {
    let wb = b.wb;
    const space = () => wb.spaces[b.mine]!;
    let n = 0;
    while (!isFull(wb, space(), now, 0.4)) { wb = chatter(wb, b.mine, 1, "很长的一句".repeat(300)); expect(++n).toBeLessThan(200); }
    const old = foldable(wb, b.mine);
    wb = digest(wb, b.mine, { text: "摘要", upto: old.at(-1)!.id, count: old.length });
    expect(isFull(wb, space(), now, 2.5)).toBe(false);
  });
  test("一直没压成，也有个头，留下的是最近的", () => {
    const wb = chatter(b.wb, b.mine, 140, "很长的一句".repeat(300));
    const h = historyOf(wb, b.mine, now);
    expect(h.reduce((n, m) => n + tokens(m.text), 0)).toBeLessThanOrEqual(MOST);
    expect(h.length).toBeLessThan(280);
    expect(h.at(-1)!.text).toBe("回答139");
  });
});

// 假的 Gemini：按顺序给出准备好的回答，并记下收到了什么
type Part = Record<string, unknown>;
type Turn = Part[] | { status: number; body: unknown } | { parts: Part[]; end?: string } | "hang";
let turns: Turn[] = [];
let got: { system: string; contents: { role: string; parts: Part[] }[]; body: any }[] = [];
let aborted = 0;
const server = Bun.serve({
  port: 0,
  async fetch(req) {
    const body = (await req.json()) as any;
    got.push({ system: JSON.stringify(body.systemInstruction), contents: body.contents, body });
    const t = turns.shift();
    if (!t) return Response.json({ error: { code: 500, message: "没有准备这一轮" } }, { status: 500 });
    const [parts, end] = t === "hang" ? [[]] : Array.isArray(t) ? [t, "STOP"] : "parts" in t ? [t.parts, t.end] : [[]];
    if (t !== "hang" && !Array.isArray(t) && "status" in t) return Response.json(t.body, { status: t.status });
    req.signal.addEventListener("abort", () => aborted++);
    const enc = new TextEncoder();
    const event = (parts: Part[], finishReason?: string) => enc.encode(`data: ${JSON.stringify({ candidates: [{ content: { role: "model", parts }, finishReason }], ...(finishReason ? { usageMetadata: { promptTokenCount: 1000 + got.length, candidatesTokenCount: 5, totalTokenCount: 1005 + got.length } } : {}) })}\n\n`);
    return new Response(new ReadableStream({
      start(c) {
        if (t === "hang") return c.enqueue(event([{ text: "说到一半" }]));
        parts.forEach((p, i) => c.enqueue(event([p], i === parts.length - 1 ? end : undefined)));
        c.close();
      },
    }), { headers: { "content-type": "text/event-stream" } });
  },
});
afterAll(() => void server.stop(true));
beforeEach(() => { turns = []; got = []; aborted = 0; });

const call = (name: string, args: unknown): Part => ({ functionCall: { id: `c${Math.random()}`, name, args }, thoughtSignature: "sig" });

/** 跑一句话。decide 是看到清单以后怎么选 */
function talk(b: ReturnType<typeof bench>, text: string, decide?: boolean | ((wb: Workbench) => Workbench), more: Pick<Job, "paused" | "changed" | "said"> = {}) {
  const q = ask(b.wb, b.mine, text, NOW);
  let wb = q.wb;
  let eyes = seenOf(wb, b.mine);
  const seen: Talk[] = [];
  const counts: number[] = [];
  let conv!: Conversation;
  const end = new Promise<Extract<Talk, { state: "done" | "failed" }>>((resolve) => {
    conv = new Conversation({
      adapter: adapter(undefined, server.url.href), threadId: q.id, text,
      system: brief(wb, wb.spaces[b.mine]!, undefined, now), history: historyOf(wb, b.mine, now, q.id),
      change(c) { const r = plan(wb, b.mine, q.id, c, NOW, eyes); if (r.ok) { wb = r.wb; eyes = r.seen; } return r.ok ? { ok: true, tell: r.tell } : r; },
      preview: (c) => plan(wb, b.mine, q.id, c, NOW, eyes),
      isBig: (c) => isBig(wb, b.mine, c),
      counted: (n) => counts.push(n),
      ...more,
    }, (t) => {
      seen.push(t);
      if (t.state === "asking" && decide !== undefined) queueMicrotask(() => {
        // 点头以前，工作台又变了
        if (typeof decide === "function") wb = decide(wb);
        conv.decide(!!decide);
      });
      if (t.state === "done" || t.state === "failed") resolve(t);
    });
  });
  return { end, conv, seen, counts, wb: () => wb, id: q.id };
}

test("状态写成中文名，结束也照样先列清单", () => {
  const b = bench();
  for (const state of ["dropped", "终止", "completed", "完结"]) expect([state, isBig(b.wb, b.mine, { do: "set_state", id: b.app, state: state as never })]).toEqual([state, true]);
  for (const state of ["paused", "维护", "没有的"]) expect([state, isBig(b.wb, b.mine, { do: "set_state", id: b.app, state: state as never })]).toEqual([state, false]);
});

describe("和 Gemini 说话", () => {
  test("结束项目会连带放弃任务的，先列清单；没有剩下任务的直接结束", async () => {
    const b = bench();
    const end = { do: "set_state", id: b.app, state: "dropped" };
    turns = [[call("change", end)], [call("change_many", { changes: [end] })], [{ text: "。" }]];
    const t = talk(b, "甲应用不做了", true);
    await t.end;
    expect(t.seen.find((s) => s.state === "asking")).toMatchObject({ changes: ["终止 甲应用，放弃剩下的 1 个任务"] });
    expect(isEnded(t.wb().projects[b.app]!)).toBe(true);
    let wb = run(b.wb, { do: "drop-task", id: nextOf(b.wb, b.app)!.id });
    // 放弃了手上的，会再提议一件
    wb = run(wb, ...tasksOf(wb, b.app).filter(isLive).map((x): Op => ({ do: "drop-task", id: x.id })));
    turns = [[call("change", end)], [{ text: "。" }]];
    const s = talk({ ...b, wb }, "甲应用不做了");
    await s.end;
    expect(s.seen.some((x) => x.state === "asking")).toBe(false);
    expect(isEnded(s.wb().projects[b.app]!)).toBe(true);
  });
  test("清单等着点头时你改了说明，点头也不会盖掉", async () => {
    const b = bench();
    b.wb = run(b.wb, { do: "edit-project", id: b.app, patch: { memo: "旧的" } });
    turns = [[call("change_many", { changes: [{ do: "edit_project", id: b.app, memo: "AI 写的" }, { do: "finish", id: b.hair }] })], [{ text: "。" }]];
    const t = talk(b, "改写说明，头发剪了", (wb) => run(wb, { do: "edit-project", id: b.app, patch: { memo: "我刚写的" } }));
    const r = await t.end;
    expect(r.text).toContain("没有改动");
    expect(t.wb().projects[b.app]!.memo).toBe("我刚写的");
    expect(t.wb().tasks[b.hair]!.state).toBe("open");
  });
  test("只是问：一段段出来，什么都不改", async () => {
    const b = bench();
    turns = [[{ text: "先补" }, { text: "邮箱。" }]];
    const t = talk(b, "先做哪件？");
    expect(await t.end).toEqual({ state: "done", text: "先补邮箱。" });
    expect(t.wb().changes).toEqual(b.wb.changes);
    expect(got[0]!.contents.at(-1)).toEqual({ role: "user", parts: [{ text: "先做哪件？" }] });
    expect(got[0]!.system).toContain("甲应用");
    expect(JSON.stringify(got)).not.toContain("机密");
    expect(got[0]!.body.generationConfig.thinkingConfig.thinkingLevel).toBe("MEDIUM");
    // 答案存回去以后，下一句会带上
    const kept = answer(t.wb(), t.id, "先补邮箱。");
    expect(threadOf(kept, b.mine).at(-1)).toMatchObject({ text: "先做哪件？", reply: "先补邮箱。" });
  });
  test("改一处：直接生效", async () => {
    const b = bench();
    turns = [[call("change", { do: "finish", id: b.hair })], [{ text: "还剩甲应用。" }]];
    const t = talk(b, "头发剪了");
    expect(await t.end).toEqual({ state: "done", text: "还剩甲应用。" });
    expect(t.wb().tasks[b.hair]!.state).toBe("done");
    expect(t.seen.some((s) => s.state === "asking")).toBe(false);
    // 工具的结果和思考签名都要还给模型
    const back = got[1]!.contents.flatMap((c) => c.parts);
    expect(back.some((p) => p.thoughtSignature === "sig")).toBe(true);
    expect(JSON.stringify(back)).toContain("完成「剪头发」");
  });
  test("等点头时退出：存下来的清单重开后能接着点头，只做一次，不用再问一遍", async () => {
    const b = bench();
    const list = { changes: [{ do: "finish", id: b.hair }, { do: "add_task", project: "甲应用", say: "截三张图" }] };
    turns = [[{ text: "两件：" }, call("change_many", list)]];
    const first = talk(b, "排一下");
    while (first.seen.at(-1)?.state !== "asking") await Bun.sleep(5);
    const paused = JSON.parse(JSON.stringify(first.conv.pause()));
    first.conv.leave();
    expect(first.wb().changes).toEqual(b.wb.changes);

    turns = [[{ text: "都好了。" }]];
    const again = talk(b, "排一下", true, { paused });
    expect(await again.end).toEqual({ state: "done", text: "两件：\n都好了。" });
    expect(again.seen[0]).toMatchObject({ state: "asking", changes: ["完成「剪头发」", "甲应用：加候选任务「截三张图」"] });
    expect(tasksOf(again.wb(), b.app).filter((t) => t.say === "截三张图").length).toBe(1);
    expect(got.length).toBe(2);
    expect(got[1]!.contents.flatMap((c) => c.parts).find((p) => p.functionCall)?.thoughtSignature).toBe("sig");
  });
  test("退出以前改过的，接着说时不能再直接改", async () => {
    const b = bench();
    turns = [[call("change", { do: "finish", id: b.hair })], [{ text: "说完了。" }]];
    const t = talk(b, "接着说", undefined, { changed: true, said: "先前说的。" });
    expect(await t.end).toEqual({ state: "done", text: "先前说的。\n说完了。" });
    expect(t.wb().changes).toEqual(b.wb.changes);
  });
  test("用量只数第一轮，后面带着工具结果的不算", async () => {
    const b = bench();
    turns = [[call("change", { do: "remember", text: "晚上不排会" })], [{ text: "好。" }]];
    const t = talk(b, "记住我晚上不排会");
    await t.end;
    expect(t.counts).toEqual([1001]);
    expect(memoriesOf(t.wb(), b.mine).map((m) => m.text)).toEqual(["晚上不排会"]);
  });
  test("压缩：旧的几句和原来的摘要一起发过去，换回新的摘要", async () => {
    const b = bench();
    const wb = digest(chatter(b.wb, b.mine, 10), b.mine, { text: "旧摘要", upto: saidIn(b.wb, b.mine).at(-1)?.id ?? b.wb.entries.at(-1)!.id, count: 3 });
    const old = foldable(wb, b.mine);
    turns = [[{ text: "定了先补" }, { text: "邮箱" }]];
    const d = await compress(wb, b.mine, adapter(undefined, server.url.href));
    expect(d).toEqual({ text: "定了先补邮箱", upto: old.at(-1)!.id, count: 3 + old.length });
    const sent = JSON.stringify(got[0]!.contents);
    expect(sent).toContain("旧摘要");
    expect(sent).toContain("随便聊聊0");
    expect(sent).not.toContain("随便聊聊9");
    expect(sent).not.toContain("机密");
    expect(got[0]!.body.tools ?? []).toEqual([]);
    // 都压过了，就不再去问
    expect(await compress(digest(wb, b.mine, d), b.mine, adapter(undefined, server.url.href))).toBeNull();
    expect(got.length).toBe(1);
  });
  test("压缩没成：说明原因，不会当成压好了", async () => {
    const b = bench();
    const wb = chatter(b.wb, b.mine, 10);
    turns = [{ status: 429, body: { error: { code: 429, message: "稍后再试" } } }];
    await expect(compress(wb, b.mine, adapter(undefined, server.url.href))).rejects.toThrow("稍后再试");
    turns = [[{ text: "" }]];
    await expect(compress(wb, b.mine, adapter(undefined, server.url.href))).rejects.toThrow("没有压出摘要");
  });
  const two = [{ do: "finish", id: "剪头发" }, { do: "add_task", project: "甲应用", say: "截三张图" }];
  test("改几处：先列出来，点头才生效", async () => {
    const b = bench();
    turns = [[{ text: "这样改：" }, call("change_many", { changes: two })], [{ text: "好了。" }]];
    const t = talk(b, "都排上", true);
    expect(await t.end).toEqual({ state: "done", text: "这样改：\n好了。" });
    expect(t.seen.find((s) => s.state === "asking")).toEqual({ state: "asking", text: "这样改：", changes: ["完成「剪头发」", "甲应用：加候选任务「截三张图」"] });
    expect(t.wb().tasks[b.hair]!.state).toBe("done");
    expect(tasksOf(t.wb(), b.app).length).toBe(2);
  });
  test("删空间只有一处也先给用户看；直接改不行", async () => {
    turns = [[call("change", { do: "remove_space", id: "工作" })], [call("change_many", { changes: [{ do: "remove_space", id: "工作" }] })], [{ text: "删了" }]];
    const b = bench();
    const t = talk(b, "把工作空间删了", true);
    await t.end;
    expect(t.seen.filter((x) => x.state === "asking").length).toBe(1);
    expect(JSON.stringify(got[1]!.contents)).toContain("先给用户看");
    expect(t.wb().spaces[b.work]).toBeUndefined();
  });
  test("清单做不成，告诉它是哪里不行", async () => {
    turns = [[call("change_many", { changes: [{ do: "add_link", id: "甲应用", url: "不是网址" }, { do: "add_task", say: "买牛奶" }] })], [{ text: "网址不对" }]];
    const t = talk(bench(), "加上", true);
    await t.end;
    expect(t.seen.some((x) => x.state === "asking")).toBe(false);
    expect(JSON.stringify(got[1]!.contents)).toContain("「不是网址」不是网址");
  });
  test("不用：一处都不改，模型知道被拒绝", async () => {
    const b = bench();
    turns = [[call("change_many", { changes: two })], [{ text: "那先不动。" }]];
    const t = talk(b, "都排上", false);
    expect(await t.end).toEqual({ state: "done", text: "那先不动。" });
    expect(t.wb().tasks).toEqual(b.wb.tasks);
    expect(got.length).toBe(2);
  });
  test("不用以后模型没再说话：写明没有改动，清单也没动过东西", async () => {
    const b = bench();
    turns = [[{ text: "这样改：" }, call("change_many", { changes: two })], [{ text: "" }]];
    const t = talk(b, "都排上", false);
    expect(await t.end).toEqual({ state: "done", text: "这样改：\n没有改动。" });
    expect(t.wb().tasks).toEqual(b.wb.tasks);
  });
  test("清单还没答复就停下，也算不用", async () => {
    const b = bench();
    turns = [[{ text: "这样改：" }, call("change_many", { changes: two })]];
    const t = talk(b, "都排上");
    while (!t.seen.some((s) => s.state === "asking")) await Bun.sleep(5);
    t.conv.stop();
    expect(await t.end).toEqual({ state: "done", text: "这样改：\n没有改动。" });
    expect(t.wb().tasks).toEqual(b.wb.tasks);
  });
  test("清单里有做不成的：不拿给用户看，退回去重列", async () => {
    const b = bench();
    turns = [[call("change_many", { changes: [...two, { do: "finish", id: "没有这个" }] })], [call("change_many", { changes: two })], [{ text: "好了。" }]];
    const t = talk(b, "都排上", true);
    await t.end;
    expect(t.seen.filter((s) => s.state === "asking").length).toBe(1);
    expect(t.wb().tasks[b.hair]!.state).toBe("done");
  });
  test("拆开多次改也绕不过清单", async () => {
    const b = bench();
    turns = [[call("change", { do: "finish", id: b.hair }), call("change", { do: "set_state", id: b.app, state: "paused" })], [{ text: "先这样。" }]];
    const t = talk(b, "都弄了");
    await t.end;
    expect(t.wb().tasks[b.hair]!.state).toBe("done");
    expect(t.wb().projects[b.app]!.state).toBe("build");
  });
  test("采纳的清单已经过时：没有照做，也说清没有改动和为什么", async () => {
    const b = bench();
    turns = [[{ text: "这样改：" }, call("change_many", { changes: two })], [{ text: "" }]];
    const t = talk(b, "都排上", (wb) => run(wb, { do: "drop-task", id: b.hair }));
    const { text } = await t.end;
    expect(text).toStartWith("这样改：\n没有改动：");
    expect(tasksOf(t.wb(), b.app).length).toBe(1);
  });
  test("说了不用，就不能再绕过清单直接改；重新列了又点头的，不再说没有改动", async () => {
    const b = bench();
    turns = [[call("change_many", { changes: two })], [call("change", { do: "finish", id: b.hair })], [{ text: "那先不动。" }]];
    const t = talk(b, "都排上", false);
    expect(await t.end).toEqual({ state: "done", text: "那先不动。" });
    expect(t.wb().tasks).toEqual(b.wb.tasks);

    let asked = 0;
    turns = [[call("change_many", { changes: two })], [call("change_many", { changes: [two[0]] })], [{ text: "" }]];
    const u = talk(b, "都排上");
    while (asked < 2) {
      await Bun.sleep(5);
      if (u.seen.filter((s) => s.state === "asking").length > asked) u.conv.decide(asked++ > 0);
    }
    expect(await u.end).toEqual({ state: "done", text: "" });
    expect(u.wb().tasks[b.hair]!.state).toBe("done");
  });
  test("一次给两张清单：一张一张问，采纳哪张就只做哪张", async () => {
    const b = bench();
    const other = [{ do: "add_task", say: "买牛奶" }, { do: "add_task", say: "买面包" }];
    for (const [first, second] of [[true, false], [false, true], [true, true]] as const) {
      turns = [[call("change_many", { changes: two }), call("change_many", { changes: other })], [{ text: "好。" }]];
      const t = talk(b, "都排上");
      const say = [first, second];
      let asked = 0;
      while (asked < 2) {
        await Bun.sleep(5);
        if (t.seen.filter((s) => s.state === "asking").length > asked) t.conv.decide(say[asked++]!);
      }
      await t.end;
      expect(t.wb().tasks[b.hair]!.state === "done").toBe(first);
      expect(Object.values(t.wb().tasks).some((x) => x.say === "买牛奶")).toBe(second);
    }
  });
  test("被审核拦下、太长截断、中途断线，都不当成答完了", async () => {
    for (const [end, why] of [["SAFETY", "内容审核"], ["MAX_TOKENS", "太长"], [undefined, "断了"]] as const) {
      turns = [{ parts: [{ text: "说到一半" }], end }];
      const r = await talk(bench(), "讲讲").end;
      expect(r).toMatchObject({ state: "failed", text: "说到一半" });
      expect((r as { why: string }).why).toContain(why);
      expect((r as { why: string }).why.replace("Google", "")).not.toMatch(/[a-z]{4}/);
    }
  });
  test("压缩到一半被拦下，不当成压好了", async () => {
    const wb = chatter(bench().wb, bench().mine, 10);
    turns = [{ parts: [{ text: "定了先" }], end: "SAFETY" }];
    await expect(compress(wb, bench().mine, adapter(undefined, server.url.href))).rejects.toThrow("内容审核");
    turns = [{ parts: [{ text: "定了先" }], end: "MAX_TOKENS" }];
    await expect(compress(wb, bench().mine, adapter(undefined, server.url.href))).rejects.toThrow();
  });
  test("没话说时回的那个句号不拿出来", async () => {
    turns = [[{ text: "。" }]];
    const t = talk(bench(), "接着说", undefined, { changed: true, said: "先前说的。" });
    // 还没建好就来报的话，那头还接不住
    expect(t.seen).toEqual([]);
    expect(await t.end).toEqual({ state: "done", text: "先前说的。" });
  });
  test("报错说得清楚，已经说出来的话留着", async () => {
    turns = [{ status: 429, body: { error: { code: 429, message: "用得太频繁或额度已用完，稍后再试" } } }];
    expect(await talk(bench(), "在吗").end).toEqual({ state: "failed", text: "", why: "用得太频繁或额度已用完，稍后再试" });
  });
  test("停下：留住说到一半的，也断开那边", async () => {
    turns = ["hang"];
    const t = talk(bench(), "讲讲");
    while (!t.seen.some((s) => s.text)) await Bun.sleep(5);
    t.conv.stop();
    expect(await t.end).toEqual({ state: "done", text: "说到一半" });
    for (let i = 0; i < 100 && !aborted; i++) await Bun.sleep(10);
    expect(aborted).toBe(1);
  });
});
