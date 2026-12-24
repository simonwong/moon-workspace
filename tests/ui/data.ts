import { addDays, mondayOf, toDay } from "../../src/domain/dates";
import { type Op, type Workbench, apply, empty, nextOf, tasksOf } from "../../src/domain/model";

/** 从空的开始一步步做出来，和真用出来的一样 */
export function build(at = new Date()) {
  let wb: Workbench = empty();
  const day = (n: number) => new Date(at.getTime() - n * 86_400_000).toISOString();
  return {
    run(days: number, op: Op): string {
      const r = apply(wb, op, day(days));
      if (r.refused) throw new Error(r.tell);
      const ids = (w: Workbench) => [w.spaces, w.areas, w.projects, w.tasks].flatMap((t) => Object.keys(t));
      const had = new Set(ids(wb));
      wb = r.wb;
      return ids(wb).find((id) => !had.has(id)) ?? "";
    },
    get wb() { return wb; },
  };
}

/** 刚建好，什么都没有 */
export function blank(): Workbench {
  const b = build();
  const id = b.run(0, { do: "space", name: "个人" });
  return { ...b.wb, activeSpaceId: id };
}

/** 用了几年：很多项目、很多任务、很多原话 */
export function heavy(): Workbench {
  const b = build();
  const space = b.run(900, { do: "space", name: "个人" });
  b.run(900, { do: "space", name: "工作" });
  const areas = Array.from({ length: 8 }, (_, i) => b.run(890, { do: "area", spaceId: space, name: `领域 ${i + 1}` }));
  for (let i = 0; i < 120; i++) {
    const p = b.run(880 - i * 7, { do: "project", spaceId: space, areaId: areas[i % 8], name: `项目 ${i + 1}`, kind: (["app", "site", "ongoing"] as const)[i % 3]!, text: `想做第 ${i + 1} 个项目`, first: { say: `项目 ${i + 1} 的第一步` } });
    for (let k = 0; k < 12; k++) b.run(Math.max(0, 870 - i * 7 - k), { do: "task", spaceId: space, projectId: p, draft: { say: `候选 ${k + 1}` }, later: true });
    for (let k = 0; k < 15; k++) b.run(Math.max(0, 860 - i * 7 - k * 2), { do: "note", on: p, text: `第 ${k + 1} 次进展：做完了一部分，剩下的明天接着做` });
    if (i % 4 === 0) b.run(Math.max(0, 800 - i * 6), { do: "set-state", id: p, state: "completed" });
  }
  for (let i = 0; i < 80; i++) b.run(i % 20, { do: "task", spaceId: space, draft: { say: `零碎的事 ${i + 1}` } });
  return { ...b.wb, activeSpaceId: space };
}

/** 又长又没有空格的字，看会不会撑破 */
export function long(): Workbench {
  const b = build();
  const word = "Pneumonoultramicroscopicsilicovolcanoconiosis".repeat(3);
  const text = "这是一个特别长的名字，长到一行放不下，会换行，也可能把旁边的按钮挤走，所以要看看它到底怎么办";
  const space = b.run(30, { do: "space", name: "一个名字很长很长的空间" });
  b.run(30, { do: "space", name: "Another Very Long Space" });
  const area = b.run(30, { do: "area", spaceId: space, name: text.slice(0, 24) });
  const p = b.run(20, { do: "project", spaceId: space, areaId: area, name: text, kind: "app", text, first: { say: `${text}，${text}`, done: `${word} ${text}` } });
  b.run(10, { do: "task", spaceId: space, projectId: p, draft: { say: word }, later: true });
  b.run(10, { do: "project", spaceId: space, name: word, kind: "site", text: word, first: { say: word } });
  b.run(5, { do: "task", spaceId: space, draft: { say: text } });
  b.run(1, { do: "note", on: p, text: `${word} ${text}` });
  return { ...b.wb, activeSpaceId: space };
}

/** 都是真会出现的内容，凑在一起最难摆：很长的、很短的、断不开的、带表情的、从右往左写的、隔了几年的、好几件同时要定的 */
export function worst(at = new Date()): Workbench {
  const b = build(at);
  const space = b.run(1200, { do: "space", name: "自媒体与内容运营实验室" });
  for (const name of ["J", "🦊 副业", "Benachrichtigungen", "نور الهدى", "工作", "Đặng Thị Ngọc Hân", "家里"]) b.run(1100, { do: "space", name });
  b.run(1190, { do: "set-background", id: space, background: `白天上班，晚上九点以后和周末才有时间，每周大约 10 小时。\n**今年只求做成一件**：作品集官网。\n- 站点能放就放，除非 https://example.com/workspaces/acme/projects/q3-launch/docs/9f8e7d6c5b4a?tab=comments&filter=unresolved 又打不开了\n- Benachrichtigungseinstellungen${"Pneumonoultramicroscopicsilicovolcanoconiosis".repeat(2)}\n${"客户的事情优先，自己的东西可以晚一点，但是不能一直拖着不做。".repeat(12)}` });
  // 跳过了提议，下一步空着：候选任务直接做成按钮
  const quiet = b.run(1100, { do: "space", name: "跳过提议" });
  const open = b.run(600, { do: "project", spaceId: quiet, name: "周刊", kind: "ongoing" });
  b.run(599, { do: "decline", id: tasksOf(b.wb, open).find((t) => t.state === "proposed")!.id });
  for (const say of ["给三十位老读者各写一封信，问他们为什么留下来，以及最近一次转发给朋友是哪一期，再把回信里提到最多的三件事整理成下一期的选题，写完先放两天再看", "Benachrichtigungseinstellungen", "整理选题"]) b.run(500, { do: "task", spaceId: quiet, projectId: open, draft: { say }, later: true });
  const areas = ["独立开发与海外产品出海增长", "一", "customer-feedback-from-enterprise"].map((name) => b.run(1000, { do: "area", spaceId: space, name }));
  // 每种状态都有一个
  const app = b.run(800, { do: "project", spaceId: space, areaId: areas[0], name: "Aleksandra Wiśniewska-Kowalczyk 的作品集官网第二次改版", kind: "app", text: "先看 https://example.com/workspaces/acme/projects/q3-launch/docs/9f8e7d6c5b4a?tab=comments&filter=unresolved\n再决定要不要重做\n第三行：<b>别丢</b> &amp; **原样**", first: { say: "回复 bartholomew.fitzgerald@northwind-industries-holdings.example.com 关于授权的问题", done: "对方书面确认，并把 Q3 Board Deck — FINAL (revised) v12 [approved by legal].pdf 存进资料夹" } });
  b.run(799, { do: "edit-project", id: app, patch: { goal: "让第一次来的人十秒内看懂我做过什么、能帮上什么忙，并且愿意留下邮箱 first.last+billing-notifications@example.com", stop: "连续三个月每月新访客不到 100 个，或者每周要花超过 5 个小时维护" } });
  b.run(400, { do: "note", on: app, text: "一年多以前说的话" });
  for (let i = 0; i < 26; i++) b.run(300 - i * 11, { do: "note", on: app, text: i % 3 ? `第 ${i + 1} 次进展` : `第 ${i + 1} 次进展：把首页的动效去掉了，换成静态图，加载从 4.2 秒降到 0.8 秒，手机上也顺了，接下来看看转化有没有变化` });
  for (const say of ["试", "IMG_20250914_183022_HDR_portrait_edited_edited.HEIC 换成压缩过的", "把所有页面的标题、描述和分享图都重新写一遍，中文、英文、日文、德文各一份，写完请朋友帮忙校对", "&lt;title&gt; 去重"]) b.run(200, { do: "task", spaceId: space, projectId: app, draft: { say }, later: true });
  // 同一周做完好几件
  for (let i = 0; i < 9; i++) b.run(40, { do: "finish", id: b.run(41, { do: "task", spaceId: space, projectId: app, draft: { say: `补上第 ${i + 1} 篇案例的截图和说明` }, later: true }) });
  b.run(700, { do: "project", spaceId: space, areaId: areas[1], name: "J", kind: "tool", first: { say: "试" } });
  // 下一步空着，候选的名字全都很长
  const pick = b.run(600, { do: "project", spaceId: space, areaId: areas[2], name: "🦊 Fox 周刊", kind: "ongoing" });
  for (const say of ["给三十位老读者各写一封信，问他们为什么留下来，以及最近一次转发给朋友是哪一期", "Benachrichtigungseinstellungen", "整理选题"]) b.run(500, { do: "task", spaceId: space, projectId: pick, draft: { say }, later: true });
  // 等人等到日子了
  const wait = b.run(90, { do: "project", spaceId: space, areaId: areas[0], name: "同名项目", kind: "site", first: { say: "等域名过户完成以后再切换 DNS，并确认旧站的跳转都还在" } });
  b.run(60, { do: "wait", id: nextOf(b.wb, wait)!.id, on: "Northwind Industries Holdings 的 Bartholomew Fitzgerald", days: 30 });
  b.run(80, { do: "project", spaceId: space, areaId: areas[0], name: "同名项目", kind: "app", first: { say: "重新提交审核" } });
  b.run(1100, { do: "project", spaceId: space, name: "نور الهدى عبد الرحمن (قصص)", kind: "app", first: { say: "把前三章翻译成中文" } });
  const paused = b.run(1000, { do: "project", spaceId: space, name: "停了三年的那个播客，名字也一直没有想好所以先这么叫着", kind: "ongoing", first: { say: "买话筒" } });
  b.run(990, { do: "set-state", id: paused, state: "paused" });
  for (const n of [1000, 700, 380, 200, 9]) b.run(n - 5, { do: "set-state", id: b.run(n, { do: "project", spaceId: space, name: n === 200 ? "Paramètres de confidentialité et de sécurité — migration vers la nouvelle plateforme" : `已经结束的项目 ${n}`, kind: "other", first: { say: "收尾" } }), state: n % 2 ? "dropped" : "completed" });
  b.run(3, { do: "task", spaceId: space, draft: { say: "买" } });
  b.run(3, { do: "task", spaceId: space, draft: { say: "把 9f8e7d6c-5b4a-4c3d-8e2f-1a0b9c8d7e6f 这笔订单的退款进度问清楚，顺便确认 $12,345,678.90 有没有写错" } });
  b.run(2, { do: "task", spaceId: space, draft: { say: "想一想要不要继续做播客" }, later: true });
  b.run(1, { do: "lead", id: app });
  // 一个项目同时做好几件，优先级各不一样
  b.run(1, { do: "edit-task", id: nextOf(b.wb, app)!.id, patch: { priority: "high" } });
  b.run(1, { do: "task", spaceId: space, projectId: app, draft: { say: "改" }, later: false });
  b.run(1, { do: "task", spaceId: space, projectId: app, draft: { say: "给每一篇案例补上开始和结束的年月、合作方的全名、我具体负责的部分，以及上线三个月以后的数据", priority: "low" }, later: false });
  b.run(1, { do: "task", spaceId: space, projectId: app, draft: { say: "把首页第一屏的字数减到三十个以内，再问三个没看过的人看懂了什么", priority: "high" }, later: true });
  // 有事到期要问，手上又有一件优先级高的：两样都要露出来
  b.run(1, { do: "task", spaceId: space, projectId: wait, draft: { say: "旧站的证书后天过期，先续一年", priority: "high" }, later: false });
  for (let i = 0; i < 40; i++) b.run(100 - i, { do: "remember", spaceId: space, text: i % 5 ? `第 ${i + 1} 条：不用 Redux` : `第 ${i + 1} 条：回信用英文，署名写 Christopher Alexander Montgomery III，抄送 ops@sub.department.region.example.test，周末不回` });
  const weeks: Record<string, number> = {};
  const p = b.wb.projects[app]!;
  for (let i = 0; i < 53; i++) weeks[addDays(mondayOf(toDay(at)), -7 * i)] = i % 6 === 0 ? 0 : i === 3 ? 1284 : (i * 37) % 160;
  return { ...b.wb, activeSpaceId: space, projects: { ...b.wb.projects, [app]: { ...p, commits: { ...(p.commits ?? {}), weeks, until: toDay(at) } as typeof p.commits } } };
}

/** 每样都只有一个 */
export function one(): Workbench {
  const b = build();
  const space = b.run(1, { do: "space", name: "个" });
  const area = b.run(1, { do: "area", spaceId: space, name: "一" });
  b.run(1, { do: "project", spaceId: space, areaId: area, name: "J", kind: "other", first: { say: "买" } });
  return { ...b.wb, activeSpaceId: space };
}

/** 一个资料齐全、手上事多的项目，和一个刚建的、一个平常的。都是编的 */
export function rich(): Workbench {
  const b = build();
  const on = (n: number) => { const d = addDays(toDay(new Date()), n); return { text: d, from: d, to: d }; };
  const space = b.run(400, { do: "space", name: "个人" });
  const area = b.run(390, { do: "area", spaceId: space, name: "独立开发" });
  const p = b.run(300, { do: "project", spaceId: space, areaId: area, name: "候鸟地图", kind: "site", first: { say: "搭好首页" } });
  b.run(290, { do: "finish", id: nextOf(b.wb, p)!.id });
  for (let i = 0; i < 34; i++) {
    const t = b.run(280 - i * 7, { do: "task", spaceId: space, projectId: p, draft: { say: `${["补全观测点", "修正迁徙路线", "压缩地图图片", "回复读者来信"][i % 4]} 第 ${i + 1} 批` }, later: false });
    b.run(279 - i * 7, { do: "finish", id: t });
  }
  b.run(200, { do: "set-state", id: p, state: "iterate" });
  const add = (n: number, draft: Extract<Op, { do: "task" }>["draft"], later = false) => b.run(n, { do: "task", spaceId: space, projectId: p, draft, later });
  add(20, { say: "修好手机上地图拖不动的问题", priority: "high", then: "再压缩一批地图图片" });
  add(15, { say: "给 40 个观测点补照片" });
  add(12, { say: "把路线数据换成新版格式，旧的留一份备查", when: on(6) });
  add(9, { say: "写一篇怎样看懂迁徙图的说明", priority: "low" });
  for (const [say, who, days] of [["观测点照片的授权", "鸟类协会回信", 9], ["英文版的校对", "小林", 7], ["地图服务的报价", "服务商", 12]] as const) b.run(3, { do: "wait", id: add(5, { say }), on: who, days });
  for (const say of ["做深色的地图", "按季节筛选路线", "加上潮汐时间", "导出成图片", "做一个观鸟日历", "支持离线查看", "整理常见问题", "试试语音播报"]) add(4, { say }, true);
  const edit = (patch: Extract<Op, { do: "edit-project" }>["patch"], id = p) => b.run(3, { do: "edit-project", id, patch });
  edit({ goal: "让第一次看鸟的人，出门前五分钟就知道附近今天能看到什么、该去哪", stop: "连续两个迁徙季都没有人用" });
  edit({ links: [{ url: "https://github.com/moonunder/bird-atlas" }, { url: "https://birds.example.com", name: "线上地址" }, { url: "https://search.example.com/console", name: "搜索后台" }, { url: "https://data.example.org/routes", name: "路线数据来源" }] });
  edit({ memo: "**发布前要做的**\n1. 跑一遍路线数据的校验\n2. 在旧手机上打开一次地图\n3. 看一眼搜索后台有没有报错\n\n**别忘了**\n- 地图服务每月 5 万次以内免费，超了会停\n- 协会的联系人只在周二、周四回信\n- 旧版数据说明在 https://data.example.org/routes/v1\n\n照片一律先问授权再放上去，来源写在图下面。" });
  edit({ priority: "high" });
  const pod = b.run(70, { do: "project", spaceId: space, name: "周末播客", kind: "ongoing", first: { say: "录第 11 期" }, text: "两周一期，先做起来" });
  edit({ goal: "两周一期，先做满二十期" }, pod);
  b.run(1, { do: "project", spaceId: space, areaId: area, name: "旧书架", kind: "tool" });
  b.run(2, { do: "task", spaceId: space, draft: { say: "给自行车打气" } });
  return { ...b.wb, activeSpaceId: space };
}

/** 十件都能做，名字有长有短，另有两件很久没动。都是编的 */
export function many(): Workbench {
  const b = build();
  const space = b.run(90, { do: "space", name: "个人" });
  const p = b.run(9, { do: "project", spaceId: space, name: "候鸟地图", kind: "site", first: { say: "修好手机上地图拖不动的问题" } });
  b.run(8, { do: "task", spaceId: space, projectId: p, draft: { say: "给 40 个观测点补照片，每张都写清楚拍摄的人和授权" }, later: false });
  for (const say of ["录第 11 期", "给自行车打气", "把旧照片导进相册，按年份分好", "续一年域名", "回小林的信", "整理书架最上面那一层", "订体检", "写一篇怎样看懂迁徙图的说明，配三张图"]) b.run(7, { do: "task", spaceId: space, draft: { say } });
  for (const say of ["修台灯", "学吉他"]) b.run(30, { do: "task", spaceId: space, draft: { say } });
  return { ...b.wb, activeSpaceId: space };
}

/** 同一个空间，从没事到很忙。都是编的 */
export function moods(level: 0 | 1 | 2 | 3 | 4): Workbench {
  const b = build();
  const on = (n: number) => { const d = addDays(toDay(new Date()), n); return { text: d, from: d, to: d }; };
  const space = b.run(90, { do: "space", name: "个人" });
  const p = b.run(80, { do: "project", spaceId: space, name: "候鸟地图", kind: "app", ...(level && { first: { say: "修好手机上地图拖不动的问题" } }) });
  if (!level) b.run(70, { do: "set-state", id: p, state: "paused" });
  const add = (say: string, more: object = {}, projectId?: string) => b.run(2, { do: "task", spaceId: space, projectId, draft: { say, ...more }, later: false });
  if (level) for (const say of ["给自行车打气", "把旧照片导进相册"]) add(say);
  if (level > 1) add("回复审稿的邮件", { when: on(0) });
  if (level > 2) { add("交季度账单", { when: on(0) }); add("续一年域名", { priority: "urgent" }, p); }
  if (level > 3) { add("给快递补地址", { when: on(0) }); add("订周五的车票", { when: on(0) }); add("把合同寄出去", { priority: "urgent" }); }
  return { ...b.wb, activeSpaceId: space };
}
