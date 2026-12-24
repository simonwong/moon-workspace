import { addDays, toDay } from "./dates";
import { AWAITS, type Awaits, type Kind, type State, isEnd } from "./lifecycle";
import type { Project, Task, Visit, Workbench } from "./model";

/**
 * 第 4 版换成第 5 版。第 4 版的阶段分类型，等审核、看效果这些都是阶段，暂停另存一栏；
 * 现在项目只有一栏状态，在等的结果是任务。只看存下来的内容，不看今天几号，同一份数据换几次都一样。
 */
export interface Visit4 { stage: string; at: string; note?: string }
export type Project4 = Omit<Project, "state" | "visits"> & { stage: string; visits: Visit4[]; paused?: boolean };
/** fires：做完它，项目就发生了哪个阶段事件 */
export type Task4 = Omit<Task, "awaits" | "ships"> & { fires?: string };
export type Bench4 = Omit<Workbench, "version" | "projects" | "tasks"> & { version: 4; projects: Record<string, Project4>; tasks: Record<string, Task4> };

/** 第 4 版各类型有哪些阶段 */
export const STAGES: Record<Kind, string[]> = {
  app: ["build", "review", "live", "care", "completed", "dropped"],
  site: ["build", "index", "grow", "watch", "care", "completed", "dropped"],
  tool: ["build", "trial", "care", "completed", "dropped"],
  ongoing: ["active", "care", "completed", "dropped"],
  other: ["active", "completed", "dropped"],
};
export const isOver = (stage: string) => isEnd(stage as State);

/** 走到过这些，就是第一版已经出来了 */
const OUT = ["live", "index", "grow", "watch", "trial", "care"];
const toState = (kind: Kind, stage: string, out: boolean): State =>
  stage === "care" || stage === "completed" || stage === "dropped" ? stage
  : stage === "active" ? (kind === "ongoing" ? "iterate" : "build")
  : out ? "iterate" : "build";

/** 原来在这些阶段里等的，现在是一件在等的任务 */
const WAITED: Record<string, { say: string; days: number; awaits?: Awaits; on?: string }> = {
  review: { say: "提交 {name} 到商店审核", days: 2, awaits: "review" },
  live: { say: "收集 {name} 的用户反馈", days: 14, on: "用户反馈" },
  index: { say: "提交 {name} 给搜索引擎收录", days: 28, awaits: "index" },
  watch: { say: "看 {name} 这批改动的效果", days: 28, awaits: "effect" },
  trial: { say: "试用 {name}", days: 14, on: "实际使用" },
};
/** 做完以后要等什么、是不是第一版 */
const FIRES: Record<string, Pick<Task, "awaits" | "ships">> = {
  submitted: { awaits: "review", ships: true }, launched: { ships: true }, released: { ships: true }, shipped: { awaits: "effect" },
};
/** 阶段说明改写过的，留给哪个状态。几个阶段并成一个，靠前的优先 */
const NOTES: Record<State, string[]> = { build: ["build", "active"], iterate: ["active", "grow", "live", "trial"], care: ["care"], paused: [], completed: ["completed"], dropped: ["dropped"] };

export function upgrade(old: Bench4): Workbench {
  const { projects, tasks, notes, ...rest } = old;
  // 撤销记录里是旧的样子，退回去会和现在的对不上，所以从这里重新记
  const wb: Workbench = { ...rest, version: 5, projects: {}, tasks: {}, notes: {}, changes: [] };
  for (const t of Object.values(tasks)) {
    const { fires, ...kept } = t;
    const live = t.state !== "done" && t.state !== "declined" && t.state !== "dropped";
    wb.tasks[t.id] = live && fires ? { ...kept, ...FIRES[fires] } : kept;
  }
  for (const p of Object.values(projects)) {
    const { stage, visits, paused: held, ...kept } = p;
    const paused = held && !isOver(stage);
    let out = false;
    const been = visits.map(({ stage: s, ...v }): Visit => ({ ...v, state: toState(p.kind, s, (out ||= OUT.includes(s))) }));
    const state = toState(p.kind, stage, out || OUT.includes(stage));
    wb.projects[p.id] = { ...kept, state: paused ? "paused" : state, visits: [...been, ...(been.at(-1)?.state === state ? [] : [{ state, at: p.since }]), ...(paused ? [{ state: "paused" as const, at: p.since }] : [])] };
    const w = WAITED[stage];
    if (!w) continue;
    const id = `x${++wb.seq}`;
    wb.tasks[id] = {
      id, spaceId: p.spaceId, projectId: p.id, say: w.say.replace("{name}", p.name), owner: "me", state: "waiting", at: p.since,
      ...(w.awaits && { awaits: w.awaits }), ...(stage === "review" && { ships: true as const }),
      wait: { on: w.awaits ? AWAITS[w.awaits].on : w.on!, until: addDays(toDay(new Date(p.since)), w.days) },
    };
  }
  for (const kind of Object.keys(STAGES) as Kind[])
    for (const [state, from] of Object.entries(NOTES)) {
      const s = from.find((x) => STAGES[kind].includes(x) && toState(kind, x, OUT.includes(x)) === state && notes[`${kind}.${x}`]);
      if (s) wb.notes[`${kind}.${state}`] = notes[`${kind}.${s}`]!;
    }
  return wb;
}
