/** 项目的状态和各类型提议什么。表就是数据，docs/two-layer.md 里的表由 scripts/print-lifecycle.ts 生成 */
export type Kind = "app" | "site" | "tool" | "ongoing" | "other";
export type Owner = "me" | "ai";
/** 哪种类型都是这六个，哪个都能直接换到哪个 */
export type State = "build" | "iterate" | "care" | "paused" | "completed" | "dropped";

/** 项目的类型，只决定提议什么 */
export const KINDS: Record<Kind, string> = { app: "APP", site: "站点", tool: "工具", ongoing: "长期", other: "其他" };

/** 做完以后还得等结果的几件事：等什么、几天后来问、结果怎么说。yes 是这件完了，no 是得接着做 */
export const AWAITS = {
  review: { on: "商店审核", days: 2, yes: "通过了", no: "被拒，接着改" },
  index: { on: "搜索引擎收录", days: 28, yes: "收录了", no: "没收录，接着查" },
  effect: { on: "搜索表现", days: 28, yes: "有效果", no: "没效果，接着改" },
} as const;
export type Awaits = keyof typeof AWAITS;

export interface Draft {
  say: string;
  /** 完成标准 */
  done?: string;
  owner?: Owner;
  why?: string;
  /** 做完它还要等什么结果 */
  awaits?: Awaits;
  /** 做成了，第一版就出来了：开发进到迭代 */
  ships?: true;
}
export interface StateInfo {
  id: State;
  name: string;
  /** 这时候是什么样子，该做什么。给你看，也给 AI 看；你可以在 Mindset 里改写 */
  means: string;
  /** 手上空出来时提议什么，轮着来。{name} 会换成项目名 */
  propose: Draft[];
}

/** 开发中的，回放 12 个仓库的提交，30 天没动静问一句，误判最少；已经在用的不拿没动静当停 */
export const QUIET_DAYS = 30;
/** 维护中的，多久问一次 */
export const CARE_DAYS = 30;

const scope: Draft = { say: "确定 {name} 下一版的范围", done: "写下要改的一两处，其余明确不做" };
const begin: Draft = { say: "确定 {name} 接下来要做的一件事", done: "写成一件能做完的任务" };
const submit: Draft = { say: "提交 {name} 到商店审核", done: "后台显示等待审核", awaits: "review", ships: true };
const release: Draft = { say: "发布 {name} 的一个可用版本", done: "换一个空目录，按 README 能跑通", ships: true };
const index: Draft = { say: "提交 {name} 给搜索引擎收录", done: "站点地图已提交", awaits: "index" };
const improve: Draft = { say: "挑出 {name} 最该改进的一页并更新", done: "改动已上线，更新日期同步修改", awaits: "effect" };
const outreach: Draft = { say: "给 {name} 发一批外链", done: "记下发在哪几个地方" };

const states = (build: [means: string, propose: Draft[], name?: string], iterate: [means: string, propose: Draft[]]): StateInfo[] => [
  { id: "build", name: build[2] ?? "开发", means: build[0], propose: build[1] },
  { id: "iterate", name: "迭代", means: iterate[0], propose: iterate[1] },
  { id: "care", name: "维护", means: "差不多了，没什么新功能。每月看一眼，出了问题或有了新想法再动。", propose: [] },
  { id: "paused", name: "暂停", means: "先放着。不提议，也不来问。", propose: [] },
  { id: "completed", name: "完结", means: "目标达到了，不再投入。需要时可以重新开始。", propose: [] },
  { id: "dropped", name: "终止", means: "没做成，或者不值得再做，到此为止。", propose: [] },
];

export const STATES: Record<Kind, StateInfo[]> = {
  app: states(
    ["把第一版做出来。只做定好的范围，审核通过、别人能下载了，就进到迭代。", [submit]],
    ["已经上架，还在加东西。看用的人怎么说，一次只定一版的范围。", [scope, submit]],
  ),
  site: states(
    ["把网站做到能上线。内容够看就行，正式域名能打开，就进到迭代。", [{ say: "把 {name} 部署上线", done: "正式域名可以访问", ships: true }]],
    ["已经上线，还在长。一次只挑一批页面改，改完等几周看效果；隔一阵发一批外链。", [improve, outreach, index]],
  ),
  tool: states(
    ["做到自己能用。换一个空目录按 README 能跑通，就进到迭代。", [release]],
    ["已经在用，还在改。记下不顺手的地方，攒够了改一版。", [scope, release]],
  ),
  // 没有终点，只能由你结束
  ongoing: states(["刚起步，先定一件能做完的事。", [begin]], ["一直做下去，没有终点。每次只定一件能做完的事。", [begin]]),
  // 哪种都不像，但做得完
  other: states(["说不清属于哪种，但做得完。做完就完结。", [begin], "进行"], ["做成过一次了，还在往下加。", [begin]]),
};
/** 第一版刚出来，先提议这件 */
export const SHIPPED: Partial<Record<Kind, Draft>> = { site: index };
/** 你说了出问题，马上开始的那件 */
export const REPAIR: Partial<Record<Kind, Draft>> = {
  app: { say: "修复 {name} 的问题并重新提交", done: "新版已提交审核", awaits: "review" },
  site: { say: "修复 {name} 的线上问题", done: "线上恢复正常" },
  tool: { say: "修复 {name} 的问题并发布", done: "问题不再出现，新版已发布" },
};
/** 说到“提交了”“上线了一批”，手上却没有这件时，照它补记一件 */
export const SENT: Partial<Record<Kind, Draft & { awaits: Awaits }>> = { app: { ...submit, awaits: "review" }, site: { ...improve, awaits: "effect" } };

export const stateOf = (kind: Kind, id: State): StateInfo => {
  const s = STATES[kind].find((x) => x.id === id);
  if (!s) throw new Error(`没有「${id}」这个状态`);
  return s;
};
export const firstState = (kind: Kind): State => (kind === "ongoing" ? "iterate" : "build");
/** 还在动的三个。暂停和结束以后，恢复到其中一个 */
export const WORKING: readonly State[] = ["build", "iterate", "care"];
export const isEnd = (s: State): s is "completed" | "dropped" => s === "completed" || s === "dropped";
