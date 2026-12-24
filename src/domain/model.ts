import { addDays, dayStart, dayText, type When, toDay } from "./dates";
import { AWAITS, type Awaits, CARE_DAYS, type Draft, KINDS, type Kind, type Owner, SHIPPED, STATES, type State, WORKING, firstState, isEnd, stateOf } from "./lifecycle";
import { type Link, MAX_LINKS, MAX_MEMO, webUrl } from "./memo";

/** 空间 > 领域（可不填）> 项目 > 任务。原话单独一张表，只往后加。用词见 GLOSSARY.md */
export interface Space {
  id: string;
  name: string;
  /** 排第几 */
  pos: number;
  /** 你写给 AI 的前提：这个空间是怎么回事、眼下什么要紧。每次都带上 */
  background?: string;
  /** 你早先排过的项目和独立任务的先后，还照着用。现在改先后用“先做这件” */
  order: string[];
}
export interface Area { id: string; spaceId: string; name: string }
/** 哪天换到哪个状态 */
export interface Visit { state: State; at: string; note?: string }
/** 从仓库导入的提交次数，只到 until 那天；键是那周的周一 */
export interface Commits { until: string; weeks: Record<string, number> }
export interface Project {
  id: string; spaceId: string; areaId?: string; name: string; kind: Kind;
  goal?: string;
  /** 出现什么情况就停 */
  stop?: string;
  /** 仓库、网站这些地址，只存着给你点开 */
  links?: Link[];
  /** 你自己写给自己看的，见 memo.ts */
  memo?: string;
  /** 名下没定优先级的任务跟着它。ranked 是哪天定的 */
  priority?: Priority;
  ranked?: string;
  /** 只有这一栏，暂停、结束也在里面。手上有没有在做的由任务算出来，不另存 */
  state: State;
  /** 什么时候换到这个状态的 */
  since: string;
  visits: Visit[];
  /** 你确认过“照旧”的时间 */
  seen?: string;
  aliases?: string[];
  commits?: Commits;
}
/** open 是进行中，一个项目可以同时有好几件；排在最前的那件叫下一步，见 underwayOf */
export type TaskState = "candidate" | "proposed" | "open" | "waiting" | "done" | "declined" | "dropped";
/** 五档，和 Linear 一样；不写是没定，排先后时和中一样 */
export type Priority = "urgent" | "high" | "medium" | "low";
export interface Task {
  id: string; spaceId: string; projectId?: string;
  say: string; done?: string; owner: Owner; state: TaskState;
  priority?: Priority;
  /** 从什么时候排起的：开始做，或者改了优先级 */
  picked?: string;
  /** 你说了先做它，从这时起算。可以是以后的某天 */
  first?: string;
  why?: string; when?: When;
  /** 见 Draft。换了说法、挪了项目，就不算了 */
  awaits?: Awaits; ships?: true;
  /** 做完它，接着做什么。做完时变成下一件任务，那件的 from 记着是从谁来的 */
  then?: string;
  from?: string;
  wait?: { on: string; until: string };
  /** 提议来自候选任务，没采纳就放回去 */
  pooled?: boolean;
  aliases?: string[];
  at: string; closedAt?: string; seen?: string;
}
export interface Entry {
  id: string; at: string; text: string; on?: string; undone?: boolean;
  /** 工作台因为这句话改了什么，和当时在哪个空间。导入的原话没有 */
  tell?: string;
  spaceId?: string;
  /** 接了 AI 时，它怎么回答的 */
  reply?: string;
  /** 没答完的原因。reply 里是断开以前说出来的 */
  cut?: string;
  /** 说这句时正看着哪个项目或任务，重试时还按它 */
  about?: string;
}

/** 以后聊天一直用得上的一句话。各空间记各自的 */
export interface Memory { id: string; spaceId: string; text: string; at: string }
/** 更早的对话压成的摘要，发给 AI 时代替原文。原话都还在，去掉摘要就回到原样，所以不算一步改动 */
export interface Digest {
  text: string;
  /** 压到哪一句为止，含这句 */
  upto: string;
  /** 一共压了几句 */
  count: number;
}

/** 今天先做哪几件，AI 排的。只记在这台 Mac，不进数据库：两台各排各的，不能算两边都改过 */
export interface Plan {
  day: string;
  at: string;
  /** born 是那件任务的 at。换了一份数据，同一个编号可能是另一件 */
  picks: { id: string; born: string; why: string; /** 可以和第一件一起做 */ with?: boolean }[];
  /** 太久没动静的独立任务里，AI 看过以后要收起的。过了今天也照它的，直到下次再排 */
  folded?: { id: string; born: string }[];
  /** 排的时候背景是怎么写的。后来改了，就得重排 */
  background?: string;
  /** 排的时候能动手的有哪些。后来多出来的它没看过，得重排。以前存下的没有这一栏 */
  saw?: { id: string; born: string }[];
  /** 你在对话里说了重新排，是什么时候说的 */
  again?: string;
}

export type Tables = { spaces: Space; areas: Area; projects: Project; tasks: Task; memories: Memory };
type Name = keyof Tables;
type Before = { [K in Name]: { table: K; id: string; was: Tables[K] | null } }[Name];
export interface Change {
  at: string; before: Before[]; entries: string[];
  /** 改了什么，撤销时说得出撤的是哪一处 */
  tell?: string;
  /** 顺带换了空间、清了摘要的，记下原来的样子 */
  active?: string;
  digests?: Record<string, Digest>;
  notes?: Record<string, string>;
}
export interface Workbench {
  version: 5;
  activeSpaceId: string;
  spaces: Record<string, Space>;
  areas: Record<string, Area>;
  projects: Record<string, Project>;
  tasks: Record<string, Task>;
  memories: Record<string, Memory>;
  /** 按空间 */
  digests: Record<string, Digest>;
  /** 你改写过的状态说明，键是“类型.状态”。没写的用 lifecycle.ts 里的 */
  notes: Record<string, string>;
  /** 按空间，见 Plan */
  plans?: Record<string, Plan>;
  entries: Entry[];
  changes: Change[];
  seq: number;
}
export type Activity = "doing" | "waiting" | "deciding" | "paused" | "ended";

export const PRIORITIES: Record<Priority, string> = { urgent: "紧急", high: "高", medium: "中", low: "低" };
const WEIGHT: Record<Priority, number> = { urgent: 2, high: 1, medium: 0, low: -1 };

/** 能撤销多少步。再往前的丢掉，免得越存越大 */
export const MAX_CHANGES = 500;
/** 一个空间最多记多少条。每次对话都会带上，太多了就没有重点 */
export const MAX_MEMORIES = 40;
/** 状态说明每次对话也会带上 */
export const MAX_NOTE = 200;
/** 空间的背景，同样每次都带上 */
export const MAX_BACKGROUND = 1000;

export const empty = (): Workbench => ({
  version: 5, activeSpaceId: "", spaces: {}, areas: {}, projects: {}, tasks: {}, memories: {}, digests: {}, notes: {}, entries: [], changes: [], seq: 0,
});

type TaskInput = Draft & { when?: When; aliases?: string[]; priority?: Priority; then?: string };
export type Op =
  | { do: "space"; name: string; text?: string }
  | { do: "rename-space"; id: string; name: string }
  | { do: "set-background"; id: string; /** 空的就是不要了 */ background: string }
  | { do: "space-up" | "remove-space"; id: string }
  | { do: "merge-space"; id: string; into: string }
  | { do: "area"; spaceId: string; name: string; projectId?: string }
  | { do: "rename-area"; id: string; name: string }
  | { do: "drop-area"; id: string }
  | { do: "project"; spaceId: string; areaId?: string; name: string; kind: Kind; state?: State; text?: string; first?: TaskInput }
  | { do: "edit-project"; id: string; patch: Partial<Pick<Project, "name" | "goal" | "stop" | "areaId" | "kind" | "links" | "memo" | "priority">>; text?: string }
  | { do: "task"; spaceId: string; projectId?: string; draft: TaskInput; text?: string; /** true 放进候选，false 马上开始；不填就看手上有没有在做的，标了高和紧急的直接开始 */ later?: boolean; /** 已经做了，在等结果 */ wait?: { on: string; days: number } }
  | { do: "edit-task"; id: string; patch: Partial<Pick<Task, "say" | "done" | "owner" | "priority" | "when" | "then">>; text?: string }
  | { do: "assign"; id: string; projectId?: string }
  | { do: "note"; on?: string; text: string; /** 没听明白时，要怎么说才行 */ hint?: string }
  | { do: "accept" | "decline"; id: string }
  | { do: "arrived"; id: string; text?: string }
  | { do: "defer" | "drop-task"; id: string; text?: string }
  | { do: "finish"; id: string; text?: string }
  | { do: "wait"; id: string; on: string; days: number; text?: string }
  | { do: "set-state"; id: string; /** 暂停、恢复、结束、重新开始都是它。和现在一样，就是“照旧”，过一阵再问 */ state: State; text?: string }
  | { do: "keep"; id: string }
  | { do: "reopen"; id: string; /** 恢复成候选还是进行中；不填就看它是怎么结束的 */ to?: "candidate" | "open"; text?: string }
  | { do: "move-space"; id: string; spaceId: string; text?: string }
  | { do: "lead"; id: string; /** 从哪天起，不填就是现在 */ from?: string; /** 说的是“优先级最高”，顺带标高 */ high?: boolean; text?: string }
  | { do: "remember"; spaceId: string; text: string }
  | { do: "edit-memory"; id: string; text: string }
  | { do: "forget"; id: string }
  | { do: "note-state"; kind: Kind; state: State; /** 空的就换回原来的说明 */ text: string }
  | { do: "undo" };

export interface Result { wb: Workbench; tell: string; refused?: true }

/** 自己这步做完了，在等结果。等别人帮忙的不算 */
export const isAwaiting = (t: Task) => !!t.awaits && t.wait?.on === AWAITS[t.awaits].on;
export const isLive = (t: Task) => ["candidate", "proposed", "open", "waiting"].includes(t.state);

/** 任务表按项目分好的组。一页里每个项目都要问好几遍，用了几年有几千条任务，不能每问一次扫一遍 */
const grouped = new WeakMap<Workbench["tasks"], Map<string | undefined, Task[]>>();
const NONE: readonly Task[] = [];
export function tasksOf(wb: Workbench, projectId: string): readonly Task[] {
  let groups = grouped.get(wb.tasks);
  if (!groups) {
    groups = new Map();
    for (const t of Object.values(wb.tasks)) groups.get(t.projectId)?.push(t) ?? groups.set(t.projectId, [t]);
    grouped.set(wb.tasks, groups);
  }
  return groups.get(projectId) ?? NONE;
}
export const weight = (t?: { priority?: Priority }) => (t?.priority ? WEIGHT[t.priority] : 0);
/** 这件有多要紧。自己没定的，跟着项目走 */
export const heft = (wb: Workbench, t?: Partial<Task>) => weight(t?.priority ? t : wb.projects[t?.projectId ?? ""]);
/** 从什么时候起这么要紧 */
const raisedAt = (wb: Workbench, t: Task) => {
  const own = pickedAt(t);
  const p = t.priority ? undefined : wb.projects[t.projectId ?? ""]?.ranked;
  return p && p > own ? p : own;
};
/** 今天的安排，过了今天就不算 */
export const planOf = (wb: Workbench, spaceId: string, today: string): Plan | undefined => {
  const p = wb.plans?.[spaceId];
  return p?.day === today ? p : undefined;
};
/** 一共几件事，说给人听 */
const count = (projects: number, tasks: number) => [projects && `${projects} 个项目`, tasks && `${tasks} 个独立任务`].filter(Boolean).join("、");
/** 日子有多近：2 是今天到期，1 是前后三天内，0 是还早、过了更久，或没有日子 */
export function soon(t: { when?: When } | undefined, today: string): 0 | 1 | 2 {
  if (!t?.when) return 0;
  const { text, from, to } = t.when;
  if (to === today) return 2;
  // “下周五前”从今天就算起，看的是最晚那天；“周二周三”看的是头一天
  return to >= addDays(today, -3) && (/[前内]$/.test(text) ? to : from) <= addDays(today, 3) ? 1 : 0;
}
export const pickedAt = (t: Task) => t.picked ?? t.at;

/** 你说了先做、现在还算数的那几件，和说的时间。后来有别的标了高或紧急，比它要紧，就先让给那件 */
function leads(wb: Workbench, spaceId: string, today: string): Map<string, string> {
  const at = new Map<string, string>();
  const raised: Task[] = [];
  for (const t of Object.values(wb.tasks)) {
    if (t.spaceId !== spaceId || t.state !== "open") continue;
    if (t.first && toDay(new Date(t.first)) <= today) at.set(t.id, t.first);
    if (heft(wb, t) > 0) raised.push(t);
  }
  for (const [id, first] of at) if (raised.some((t) => heft(wb, t) > heft(wb, wb.tasks[id]) && raisedAt(wb, t) > first)) at.delete(id);
  return at;
}
/** 比先后时逐项看，前一项一样才看下一项。首页、项目页、发给 AI 的都用这一个 */
export type Reason = "said" | "level" | "ai" | "today" | "order" | "near" | "since";
/** 首页上问你的那格可能没有任务，只有项目 */
export type Turn = Partial<Task> & { id: string };
export function inTurn(wb: Workbench, spaceId: string, today: string) {
  const said = leads(wb, spaceId, today);
  const order = wb.spaces[spaceId]?.order ?? [];
  const spot = (t: Turn) => { const i = heft(wb, t) > 0 ? -1 : order.indexOf(t.projectId ?? t.id); return i < 0 ? order.length : i; };
  const day = (t: Turn) => (soon(t, today) === 1 ? t.when!.to : "");
  const plan = planOf(wb, spaceId, today);
  // 安排好以后你又标了高的，不等下次重排，先提到前面
  const isRaised = (t: Turn) => !!plan && !!t.at && heft(wb, t) > 0 && raisedAt(wb, t as Task) > plan.at;
  const picked = (t: Turn) => {
    if (!plan) return 0;
    if (isRaised(t)) return -1;
    const i = plan.picks.findIndex((x) => x.id === t.id && x.born === t.at);
    return i < 0 ? plan.picks.length : i;
  };
  const steps: [Reason, (a: Turn, b: Turn) => number][] = [
    ["said", (a, b) => (said.get(b.id) ?? "").localeCompare(said.get(a.id) ?? "")],
    // 急事不归 AI 排
    ["level", (a, b) => Number(heft(wb, b) > 1) - Number(heft(wb, a) > 1)],
    ["ai", (a, b) => picked(a) - picked(b)],
    ["level", (a, b) => heft(wb, b) - heft(wb, a)],
    ["today", (a, b) => Number(soon(b, today) > 1) - Number(soon(a, today) > 1)],
    ["order", (a, b) => spot(a) - spot(b)],
    ["near", (a, b) => soon(b, today) - soon(a, today) || day(a).localeCompare(day(b))],
    ["since", (a, b) => (a.picked ?? a.at ?? "").localeCompare(b.picked ?? b.at ?? "") || Number(a.id.slice(1)) - Number(b.id.slice(1))],
  ];
  return {
    /** 你说过先做它，现在还算数 */
    isSaid: (id: string) => said.has(id),
    /** 今天排好以后你才标的高，AI 排的时候没看到 */
    isRaised,
    compare: (a: Turn, b: Turn) => { for (const [, by] of steps) { const n = by(a, b); if (n) return n; } return 0; },
    /** a 凭哪一项排在 b 前面 */
    why: (a: Turn, b: Turn): Reason | undefined => steps.find(([, by]) => by(a, b))?.[0],
  };
}
/** 一个项目里进行中的，按先后。总有一件是最优先的 */
export function underwayOf(wb: Workbench, projectId: string, today: string): Task[] {
  const open = tasksOf(wb, projectId).filter((t) => t.state === "open");
  return open.length > 1 ? open.sort(inTurn(wb, open[0]!.spaceId, today).compare) : open;
}
/** 一个空间里此刻能动手的，按先后。暂停的项目不算 */
export const turnOf = (wb: Workbench, spaceId: string, today: string): Task[] =>
  Object.values(wb.tasks).filter((t) => t.spaceId === spaceId && t.state === "open" && !isPaused(wb.projects[t.projectId ?? ""])).sort(inTurn(wb, spaceId, today).compare);
/** 今天排好以后手上才多出来的，AI 排的时候没看到 */
export function unseenOf(wb: Workbench, spaceId: string, today: string): Task[] {
  const plan = planOf(wb, spaceId, today);
  if (!plan) return [];
  const saw = plan.saw && new Set(plan.saw.map((x) => `${x.id} ${x.born}`));
  return turnOf(wb, spaceId, today).filter((t) => (saw ? !saw.has(`${t.id} ${t.at}`) : t.at > plan.at));
}
/** 没说现在做不做的新任务，要不要先放候选。手上有事就先放着；要紧的、三天内到日子的直接开始。暂停着的项目不替你恢复 */
export function goesLater(wb: Workbench, projectId: string | undefined, draft: { priority?: Priority; when?: When }, today: string): boolean {
  const p = projectId ? wb.projects[projectId] : undefined;
  return !!p && (isPaused(p) || (!!nextOf(wb, p.id, today) && weight(draft) < 1 && !soon(draft, today)));
}
/** 下一步：进行中排在最前的那件 */
export const nextOf = (wb: Workbench, projectId: string, today = toDay(new Date())): Task | undefined => underwayOf(wb, projectId, today)[0];
export const isEnded = (p: Project) => isEnd(p.state);
export const isPaused = (p?: Project) => p?.state === "paused";
/** 只说“恢复”没说到哪个：上一个还在动的状态 */
export const backTo = (p: Project): State => p.visits.filter((v) => WORKING.includes(v.state)).at(-1)?.state ?? firstState(p.kind);

export function activityOf(wb: Workbench, p: Project): Activity {
  if (isEnded(p)) return "ended";
  if (isPaused(p)) return "paused";
  const mine = tasksOf(wb, p.id);
  if (mine.some((t) => t.state === "open")) return "doing";
  if (mine.some((t) => t.state === "waiting") || p.state === "care") return "waiting";
  return "deciding";
}

/** 先记下的在前。撤销会打乱表里的次序，所以不能靠表 */
export const byAge = (a: { id: string; at?: string }, b: { id: string; at?: string }) =>
  (a.at ?? "").localeCompare(b.at ?? "") || Number(a.id.slice(1)) - Number(b.id.slice(1));

/** 过了日子，说过“还在做”以后，几天再问一次 */
export const ASK_AGAIN = 3;
/** 过了日子要问一声的。说过还在做，或者过了以后才开始的，隔几天再问 */
export function isOverdue(t: Task, today: string): boolean {
  if (!t.when || t.when.to >= today || (t.state !== "open" && t.state !== "candidate")) return false;
  const told = t.seen && toDay(new Date(t.seen));
  return !told || told <= t.when.to || addDays(told, ASK_AGAIN) <= today;
}

/** 还没开始的谁先做：优先级高的，日子近的，先记下的 */
export const byPlan = (today: string) => (a: Task, b: Task) => weight(b) - weight(a) || soon(b, today) - soon(a, today) || byAge(a, b);

export const memoriesOf = (wb: Workbench, spaceId: string) => Object.values(wb.memories).filter((m) => m.spaceId === spaceId).sort(byAge);

/** 原话说的那件事现在在哪个空间 */
export const spaceOf = (wb: Workbench, e: Entry) => (e.on ? (wb.projects[e.on] ?? wb.tasks[e.on])?.spaceId : undefined);

const ranks = (wb: Workbench, spaceId: string) => {
  const order = wb.spaces[spaceId]?.order ?? [];
  return (id: string) => { const i = order.indexOf(id); return i < 0 ? order.length : i; };
};
/** 一个空间里还没结束的项目和独立任务，按先后 */
export function orderedIn(wb: Workbench, spaceId: string): string[] {
  const rank = ranks(wb, spaceId);
  return [
    ...Object.values(wb.projects).filter((p) => p.spaceId === spaceId && !isEnded(p)).sort(byAge),
    ...Object.values(wb.tasks).filter((t) => t.spaceId === spaceId && !t.projectId && isLive(t)).sort(byAge),
  ]
    .map((x) => x.id)
    .sort((a, b) => rank(a) - rank(b));
}

/** 所有改动都经过这里。做不成就原样退回，并说明原因 */
export function apply(wb: Workbench, op: Op, now: string): Result {
  if (op.do === "undo") return undo(wb);
  const next: Workbench = {
    ...wb, spaces: { ...wb.spaces }, areas: { ...wb.areas }, projects: { ...wb.projects }, tasks: { ...wb.tasks }, memories: { ...wb.memories }, entries: [...wb.entries],
  };
  const before: Before[] = [];
  const said: string[] = [];
  const newId = () => `x${++next.seq}`;
  const put = <K extends Name>(table: K, id: string, row: Tables[K] | null) => {
    const rows = next[table] as Record<string, Tables[K]>;
    if (!before.some((b) => b.table === table && b.id === id)) before.push({ table, id, was: rows[id] ?? null } as Before);
    if (row) rows[id] = row;
    else delete rows[id];
    // 改动做到一半，表是原地改的，分好的组就不作数了
    if (table === "tasks") grouped.delete(next.tasks);
  };
  const say = (text: string | undefined, on?: string) => {
    if (!text) return;
    const e: Entry = { id: newId(), at: now, text, on };
    next.entries.push(e);
    said.push(e.id);
  };
  const no = (tell: string): Result => ({ wb, tell, refused: true });
  const ok = (tell: string): Result => {
    for (const e of next.entries) if (said.includes(e.id)) Object.assign(e, { tell, spaceId: spaceOf(next, e) ?? next.activeSpaceId });
    const change: Change = { at: now, before, entries: said, tell };
    if (next.activeSpaceId !== wb.activeSpaceId) change.active = wb.activeSpaceId;
    if (next.digests !== wb.digests) change.digests = wb.digests;
    if (next.notes !== wb.notes) change.notes = wb.notes;
    return { wb: { ...next, changes: [...wb.changes, change].slice(-MAX_CHANGES) }, tell };
  };
  const setTask = (id: string, patch: Partial<Task>) => put("tasks", id, { ...next.tasks[id]!, ...patch });
  const setProject = (id: string, patch: Partial<Project>) => put("projects", id, { ...next.projects[id]!, ...patch });

  const newTask = (spaceId: string, projectId: string | undefined, d: TaskInput, state: TaskState): Task => {
    const name = projectId ? next.projects[projectId]!.name : "";
    const t: Task = { id: newId(), spaceId, projectId, ...d, say: d.say.replaceAll("{name}", name), owner: d.owner ?? "me", state, at: now };
    put("tasks", t.id, t);
    return t;
  };
  const moveTo = (p: Project, state: State) => setProject(p.id, { state, since: now, visits: [...p.visits, { state, at: now }] });
  const hold = (id: string, on: string, days: number) => setTask(id, { state: "waiting", pooled: undefined, wait: { on, until: addDays(today, days) } });
  const close = (id: string, state: "done" | "declined" | "dropped") => setTask(id, { state, closedAt: now, wait: undefined, pooled: undefined });
  /** 写过“做完以后”的，接着那件变成任务：手上没有别的就直接开始，不然先放候选。返回接上的那句 */
  const follow = (id: string): string | undefined => {
    const t = next.tasks[id]!;
    const p = t.projectId ? next.projects[t.projectId]! : undefined;
    // 恢复过又做完的，上次接上的那件还在，不再来一件
    if (!t.then || (p && isEnded(p)) || Object.values(next.tasks).some((x) => x.from === id)) return;
    const n = newTask(t.spaceId, t.projectId, { say: t.then }, "candidate");
    setTask(n.id, { from: id });
    if (!p || (!isPaused(p) && !first(p.id))) start(n.id);
    return t.then;
  };
  /** 点错了完成又恢复：接上的那件还没动过，就一起收回 */
  const unfollow = (id: string) => {
    for (const x of Object.values(next.tasks)) if (x.from === id && x.say === next.tasks[id]!.then && ["candidate", "open", "proposed"].includes(x.state) && !next.entries.some((e) => e.on === x.id)) put("tasks", x.id, null);
  };
  /** 收回提议：来自候选的放回候选，其余作废。人没点过头的，不算放弃 */
  const withdraw = (projectId: string) => {
    for (const t of tasksOf(next, projectId))
      if (t.state === "proposed") t.pooled ? setTask(t.id, { state: "candidate", pooled: undefined }) : close(t.id, "declined");
  };
  const today = toDay(new Date(now));
  const first = (projectId: string) => nextOf(next, projectId, today);
  /** 开始做。手上别的照样进行，谁在最前由 underwayOf 排 */
  const start = (id: string) => {
    const { projectId } = next.tasks[id]!;
    // 等到了、换了项目的，还在原来的位置，不因为耽搁了就排到后面
    const t = next.tasks[id]!;
    setTask(id, { state: "open", pooled: undefined, wait: undefined, seen: now, picked: t.state === "open" || t.state === "waiting" ? pickedAt(t) : now });
    if (!projectId) return;
    withdraw(projectId);
    const p = next.projects[projectId]!;
    if (isPaused(p)) moveTo(p, backTo(p));
  };
  /** 开始暂停着的项目里的事，项目也就恢复了，要说一声 */
  const started = (id: string) => {
    const { projectId } = next.tasks[id]!;
    const lead = projectId && first(projectId);
    if (!lead) return "已开始这个任务";
    const p = next.projects[projectId]!;
    return `${lead.id === id ? `已设为「${p.name}」的下一步` : `已开始，排在「${lead.say}」后面`}${isPaused(wb.projects[projectId]) ? "，项目已恢复" : ""}`;
  };
  /** 固定的那几件轮着提：没提过的先提，都提过就挑隔得最久的 */
  const turnTo = (p: Project): Draft | undefined => {
    const lastAt = (d: Draft) => tasksOf(next, p.id).filter((t) => t.say === d.say.replaceAll("{name}", p.name)).map((t) => t.closedAt ?? t.at).sort().at(-1) ?? "";
    return [...stateOf(p.kind, p.state).propose].sort((a, b) => lastAt(a).localeCompare(lastAt(b)))[0];
  };
  /** 手上没有在做的才提议，最多一个。候选任务比固定的那几件具体，先用候选。维护、暂停、结束的不提议 */
  const propose = (projectId: string, d?: Draft) => {
    const p = next.projects[projectId]!;
    if (p.state !== "build" && p.state !== "iterate") return;
    const mine = tasksOf(next, projectId);
    const busy = mine.some((t) => t.state === "open" || t.state === "proposed");
    if (d) return void newTask(p.spaceId, projectId, d, busy ? "candidate" : "proposed");
    // 第一版已经交上去，就等结果，不催别的，提过的也收回
    if (p.state === "build" && mine.some((t) => t.ships && isAwaiting(t))) return withdraw(projectId);
    if (busy) return;
    const pooled = mine.filter((t) => t.state === "candidate").sort(byPlan(today))[0];
    if (pooled) return setTask(pooled.id, { state: "proposed", pooled: true });
    const fixed = activityOf(next, p) === "deciding" && turnTo(p);
    if (fixed) newTask(p.spaceId, projectId, fixed, "proposed");
  };
  /** 换状态。done 是刚做成、带着第一版出来的那件。返回要接着说的话 */
  const enter = (id: string, state: State, done?: string): string => {
    const p = next.projects[id]!;
    const ended = isEnded(p);
    // 已经结束的只是换个说法，什么时候结束的、带走了哪几件都不变
    if (ended && isEnd(state)) {
      setProject(id, { state, visits: [...p.visits, { state, at: now }] });
      return "";
    }
    const back = ended ? tasksOf(next, id).filter((t) => t.state === "dropped" && t.closedAt === p.since) : [];
    // 第一版出来了，促它出来的那件也就做完了
    const out = p.state === "build" && (state === "iterate" || state === "care");
    const did = [...(done ? [done] : []), ...(out ? tasksOf(next, id).filter((t) => isLive(t) && t.ships).map((t) => t.id) : [])];
    for (const x of did) if (isLive(next.tasks[x]!)) close(x, "done");
    withdraw(id);
    moveTo(next.projects[id]!, state);
    if (isEnd(state)) {
      const left = tasksOf(next, id).filter(isLive);
      for (const t of left) close(t.id, "dropped");
      const lost = left.filter((t) => wb.tasks[t.id]?.state !== "proposed").length;
      return lost ? `，${lost} 件没做完的一起结束` : "";
    }
    for (const t of back) setTask(t.id, { state: "candidate", closedAt: undefined });
    for (const x of did) follow(x);
    const after = out && state === "iterate" ? SHIPPED[p.kind] : undefined;
    if (after) propose(id, after);
    propose(id);
    return back.length ? `，${back.length} 件任务放回候选` : "";
  };

  switch (op.do) {
    case "space": {
      if (Object.values(next.spaces).some((s) => s.name === op.name)) return no("已经有同名的空间");
      const id = newId();
      const pos = Math.max(-1, ...Object.values(next.spaces).map((s) => s.pos)) + 1;
      put("spaces", id, { id, name: op.name, pos, order: [] });
      next.activeSpaceId = id;
      say(op.text);
      return ok(`已新建空间「${op.name}」`);
    }
    case "rename-space": {
      const s = next.spaces[op.id];
      if (!s) return no("没有这个空间");
      if (Object.values(next.spaces).some((x) => x !== s && x.name === op.name)) return no("已经有同名的空间");
      put("spaces", s.id, { ...s, name: op.name });
      return ok(`空间已改名为「${op.name}」`);
    }
    case "set-background": {
      const s = next.spaces[op.id];
      if (!s) return no("没有这个空间");
      const background = op.background.trim() || undefined;
      if ((background?.length ?? 0) > MAX_BACKGROUND) return no(`背景最多 ${MAX_BACKGROUND} 个字`);
      put("spaces", s.id, { ...s, background });
      return ok(background ? `「${s.name}」的背景已保存` : `「${s.name}」的背景已清空`);
    }
    case "space-up": {
      const all = Object.values(next.spaces).sort((a, b) => a.pos - b.pos);
      const i = all.findIndex((s) => s.id === op.id);
      if (i < 1) return no("已经在最前面");
      const [a, b] = [all[i - 1]!, all[i]!];
      put("spaces", a.id, { ...a, pos: b.pos });
      put("spaces", b.id, { ...b, pos: a.pos });
      return ok(`「${b.name}」已前移`);
    }
    case "merge-space": case "remove-space": {
      const from = next.spaces[op.id];
      const into = op.do === "merge-space" ? next.spaces[op.into] : undefined;
      if (!from || from === into || (op.do === "merge-space" && !into)) return no("没有这个空间");
      if (Object.keys(next.spaces).length < 2) return no("至少留一个空间");
      const [ps, ts] = [Object.values(next.projects), Object.values(next.tasks)].map((all) => all.filter((x) => x.spaceId === from.id && !("projectId" in x && x.projectId)).length);
      // 两边同名的领域并成一个
      const twin = new Map(into ? Object.values(next.areas).filter((a) => a.spaceId === from.id).flatMap((a) => {
        const same = Object.values(next.areas).find((b) => b.spaceId === into.id && b.name === a.name);
        return same ? [[a.id, same.id] as const] : [];
      }) : []);
      for (const p of Object.values(next.projects)) if (p.areaId && twin.has(p.areaId)) setProject(p.id, { areaId: twin.get(p.areaId) });
      for (const id of twin.keys()) put("areas", id, null);
      for (const table of ["areas", "projects", "tasks", "memories"] as const)
        for (const row of Object.values(next[table]))
          if (row.spaceId === from.id) put(table, row.id, into ? ({ ...row, spaceId: into.id } as never) : null);
      if (into) put("spaces", into.id, { ...into, background: [into.background, from.background].filter(Boolean).join("\n") || undefined, order: [...into.order, ...from.order] });
      put("spaces", from.id, null);
      // 两边的先后接不上了，重新压
      next.digests = Object.fromEntries(Object.entries(wb.digests).filter(([id]) => id !== from.id && id !== into?.id));
      if (next.activeSpaceId === from.id) next.activeSpaceId = into?.id ?? Object.keys(next.spaces)[0]!;
      return ok(into ? `「${from.name}」已合并到「${into.name}」` : `已删除空间「${from.name}」${ps || ts ? `，连同 ${count(ps!, ts!)}` : ""}`);
    }
    case "area": {
      if (!next.spaces[op.spaceId]) return no("没有这个空间");
      if (Object.values(next.areas).some((a) => a.spaceId === op.spaceId && a.name === op.name)) return no("已经有同名的领域");
      const id = newId();
      put("areas", id, { id, spaceId: op.spaceId, name: op.name });
      if (op.projectId && next.projects[op.projectId]?.spaceId === op.spaceId) setProject(op.projectId, { areaId: id });
      return ok(`已新建领域「${op.name}」`);
    }
    case "rename-area": {
      const a = next.areas[op.id];
      if (!a) return no("没有这个领域");
      if (Object.values(next.areas).some((x) => x !== a && x.spaceId === a.spaceId && x.name === op.name)) return no("已经有同名的领域");
      put("areas", a.id, { ...a, name: op.name });
      return ok(`领域已改名为「${op.name}」`);
    }
    case "drop-area": {
      const a = next.areas[op.id];
      if (!a) return no("没有这个领域");
      for (const p of Object.values(next.projects)) if (p.areaId === a.id) setProject(p.id, { areaId: undefined });
      put("areas", a.id, null);
      return ok(`已解散领域「${a.name}」，项目仍保留`);
    }
    case "project": {
      if (!next.spaces[op.spaceId]) return no("没有这个空间");
      if (op.areaId && next.areas[op.areaId]?.spaceId !== op.spaceId) return no("领域不在这个空间里");
      const state = op.state ?? firstState(op.kind);
      if (!WORKING.includes(state)) return no("新项目不能从暂停或结束开始");
      const p: Project = { id: newId(), spaceId: op.spaceId, areaId: op.areaId, name: op.name, kind: op.kind, state, since: now, visits: [{ state, at: now }] };
      put("projects", p.id, p);
      say(op.text, p.id);
      if (op.first) newTask(p.spaceId, p.id, op.first, "open");
      else propose(p.id);
      return ok(`已新建项目「${p.name}」`);
    }
    case "edit-project": {
      const p = next.projects[op.id];
      if (!p) return no("没有这个项目");
      if (op.patch.areaId && next.areas[op.patch.areaId]?.spaceId !== p.spaceId) return no("领域不在这个空间里");
      const { kind, ...rest } = op.patch;
      if (rest.links) {
        const seen = new Set<string>();
        const links: Link[] = [];
        for (const l of rest.links) {
          const url = webUrl(l.url);
          if (!url) return no("这不是网址，写成 github.com/… 这样");
          if (seen.has(url)) return no("已经有这个链接了");
          seen.add(url);
          links.push(l.name?.trim() ? { url, name: l.name.trim() } : { url });
        }
        if (links.length > MAX_LINKS) return no(`链接最多 ${MAX_LINKS} 个`);
        rest.links = links.length ? links : undefined;
      }
      if (rest.memo !== undefined) {
        rest.memo = rest.memo.trim() || undefined;
        if ((rest.memo?.length ?? 0) > MAX_MEMO) return no(`说明最多 ${MAX_MEMO} 个字`);
      }
      say(op.text, p.id);
      setProject(p.id, rest);
      if ("priority" in rest) setProject(p.id, { ranked: now });
      if (kind && kind !== p.kind) {
        // 状态不变，换掉的只是提议什么
        withdraw(p.id);
        setProject(p.id, { kind });
        propose(p.id);
        return ok(`「${op.patch.name ?? p.name}」的类型已改为「${KINDS[kind]}」`);
      }
      if ("priority" in rest) {
        return ok(rest.priority ? `「${p.name}」优先级已改为${PRIORITIES[rest.priority]}，没定优先级的任务跟着它` : `「${p.name}」已去掉优先级`);
      }
      if ("links" in rest) return ok((rest.links?.length ?? 0) < (p.links?.length ?? 0) ? "链接已删除" : "链接已保存");
      if ("memo" in rest) return ok(rest.memo ? "说明已保存" : "说明已清空");
      return ok(`已更新「${op.patch.name ?? p.name}」`);
    }
    case "task": {
      const p = op.projectId ? next.projects[op.projectId] : undefined;
      if (op.projectId && !p) return no("没有这个项目");
      if (p && isEnded(p)) return no(`「${p.name}」已结束，不能再加任务`);
      if (!next.spaces[op.spaceId] || (p && p.spaceId !== op.spaceId)) return no("空间对不上");
      const later = op.later ?? goesLater(next, op.projectId, op.draft, today);
      const t = newTask(op.spaceId, op.projectId, op.draft, "candidate");
      say(op.text, t.id);
      if (op.wait) {
        hold(t.id, op.wait.on, op.wait.days);
        if (p) propose(p.id);
        return ok(`已记下「${short(t.say)}」，接下来等${op.wait.on}，${op.wait.days} 天后回访`);
      }
      if (!later) start(t.id);
      return ok(later ? `已加入候选任务${isPaused(p) ? "，项目还暂停着" : ""}` : p ? started(t.id) : "已记为独立任务");
    }
    case "edit-task": {
      const t = next.tasks[op.id];
      if (!t) return no("没有这个任务");
      if (!isLive(t)) return no("这个任务已经结束");
      say(op.text, t.id);
      const { priority, when } = op.patch;
      setTask(t.id, op.patch);
      // 说法换了就是另一件事，不再等于提交了审核、发了第一版
      if (op.patch.say && op.patch.say !== t.say) setTask(t.id, { awaits: undefined, ships: undefined });
      if ("priority" in op.patch) {
        // 没定和中一样重，互相换不用重新排
        if (weight({ priority }) !== weight(t)) setTask(t.id, { picked: now });
        // 后说了不急，前面那句“先做它”就不算了
        if (priority === "low") setTask(t.id, { first: undefined });
        const raised = weight({ priority }) > 0;
        const idle = raised && (t.state === "candidate" || t.state === "proposed");
        const [top] = raised && t.state === "open" ? turnOf(next, t.spaceId, today) : [];
        if (!priority) return ok("已去掉优先级");
        return ok(`优先级已改为${PRIORITIES[priority]}${idle ? "，还没开始" : top && top.id !== t.id ? `，排在「${top.say}」后面` : ""}`);
      }
      if ("then" in op.patch) return ok(op.patch.then ? "已记下，做完它就接着这件" : "已去掉做完以后的事");
      if ("when" in op.patch) return ok(when ? `日期已改为 ${dayText(when.to, new Date(now))}` : "已去掉日期");
      const had = t.awaits ? `，完成它不再等${AWAITS[t.awaits].on}` : t.ships ? "，完成它不再带着项目进到迭代" : "";
      return ok(`已更新任务${next.tasks[t.id]!.awaits || next.tasks[t.id]!.ships ? "" : had}`);
    }
    case "assign": {
      const t = next.tasks[op.id];
      const p = op.projectId ? next.projects[op.projectId] : undefined;
      if (!t || !isLive(t)) return no("这个任务已经结束");
      if (t.projectId === op.projectId) return no("不用移动");
      if (op.projectId && (!p || isEnded(p) || p.spaceId !== t.spaceId)) return no("不能放进这个项目");
      const wasNext = t.state === "open";
      const state: TaskState = t.state === "proposed" || (wasNext && isPaused(p)) ? "candidate" : t.state;
      setTask(t.id, { projectId: op.projectId, state, pooled: undefined, awaits: undefined, ships: undefined });
      if (p && state === "open") start(t.id);
      if (t.projectId && wasNext) propose(t.projectId);
      return ok(p ? `已归入「${p.name}」${isPaused(p) ? "，项目还暂停着" : ""}` : "已改为独立任务");
    }
    case "note": {
      if (op.on && !next.projects[op.on] && !next.tasks[op.on]) return no("没有这个对象");
      say(op.text, op.on);
      return ok(op.hint ? `已记录。${op.hint}` : "已记录");
    }
    case "accept": {
      const t = next.tasks[op.id];
      if (!t || (t.state !== "proposed" && t.state !== "candidate")) return no("这个任务已经不能采纳");
      start(t.id);
      return ok(started(t.id));
    }
    case "decline": {
      const t = next.tasks[op.id];
      if (t?.state !== "proposed") return no("这条提议已经失效");
      withdraw(t.projectId!);
      return ok(t.pooled ? "已放回候选任务" : "已跳过这条提议");
    }
    case "defer": {
      const t = next.tasks[op.id];
      if (!t || !isLive(t) || t.state === "candidate") return no("这个任务已经在候选里");
      say(op.text, t.id);
      setTask(t.id, { state: "candidate", first: undefined, pooled: undefined, wait: undefined });
      return ok("已放回候选任务");
    }
    case "drop-task": {
      const t = next.tasks[op.id];
      if (!t || !isLive(t)) return no("这个任务已经结束");
      say(op.text, t.id);
      close(t.id, "dropped");
      // 放弃的就是一条提议，别马上又提一条
      if (t.projectId && t.state !== "candidate" && t.state !== "proposed") propose(t.projectId);
      return ok(`已放弃「${short(t.say)}」`);
    }
    case "wait": {
      const t = next.tasks[op.id];
      if (!t || !isLive(t)) return no("这个任务已经结束");
      say(op.text, t.id);
      hold(t.id, op.on, op.days);
      if (t.projectId && t.state === "open") propose(t.projectId);
      return ok(`等待${/^[\x21-\x7e]/.test(op.on) ? " " : ""}${op.on}，${op.days} 天后回访`);
    }
    case "arrived": {
      const t = next.tasks[op.id];
      if (t?.state !== "waiting") return no("这个任务不在等待");
      say(op.text, t.id);
      start(t.id);
      return ok("等待结束，可以继续");
    }
    case "finish": {
      const t = next.tasks[op.id];
      if (!t || !isLive(t)) return no("这个任务已经结束");
      say(op.text, t.id);
      const p = t.projectId ? next.projects[t.projectId]! : undefined;
      // 提交了审核不等于过了：自己这步做完，还要等结果
      const wait = !isAwaiting(t) && t.awaits && AWAITS[t.awaits];
      if (wait) {
        hold(t.id, wait.on, wait.days);
        if (p) propose(p.id);
        return ok(`已完成「${short(t.say)}」，接下来等${wait.on}，${wait.days} 天后回访`);
      }
      close(t.id, "done");
      const did = `已完成「${short(t.say)}」`;
      if (p && t.ships && p.state === "build") {
        enter(p.id, "iterate", t.id);
        const lead = first(p.id);
        return ok(`${did}，${p.name} 进入「${stateOf(p.kind, "iterate").name}」${lead ? `，接着是「${lead.say}」` : ""}`);
      }
      const more = follow(t.id);
      if (!p) return ok(`${did}${more ? `，接着是「${more}」` : ""}`);
      propose(p.id);
      const then = isPaused(p) ? undefined : first(p.id);
      return ok([did, then && `接着是「${then.say}」`, more && then?.say !== more && `「${more}」放进了候选`].filter(Boolean).join("，"));
    }
    case "set-state": {
      const p = next.projects[op.id];
      if (!p) return no("没有这个项目");
      const { name } = stateOf(p.kind, op.state);
      if (p.state === op.state) {
        if (!WORKING.includes(p.state)) return no(`「${p.name}」已经${name}了`);
        say(op.text, p.id);
        setProject(p.id, { seen: now });
        return ok(op.state === "care" ? `「${p.name}」继续维护，${CARE_DAYS} 天后再问` : "继续推进");
      }
      say(op.text, p.id);
      const also = enter(p.id, op.state);
      return ok(!WORKING.includes(op.state) ? `「${p.name}」已${name}${also}`
        : `「${p.name}」${isEnded(p) ? "已重新开始，" : isPaused(p) ? "已恢复，" : ""}进入「${name}」${also}${op.state === "care" ? `，${CARE_DAYS} 天后回访` : ""}`);
    }
    case "keep": {
      const t = next.tasks[op.id];
      if (!t || !isLive(t)) return no("这个任务已经结束");
      setTask(t.id, { seen: now });
      return ok(t.when && t.when.to < today ? `继续做，还没做完的话 ${ASK_AGAIN} 天后再问` : "继续推进");
    }
    case "reopen": {
      const t = next.tasks[op.id];
      if (!t || isLive(t)) return no("任务没有结束");
      const on = t.projectId ? next.projects[t.projectId]! : undefined;
      if (on && isEnded(on)) return no(`「${on.name}」已结束`);
      unfollow(t.id);
      say(op.text, t.id);
      setTask(t.id, { state: "candidate", closedAt: undefined });
      // 点错了发第一版那件的完成，项目也跟着退回去
      const [was, last] = (on?.visits ?? []).slice(-2);
      if (on && was && last && t.state === "done" && t.ships && last.at === t.closedAt && last.state === on.state) {
        withdraw(on.id);
        setProject(on.id, { state: was.state, since: was.at, visits: on.visits.slice(0, -1) });
        if (op.to !== "candidate") start(t.id);
        return ok(`任务已恢复，「${on.name}」退回「${stateOf(on.kind, was.state).name}」`);
      }
      // 点错了完成的，接着做；放弃过的，手上有别的事就先放进候选。项目暂停着，就不替你开始
      if (op.to ? op.to === "candidate" : on && (isPaused(on) || (t.state !== "done" && first(on.id)))) return ok("已恢复到候选任务");
      start(t.id);
      return ok(on ? `任务已恢复，${started(t.id)}` : "任务已恢复");
    }
    case "move-space": {
      const to = next.spaces[op.spaceId];
      const p = next.projects[op.id];
      const t = next.tasks[op.id];
      if (!to || (p ?? t)?.spaceId === to.id || (!p && (!t || t.projectId))) return no("不能移到这个空间");
      // 不记在它名下，不然这句话也跟着去了那边，这里看不到，也撤不了
      say(op.text);
      if (p) {
        setProject(p.id, { spaceId: to.id, areaId: undefined });
        for (const x of tasksOf(next, p.id)) setTask(x.id, { spaceId: to.id });
      } else setTask(op.id, { spaceId: to.id });
      return ok(`已移到「${to.name}」`);
    }
    case "lead": {
      const p = next.projects[op.id];
      const t = p ? first(p.id) : next.tasks[op.id];
      if (p && !t) return no(`「${p.name}」手上没有在做的任务，先说下一步`);
      if (!t || !isLive(t)) return no("这个任务已经结束");
      say(op.text, t.id);
      if (t.state !== "open" || isPaused(next.projects[t.projectId ?? ""])) start(t.id);
      const later = op.from !== undefined && op.from > today;
      // 从以后哪天起的，到那天再提前，现在还照原来的先后
      setTask(t.id, { seen: now, first: later ? dayStart(op.from!) : now, ...(op.high && !later && weight(t) < 1 && { priority: "high", picked: now }) });
      return ok(later ? `${dayText(op.from!, new Date(now))}起先做「${t.say}」` : `接下来先做「${t.say}」`);
    }
    case "remember": {
      const text = op.text.trim();
      const mine = memoriesOf(next, op.spaceId);
      if (!next.spaces[op.spaceId]) return no("没有这个空间");
      if (!text) return no("没有要记的内容");
      if (mine.some((m) => m.text === text)) return no("已经记着了");
      if (mine.length >= MAX_MEMORIES) return no(`记忆最多 ${MAX_MEMORIES} 条，先删掉用不上的`);
      const id = newId();
      put("memories", id, { id, spaceId: op.spaceId, text, at: now });
      return ok("已记住");
    }
    case "edit-memory": {
      const m = next.memories[op.id];
      const text = op.text.trim();
      if (!m) return no("没有这条记忆");
      if (!text) return no("没有要记的内容");
      if (memoriesOf(next, m.spaceId).some((x) => x.id !== m.id && x.text === text)) return no("已经记着了");
      put("memories", m.id, { ...m, text });
      return ok("记忆已更新");
    }
    case "note-state": {
      const s = STATES[op.kind].find((x) => x.id === op.state);
      if (!s) return no("没有这个状态");
      const text = op.text.trim();
      if (text.length > MAX_NOTE) return no(`最多 ${MAX_NOTE} 个字`);
      const key = `${op.kind}.${op.state}`;
      const { [key]: _, ...rest } = next.notes;
      const own = text && text !== s.means;
      next.notes = own ? { ...rest, [key]: text } : rest;
      return ok(own ? `「${s.name}」的说明已保存` : `「${s.name}」已换回原来的说明`);
    }
    case "forget": {
      if (!next.memories[op.id]) return no("没有这条记忆");
      put("memories", op.id, null);
      return ok("已删除这条记忆");
    }
  }
}

/** 对话里问 AI 的一句。先记下原话，答不答得上来都不会丢；没改东西，所以不算一步 */
export function ask(wb: Workbench, spaceId: string, text: string, now: string, about?: string): { wb: Workbench; id: string } {
  const e: Entry = { id: `x${wb.seq + 1}`, at: now, text, spaceId, ...(about && { about }) };
  return { wb: { ...wb, seq: wb.seq + 1, entries: [...wb.entries, e] }, id: e.id };
}

const setEntry = (wb: Workbench, id: string, patch: Partial<Entry>): Workbench => ({
  ...wb, entries: wb.entries.map((e) => (e.id === id ? { ...e, ...patch } : e)),
});
/** 这句话让工作台做了一件不算改动的事，只写明做了什么 */
export const tellOn = (wb: Workbench, id: string, tell: string) => setEntry(wb, id, { tell });
export const answer = (wb: Workbench, id: string, reply: string | undefined, cut?: string) => setEntry(wb, id, { reply, cut });

/** 换上新的摘要；null 是去掉，回到原文 */
export function digest(wb: Workbench, spaceId: string, d: Digest | null): Workbench {
  const { [spaceId]: _, ...rest } = wb.digests;
  return { ...wb, digests: d ? { ...rest, [spaceId]: d } : rest };
}

/** 因为一句话做的几处改动，算一步，一起撤销。有一处做不成就都不做 */
export function applyFor(wb: Workbench, entryId: string, ops: Op[], now: string, summary?: string): Result {
  let cur: Workbench = { ...wb, changes: [] };
  const tells: string[] = [];
  let on: string | undefined;
  for (const op of ops) {
    // 这句话已经记过了，不用再记一遍
    if (op.do === "note") {
      const x = op.on ? cur.projects[op.on]?.name ?? cur.tasks[op.on]?.say : undefined;
      if (op.on && !x) return { wb, tell: "没有这个对象", refused: true };
      on ??= op.on;
      tells.push(x ? `已记到「${x}」` : "已记录");
      continue;
    }
    const r = apply(cur, op, now);
    if (r.refused) return { ...r, wb };
    const made = r.wb.changes.at(-1)!.before.find((b) => (b.table === "projects" || b.table === "tasks") && !b.was)?.id;
    const about = "id" in op && (cur.projects[op.id] ?? cur.tasks[op.id]) ? op.id : made;
    on ??= about;
    tells.push(r.tell);
    cur = r.wb;
  }
  const last = wb.changes.at(-1);
  const same = last?.entries.includes(entryId) ? last : undefined;
  const before: Before[] = [...(same?.before ?? [])];
  for (const b of cur.changes.flatMap((c) => c.before)) if (!before.some((x) => x.table === b.table && x.id === b.id)) before.push(b);
  const was = wb.entries.find((e) => e.id === entryId);
  const did = summary ?? tells.join("；");
  const tell = [was?.undone ? undefined : was?.tell, did].filter(Boolean).join("\n");
  const change: Change = { at: now, before, entries: [entryId], tell: [same?.tell, did].filter(Boolean).join("\n") };
  const notes = same?.notes ?? cur.changes.find((c) => c.notes)?.notes;
  if (notes) change.notes = notes;
  const active = same?.active ?? cur.changes.find((c) => c.active)?.active;
  if (active) change.active = active;
  const digests = same?.digests ?? cur.changes.find((c) => c.digests)?.digests;
  if (digests) change.digests = digests;
  const next = { ...cur, changes: [...(same ? wb.changes.slice(0, -1) : wb.changes), change].slice(-MAX_CHANGES) };
  const x = on ? next.projects[on] ?? next.tasks[on] : undefined;
  // 这句话把它移到了别的空间：话留在说的地方，不跟过去
  const stay = !!was?.spaceId && !!x && x.spaceId !== was.spaceId;
  // 把说话的这个空间删了、并走了：话跟到接下来看的那个，不然看不到也撤不了
  const home = stay ? was.spaceId : x?.spaceId ?? was?.spaceId;
  const spaceId = home && !next.spaces[home] ? next.activeSpaceId : home;
  return { wb: setEntry(next, entryId, { tell, on: stay ? undefined : was?.on ?? on, spaceId, undone: undefined }), tell: did };
}

/** 回应里提到刚结束的那件：它从眼前消失了，要叫得出名字，又不能长到把“接着是”挤没 */
const short = (say: string) => ([...say].length > 24 ? `${[...say].slice(0, 24).join("").trimEnd()}…` : say);

/** 撤的是什么：只留第一句，去掉“已”。“已撤销：任务已完成”会读成任务完成了。引号里的名字不动 */
function whatWas(tell: string): string {
  let cut = false;
  return tell.match(/^(?:「[^」]*」|[^，。])*/)![0].replace(/「[^」]*」|已/g, (m) => (m !== "已" || cut ? m : ((cut = true), "")));
}

/** 退回上一步。结构回到原样，说过的话留着，只标成已撤销 */
function undo(wb: Workbench): Result {
  const last = wb.changes.at(-1);
  if (!last) return { wb, tell: "没有可以撤销的改动", refused: true };
  const next: Workbench = {
    ...wb, spaces: { ...wb.spaces }, areas: { ...wb.areas }, projects: { ...wb.projects }, tasks: { ...wb.tasks }, memories: { ...wb.memories }, changes: wb.changes.slice(0, -1),
  };
  for (const b of last.before) {
    const rows = next[b.table] as Record<string, unknown>;
    if (b.was) rows[b.id] = b.was;
    else delete rows[b.id];
  }
  if (last.active && next.spaces[last.active]) next.activeSpaceId = last.active;
  if (last.digests) next.digests = last.digests;
  if (last.notes) next.notes = last.notes;
  // 一句话分几次改的，只撤了后一次，前面的还算数
  const revived = last.active && !wb.spaces[last.active] && next.spaces[last.active] ? last.active : undefined;
  next.entries = wb.entries.map((e) => {
    if (!last.entries.includes(e.id)) return e;
    // 说话的那个空间回来了，话也回去
    if (revived && e.spaceId) e = { ...e, spaceId: revived };
    const left = next.changes.filter((c) => c.entries.includes(e.id));
    return left.length ? { ...e, tell: left.flatMap((c) => c.tell ?? []).join("\n") || e.tell } : { ...e, undone: true };
  });
  if (!next.spaces[next.activeSpaceId]) next.activeSpaceId = Object.values(next.spaces).sort((a, b) => a.pos - b.pos)[0]?.id ?? "";
  return { wb: next, tell: last.tell ? `已撤销：${last.tell.split("\n").map(whatWas).join("；")}` : "已撤销" };
}
