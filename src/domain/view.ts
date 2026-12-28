import { addDays, daysBetween, dayText, mondayOf, toDay } from "./dates";
import { type Kind, type StateInfo, AWAITS, CARE_DAYS, QUIET_DAYS, WORKING, stateOf } from "./lifecycle";
import {
  type Activity, type Entry, type Op, type Project, type Space, type Task, type Workbench,
  type Reason, type Turn,
  activityOf, byAge, byPlan, heft, inTurn, isAwaiting, isEnded, isLive, isOverdue, isPaused, orderedIn, pickedAt, planOf, soon, spaceOf, tasksOf, turnOf, underwayOf, weight,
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

/** 独立任务多少天没动静，就可以收起了 */
export const FOLD_DAYS = 20;
/** 可以收起的：太久没动静，也没标高。项目不会被收起 */
export function isStale(wb: Workbench, t: Task, now: Date): boolean {
  if (t.projectId || t.state !== "open" || weight(t) > 0) return false;
  // 有日子的，从那天算起，不会刚过期就不见了
  if (t.when && daysBetween(t.when.to, toDay(now)) < FOLD_DAYS) return false;
  return quietDays(wb, t, now) >= FOLD_DAYS;
}
/** 收起了没有。收不收由 AI 定；它还没看过，或者没接 AI，到了天数就收。再提到就回来 */
export function isFolded(wb: Workbench, t: Task, now: Date): boolean {
  if (!isStale(wb, t, now)) return false;
  const told = wb.plans?.[t.spaceId]?.folded;
  return !told || told.some((x) => x.id === t.id && x.born === t.at);
}

/** 首页最多说几件。AI 排过的，在这以内由它定 */
export const MOST = 10;
/** 没有 AI 的安排时说几件 */
const FEW = 4;
/** 首页最多同时问几件，再多就成了一排问题 */
const ASKS = 3;

/** 维护中的，哪天来问。说过“照旧”的，从那天重新算 */
export const reviewDay = (p: Project): string | null =>
  p.state === "care" ? addDays(dayOf(p.seen && p.seen > p.since ? p.seen : p.since), CARE_DAYS) : null;

/** choices 是点开再选的，自己没有 op */
export type Answer = { label: string; quiet?: boolean } & ({ op: Op; choices?: undefined } | { op?: undefined; choices: { label: string; op: Op }[] });
export interface Ask { say: string; note?: string; answers: Answer[] }
/** 首页的一格：一个项目或一个独立任务。ask 是要你定的，task 是要你做的 */
export interface Line { id: string; project?: Project; task?: Task; ask?: Ask; urgent?: boolean; /** 这个项目还有几件在进行，没露在这一格里 */ others?: number }

/** 暂停和结束以后，恢复到哪个 */
export const backAnswers = (p: Project): Answer[] =>
  WORKING.map((state) => ({ label: stateOf(p.kind, state).name, op: { do: "set-state", id: p.id, state } }));

/** 到了回访的日子才返回 */
export function reviewOf(p: Project, now: Date): Ask | null {
  const day = reviewDay(p);
  if (!day || toDay(now) < day) return null;
  return {
    say: "需要再迭代一轮吗？",
    answers: [
      { label: "保持现状", op: { do: "set-state", id: p.id, state: "care" } },
      { label: "迭代", op: { do: "set-state", id: p.id, state: "iterate" } },
      { label: "完结", op: { do: "set-state", id: p.id, state: "completed" }, quiet: true },
    ],
  };
}

export const candidatesOf = (wb: Workbench, projectId: string, now = new Date()) =>
  tasksOf(wb, projectId).filter((t) => t.state === "candidate").sort(byPlan(toDay(now)));

/** 在等的那件，结果怎么样。没到日子也能先说 */
export function waitAsk(t: Task): Ask {
  const { on } = t.wait!;
  const known = isAwaiting(t) ? AWAITS[t.awaits!] : undefined;
  const days = known?.days ?? 7;
  return {
    say: `${t.say}：${on}${/[\x21-\x7e]$/.test(on) ? " " : ""}有结果了吗？`,
    answers: [
      ...(known
        ? [{ label: known.yes, op: { do: "finish" as const, id: t.id } }, { label: known.no, op: { do: "arrived" as const, id: t.id } }]
        : [{ label: "有结果，继续", op: { do: "arrived" as const, id: t.id } }, { label: "已完成", op: { do: "finish" as const, id: t.id } }]),
      { label: days === 7 ? "再等一周" : days % 7 ? `再等 ${days} 天` : `再等 ${days / 7} 周`, op: { do: "wait", id: t.id, on, days }, quiet: true },
    ],
  };
}

/** 不要这条提议：还有别的候选才叫“换一件” */
export const skipLabel = (wb: Workbench, t: Task) => (tasksOf(wb, t.projectId!).some((x) => x.state === "candidate") ? "换一件" : "跳过");

/** 候选里有日子的，最晚到前一天就得问，不然过了都不知道 */
const dueSoon = (t: Task, now: Date) => t.state === "candidate" && !!t.when && t.when.to >= toDay(now) && t.when.to <= addDays(toDay(now), 1);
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

/** 改日子时点开的几个选择。写别的日子，去任务页改 */
export function dayChoices(t: Task, now: Date): { label: string; op: Op }[] {
  const today = toDay(now);
  const monday = mondayOf(today);
  const set = (label: string, to?: string) => ({ label, op: { do: "edit-task", id: t.id, patch: { when: to ? { text: dayText(to), from: to, to } : undefined } } as Op });
  const friday = addDays(monday, 4);
  return [set("今天", today), set("明天", addDays(today, 1)), ...(friday > addDays(today, 1) ? [set("周五", friday)] : []), set("下周一", addDays(monday, 7)), set("去掉日期")];
}
/** 过了日子的，问一声。日子只由你改 */
function overdueAsk(t: Task, now: Date, more = 0): Ask {
  const started = t.state === "open";
  return {
    say: `${t.say}：${started ? "做完了吗" : "还做吗"}？`,
    note: `${deadline(t, now)}${more ? `。另有 ${more} 件也过了日子` : ""}`,
    answers: [
      started ? { label: "做完了", op: { do: "finish", id: t.id } } : { label: "开始", op: { do: "accept", id: t.id } },
      { label: "改日子", choices: dayChoices(t, now) },
      { label: "不做了", op: { do: "drop-task", id: t.id } },
      started ? { label: "还在做", op: { do: "keep", id: t.id }, quiet: true } : { label: "做完了", op: { do: "finish", id: t.id }, quiet: true },
    ],
  };
}
/** 过了日子、该问的，先问要紧的，再问过得久的 */
const overdueIn = (wb: Workbench, tasks: readonly Task[], today: string) =>
  tasks.filter((t) => isOverdue(t, today)).sort((a, b) => heft(wb, b) - heft(wb, a) || a.when!.to.localeCompare(b.when!.to) || byAge(a, b));

const WHY: Record<Reason, string> = { said: "你说过先做它", level: "你标了高", ai: "", today: "今天到期", order: "你早先把它排在前面", near: "日子近", since: "开始得早" };
/** 一句话说清 a 为什么排在别的前面：只说赢过后面那件的那一项。没有别的，就不用说 */
export function reasonOf(wb: Workbench, a: Task, among: readonly Task[], today: string): string {
  const next = among[among.indexOf(a) + 1];
  if (!next || !among.includes(a)) return "";
  const by = inTurn(wb, a.spaceId, today).why(a, next)!;
  if (by === "ai") return tipOf(wb, a, today) || "AI 排在前面";
  const level = heft(wb, a);
  // 自己没定、跟着项目走的，说清是项目标的
  const who = a.priority ? "你" : "项目";
  if (by === "level") return level > 1 ? `${who}标了紧急` : level > 0 ? `${who}标了高` : "别的都不急";
  // 后面那件只是跟着项目才高，说“标高得早”就看不懂了
  if (by === "since" && a.priority && level > 0 && !next.priority) return level > 1 ? "你标了紧急" : "你标了高";
  if (by === "since") return pickedAt(a) === pickedAt(next) ? "先记下的" : !a.priority || level < 1 ? WHY.since : level > 1 ? "标紧急得早" : "标高得早";
  return WHY[by];
}
/** AI 今天为什么挑了这件，没挑就是空的 */
export const tipOf = (wb: Workbench, t: Task, today: string): string =>
  planOf(wb, t.spaceId, today)?.picks.find((x) => x.id === t.id && x.born === t.at)?.why ?? "";

/** 项目里等人、等回访等到日子的那一问。过了日子的任务排在它后面问 */
function arrivedOf(wb: Workbench, p: Project, now: Date): { task?: Task; ask: Ask } | null {
  const due = tasksOf(wb, p.id).filter((t) => t.state === "waiting" && t.wait!.until <= toDay(now)).sort(byPlan(toDay(now)))[0];
  if (due) return { task: due, ask: waitAsk(due) };
  const review = reviewOf(p, now);
  return review && { ask: review };
}

/** 一个项目此刻最该让你看到的一样东西。只是在等、已暂停、已结束的，没有。
 *  over 是过了日子要问的那件；首页一次只问一件，由它指定，null 是这里先不问 */
export function lineOf(wb: Workbench, p: Project, now: Date, over: Task | null | undefined = overdueIn(wb, tasksOf(wb, p.id), toDay(now))[0]): Line | null {
  const activity = activityOf(wb, p);
  if (activity === "paused" || activity === "ended") return null;
  const underway = underwayOf(wb, p.id, toDay(now));
  const base = { id: p.id, project: p, others: underway.length };
  const arrived = arrivedOf(wb, p, now);
  if (arrived) return { ...base, ...arrived, urgent: true };
  const mine = [...tasksOf(wb, p.id)].sort(byPlan(toDay(now)));

  if (over) return { ...base, task: over, ask: overdueAsk(over, now), urgent: true };

  const pause: Answer = { label: "暂停项目", op: { do: "set-state", id: p.id, state: "paused" }, quiet: true };
  const [next] = underway;
  const dated = mine.find((t) => dueSoon(t, now));
  if (dated && heft(wb, dated) >= heft(wb, next)) return { ...base, task: dated, ask: dueAsk(dated, now), urgent: true };
  if (next) {
    base.others--;
    const days = quietDays(wb, p, now);
    // 标了高、日子就在眼前的，就是要做，不再问还做不做
    if (p.state === "build" && days >= QUIET_DAYS && heft(wb, next) < 1 && !(next.when && daysBetween(next.when.to, toDay(now)) < QUIET_DAYS))
      return { ...base, task: next, ask: { say: `${days} 天没有进展，还继续吗？`, answers: [{ label: "继续", op: { do: "set-state", id: p.id, state: p.state } }, pause] } };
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
  /** 最前面那件凭什么在前 */
  why: string;
  rest: Line[];
  /** 首页放不下的格数 */
  hidden: number;
  /** 放不下的那几格 */
  out: Line[];
}

/** most 是最前面那件之外再放几格 */
export function homeOf(wb: Workbench, space: Space, now: Date, most = ASKS): HomeView {
  // 有事要问你，也不能盖住要紧的那件：优先级高的、今天到期的，两样都露出来。
  // 平常的先记着，只有它比别处能动手的都要紧时才露出来，不然最前面会变成一件“低”的
  const covered: { line: Line; ask: Line }[] = [];
  const today = toDay(now);
  const turn = inTurn(wb, space.id, today);
  // 过了日子的，一次只问一件，不让首页变成一排问题
  const overdue = overdueIn(wb, Object.values(wb.tasks).filter((t) => {
    const p = wb.projects[t.projectId ?? ""];
    return t.spaceId === space.id && !isPaused(p) && !(p && arrivedOf(wb, p, now)) && !isFolded(wb, t, now);
  }), today);
  const over = overdue[0];
  const askOver = over && overdueAsk(over, now, overdue.length - 1);
  const lines = orderedIn(wb, space.id).flatMap((id): Line[] => {
    const p = wb.projects[id];
    if (p) {
      const l = lineOf(wb, p, now, over?.projectId === id ? over : null);
      if (!l) return [];
      const asking = !!over && l.ask !== undefined && l.task === over;
      const top = underwayOf(wb, id, today).find((t) => !asking || t !== over);
      const line = top && { id: top.id, project: p, task: top };
      // 在问那件做完没有，不耽误接着做下一件
      if (asking) return [...(line ? [line] : []), { ...l, ask: askOver }];
      if (!l.ask || !line || l.task === top) return [l];
      if (heft(wb, top) > 0 || tipOf(wb, top, today) || (heft(wb, top) === 0 && soon(top, today) > 1)) return [line, l];
      covered.push({ line, ask: l });
      return [l];
    }
    const t = wb.tasks[id]!;
    if (t === over) return [{ id, task: t, ask: askOver, urgent: true }];
    if (dueSoon(t, now)) return [{ id, task: t, ask: dueAsk(t, now), urgent: true }];
    if (t.state === "waiting") return t.wait!.until <= today ? [{ id, task: t, ask: waitAsk(t), urgent: true }] : [];
    return t.state === "open" && !isFolded(wb, t, now) ? [{ id, task: t }] : [];
  });
  // 没有任务的那格是在问项目的事，从它换到这个状态排起
  const at = (l: Line): Turn => l.task ?? { id: l.id, projectId: l.id, at: l.project!.since };
  const compare = (a: Line, b: Line) => turn.compare(at(a), at(b));
  const due = (l: Line) => soon(l.task, today) > 1;
  const high = (l: Line) => heft(wb, l.task) > 0 || (!!l.task && !l.ask && !!tipOf(wb, l.task, today));
  const ready = Math.max(-2, ...lines.filter((l) => !l.ask).map((l) => heft(wb, l.task)));
  const best = covered.filter((c) => heft(wb, c.line.task) > ready).sort((a, b) => compare(a.line, b.line))[0];
  if (best && lines.some((l) => !l.ask)) lines.splice(lines.indexOf(best.ask), 0, best.line);
  const sorted = [...lines].sort(compare);
  // 最前面放能动手的。只是它要是低，而有一件更要紧的正问你还做不做，就先问那件
  const act = sorted.find((l) => !l.ask);
  const hero = (act && sorted.find((l) => l.ask && l.task?.state === "open" && heft(wb, l.task) > heft(wb, act.task) && compare(l, act) < 0)) ?? act ?? sorted[0] ?? null;
  // 你说了先做的、优先级高的还在前面，接着是今天到期的、到日子的回访，其余照先后
  const lead = (l: Line) => (high(l) || turn.isSaid(l.task?.id ?? "") ? 3 : due(l) && !l.ask && heft(wb, l.task) === 0 ? 2 : l.urgent ? 1 : 0);
  const others = sorted.filter((l) => l !== hero).sort((a, b) => lead(b) - lead(a));
  // 标高的再多，也给要问的和今天到期的各留一格，靠前放，窗口小也看得到
  const kept = [others.find((l) => l.urgent), others.find((l) => due(l) && !l.ask && heft(wb, l.task) >= 0)].filter((l) => l !== undefined);
  kept.forEach((l, i) => {
    const slot = i + Math.max(0, Math.min(1, most - kept.length));
    if (slot < most && others.indexOf(l) > slot) others.splice(slot, 0, ...others.splice(others.indexOf(l), 1));
  });
  const rest = others.slice(0, most);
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
  const why = hero?.task && !hero.ask ? reasonOf(wb, hero.task, turnOf(wb, space.id, today).filter((t) => t !== over && !isFolded(wb, t, now)), today) : "";
  return { hero: hero && counted.shift()!, why, rest: counted, hidden: Math.max(0, others.length - most), out: others.slice(most) };
}

/** 今天有多满：没有要做的、悠闲、不忙、有点忙、很忙。首页的月亮照它变圆 */
export type Mood = 0 | 1 | 2 | 3 | 4;
export interface Today {
  mood: Mood;
  /** 说今天忙不忙，凭什么 */
  line: string;
  /** 先要你定的一件，有它就没有 first */
  ask: Line | null;
  /** 建议先做的。后面几件 forced 时是今天也得做，不然是可以一起做 */
  first: Task[];
  forced: boolean;
  /** 为什么先做第一件，接在句子后面说。没什么可说的就空着 */
  why: string;
  /** 也得今天做的，做完再接着 */
  then: Task[];
  /** 有时间再做的 */
  spare: Task[];
  /** 另外要你定的 */
  asks: Line[];
}

/** 首页要说的话。先后照 homeOf，这里只定哪几件放在一句里说 */
export function todayOf(wb: Workbench, space: Space, now: Date): Today {
  const { hero, why, rest, out } = homeOf(wb, space, now);
  const today = toDay(now);
  const lines = [...(hero ? [hero] : []), ...rest, ...out];
  const asked = new Set(lines.flatMap((l) => (l.ask && l.task ? [l.task.id] : [])));
  const { mood, line } = moodOf(wb, space, now, !hero);
  const ask = hero?.ask ? hero : null;
  const head = ask ? undefined : hero?.task;
  const pool = actionable(wb, space, now).filter((t) => t !== head && !asked.has(t.id));
  const must = (t: Task) => soon(t, today) > 1 || heft(wb, t) > 1;
  const plan = planOf(wb, space.id, today);
  const along = (t: Task) => must(t) || (plan
    ? !!plan.picks.find((x) => x.id === t.id && x.born === t.at)?.with
    // 没有 AI 的安排，只说有把握的：同一个项目里你也标了高的
    : !!head?.projectId && t.projectId === head.projectId && weight(t) > 0);
  const asks = rest.filter((l) => l.ask);
  // AI 挑了几件就说几件，连要问的一共不超过 MOST；没有它的安排，每句最多两件
  const room = plan ? MOST - asks.length - (ask ? 1 : 0) : FEW;
  const each = plan ? MOST : 2;
  const first = head ? [head, ...pool.filter(along).slice(0, 2)] : [];
  const left = pool.filter((t) => !first.includes(t));
  const then = left.filter(must).slice(0, Math.min(each, room - first.length));
  // 你说了先做的、排好以后才标高的，AI 没写理由，也要说出来，不然排在前面却看不到
  const turn = inTurn(wb, space.id, today);
  const idle = plan ? left.filter((t) => !must(t) && (tipOf(wb, t, today) || turn.isSaid(t.id) || turn.isRaised(t)))
    // 有今天得做的，或者已经很忙了，就不劝你多做
    : then.length || mood > 3 ? [] : [...rest, ...out].flatMap((l) => (l.task && !l.ask && !first.includes(l.task) ? [l.task] : []));
  const spare = [...new Set(idle)].slice(0, Math.min(each, room - first.length - then.length));
  // “先记下的”“开始得早”只够排个先后，拿来劝人就太弱了
  const tip = head ? tipOf(wb, head, today) : "";
  const level = heft(wb, head);
  const by = tip || (/早$|先记下/.test(why) ? (level > 0 ? `${head?.priority ? "你" : "项目"}标了${level > 1 ? "紧急" : "高"}` : "") : why);
  // AI 说了为什么是它，就不再抄一遍当初写的理由
  return { mood, line, ask, first, forced: first.length > 1 && first.slice(1).every(must), why: head ? reasons(by, tip ? { ...head, why: undefined } : head, now) : "", then, spare, asks };
}

/** 只数今天真要顾的：到期的、标了紧急的各算一件，明天到期的、该回访的各算半件。手上开着多少件不算忙 */
function moodOf(wb: Workbench, space: Space, now: Date, none: boolean): { mood: Mood; line: string } {
  const today = toDay(now);
  const mine = actionable(wb, space, now);
  const n = { due: 0, past: 0, urgent: 0, next: 0 };
  for (const t of mine) {
    if (t.when && t.when.to < today) n.past++;
    else if (t.when?.to === today) n.due++;
    else if (heft(wb, t) > 1) n.urgent++;
    else if (t.when?.to === addDays(today, 1)) n.next++;
  }
  const back = orderedIn(wb, space.id).filter((id) => {
    const p = wb.projects[id];
    return p ? !isPaused(p) && !!arrivedOf(wb, p, now) : wb.tasks[id]!.state === "waiting" && wb.tasks[id]!.wait!.until <= today;
  }).length;
  const done = Object.values(wb.tasks).filter((t) => t.spaceId === space.id && t.state === "done" && t.closedAt && dayOf(t.closedAt) === today).length;
  const load = n.due + n.past + n.urgent + (n.next + back) / 2;
  if (none) return { mood: 0, line: done ? `今天做完了 ${done} 件，没有别的了。` : "今天没有要做的，可以歇一歇。" };
  if (!load) return { mood: 1, line: done ? `今天做完了 ${done} 件，剩下的都不急。` : "今天很悠闲，没有赶着要的事。" };
  const facts = [n.due && `${n.due} 件今天到期`, n.past && `${n.past} 件过了日子`, n.urgent && `${n.urgent} 件标了紧急`, n.next && `${n.next} 件明天到期`, back && `${back} 件该回访了`].filter(Boolean).slice(0, 2).join("、");
  const mood = load > 4 ? 4 : load > 2 ? 3 : 2;
  return { mood, line: `${{ 2: "今天不算忙", 3: "今天有点忙", 4: "今天很忙" }[mood]}，${facts}。` };
}

/** 能动手的，收起的不算 */
export const actionable = (wb: Workbench, space: Space, now: Date): Task[] => turnOf(wb, space.id, toDay(now)).filter((t) => !isFolded(wb, t, now));
/** 现在最前面的就是它 */
export const isFront = (wb: Workbench, t: Task, now: Date) => turnOf(wb, t.spaceId, toDay(now))[0]?.id === t.id;

export interface AllView {
  groups: { id: string | null; name: string; projects: Project[] }[];
  paused: Project[];
}
/** 一个空间里没结束的项目，按领域分组，一个不漏 */
export function allOf(wb: Workbench, space: Space): AllView {
  const projects = orderedIn(wb, space.id).flatMap((id) => wb.projects[id] ?? []);
  const going = projects.filter((p) => !isPaused(p));
  const areas = areasOf(wb, space.id);
  return {
    groups: [
      ...areas.map((a) => ({ id: a.id, name: a.name, projects: going.filter((p) => p.areaId === a.id) })),
      { id: null, name: areas.length ? "未分领域" : "项目", projects: going.filter((p) => !p.areaId) },
    ].filter((g) => g.id || g.projects.length),
    paused: projects.filter(isPaused),
  };
}

export interface TaskGroup { id: "open" | "proposed" | "waiting" | "candidate" | "folded" | "paused"; name: string; tasks: Task[] }
/** 一个空间里没结束的任务，每件恰好在一组里。手上的照先后，在等的照回访的日子，候选照打算什么时候做 */
export function taskGroups(wb: Workbench, space: Space, now: Date): TaskGroup[] {
  const today = toDay(now);
  const held = (t: Task) => isPaused(wb.projects[t.projectId ?? ""]);
  const rest = Object.values(wb.tasks).filter((t) => t.spaceId === space.id && isLive(t) && !held(t));
  const state = (id: Task["state"]) => rest.filter((t) => t.state === id).sort(byPlan(today));
  const turn = turnOf(wb, space.id, today);
  const groups: TaskGroup[] = [
    { id: "open", name: "进行中", tasks: turn.filter((t) => !isFolded(wb, t, now)) },
    { id: "proposed", name: "提议", tasks: state("proposed") },
    { id: "waiting", name: "在等", tasks: rest.filter((t) => t.state === "waiting").sort((a, b) => a.wait!.until.localeCompare(b.wait!.until) || byAge(a, b)) },
    { id: "candidate", name: "候选", tasks: state("candidate") },
    { id: "folded", name: "已收起", tasks: turn.filter((t) => isFolded(wb, t, now)) },
    { id: "paused", name: "项目已暂停", tasks: orderedIn(wb, space.id).flatMap((id) => (isPaused(wb.projects[id]) ? tasksOf(wb, id).filter(isLive).sort(byPlan(today)) : [])) },
  ];
  return groups.filter((g) => g.tasks.length);
}
export const areasOf = (wb: Workbench, spaceId: string) => Object.values(wb.areas).filter((a) => a.spaceId === spaceId).sort(byAge);
export const spacesOf = (wb: Workbench) => Object.values(wb.spaces).sort((a, b) => a.pos - b.pos);

/** 没人点过头就作废的提议。早先存成了“放弃”，不该当成你放弃过的事 */
const unasked = (wb: Workbench, t: Task) => t.state === "declined" ||
  (t.state === "dropped" && !!t.done && !t.picked && !t.seen && !wb.entries.some((e) => e.on === t.id));

/** 已经结束的项目，和完成、放弃的任务，最近的在前。随项目一起结束的不单列 */
export function endedIn(wb: Workbench, spaceId: string): { id: string; name: string; note: string; at: string }[] {
  return [
    ...Object.values(wb.projects).filter((p) => p.spaceId === spaceId && isEnded(p)).map((p) => ({ id: p.id, name: p.name, note: `项目${stateOf(p.kind, p.state).name}`, at: p.since })),
    ...Object.values(wb.tasks)
      .filter((t) => t.spaceId === spaceId && (t.state === "done" || (t.state === "dropped" && !unasked(wb, t) && wb.projects[t.projectId ?? ""]?.since !== t.closedAt)))
      .map((t) => ({ id: t.id, name: t.say, note: `${(t.projectId && wb.projects[t.projectId]?.name) || "独立任务"}${t.state === "dropped" ? "，已放弃" : ""}`, at: t.closedAt! })),
  ].sort((a, b) => b.at.localeCompare(a.at));
}

/** 一个状态的说明：你改写过就用你的 */
export const meansOf = (wb: Workbench, kind: Kind, s: StateInfo) => wb.notes[`${kind}.${s.id}`] ?? s.means;

/** 现在这个状态是从哪天起的；维护中的说哪天来问 */
export function sinceOf(p: Project, now: Date): string {
  const review = reviewDay(p);
  return review ? `${dayText(review, now)}回访` : p.visits.at(-1)?.note ?? `${dayText(dayOf(p.since), now)}起`;
}

/** 状态之外，手上眼下有没有在动 */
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

/** 凭什么在前、日子、当初写的理由。日子已经说明了的，不说两遍 */
export function reasons(why: string, t: Task, now: Date): string {
  const day = deadline(t, now);
  return [day && (why === WHY.today || why === WHY.near) ? "" : why, day, t.why].filter(Boolean).join("。");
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
