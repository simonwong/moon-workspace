import { z } from "zod";
import { dayText } from "../domain/dates";
import { KINDS, LIFECYCLES, stageOf } from "../domain/lifecycle";
import { type Op, type Priority, type Project, type Workbench, PRIORITIES, applyFor, isEnded, isLive, memoriesOf, nextOf, tasksOf, weight } from "../domain/model";

/** AI 能改什么。每一种都落到 model.ts 的一个操作上，规则由那边把关 */
const DO = [
  "add_task", "edit_task", "finish", "start", "decline", "defer", "drop_task", "wait", "arrived", "assign",
  "add_project", "edit_project", "event", "set_stage", "pause", "resume", "keep", "end", "reopen",
  "move_space", "lead", "add_area", "note",
  "remember", "edit_memory", "forget",
] as const;
const day = z.string().regex(/^\d{4}-\d{2}-\d{2}$/);

export const Change = z.object({
  do: z.enum(DO),
  id: z.string().optional().describe("改哪个项目、任务或记忆：方括号里的编号；同一批里刚新建的，写它的名字"),
  project: z.string().optional().describe("add_task、assign：放进哪个项目。不填就是独立任务"),
  say: z.string().optional().describe("add_task、edit_task：任务，一件能做完的事，动词开头，不带句号，也不写“明天”这类日子"),
  done: z.string().optional().describe("add_task、edit_task：完成标准，看得见的结果"),
  later: z.boolean().optional().describe("add_task：true 放进候选；false 马上开始，手上别的照样进行；不填则手上没有在做的、或优先级是 high、urgent 才开始"),
  priority: z.enum(["urgent", "high", "normal", "low", "none"]).optional().describe("add_task、edit_task、edit_project、lead：优先级。urgent 是急事，比如线上出了故障，马上开始，排在 high 前面。用户说了多要紧才填；none 去掉已有的"),
  then: z.string().optional().describe("add_task、edit_task：做完它以后接着做的那一件，写法和 say 一样。做完时会自己变成任务"),
  when: z.object({ text: z.string().describe("用户原话里的时间，如 周五前"), from: day, to: day }).optional().describe("add_task、edit_task：用户说了时间才填。text 照抄用户说的，from 和 to 自己算成日期"),
  undated: z.boolean().optional().describe("edit_task：true 去掉原来的日期"),
  name: z.string().optional().describe("add_project、edit_project、add_area：名字"),
  kind: z.enum(["app", "site", "tool", "ongoing", "other"]).optional().describe("add_project、edit_project：项目的类型。APP、网站、自用工具、一直做下去没有终点的（ongoing）；都不是就用 other"),
  area: z.string().optional().describe("add_project、edit_project：领域的名字，要已经有"),
  goal: z.string().optional().describe("edit_project：目标"),
  stop: z.string().optional().describe("edit_project：出现什么情况就停"),
  event: z.string().optional().describe("event：只能用这个项目当前列出的事件代号"),
  stage: z.string().optional().describe("set_stage：阶段代号，只用来更正记错的阶段"),
  how: z.enum(["completed", "dropped"]).optional().describe("end：完结还是终止"),
  on: z.string().optional().describe("wait：在等谁或等什么"),
  days: z.number().int().min(1).max(365).optional().describe("wait：几天后回访，默认 7"),
  space: z.string().optional().describe("move_space：空间的名字"),
  from: day.optional().describe("lead：从哪天起先做它，如“明天先做”就填明天的日期；现在就先做，不填"),
  text: z.string().max(200).optional().describe("remember、edit_memory：要记的一句话，单独看也看得懂"),
});
export type Change = z.infer<typeof Change>;

export const GUIDE = `add_task 加任务；edit_task 改任务的说法、完成标准、优先级、日期，或做完以后接着做什么；finish 任务做完了；start 开始做一个候选或提议，可以和别的同时进行；decline 跳过一条提议；defer 把进行中的放回候选；drop_task 放弃任务；wait 任务在等别人；arrived 等到了；assign 把任务归入项目或改为独立任务；
add_project 新建项目；edit_project 改名、类型、领域、目标、停止条件、优先级；event 项目发生了一个阶段事件（如已提交审核），阶段会跟着走；set_stage 更正记错的阶段；pause 暂停；resume 恢复；keep 确认还在推进；end 结束项目；reopen 重新开始；
move_space 移到别的空间；lead 先做这件：排到所有事前面，做完、放回候选或又说了先做别的为止，id 填任务，或项目（指它的下一步）。用户说“先做 X”“X 优先级最高”“X 最要紧”都用它，说了“最高”再填 priority 为 high；add_area 新建领域；note 这句话是某个项目或任务的进展，但什么都不用改，只归到它名下；
remember 长期记住一句话；edit_memory 改一条记忆；forget 删一条记忆。`;

const squash = (s: string) => s.toLowerCase().replace(/\s+/g, "");
class Unclear extends Error {}
const need = <T>(x: T | undefined, what: string): T => {
  if (x === undefined || x === "") throw new Unclear(`缺少 ${what}`);
  return x;
};
/** 空的当没写。不然一个空名字会把原来的名字清掉 */
const tidy = (c: Change): Change => Object.fromEntries(Object.entries(c).map(([k, v]) => [k, typeof v === "string" ? v.trim() || undefined : v])) as Change;
/** 做成了，但和想的不完全一样：前面还有更急的、项目还停着。照实带上 */
const REST = /，((?:项目还暂停着|还没开始|项目已恢复|排在「|完成它不再带着).*)$/;

/** 只认这个空间里的东西，别的空间的编号给了也不认 */
function finder(wb: Workbench, spaceId: string) {
  const pick = <T extends { id: string; spaceId: string }>(all: Record<string, T>, ref: string, names: (x: T) => (string | undefined)[], alive: (x: T) => boolean): T | undefined => {
    const here = Object.values(all).filter((x) => x.spaceId === spaceId);
    const bare = ref.replace(/^\[|\]$/g, "");
    const named = here.filter((x) => names(x).some((n) => n && squash(n) === squash(ref)));
    return here.find((x) => x.id === bare) ?? named.find(alive) ?? named[0];
  };
  const project = (ref: string) => pick(wb.projects, ref, (p) => [p.name, ...(p.aliases ?? [])], (p) => !isEnded(p));
  const task = (ref: string) => pick(wb.tasks, ref, (t) => [t.say, ...(t.aliases ?? [])], isLive);
  const must = <T>(x: T | undefined, ref: string) => {
    if (!x) throw new Unclear(`当前空间里没有「${ref}」`);
    return x;
  };
  return {
    project: (ref: string | undefined) => must(project(need(ref, "项目")), ref!),
    task: (ref: string | undefined) => must(task(need(ref, "任务")), ref!),
    either: (ref: string | undefined) => must(project(need(ref, "id")) ?? task(ref!), ref!),
    memory: (ref: string | undefined) => {
      const bare = need(ref, "id").replace(/^\[|\]$/g, "");
      return must(memoriesOf(wb, spaceId).find((m) => m.id === bare || squash(m.text) === squash(bare)), ref!);
    },
    area: (name: string) => must(Object.values(wb.areas).find((a) => a.spaceId === spaceId && a.name === name)?.id, name),
  };
}

const level = (p: Change["priority"]): Priority | undefined => (p === "normal" ? "medium" : p === "none" ? undefined : p);
const cut = <T extends object>(x: T) => Object.fromEntries(Object.entries(x).filter(([, v]) => v !== undefined)) as T;

/** 一处改动：要做的操作，和给用户看的一句话 */
function read(wb: Workbench, spaceId: string, c: Change): { op: Op; says: string } {
  const find = finder(wb, spaceId);
  switch (c.do) {
    case "add_task": {
      const p = c.project ? find.project(c.project) : undefined;
      const say = need(c.say, "say");
      const priority = level(c.priority);
      const later = c.later ?? (!!p && !!nextOf(wb, p.id) && weight({ priority }) < 1);
      return {
        op: { do: "task", spaceId, projectId: p?.id, draft: cut({ say, done: c.done, when: c.when, priority, then: c.then }), later },
        says: `${p ? `${p.name}：` : ""}${later ? "加候选任务" : p ? "开始" : "加独立任务"}「${say}」${c.when ? `，${dayText(c.when.to)}${c.when.from === c.when.to ? "" : "前"}` : ""}${priority ? `，优先级${PRIORITIES[priority]}` : ""}${c.then ? `，做完接着「${c.then}」` : ""}`,
      };
    }
    case "edit_task": {
      const t = find.task(c.id);
      const patch = { ...cut({ say: c.say, done: c.done, then: c.then }), ...(c.priority && { priority: level(c.priority) }), ...((c.when || c.undated) && { when: c.when }) };
      if (!Object.keys(patch).length) throw new Unclear("没有说要改什么");
      return { op: { do: "edit-task", id: t.id, patch }, says: `任务「${t.say}」：${[c.say && `改为「${c.say}」`, c.done && `完成标准改为「${c.done}」`, c.priority && (level(c.priority) ? `优先级改为${PRIORITIES[level(c.priority)!]}` : "去掉优先级"), c.when ? `日期改为 ${dayText(c.when.to)}` : c.undated && "去掉日期", c.then && `做完接着「${c.then}」`].filter(Boolean).join("，")}` };
    }
    case "finish": { const t = find.task(c.id); return { op: { do: "finish", id: t.id }, says: `完成「${t.say}」` }; }
    case "start": {
      const t = find.task(c.id);
      return { op: { do: "accept", id: t.id }, says: `${t.projectId ? `${wb.projects[t.projectId]!.name}：` : ""}开始「${t.say}」` };
    }
    case "decline": { const t = find.task(c.id); return { op: { do: "decline", id: t.id }, says: `跳过提议「${t.say}」` }; }
    case "defer": { const t = find.task(c.id); return { op: { do: "defer", id: t.id }, says: `「${t.say}」放回候选` }; }
    case "drop_task": { const t = find.task(c.id); return { op: { do: "drop-task", id: t.id }, says: `放弃「${t.say}」` }; }
    case "wait": {
      const t = find.task(c.id);
      const on = need(c.on, "on");
      const days = c.days ?? 7;
      return { op: { do: "wait", id: t.id, on, days }, says: `「${t.say}」等待${on}，${days} 天后回访` };
    }
    case "arrived": { const t = find.task(c.id); return { op: { do: "arrived", id: t.id }, says: `「${t.say}」等到了，可以继续` }; }
    case "assign": {
      const t = find.task(c.id);
      const p = c.project ? find.project(c.project) : undefined;
      return { op: { do: "assign", id: t.id, projectId: p?.id }, says: p ? `「${t.say}」归入 ${p.name}` : `「${t.say}」改为独立任务` };
    }
    case "add_project": {
      const name = need(c.name, "name");
      const kind = need(c.kind, "kind");
      return { op: { do: "project", spaceId, name, kind, areaId: c.area ? find.area(c.area) : undefined }, says: `新建项目「${name}」，类型「${KINDS[kind]}」` };
    }
    case "edit_project": {
      const p = find.project(c.id);
      const patch = cut({ name: c.name, goal: c.goal, stop: c.stop, kind: c.kind, areaId: c.area ? find.area(c.area) : undefined }) as Partial<Project>;
      if (c.priority) patch.priority = level(c.priority);
      const parts = [c.name && `改名为「${c.name}」`, c.kind && `类型改为「${KINDS[c.kind]}」`, c.area && `归入领域「${c.area}」`, c.goal && `目标改为「${c.goal}」`, c.stop && `停止条件改为「${c.stop}」`, c.priority && (level(c.priority) ? `优先级改为${PRIORITIES[level(c.priority)!]}` : "去掉优先级")].filter(Boolean);
      if (!parts.length) throw new Unclear("没有说要改什么");
      return { op: { do: "edit-project", id: p.id, patch }, says: `${p.name}：${parts.join("，")}` };
    }
    case "event": {
      const p = find.project(c.id);
      const m = stageOf(p.kind, p.stage).moves.find((x) => x.on === c.event);
      if (!m) throw new Unclear(`「${p.name}」现在没有「${c.event}」这个事件，能用的是：${stageOf(p.kind, p.stage).moves.map((x) => x.on).join("、") || "无"}`);
      const to = stageOf(p.kind, m.to).name;
      return { op: { do: "happen", id: p.id, on: m.on }, says: `${p.name}：${m.label}，${stageOf(p.kind, m.to).end ? `项目${to}` : `进入「${to}」`}` };
    }
    case "set_stage": {
      const p = find.project(c.id);
      const s = LIFECYCLES[p.kind].find((x) => x.id === c.stage);
      if (!s) throw new Unclear(`没有「${c.stage}」这个阶段`);
      return { op: { do: "set-stage", id: p.id, stage: s.id }, says: `${p.name}：阶段更正为「${s.name}」` };
    }
    case "pause": { const p = find.project(c.id); return { op: { do: "pause", id: p.id }, says: `暂停 ${p.name}` }; }
    case "resume": { const p = find.project(c.id); return { op: { do: "resume", id: p.id }, says: `恢复 ${p.name}` }; }
    case "keep": { const x = find.either(c.id); return { op: { do: "keep", id: x.id }, says: `确认「${"say" in x ? x.say : x.name}」还在推进` }; }
    case "end": {
      const p = find.project(c.id);
      const how = need(c.how, "how");
      const left = tasksOf(wb, p.id).filter(isLive).length;
      return { op: { do: "end", id: p.id, how }, says: `${how === "completed" ? "完结" : "终止"} ${p.name}${left ? `，放弃剩下的 ${left} 个任务` : ""}` };
    }
    case "reopen": { const x = find.either(c.id); return { op: { do: "reopen", id: x.id }, says: `重新开始「${"say" in x ? x.say : x.name}」` }; }
    case "move_space": {
      const x = find.either(c.id);
      const to = Object.values(wb.spaces).find((s) => s.name === need(c.space, "space"));
      if (!to) throw new Unclear(`没有叫「${c.space}」的空间`);
      return { op: { do: "move-space", id: x.id, spaceId: to.id }, says: `「${"say" in x ? x.say : x.name}」移到${to.name}` };
    }
    case "lead": {
      const x = find.either(c.id);
      return { op: { do: "lead", id: x.id, from: c.from, high: weight({ priority: level(c.priority) }) > 0 }, says: `先做「${"say" in x ? x.say : x.name}」` };
    }
    case "add_area": { const name = need(c.name, "name"); return { op: { do: "area", spaceId, name }, says: `新建领域「${name}」` }; }
    case "note": { const x = find.either(c.id); return { op: { do: "note", on: x.id, text: "" }, says: `记到「${"say" in x ? x.say : x.name}」` }; }
    case "remember": { const text = need(c.text, "text"); return { op: { do: "remember", spaceId, text }, says: `记住「${text}」` }; }
    case "edit_memory": {
      const m = find.memory(c.id);
      const text = need(c.text, "text");
      return { op: { do: "edit-memory", id: m.id, text }, says: `记忆「${m.text}」改为「${text}」` };
    }
    case "forget": { const m = find.memory(c.id); return { op: { do: "forget", id: m.id }, says: `忘掉「${m.text}」` }; }
  }
}

export type Plan = { ok: true; wb: Workbench; tell: string; says: string[] } | { ok: false; why: string };

/** 先在副本上照着做一遍：做得成，返回改好的副本；做不成，说明原因。原来的数据不动 */
export function plan(wb: Workbench, spaceId: string, entryId: string, changes: Change[], now: string): Plan {
  let cur = wb;
  const ops: Op[] = [];
  const says: string[] = [];
  try {
    for (const c of changes) {
      const { op, says: line } = read(cur, spaceId, tidy(c));
      const r = applyFor(cur, entryId, [op], now);
      if (r.refused) return { ok: false, why: `${line}：${r.tell}` };
      ops.push(op);
      const rest = REST.exec(r.tell)?.[1];
      says.push(op.do === "lead" ? r.tell : rest ? `${line}，${rest}` : line);
      cur = r.wb;
    }
  } catch (e) {
    if (e instanceof Unclear) return { ok: false, why: e.message };
    throw e;
  }
  // 是 AI 替你改的，就写清楚改了什么，一行一处
  const all = applyFor(wb, entryId, ops, now, says.join("\n"));
  return all.refused ? { ok: false, why: all.tell } : { ok: true, wb: all.wb, tell: all.tell, says };
}
