/** 每种类型的生命周期：阶段、事件、转移。表就是数据，docs/two-layer.md 里的表由 scripts/print-lifecycle.ts 生成 */
export type Kind = "app" | "site" | "tool" | "ongoing" | "other";
export type Owner = "me" | "ai";

/** 项目的类型，只决定走哪套生命周期 */
export const KINDS: Record<Kind, string> = { app: "APP", site: "站点", tool: "工具", ongoing: "长期", other: "其他" };

export interface Draft {
  say: string;
  /** 完成标准 */
  done?: string;
  owner?: Owner;
  why?: string;
  /** 做完它，项目就发生了哪个阶段事件 */
  fires?: string;
}
export interface Move {
  on: string;
  label: string;
  to: string;
  /** 话里出现这些词，就是在说这件事 */
  said?: string[];
  /** 换掉目标阶段默认的提议 */
  propose?: Draft;
}
export interface Stage {
  id: string;
  name: string;
  /** 走到这里是什么样子，做什么，到什么程度算过去了。给你看，也给 AI 看；你可以在 Mindset 里改写 */
  means: string;
  /** 项目页上，还没走到时写的那行 */
  hint?: string;
  /** 在等谁，几天后回访 */
  waits?: { on: string; days: number; ask: string; /** 不提项目名，光说这个词也知道是它 */ about?: string; /** 等的时候不提议任务，只等回访 */ hold?: true };
  /** 下一步空出来时提议什么。{name} 会换成项目名 */
  propose?: Draft;
  /** 几天没有进展就问一句；没有就不问 */
  quiet?: number;
  end?: "completed" | "dropped";
  moves: Move[];
}

/** 没发布的项目，回放 12 个仓库的提交，30 天误判最少；已发布的不拿没动静当停 */
const QUIET = 30;
const BROKEN = ["闪退", "崩溃", "打不开", "用不了", "挂了", "报错"];

const scope: Draft = { say: "确定 {name} 下一版的范围", done: "写下要改的一两处，其余明确不做" };
const repairApp: Draft = { say: "修复 {name} 的问题并重新提交", done: "新版已提交审核", fires: "submitted" };
const begin: Draft = { say: "确定 {name} 接下来要做的一件事", done: "写成一件能做完的任务" };
const completed: Stage = { id: "completed", name: "完结", means: "目标达到了，不再投入。需要时可以重新开始。", end: "completed", moves: [] };
const dropped: Stage = { id: "dropped", name: "终止", means: "没做成，或者不值得再做，到此为止。", end: "dropped", moves: [] };
const drop: Move = { on: "drop", label: "终止", to: "dropped" };
/** 稳定以后每月回访一次，只问要不要迭代 */
const care = (moves: Move[]): Stage => ({
  id: "care", name: "维护", means: "已经稳定，不主动改。每月看一眼，出了问题或有了新想法再动。", hint: "每月回访一次",
  waits: { on: "下次回访", days: 30, ask: "需要再迭代一轮吗？", hold: true },
  moves: [{ on: "keep", label: "保持现状", to: "care" }, ...moves],
});

export const LIFECYCLES: Record<Kind, Stage[]> = {
  app: [
    {
      id: "build", name: "开发", means: "把这一版做出来。只做定好的范围，能提交审核就算过去。", quiet: QUIET,
      propose: { say: "提交 {name} 到商店审核", done: "后台显示等待审核", fires: "submitted" },
      moves: [
        { on: "submitted", label: "已提交审核", to: "review", said: ["提交了", "提审了", "送审了", "提交上架", "提交审核"] },
        { on: "released", label: "已上架", to: "live", said: ["上架了", "过审了"] },
        drop,
      ],
    },
    {
      id: "review", name: "等审核", means: "已经交给商店，结果不由你定。这几天不用催自己，等通过或被拒。", hint: "提交后 2 天回访",
      waits: { on: "商店审核", days: 2, ask: "审核有结果了吗？", about: "审核", hold: true },
      moves: [
        { on: "approved", label: "已通过", to: "live", said: ["过了", "通过", "上架了"] },
        {
          on: "rejected", label: "被拒", to: "build", said: ["被拒", "拒了", "打回", "没过", "没通过", "没有通过", "不通过", "不予通过", "未通过", "驳回", "rejected"],
          propose: { say: "按审核意见修改 {name} 并重新提交", done: "后台重新显示等待审核", fires: "submitted" },
        },
        { on: "still", label: "仍在等", to: "review", said: ["还在等", "仍在等"] },
        { on: "withdrawn", label: "已撤回", to: "build", said: ["撤回"], propose: scope },
      ],
    },
    {
      id: "live", name: "收集反馈", means: "用户能下载了。先不急着加功能，看用的人怎么说，再决定是修、是迭代还是放着。", hint: "上架后 14 天回访",
      waits: { on: "用户反馈", days: 14, ask: "上架后反馈怎么样？" },
      moves: [
        { on: "steady", label: "转入维护", to: "care", said: ["转维护", "先维护", "转入维护"] },
        { on: "iterate", label: "迭代一版", to: "build", said: ["迭代", "下一版"], propose: scope },
        { on: "broken", label: "先修问题", to: "build", said: BROKEN, propose: repairApp },
        { on: "retire", label: "已下架", to: "completed", said: ["下架"] },
      ],
    },
    care([
      { on: "iterate", label: "迭代一版", to: "build", said: ["迭代", "下一版"], propose: scope },
      { on: "broken", label: "先修问题", to: "build", said: BROKEN, propose: repairApp },
      { on: "retire", label: "已下架", to: "completed", said: ["下架"] },
    ]),
    completed, dropped,
  ],
  site: [
    {
      id: "build", name: "搭建", means: "把网站做到能上线。内容够看就行，正式域名能打开就算过去。", quiet: QUIET,
      propose: { say: "把 {name} 部署上线", done: "正式域名可以访问", fires: "launched" },
      moves: [{ on: "launched", label: "已上线", to: "index", said: ["上线了"] }, drop],
    },
    {
      id: "index", name: "等收录", means: "网站上线了，等搜索引擎发现它。通常要几周，这段时间可以补内容，不用天天查。", hint: "上线 4 周后回访",
      waits: { on: "搜索引擎收录", days: 28, ask: "被搜索引擎收录了吗？" },
      moves: [
        { on: "found", label: "已收录", to: "grow", said: ["收录了", "能搜到"] },
        { on: "nothing", label: "未收录", to: "grow", said: ["没收录", "搜不到"], propose: { say: "查明 {name} 未被收录的原因", done: "写下原因和要改的一处" } },
        { on: "still", label: "再等 4 周", to: "index" },
      ],
    },
    {
      id: "grow", name: "改进", means: "一次只挑一批页面改，改完上线。不要边改边换方向，不然看不出是哪处起了作用。", hint: "收录后持续改进",
      propose: { say: "挑出 {name} 最该改进的一页并更新", done: "改动已上线，更新日期同步修改", fires: "shipped" },
      moves: [
        { on: "shipped", label: "已上线一批", to: "watch", said: ["上线了", "发布了", "推上去了"] },
        { on: "steady", label: "转入维护", to: "care", said: ["转维护", "先维护", "转入维护"] },
      ],
    },
    {
      id: "watch", name: "看效果", means: "改动上线了，等搜索表现出来再判断。这几周先不动同一批页面。", hint: "上线 4 周后回访",
      waits: { on: "搜索表现", days: 28, ask: "这批改动有效果吗？" },
      moves: [
        { on: "up", label: "有效，继续改进", to: "grow", said: ["有效果", "涨了"] },
        { on: "still", label: "再等 4 周", to: "watch" },
        { on: "other", label: "无效，换个方向", to: "grow", said: ["没效果", "没用"], propose: { say: "重新确定 {name} 的改进方向", done: "写下下一批只改哪一类页面" } },
        { on: "steady", label: "转入维护", to: "care", said: ["转维护", "先维护", "转入维护"] },
      ],
    },
    care([
      { on: "resume", label: "继续改进", to: "grow", said: ["继续改"] },
      { on: "broken", label: "先修问题", to: "grow", said: BROKEN, propose: { say: "修复 {name} 的线上问题", done: "线上恢复正常", fires: "shipped" } },
      { on: "retire", label: "已关站", to: "completed", said: ["关站", "关掉"] },
    ]),
    completed, dropped,
  ],
  tool: [
    {
      id: "build", name: "开发", means: "做到自己能用。换一个空目录按 README 能跑通，就算过去。", quiet: QUIET,
      propose: { say: "发布 {name} 的一个可用版本", done: "换一个空目录，按 README 能跑通", fires: "released" },
      moves: [{ on: "released", label: "已可用", to: "trial", said: ["能用了", "发布了"] }, drop],
    },
    {
      id: "trial", name: "试用", means: "在真实的事情上用两周，记下不顺手的地方。用不上也是结论。", hint: "可用后 14 天回访",
      waits: { on: "实际使用", days: 14, ask: "试用下来稳定吗？" },
      moves: [
        { on: "steady", label: "稳定，转入维护", to: "care", said: ["稳定", "够用"] },
        { on: "iterate", label: "迭代一版", to: "build", said: ["迭代", "改一版", "不稳定"], propose: scope },
        { on: "unused", label: "没在用，终止", to: "dropped", said: ["没在用"] },
      ],
    },
    care([
      { on: "iterate", label: "迭代一版", to: "build", said: ["迭代", "改一版"], propose: scope },
      { on: "broken", label: "先修问题", to: "build", said: BROKEN, propose: { say: "修复 {name} 的问题并发布", done: "问题不再出现，新版已发布", fires: "released" } },
      { on: "retire", label: "不再需要", to: "completed" },
    ]),
    completed, dropped,
  ],
  // 没有终点，只能由你结束；没有进展也不催
  ongoing: [
    { id: "active", name: "进行", means: "一直做下去，没有终点。每次只定一件能做完的事。", propose: begin, moves: [{ on: "steady", label: "转入维护", to: "care" }] },
    care([{ on: "resume", label: "继续推进", to: "active", said: ["继续"] }]),
    completed, dropped,
  ],
  // 哪种都不像，但做得完
  other: [
    { id: "active", name: "进行", means: "说不清属于哪种，但做得完。做完就完结。", quiet: QUIET, propose: begin, moves: [{ on: "finished", label: "已完成", to: "completed" }, drop] },
    completed, dropped,
  ],
};

export const stageOf = (kind: Kind, id: string): Stage => {
  const s = LIFECYCLES[kind].find((x) => x.id === id);
  if (!s) throw new Error(`${kind} 没有「${id}」这个阶段`);
  return s;
};
export const firstStage = (kind: Kind) => LIFECYCLES[kind][0]!.id;
