import { addDays, daysBetween, dayText, mondayOf, toDay } from "./dates";
import { type Stage, LIFECYCLES, stageOf } from "./lifecycle";
import {
  type Activity, type Entry, type Op, type Project, type Space, type Task, type Workbench,
  activityOf, byAge, byPlan, isEnded, isLive, orderedIn, pickedAt, soon, spaceOf, tasksOf, underwayOf, weight,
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
  // 有日子的，从那天算起，不会刚过期就不见了
  if (t.when && daysBetween(t.when.to, toDay(now)) < foldAfterDays) return false;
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

export const candidatesOf = (wb: Workbench, projectId: string, now = new Date()) =>
  tasksOf(wb, projectId).filter((t) => t.state === "candidate").sort(byPlan(toDay(now)));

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

/** 不要这条提议：还有别的候选才叫“换一件” */
export const skipLabel = (wb: Workbench, t: Task) => (tasksOf(wb, t.projectId!).some((x) => x.state === "candidate") ? "换一件" : "跳过");

/** 候选里有日子的，最晚到前一天就得问，不然过了都不知道 */
const dueSoon = (t: Task, now: Date) => t.state === "candidate" && !!t.when && t.when.to <= addDays(toDay(now), 1);
function dueAsk(t: Task, now: Date): Ask {
  return {
    say: `${t.say}：${deadline(t, now)}，现在开始吗？`,
    answers: [
      { label: "开始", op: { do: "accept", id: t.id } },
      { label: "已完成", op: { do: "finish", id: t.id } },
      { label: "去掉日期", op: { do: "edit-task", id: t.id, patch: { when: undefined } }, quiet: true },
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
  const mine = [...tasksOf(wb, p.id)].sort(byPlan(toDay(now)));
  const due = mine.find((t) => t.state === "waiting" && t.wait!.until <= toDay(now));
  if (due) return { ...base, task: due, ask: waitAsk(due), urgent: true };

  const pause: Answer = { label: "暂停项目", op: { do: "pause", id: p.id }, quiet: true };
  const [next] = underway;
  const dated = mine.find((t) => dueSoon(t, now));
  if (dated && weight(dated) >= weight(next)) return { ...base, task: dated, ask: dueAsk(dated, now), urgent: true };
  if (next) {
    base.others--;
    const { quiet } = stageOf(p.kind, p.stage);
    const days = quietDays(wb, p, now);
    // 标了高、日子就在眼前的，就是要做，不再问还做不做
    if (quiet && days >= quiet && weight(next) < 1 && !(next.when && daysBetween(next.when.to, toDay(now)) < quiet))
      return { ...base, task: next, ask: { say: `${days} 天没有进展，还继续吗？`, answers: [{ label: "继续", op: { do: "keep", id: p.id } }, pause] } };
    return { ...base, task: next };
  }
  const proposed = mine.find((t) => t.state === "proposed");
  if (proposed)
    return {
      ...base, task: proposed,
      ask: { say: `${proposed.say}？`, note: proposed.why, answers: [{ label: "采纳", op: { do: "accept", id: proposed.id } }, { label: skipLabel(wb, proposed), op: { do: "decline", id: proposed.id } }, pause] },
    };
  if (activity !== "deciding") return null;
  return {
    ...base,
    ask: {
      say: "下一步是什么？",
      answers: [...candidatesOf(wb, p.id, now).slice(0, 3).map((t): Answer => ({ label: t.say, op: { do: "accept", id: t.id } })), pause],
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
  // 有事要问你，也不能盖住要紧的那件：优先级高的、今天到期的，两样都露出来。
  // 平常的先记着，只有它比别处能动手的都要紧时才露出来，不然最前面会变成一件“低”的
  const covered: { line: Line; ask: Line }[] = [];
  const lines = orderedIn(wb, space.id).flatMap((id): Line[] => {
    const p = wb.projects[id];
    if (p) {
      const l = lineOf(wb, p, now);
      if (!l) return [];
      const top = underwayOf(wb, id, toDay(now))[0];
      if (!l.ask || !top || l.task === top) return [l];
      const line = { id: top.id, project: p, task: top };
      if (weight(top) > 0 || (weight(top) === 0 && soon(top, toDay(now)) > 1)) return [line, l];
      covered.push({ line, ask: l });
      return [l];
    }
    const t = wb.tasks[id]!;
    if (dueSoon(t, now)) return [{ id, task: t, ask: dueAsk(t, now), urgent: true }];
    if (t.state === "waiting") return t.wait!.until <= toDay(now) ? [{ id, task: t, ask: waitAsk(t), urgent: true }] : [];
    return t.state === "open" && !isFolded(wb, t, now) ? [{ id, task: t }] : [];
  });
  // 先看优先级，再看今天到不到期，然后照你排过的，没排过的日子近的在前。
  // 标高也算挑过一次：排完以后才提到高的，在排过的前面，刚挑中的在最前
  const day = (l: Line) => soon(l.task, toDay(now));
  const due = (l: Line) => Number(day(l) > 1);
  const high = (l: Line) => weight(l.task) > 0;
  const ranked = (l: Line) => Number(high(l) ? pickedAt(l.task!) <= (space.rankedAt ?? "") : space.order.includes(l.id));
  const compare = (a: Line, b: Line) => weight(b.task) - weight(a.task) || due(b) - due(a) ||
    (high(a) ? ranked(a) - ranked(b) : ranked(b) - ranked(a)) ||
    (ranked(a) ? 0 : day(b) - day(a) || (high(a) ? pickedAt(b.task!).localeCompare(pickedAt(a.task!)) : 0));
  const ready = Math.max(-2, ...lines.filter((l) => !l.ask).map((l) => weight(l.task)));
  const best = covered.filter((c) => weight(c.line.task) > ready).sort((a, b) => compare(a.line, b.line))[0];
  if (best && lines.some((l) => !l.ask)) lines.splice(lines.indexOf(best.ask), 0, best.line);
  const sorted = [...lines].sort(compare);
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
  const rest = others.slice(0, space.max);
  // 同一个项目可能露出两格。“另有几件”写在前面那格，露出来的不算
  const shown = hero ? [hero, ...rest] : rest;
  const seen = new Set<string>();
  const counted = shown.map((l): Line => {
    if (!l.project) return l;
    const { id } = l.project;
    const again = seen.has(id);
    seen.add(id);
    const mine = shown.filter((x) => x.project?.id === id && x.task?.state === "open").length;
    return { ...l, others: again ? 0 : underwayOf(wb, id, toDay(now)).length - mine };
  });
  return { hero: hero && counted.shift()!, rest: counted, hidden: Math.max(0, others.length - space.max) };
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

/** 没人点过头就作废的提议。早先存成了“放弃”，不该当成你放弃过的事 */
const unasked = (wb: Workbench, t: Task) => t.state === "declined" ||
  (t.state === "dropped" && !!t.done && !t.picked && !t.seen && !wb.entries.some((e) => e.on === t.id));

/** 已经结束的项目，和完成、放弃的任务，最近的在前。随项目一起结束的不单列 */
export function endedIn(wb: Workbench, spaceId: string): { id: string; name: string; note: string; at: string }[] {
  return [
    ...Object.values(wb.projects).filter((p) => p.spaceId === spaceId && isEnded(p)).map((p) => ({ id: p.id, name: p.name, note: `项目${stageOf(p.kind, p.stage).name}`, at: p.since })),
    ...Object.values(wb.tasks)
      .filter((t) => t.spaceId === spaceId && (t.state === "done" || (t.state === "dropped" && !unasked(wb, t) && wb.projects[t.projectId ?? ""]?.since !== t.closedAt)))
      .map((t) => ({ id: t.id, name: t.say, note: `${(t.projectId && wb.projects[t.projectId]?.name) || "独立任务"}${t.state === "dropped" ? "，已放弃" : ""}`, at: t.closedAt! })),
  ].sort((a, b) => b.at.localeCompare(a.at));
}

export interface StageMark { stage: Stage; state: "past" | "now" | "ahead"; note: string }
/** 生命周期上的每一站。已经结束的只列走过的，没走到的不算完成 */
export function pathOf(p: Project): StageMark[] {
  const stages = LIFECYCLES[p.kind].filter((s) => s.id === p.stage || (isEnded(p) ? p.visits.some((v) => v.stage === s.id) : !s.end));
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
  const { text, from, to } = t.when;
  const today = toDay(now);
  const left = daysBetween(today, to);
  if (left < 0) return `原定 ${dayText(to, now)}，已过 ${-left} 天`;
  if (left < 2) return left ? "最晚明天" : "最晚今天";
  // 不照抄“下周五”：过了这周末，它指的就是另一天了
  const name = (day: string) => (mondayOf(day) === mondayOf(today) ? `周${"一二三四五六日"[daysBetween(mondayOf(day), day)]}` : dayText(day, now));
  return from === to ? name(to) : from > today && !/前$/.test(text) ? `${name(from)}至${name(to)}` : `${name(to)}前`;
}

const stop = (s: string) => (/[。？！?!]$/.test(s) ? s : `${s}。`);
export function heroLine(l: Line, now: Date): string {
  if (l.ask) return l.ask.say;
  const { say, when } = l.task!;
  if (/^(先|今天|继续)/.test(say)) return stop(say);
  return stop(`${when && when.from <= toDay(now) && when.to >= toDay(now) ? "今天" : "先"}${say}`);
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
      .filter((t) => (has(t.say) || said(t.id)) && !unasked(wb, t))
      .map((t) => row(t.id, t.say, `${(t.projectId && wb.projects[t.projectId]?.name) || `${where(t.spaceId)} · 独立任务`}${isLive(t) ? "" : t.state === "done" ? "，已完成" : "，已放弃"}`)),
  ];
}
