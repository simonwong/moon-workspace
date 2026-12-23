import { addDays, daysBetween, dayText, mondayOf, toDay } from "./dates";
import { type Stage, LIFECYCLES, stageOf } from "./lifecycle";
import {
  type Activity, type Entry, type Op, type Project, type Space, type Task, type Workbench,
  activityOf, byAge, byWeight, isEnded, isLive, orderedIn, pickedAt, soon, spaceOf, tasksOf, underwayOf, weight,
} from "./model";

/** 只读：从存下来的数据算出界面要显示的东西，不改任何东西 */

const dayOf = (iso: string) => toDay(new Date(iso));

/** 说过的话，不含已撤销的。项目的包括它名下任务的 */
export function entriesOf(wb: Workbench, id: string): Entry[] {
  const ids = new Set([id, ...tasksOf(wb, id).map((t) => t.id)]);
  return wb.entries.filter((e) => e.on && ids.has(e.on) && !e.undone);
}

/** 一个空间里的对话。只有当面说的，导入的原话不算；改成任务会重记一遍，撤掉的那遍不重复显示 */
export const saidIn = (wb: Workbench, spaceId: string): Entry[] =>
  wb.entries.filter((e, i) => e.spaceId && (spaceOf(wb, e) ?? e.spaceId) === spaceId && !(e.undone && wb.entries[i + 1]?.text === e.text));
export const threadOf = (wb: Workbench, spaceId: string): Entry[] => saidIn(wb, spaceId).slice(-50);

/** 多少天没有进展：没说过话，也没动过任务 */
export function quietDays(wb: Workbench, x: Project | Task, now: Date): number {
  const days = ["at" in x ? x.at : x.since, x.seen, ...entriesOf(wb, x.id).map((e) => e.at)];
  if (!("at" in x)) for (const t of tasksOf(wb, x.id)) days.push(t.at, t.closedAt, t.seen);
  const last = days.filter((d) => d !== undefined).sort().at(-1)!;
  return Math.max(0, daysBetween(dayOf(last), toDay(now)));
}

/** 独立任务太久没动静就收起，再提到就回来。项目不会被收起 */
export function isFolded(wb: Workbench, t: Task, now: Date): boolean {
  const { foldAfterDays } = wb.spaces[t.spaceId]!;
  if (t.projectId || t.state !== "open" || foldAfterDays === null || weight(t) > 0) return false;
  if (t.when && t.when.to >= toDay(now)) return false;
  return quietDays(wb, t, now) >= foldAfterDays;
}

export const reviewDay = (p: Project): string | null => {
  const w = stageOf(p.kind, p.stage).waits;
  return w && !p.paused ? addDays(dayOf(p.since), w.days) : null;
};

export interface Answer { label: string; op: Op; quiet?: boolean }
export interface Ask { say: string; note?: string; answers: Answer[] }
/** 首页的一格：一个项目或一个独立任务。ask 是要你定的，task 是要你做的 */
export interface Line { id: string; project?: Project; task?: Task; ask?: Ask; urgent?: boolean; /** 这个项目还有几件在进行，没露在这一格里 */ others?: number }

const moveAnswers = (p: Project): Answer[] =>
  stageOf(p.kind, p.stage).moves.map((m) => ({ label: m.label, op: { do: "happen", id: p.id, on: m.on } }));

/** 到了回访的日子才返回 */
export function reviewOf(p: Project, now: Date): Ask | null {
  const day = reviewDay(p);
  if (!day || toDay(now) < day) return null;
  return { say: stageOf(p.kind, p.stage).waits!.ask, answers: moveAnswers(p) };
}

export const candidatesOf = (wb: Workbench, projectId: string) =>
  tasksOf(wb, projectId).filter((t) => t.state === "candidate").sort(byWeight);

function waitAsk(t: Task): Ask {
  const { on } = t.wait!;
  return {
    say: `${t.say}：${on}${/[\x21-\x7e]$/.test(on) ? " " : ""}有结果了吗？`,
    answers: [
      { label: "有结果，继续", op: { do: "arrived", id: t.id } },
      { label: "已完成", op: { do: "finish", id: t.id } },
      { label: "再等一周", op: { do: "wait", id: t.id, on, days: 7 }, quiet: true },
    ],
  };
}

/** 一个项目此刻最该让你看到的一样东西。只是在等、已暂停、已结束的，没有 */
export function lineOf(wb: Workbench, p: Project, now: Date): Line | null {
  const activity = activityOf(wb, p);
  if (activity === "paused" || activity === "ended") return null;
  const underway = underwayOf(wb, p.id, toDay(now));
  const base = { id: p.id, project: p, others: underway.length };
  const review = reviewOf(p, now);
  if (review) return { ...base, ask: review, urgent: true };
  const mine = [...tasksOf(wb, p.id)].sort(byAge);
  const due = mine.find((t) => t.state === "waiting" && t.wait!.until <= toDay(now));
  if (due) return { ...base, task: due, ask: waitAsk(due), urgent: true };

  const pause: Answer = { label: "暂停项目", op: { do: "pause", id: p.id }, quiet: true };
  const [next] = underway;
  if (next) {
    base.others--;
    const { quiet } = stageOf(p.kind, p.stage);
    const days = quietDays(wb, p, now);
    // 标了高就是要做，不再问还做不做
    if (quiet && days >= quiet && weight(next) < 1)
      return { ...base, task: next, ask: { say: `${days} 天没有进展，还继续吗？`, answers: [{ label: "继续", op: { do: "keep", id: p.id } }, pause] } };
    return { ...base, task: next };
  }
  const proposed = mine.find((t) => t.state === "proposed");
  if (proposed)
    return {
      ...base, task: proposed,
      ask: { say: `${proposed.say}？`, note: proposed.why, answers: [{ label: "采纳", op: { do: "accept", id: proposed.id } }, { label: "换一件", op: { do: "decline", id: proposed.id } }, pause] },
    };
  if (activity !== "deciding") return null;
  return {
    ...base,
    ask: {
      say: "下一步是什么？",
      answers: [...candidatesOf(wb, p.id).slice(0, 3).map((t): Answer => ({ label: t.say, op: { do: "accept", id: t.id } })), pause],
    },
  };
}

export interface HomeView {
  hero: Line | null;
  rest: Line[];
  /** 首页放不下的格数 */
  hidden: number;
}

export function homeOf(wb: Workbench, space: Space, now: Date): HomeView {
  const lines = orderedIn(wb, space.id).flatMap((id): Line[] => {
    const p = wb.projects[id];
    if (p) {
      const l = lineOf(wb, p, now);
      if (!l) return [];
      // 有事要问你，也不能盖住优先级高的那件：这时两样都露出来
      const top = underwayOf(wb, id, toDay(now))[0];
      return l.ask && top && weight(top) > 0 && l.task !== top ? [{ id: top.id, project: p, task: top, others: l.others! - 1 }, { ...l, others: 0 }] : [l];
    }
    const t = wb.tasks[id]!;
    if (t.state === "waiting") return t.wait!.until <= toDay(now) ? [{ id, task: t, ask: waitAsk(t), urgent: true }] : [];
    return t.state === "open" && !isFolded(wb, t, now) ? [{ id, task: t }] : [];
  });
  // 先看优先级，再看今天到不到期，然后照你排过的，没排过的日子近的在前。
  // 标高也算挑过一次：排完以后才提到高的，在排过的前面，刚挑中的在最前
  const day = (l: Line) => soon(l.task, toDay(now));
  const due = (l: Line) => Number(day(l) > 1);
  const high = (l: Line) => weight(l.task) > 0;
  const ranked = (l: Line) => Number(high(l) ? pickedAt(l.task!) <= (space.rankedAt ?? "") : space.order.includes(l.id));
  const sorted = [...lines].sort((a, b) => weight(b.task) - weight(a.task) || due(b) - due(a) ||
    (high(a) ? ranked(a) - ranked(b) : ranked(b) - ranked(a)) ||
    (ranked(a) ? 0 : day(b) - day(a) || (high(a) ? pickedAt(b.task!).localeCompare(pickedAt(a.task!)) : 0)));
  // 最前面放能动手的。只是它要是低，而有一件更要紧的正问你还做不做，就先问那件
  const act = sorted.find((l) => !l.ask);
  const hero = (act && sorted.find((l) => l.task?.state === "open" && weight(l.task) > weight(act.task))) ?? act ?? sorted[0] ?? null;
  // 优先级高的还在前面，接着是今天到期的、到日子的回访，其余照先后
  const lead = (l: Line) => (high(l) ? 3 : due(l) && !l.ask && weight(l.task) === 0 ? 2 : l.urgent ? 1 : 0);
  const others = sorted.filter((l) => l !== hero).sort((a, b) => lead(b) - lead(a));
  // 标高的再多，也给到日子的回访留一格，靠前放，窗口小也看得到
  const review = others.findIndex((l) => l.urgent);
  const slot = Math.min(1, space.max - 1);
  if (review > slot && slot >= 0) others.splice(slot, 0, ...others.splice(review, 1));
  return { hero, rest: others.slice(0, space.max), hidden: Math.max(0, others.length - space.max) };
}

export interface AllView {
  groups: { id: string | null; name: string; projects: Project[] }[];
  tasks: Task[];
  candidates: Task[];
  folded: Task[];
  paused: Project[];
}
/** 一个空间里的全部，按领域分组，一样不漏 */
export function allOf(wb: Workbench, space: Space, now: Date): AllView {
  const ids = orderedIn(wb, space.id);
  const projects = ids.flatMap((id) => wb.projects[id] ?? []);
  const loose = ids.flatMap((id) => wb.tasks[id] ?? []).sort((a, b) => weight(b) - weight(a));
  const going = projects.filter((p) => !p.paused);
  const areas = areasOf(wb, space.id);
  return {
    groups: [
      ...areas.map((a) => ({ id: a.id, name: a.name, projects: going.filter((p) => p.areaId === a.id) })),
      { id: null, name: areas.length ? "未分领域" : "项目", projects: going.filter((p) => !p.areaId) },
    ].filter((g) => g.id || g.projects.length),
    tasks: loose.filter((t) => t.state !== "candidate" && !isFolded(wb, t, now)),
    candidates: loose.filter((t) => t.state === "candidate"),
    folded: loose.filter((t) => isFolded(wb, t, now)),
    paused: projects.filter((p) => p.paused),
  };
}
export const areasOf = (wb: Workbench, spaceId: string) => Object.values(wb.areas).filter((a) => a.spaceId === spaceId).sort(byAge);
export const spacesOf = (wb: Workbench) => Object.values(wb.spaces).sort((a, b) => a.pos - b.pos);

/** 已经结束的项目和完成的任务，最近的在前 */
export function endedIn(wb: Workbench, spaceId: string): { id: string; name: string; note: string; at: string }[] {
  return [
    ...Object.values(wb.projects).filter((p) => p.spaceId === spaceId && isEnded(p)).map((p) => ({ id: p.id, name: p.name, note: `项目${stageOf(p.kind, p.stage).name}`, at: p.since })),
    ...Object.values(wb.tasks).filter((t) => t.spaceId === spaceId && t.state === "done").map((t) => ({ id: t.id, name: t.say, note: (t.projectId && wb.projects[t.projectId]?.name) || "独立任务", at: t.closedAt! })),
  ].sort((a, b) => b.at.localeCompare(a.at));
}

export interface StageMark { stage: Stage; state: "past" | "now" | "ahead"; note: string }
/** 生命周期上的每一站。终止只在走到时出现 */
export function pathOf(p: Project): StageMark[] {
  const stages = LIFECYCLES[p.kind].filter((s) => !s.end || s.id === p.stage);
  const at = stages.findIndex((s) => s.id === p.stage);
  return stages.map((stage, i) => {
    const visit = p.visits.filter((v) => v.stage === stage.id).at(-1);
    // 走回前面的阶段时，后面的重新算作还没到
    const state = i === at ? "now" : i < at ? "past" : "ahead";
    const review = state === "now" ? reviewDay(p) : null;
    const note = review ? `${dayText(review)}回访` : state === "ahead" ? (stage.hint ?? "") : visit ? (visit.note ?? `${dayText(dayOf(visit.at))}起`) : "";
    return { stage, state, note };
  });
}

export interface Week { monday: string; commits: number; records: number; /** 这周完成的任务 */ done: string[] }
/** 最近 53 周：导入的提交，和在工作台里留下的记录（说过的话、完成的任务、换过的阶段） */
export function yearOf(wb: Workbench, p: Project, now: Date): Week[] {
  const records = new Map<string, number>();
  const hit = (iso: string) => { const m = mondayOf(dayOf(iso)); records.set(m, (records.get(m) ?? 0) + 1); };
  for (const e of entriesOf(wb, p.id)) hit(e.at);
  const finished = tasksOf(wb, p.id).filter((t) => t.state === "done");
  for (const t of finished) hit(t.closedAt!);
  for (const v of p.visits.slice(1)) hit(v.at);
  const last = mondayOf(toDay(now));
  return Array.from({ length: 53 }, (_, i) => {
    const monday = addDays(last, (i - 52) * 7);
    return { monday, commits: p.commits?.weeks[monday] ?? 0, records: records.get(monday) ?? 0, done: finished.filter((t) => mondayOf(dayOf(t.closedAt!)) === monday).map((t) => t.say) };
  });
}

/** 圆点的疏密：越密，越有动静 */
export const DENSITY: Record<Activity, number> = { doing: 1, deciding: 0.5, waiting: 0.3, paused: 0.06, ended: 0.06 };

export const ACTIVITY: Record<Activity, string> = { doing: "推进中", waiting: "等待中", deciding: "待决定", paused: "已暂停", ended: "已结束" };

export function deadline(t: Task, now: Date): string {
  if (!t.when) return "";
  const left = daysBetween(toDay(now), t.when.to);
  if (left < 0) return "原定日期已过";
  return left === 0 ? "最晚今天" : left === 1 ? "最晚明天" : t.when.text;
}

const stop = (s: string) => (/[。？！?!]$/.test(s) ? s : `${s}。`);
export function heroLine(l: Line, now: Date): string {
  if (l.ask) return l.ask.say;
  const { say, when } = l.task!;
  if (/^(先|今天|继续)/.test(say)) return stop(say);
  return stop(`${when && when.from <= toDay(now) ? "今天" : "先"}${say}`);
}

export function findText(wb: Workbench, query: string): { id: string; name: string; note: string }[] {
  const q = query.trim().toLowerCase();
  if (!q) return [];
  const has = (s?: string) => !!s?.toLowerCase().includes(q);
  const said = (id: string) => wb.entries.find((e) => e.on === id && has(e.text));
  const where = (spaceId: string) => wb.spaces[spaceId]!.name;
  const row = (id: string, name: string, note: string) => ({ id, name, note: said(id) ? `${note}：${said(id)!.text}` : note });
  return [
    ...Object.values(wb.projects).filter((p) => has(p.name) || p.aliases?.some(has) || said(p.id)).map((p) => row(p.id, p.name, `${where(p.spaceId)} · 项目`)),
    ...Object.values(wb.tasks)
      .filter((t) => (has(t.say) || said(t.id)) && t.state !== "declined")
      .map((t) => row(t.id, t.say, `${(t.projectId && wb.projects[t.projectId]?.name) || `${where(t.spaceId)} · 独立任务`}${isLive(t) ? "" : t.state === "done" ? "，已完成" : "，已放弃"}`)),
  ];
}
