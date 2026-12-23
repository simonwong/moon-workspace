import type { Kind } from "./lifecycle";
import { LIFECYCLES, firstStage, stageOf } from "./lifecycle";
import type { When } from "./dates";
import { type Entry, type Project, type Task, type Workbench, empty } from "./model";
import { FACTS, GROUPS, type Known } from "./facts";

/** 第 1 到 3 版：所有东西都是一种条目。只列迁移要读的字段 */
export interface OldThing {
  id: string; spaceId: string; name: string; say: string;
  log: { at: string; text: string }[];
  facts: {
    rank?: number; rhythm?: "once" | "ongoing" | "watch"; stage?: string; step?: string; kind?: Kind;
    steps?: { name: string; say: string; wait?: unknown }[];
    since?: string; when?: When; aliases?: string[]; stoppedAt?: string; doneAt?: string;
    [key: string]: unknown;
  };
}
export interface OldBench {
  version: number; activeSpaceId: string;
  spaces: { id: string; name: string; max: number; foldAfterDays: number | null; advice: boolean }[];
  things: OldThing[];
}

/** 旧的步骤名对应哪个阶段；不在表里的都是动手做，算第一个阶段 */
const STAGE: Record<string, string> = { 等审核: "review", 看反馈: "live", 等收录: "index", 用一阵: "trial" };

/**
 * 拆成项目和任务。有类型、有几步、或长期做的是项目，其余是独立任务。
 * 原话逐条搬过来，时间和文字不变；系统写的建议和理由不搬。
 */
export function migrate(old: OldBench): Workbench {
  const wb: Workbench = empty();
  const id = () => `x${++wb.seq}`;
  const spaceIds = new Map<string, string>();
  old.spaces.forEach((s, pos) => {
    const i = id();
    spaceIds.set(s.id, i);
    // 第 1 版首页默认 5 件，后来你定了 3 件；自己改过的不动
    const max = old.version === 1 && s.advice && s.max === 5 ? 3 : s.max;
    wb.spaces[i] = { id: i, name: s.name, pos, max, foldAfterDays: s.foldAfterDays, advice: s.advice, order: [] };
  });
  wb.activeSpaceId = spaceIds.get(old.activeSpaceId) ?? spaceIds.values().next().value!;

  const made = new Map<string, string>();
  for (const t of old.things) {
    const f = t.facts;
    const spaceId = spaceIds.get(t.spaceId) ?? wb.activeSpaceId;
    const known = FACTS[t.id];
    const at = t.log[0]?.at ?? new Date(0).toISOString();
    const last = t.log.at(-1)?.at ?? at;
    const steady = f.rhythm === "ongoing" || f.rhythm === "watch";
    const step = f.steps?.[0];
    const i = id();
    made.set(t.id, i);
    if (known || f.kind || steady || (f.steps?.length ?? 0) > 1) {
      const kind: Kind = known?.kind ?? (f.rhythm === "ongoing" ? "ongoing" : (f.kind ?? (steady ? "ongoing" : "tool")));
      const named = step?.wait ? STAGE[step.name] : undefined;
      const stage = f.doneAt ? "completed"
        // 说过“提交了”的，旧数据停在等审核，照旧数据
        : known ? (named && known.stage === firstStage(kind) && LIFECYCLES[kind].some((s) => s.id === named) ? named : known.stage)
        : f.rhythm === "watch" ? "care"
        : named && LIFECYCLES[kind].some((s) => s.id === named) ? named : firstStage(kind);
      const since = f.since ?? f.doneAt ?? last;
      const p: Project = {
        id: i, spaceId, name: known?.name ?? t.name, kind, stage, since, visits: [{ stage, at: since }],
        aliases: [...(known && known.name !== t.name ? [t.name] : []), ...(f.aliases ?? [])],
        // 仓库里查得到还在动的，不照旧数据算停着；你自己点过“先放下”的照旧
        paused: f.stoppedAt || (f.stage === "paused" && !known) ? true : undefined,
      };
      wb.projects[i] = p;
      const doing = step && !step.wait ? { say: step.say || step.name, aliases: [step.name] } : f.step ? { say: `继续做 ${f.step}`, aliases: [f.step, ...(f.aliases ?? [])] } : null;
      const untouched = t.log.length < 2;
      if (doing && !stageOf(kind, stage).end && !(known && untouched)) {
        const n = id();
        wb.tasks[n] = { id: n, spaceId, projectId: i, ...doing, owner: "me", state: "open", at: last };
      }
      if (known && !stageOf(kind, stage).end) addFacts(wb, p, known, id);
    } else {
      const state = f.doneAt ? "done" : f.stoppedAt || f.stage === "idea" ? "candidate" : "open";
      const task: Task = { id: i, spaceId, say: step?.say || t.say, owner: "me", state, when: f.when, aliases: [t.name, ...(f.aliases ?? [])], at: last, closedAt: f.doneAt };
      wb.tasks[i] = task;
    }
    for (const e of t.log) wb.entries.push({ id: id(), at: e.at, text: e.text, on: i } satisfies Entry);
  }
  wb.entries.sort((a, b) => a.at.localeCompare(b.at));

  for (const s of old.spaces) {
    const mine = old.things.filter((t) => t.spaceId === s.id);
    const ranked = mine.filter((t) => t.facts.rank !== undefined).sort((a, b) => a.facts.rank! - b.facts.rank!);
    const facts = Object.keys(FACTS).flatMap((k) => mine.find((t) => t.id === k && !ranked.includes(t)) ?? []);
    wb.spaces[spaceIds.get(s.id)!]!.order = [...ranked, ...facts].map((t) => made.get(t.id)!);
  }
  for (const [name, members] of Object.entries(GROUPS)) {
    const mine = members.flatMap((k) => wb.projects[made.get(k) ?? ""] ?? []);
    if (!mine[0]) continue;
    const a = id();
    wb.areas[a] = { id: a, spaceId: mine[0].spaceId, name };
    for (const p of mine) if (p.spaceId === mine[0].spaceId) p.areaId = a;
  }
  return wb;
}

/** 三个真实项目：补上从仓库核实过的历史。你已经动过的，下一步不改，核实到的只放进候选 */
function addFacts(wb: Workbench, p: Project, k: Known, id: () => string) {
  const noon = (day: string) => new Date(`${day}T12:00:00`).toISOString();
  const add = (t: Partial<Task> & Pick<Task, "say" | "state" | "at">) => {
    const i = id();
    wb.tasks[i] = { id: i, spaceId: p.spaceId, projectId: p.id, owner: "me", ...t };
  };
  const moved = p.stage !== k.stage;
  const busy = moved || Object.values(wb.tasks).some((t) => t.projectId === p.id && t.state === "open");
  p.goal = "先做到稳定";
  p.commits = k.commits;
  p.visits = [...k.visits.map((v) => ({ ...v, at: noon(v.at) })), ...(moved ? [{ stage: p.stage, at: p.since }] : [])];
  for (const d of k.done) add({ say: d.say, done: d.done, state: "done", at: noon(d.at), closedAt: noon(d.closed) });
  add({ ...k.next, state: busy ? "candidate" : "open", at: noon(k.until) });
  for (const c of k.candidates) add({ ...c, state: "candidate", at: noon(k.until) });
  for (const text of k.said ?? []) wb.entries.push({ id: id(), at: noon(k.until), text, on: p.id });
}
