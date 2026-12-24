import { type Op, type Workbench, apply, empty, nextOf } from "./model";

/** 测试版第一次打开时的内容，都是编的。各种状态都有一件，改界面时一眼看得全 */
export function sample(now = new Date()): Workbench {
  const ago = (days: number) => new Date(now.getTime() - days * 86_400_000).toISOString();
  let wb = empty();
  const run = (days: number, op: Op): string => {
    const r = apply(wb, op, ago(days));
    if (r.refused) throw new Error(`示例数据：${r.tell}`);
    const had = new Set([...Object.keys(wb.spaces), ...Object.keys(wb.projects), ...Object.keys(wb.areas), ...Object.keys(wb.tasks)]);
    wb = r.wb;
    return [wb.spaces, wb.projects, wb.areas, wb.tasks].flatMap((t) => Object.keys(t)).find((id) => !had.has(id)) ?? "";
  };
  const work = run(60, { do: "space", name: "工作" });
  run(12, { do: "project", spaceId: work, name: "示例官网改版", kind: "site", text: "官网要改版，先把首页做出来", first: { say: "写完首页的文案", done: "三段，每段不超过两句" } });
  run(3, { do: "task", spaceId: work, draft: { say: "订下周二的会议室" }, text: "下周二要开会，订个会议室" });

  const home = run(60, { do: "space", name: "个人" });
  run(60, { do: "set-background", id: home, background: "白天上班，晚上和周末才有时间。\n今年最想做成的是番茄钟上架，其余的不急。" });
  const solo = run(58, { do: "area", spaceId: home, name: "独立开发" });
  const app = run(50, { do: "project", spaceId: home, areaId: solo, name: "番茄钟", kind: "app", text: "想做一个番茄钟", first: { say: "画出计时页", done: "开始、暂停、结束都有" } });
  run(20, { do: "finish", id: nextOf(wb, app)!.id, text: "计时页画好了" });
  run(9, { do: "task", spaceId: home, projectId: app, draft: { say: "写上架要用的介绍" }, later: false });
  run(9, { do: "task", spaceId: home, projectId: app, draft: { say: "加上结束时的提示音", priority: "high" }, later: false });
  run(8, { do: "task", spaceId: home, projectId: app, draft: { say: "试试深色的图标", priority: "low" }, later: true });
  const blog = run(40, { do: "project", spaceId: home, areaId: solo, name: "读书笔记站", kind: "site", text: "把读书笔记放到网上", first: { say: "整理前十篇笔记" } });
  run(6, { do: "wait", id: nextOf(wb, blog)!.id, on: "朋友帮忙校对", days: 5, text: "前十篇发给朋友校对了" });
  const garden = run(45, { do: "project", spaceId: home, name: "阳台种菜", kind: "ongoing", text: "阳台想种点菜", first: { say: "买两袋营养土" } });
  run(10, { do: "set-state", id: garden, state: "paused", text: "太冷了，开春再说" });
  run(2, { do: "task", spaceId: home, draft: { say: "给自行车打气" }, text: "自行车没气了" });
  run(1, { do: "lead", id: app });
  return { ...wb, activeSpaceId: home };
}
