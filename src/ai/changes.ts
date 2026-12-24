import { z } from "zod";
import { dayText, toDay } from "../domain/dates";
import { type Kind, KINDS, STATES, type StateInfo, isEnd } from "../domain/lifecycle";
import { linkName, webUrl } from "../domain/memo";
import { type Op, type Priority, type Project, type Space, type Workbench, PRIORITIES, apply, applyFor, goesLater, isEnded, isLive, memoriesOf, orderedIn, planOf, tasksOf, tellOn, turnOf, weight } from "../domain/model";

/** AI 能改什么：你在界面上能改的，它都能改。每一种都落到 model.ts 的一个操作上，规则由那边把关 */
const DO = [
  "add_task", "edit_task", "finish", "start", "decline", "defer", "drop_task", "wait", "arrived", "assign",
  "add_project", "edit_project", "add_link", "drop_link", "add_memo", "set_state", "keep", "reopen",
  "move_space", "lead", "add_area", "rename_area", "drop_area", "note",
  "remember", "edit_memory", "forget",
  "set_background", "note_state", "add_space", "rename_space", "space_up", "merge_space", "remove_space",
  "rearrange", "undo",
] as const;
/** 每个操作由哪一种来做。model.ts 加了操作，这里不补就编译不过：不许有人能改、AI 改不了的 */
export const COVERS = {
  task: "add_task", "edit-task": "edit_task", finish: "finish", accept: "start", decline: "decline", defer: "defer", "drop-task": "drop_task", wait: "wait", arrived: "arrived", assign: "assign",
  project: "add_project", "edit-project": "edit_project", "set-state": "set_state", keep: "keep", reopen: "reopen",
  "move-space": "move_space", lead: "lead", area: "add_area", "rename-area": "rename_area", "drop-area": "drop_area", note: "note",
  remember: "remember", "edit-memory": "edit_memory", forget: "forget",
  "set-background": "set_background", "note-state": "note_state", space: "add_space", "rename-space": "rename_space", "space-up": "space_up", "merge-space": "merge_space", "remove-space": "remove_space",
  undo: "undo",
} satisfies Record<Op["do"], (typeof DO)[number]>;
/** 一下子动整个空间的，和结束项目时会连带放弃任务的，只有一处也先给你看 */
export function isBig(wb: Workbench, spaceId: string, c: Change): boolean {
  if (c.do === "merge_space" || c.do === "remove_space") return true;
  if (c.do !== "set_state" || !wb.spaces[spaceId]) return false;
  try {
    const p = finder(wb, spaceId).project(c.id);
    return isEnd(whichState(p.kind, c.state).id) && tasksOf(wb, p.id).some(isLive);
  } catch (e) {
    // 没找到是哪个项目、哪个状态，照着做的时候会说
    if (e instanceof Unclear) return false;
    throw e;
  }
}
/** 空间和领域的名字，和界面上一样长 */
const MAX_NAME = 12;
/** 正看着的项目，说明全带上；别的每个最多这么长，加起来也有个头 */
const MEMO_SEEN = 1000;
const MEMOS_SEEN = 8000;
/** 对话时每个项目的说明带上多少。没带全的不许整段换掉，免得把没看到的弄丢 */
export function memosSeen(wb: Workbench, spaceId: string, about?: string): Map<string, string> {
  const at = about && (wb.projects[about]?.id ?? wb.tasks[about]?.projectId);
  const seen = new Map<string, string>();
  let left = MEMOS_SEEN;
  for (const id of new Set([...(at && wb.projects[at]?.spaceId === spaceId ? [at] : []), ...orderedIn(wb, spaceId)])) {
    const memo = wb.projects[id]?.memo;
    if (!memo) continue;
    const part = id === at ? memo : memo.slice(0, Math.min(MEMO_SEEN, left));
    left = Math.max(0, left - part.length);
    seen.set(id, part);
  }
  return seen;
}
/** 回答这句话时，AI 眼里的背景和说明各是什么。整段换掉以前拿它比：你中途改过的，不能被旧稿盖掉。会存下来，所以只放普通对象 */
export interface Seen { background?: string; memos: Record<string, string> }
export const seenOf = (wb: Workbench, spaceId: string, about?: string): Seen =>
  ({ background: wb.spaces[spaceId]?.background, memos: Object.fromEntries(memosSeen(wb, spaceId, about)) });
/** AI 自己改过以后，新的样子它也知道。改以前就没看全的，还是没看全 */
function learn(seen: Seen, spaceId: string, was: Workbench, now: Workbench): Seen {
  const [before, after] = [was.spaces[spaceId]?.background, now.spaces[spaceId]?.background];
  const memos = { ...seen.memos };
  for (const p of Object.values(now.projects)) {
    const old = was.projects[p.id]?.memo;
    if (p.memo && p.memo !== old && (!old || memos[p.id] === old)) memos[p.id] = p.memo;
  }
  return { background: !before || seen.background === before ? after : seen.background, memos };
}
const day = z.string().regex(/^\d{4}-\d{2}-\d{2}$/);

export const Change = z.object({
  do: z.enum(DO),
  id: z.string().optional().describe("改哪个项目、任务或记忆：方括号里的编号；同一批里刚新建的，写它的名字。rename_area、drop_area 写领域现在的名字；set_background、rename_space、space_up、merge_space、remove_space 写空间现在的名字，前三个不填就是当前空间"),
  project: z.string().optional().describe("add_task、assign：放进哪个项目。不填就是独立任务"),
  say: z.string().optional().describe("add_task、edit_task：任务，一件能做完的事，动词开头，不带句号，也不写“明天”这类日子"),
  done: z.string().optional().describe("add_task、edit_task：完成标准，看得见的结果"),
  later: z.boolean().optional().describe("add_task：true 放进候选；false 马上开始，手上别的照样进行，项目暂停着也会恢复。用户说了先放着或现在就做才填；不填就照规则：项目暂停着的放候选，手上没有在做的、优先级是 high 或 urgent 的、三天内到日子的直接开始。reopen 任务：true 恢复到候选"),
  priority: z.enum(["urgent", "high", "normal", "low", "none"]).optional().describe("add_task、edit_task、edit_project、lead：优先级。urgent 是急事，比如线上出了故障，马上开始，排在 high 前面。用户说了多要紧才填；none 去掉已有的"),
  then: z.string().optional().describe("add_task、edit_task：做完它以后接着做的那一件，写法和 say 一样。做完时会自己变成任务"),
  when: z.object({ text: z.string().describe("用户原话里的时间，如 周五前"), from: day, to: day }).optional().describe("add_task、edit_task：用户说了时间才填。text 照抄用户说的，from 和 to 自己算成日期"),
  owner: z.enum(["me", "ai"]).optional().describe("add_task、edit_task：执行者。用户说了交给 AI 做才填 ai，只是记一笔"),
  undated: z.boolean().optional().describe("edit_task：true 去掉原来的日期"),
  name: z.string().optional().describe("add_project、edit_project、add_area、add_space：名字；rename_area、rename_space：新名字；add_link：链接显示的名字，可以不填"),
  kind: z.enum(["app", "site", "tool", "ongoing", "other"]).optional().describe("add_project、edit_project、note_state：项目的类型。APP、网站、自用工具、一直做下去没有终点的（ongoing）；都不是就用 other"),
  area: z.string().optional().describe("add_project、edit_project：领域的名字，要已经有"),
  goal: z.string().optional().describe("edit_project：目标"),
  stop: z.string().optional().describe("edit_project：出现什么情况就停"),
  memo: z.string().optional().describe("项目的说明，写给用户自己看的背景、约定、别忘了的事。edit_project 是整段换掉，要把该留的原样写进来；add_memo 是加在后面。可以分行，行首“- ”成列表"),
  url: z.string().optional().describe("add_link、drop_link：网址，一次一个"),
  background: z.string().optional().describe("set_background：空间的背景，整段换掉，要把该留的原样写进来。最多 1000 字"),
  clear: z.array(z.enum(["goal", "stop", "area", "memo", "done", "then", "background"])).optional().describe("edit_project、edit_task、set_background：用户要去掉、清空哪几栏"),
  state: z.enum(["build", "iterate", "care", "paused", "completed", "dropped"]).optional().describe("set_state、note_state、add_project：项目的状态。build 开发，第一版还没出来；iterate 迭代，已经在用，还在加东西；care 维护，差不多了，没什么新功能；paused 暂停；completed 完结；dropped 终止。add_project 不填就从头开始"),
  on: z.string().optional().describe("wait：在等谁或等什么。add_task 也能填：这件已经做了，只等结果"),
  days: z.number().int().min(1).max(365).optional().describe("wait、add_task 填了 on 时：几天后回访，默认 7"),
  space: z.string().optional().describe("move_space：移到哪个空间；merge_space：并进哪个空间。写名字"),
  from: day.optional().describe("lead：从哪天起先做它，如“明天先做”就填明天的日期；现在就先做，不填"),
  text: z.string().max(200).optional().describe("remember、edit_memory：要记的一句话，单独看也看得懂；note_state：这个状态是什么样子，不填就换回原来的"),
});
export type Change = z.infer<typeof Change>;

export const GUIDE = `add_task 加任务；edit_task 改任务的说法、完成标准、优先级、日期、执行者，或做完以后接着做什么；finish 任务做完了；start 开始做一个候选或提议，可以和别的同时进行；decline 跳过一条提议；defer 把进行中的放回候选；drop_task 放弃任务；wait 任务在等别人；arrived 等到了；assign 把任务归入项目或改为独立任务；
add_project 新建项目；edit_project 改名、类型、领域、目标、停止条件、优先级、说明；add_link 给项目加一个链接（网站、仓库），网址已经有了就换它的名字；drop_link 删一个链接；add_memo 在说明后面加一段；set_state 换项目的状态，哪个都能直接换到哪个：暂停、恢复、结束、重新开始都是它。用户只说恢复，没说到哪个，就看情况选，看不出才问；写的和现在一样，就是照旧，过一阵再问。结束时没做完的任务会一起放弃，有这样的任务时只有一处也要放进 change_many，先给用户看；keep 过了日子的任务还在做；reopen 恢复一个已经结束的任务；
move_space 移到别的空间；lead 先做这件：排到所有事前面，做完、放回候选或又说了先做别的为止，id 填任务，或项目（指它的下一步）。用户说“先做 X”“X 优先级最高”“X 最要紧”都用它，说了“最高”再填 priority 为 high；add_area 新建领域；rename_area 给领域改名；drop_area 解散领域，项目还在；note 这句话是某个项目或任务的进展，但什么都不用改，只归到它名下；
remember 长期记住一句话；edit_memory 改一条记忆；forget 删一条记忆；
set_background 改空间的背景；note_state 改写某种类型的某个状态是什么样子；add_space 新建空间；rename_space 给空间改名；space_up 空间往前移一位；merge_space 把一个空间并进另一个；remove_space 删掉空间和里面的全部内容。最后两个只有一处也要放进 change_many，先给用户看；
rearrange 重新排今天的先后；undo 撤销上一步改动，只能单独用。`;

const squash = (s: string) => s.toLowerCase().replace(/\s+/g, "");
class Unclear extends Error {}
const need = <T>(x: T | undefined, what: string): T => {
  if (x === undefined || x === "") throw new Unclear(`缺少 ${what}`);
  return x;
};
/** 空的当没写。不然一个空名字会把原来的名字清掉 */
const tidy = (c: Change): Change => Object.fromEntries(Object.entries(c).map(([k, v]) => [k, typeof v === "string" ? v.trim() || undefined : v])) as Change;
/** 做成了，但和想的不完全一样：前面还有更急的、项目还停着。照实带上 */
const REST = /，((?:项目还暂停着|还没开始|项目已恢复|排在「|完成它不再|接下来等|[^，。]* 进入「).*)$/;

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
  /** 空间之间本来就隔着，只按用户说的名字找 */
  const space = (ref: string): Space => {
    const bare = ref.replace(/^\[|\]$/g, "");
    const s = wb.spaces[bare] ?? Object.values(wb.spaces).find((x) => squash(x.name) === squash(ref));
    if (!s) throw new Unclear(`没有叫「${ref}」的空间`);
    return s;
  };
  return {
    project: (ref: string | undefined) => must(project(need(ref, "项目")), ref!),
    task: (ref: string | undefined) => must(task(need(ref, "任务")), ref!),
    either: (ref: string | undefined) => must(project(need(ref, "id")) ?? task(ref!), ref!),
    memory: (ref: string | undefined) => {
      const bare = need(ref, "id").replace(/^\[|\]$/g, "");
      return must(memoriesOf(wb, spaceId).find((m) => m.id === bare || squash(m.text) === squash(bare)), ref!);
    },
    area: (name: string) => must(Object.values(wb.areas).find((a) => a.spaceId === spaceId && squash(a.name) === squash(name)), name),
    space,
  };
}

const level = (p: Change["priority"]): Priority | undefined => (p === "normal" ? "medium" : p === "none" ? undefined : p);
const named = (name: string | undefined) => {
  if (need(name, "name").length > MAX_NAME) throw new Unclear(`名字最多 ${MAX_NAME} 个字`);
  return name!;
};
/** 写代号写名字都认；写错了，说清有哪些 */
const whichState = (kind: Kind, ref: string | undefined): StateInfo => {
  const all = STATES[kind];
  const s = all.find((x) => x.id === ref || x.name === ref);
  if (!s) throw new Unclear(`没有「${need(ref, "state")}」这个状态，有的是：${all.map((x) => `${x.id}=${x.name}`).join("、")}`);
  return s;
};
/** 分行写的一段话，在清单里只占一行，太长只露开头 */
const flat = (s: string) => { const one = s.trim().replace(/\s*\n\s*/g, " "); return one.length > 120 ? `${one.slice(0, 120)}…（共 ${s.length} 个字）` : one; };
const WHO = { me: "我", ai: "AI" };
const cut = <T extends object>(x: T) => Object.fromEntries(Object.entries(x).filter(([, v]) => v !== undefined)) as T;

/** 一处改动：要做的操作，和给用户看的一句话 */
function read(wb: Workbench, spaceId: string, c: Change, seen: Seen, today: string): { op: Op; says: string } {
  const find = finder(wb, spaceId);
  const clear = new Set(c.clear);
  switch (c.do) {
    case "add_task": {
      const p = c.project ? find.project(c.project) : undefined;
      const say = need(c.say, "say");
      const priority = level(c.priority);
      const later = c.later ?? goesLater(wb, p?.id, { priority, when: c.when }, today);
      if (c.on) {
        const wait = { on: c.on, days: c.days ?? 7 };
        return { op: { do: "task", spaceId, projectId: p?.id, draft: cut({ say, done: c.done, when: c.when, priority, then: c.then, owner: c.owner }), wait }, says: `${p ? `${p.name}：` : ""}记下「${say}」` };
      }
      return {
        op: { do: "task", spaceId, projectId: p?.id, draft: cut({ say, done: c.done, when: c.when, priority, then: c.then, owner: c.owner }), later },
        says: `${p ? `${p.name}：` : ""}${later ? "加候选任务" : p ? "开始" : "加独立任务"}「${say}」${c.when ? `，${dayText(c.when.to)}${c.when.from === c.when.to ? "" : "前"}` : ""}${priority ? `，优先级${PRIORITIES[priority]}` : ""}${c.then ? `，做完接着「${c.then}」` : ""}${c.owner === "ai" ? "，执行者是 AI" : ""}`,
      };
    }
    case "edit_task": {
      const t = find.task(c.id);
      const patch = { ...(clear.has("done") && { done: undefined }), ...(clear.has("then") && { then: undefined }), ...cut({ say: c.say, done: c.done, then: c.then, owner: c.owner }), ...(c.priority && { priority: level(c.priority) }), ...((c.when || c.undated) && { when: c.when }) };
      if (!Object.keys(patch).length) throw new Unclear("没有说要改什么");
      return { op: { do: "edit-task", id: t.id, patch }, says: `任务「${t.say}」：${[c.say && `改为「${c.say}」`, c.done && `完成标准改为「${c.done}」`, c.priority && (level(c.priority) ? `优先级改为${PRIORITIES[level(c.priority)!]}` : "去掉优先级"), c.when ? `日期改为 ${dayText(c.when.to)}` : c.undated && "去掉日期", c.then ? `做完接着「${c.then}」` : clear.has("then") && "去掉做完以后", !c.done && clear.has("done") && "去掉完成标准", c.owner && `执行者改为${WHO[c.owner]}`].filter(Boolean).join("，")}` };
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
      const state = c.state && whichState(kind, c.state);
      return { op: { do: "project", spaceId, name, kind, areaId: c.area ? find.area(c.area).id : undefined, state: state?.id }, says: `新建项目「${name}」，类型「${KINDS[kind]}」${state ? `，状态「${state.name}」` : ""}` };
    }
    case "edit_project": {
      const p = find.project(c.id);
      if (c.url) throw new Unclear("网址用 add_link 加");
      if (c.memo && p.memo && seen.memos[p.id] !== p.memo)
        throw new Unclear(`「${p.name}」的说明 AI 没看全，或者刚被改过，整段换掉会丢内容。只是补充，可以加在后面；要改写，请打开这个项目再说一遍`);
      const gone = { ...(clear.has("goal") && { goal: undefined }), ...(clear.has("stop") && { stop: undefined }), ...(clear.has("area") && { areaId: undefined }), ...(clear.has("memo") && { memo: "" }) };
      const patch = { ...gone, ...cut({ name: c.name, goal: c.goal, stop: c.stop, kind: c.kind, memo: c.memo, areaId: c.area ? find.area(c.area).id : undefined }) } as Partial<Project>;
      if (c.priority) patch.priority = level(c.priority);
      const parts = [c.name && `改名为「${c.name}」`, c.kind && `类型改为「${KINDS[c.kind]}」`, c.area && `归入领域「${c.area}」`, c.goal && `目标改为「${c.goal}」`, c.stop && `停止条件改为「${c.stop}」`, c.priority && (level(c.priority) ? `优先级改为${PRIORITIES[level(c.priority)!]}` : "去掉优先级"), c.memo && `说明改为「${flat(c.memo)}」`,
        !c.goal && clear.has("goal") && "去掉目标", !c.stop && clear.has("stop") && "去掉停止条件", !c.area && clear.has("area") && "不归入领域", !c.memo && clear.has("memo") && "清空说明"].filter(Boolean);
      if (!parts.length) throw new Unclear("没有说要改什么");
      return { op: { do: "edit-project", id: p.id, patch }, says: `${p.name}：${parts.join("，")}` };
    }
    case "add_link": {
      const p = find.project(c.id);
      const url = webUrl(need(c.url, "url"));
      if (!url) throw new Unclear(`「${c.url}」不是网址`);
      const old = p.links?.find((l) => l.url === url);
      if (old && (!c.name || c.name === old.name)) throw new Unclear(`「${p.name}」已经有这个链接了`);
      const link = { url, name: c.name };
      return { op: { do: "edit-project", id: p.id, patch: { links: old ? p.links!.map((l) => (l === old ? link : l)) : [...(p.links ?? []), link] } }, says: `${p.name}：${old ? `链接 ${url} 改名为「${c.name}」` : `加链接 ${c.name ? `「${c.name}」` : ""}${url}`}` };
    }
    case "drop_link": {
      const p = find.project(c.id);
      const ref = need(c.url ?? c.name, "url");
      const old = p.links?.find((l) => l.url === webUrl(ref)) ?? p.links?.find((l) => squash(linkName(l)) === squash(ref));
      if (!old) throw new Unclear(`「${p.name}」没有「${ref}」这个链接`);
      return { op: { do: "edit-project", id: p.id, patch: { links: p.links!.filter((l) => l !== old) } }, says: `${p.name}：删链接 ${old.url}` };
    }
    case "add_memo": {
      const p = find.project(c.id);
      const memo = need(c.memo ?? c.text, "memo");
      return { op: { do: "edit-project", id: p.id, patch: { memo: [p.memo, memo].filter(Boolean).join("\n") } }, says: `${p.name}：说明加上「${flat(memo)}」` };
    }
    case "set_state": {
      const p = find.project(c.id);
      const { id: state, name } = whichState(p.kind, c.state);
      const left = isEnd(state) ? tasksOf(wb, p.id).filter(isLive).length : 0;
      return { op: { do: "set-state", id: p.id, state }, says: state === p.state ? `${p.name}：照旧「${name}」` : isEnd(state) || state === "paused" ? `${name} ${p.name}${left ? `，放弃剩下的 ${left} 个任务` : ""}` : `${p.name}：状态改为「${name}」` };
    }
    case "keep": { const t = find.task(c.id); return { op: { do: "keep", id: t.id }, says: `「${t.say}」还在做` }; }
    case "reopen": { const t = find.task(c.id); return { op: { do: "reopen", id: t.id, ...(c.later !== undefined && { to: c.later ? "candidate" as const : "open" as const }) }, says: c.later ? `「${t.say}」恢复到候选` : `重新开始「${t.say}」` }; }
    case "move_space": {
      const x = find.either(c.id);
      const to = find.space(need(c.space, "space"));
      return { op: { do: "move-space", id: x.id, spaceId: to.id }, says: `「${"say" in x ? x.say : x.name}」移到${to.name}` };
    }
    case "lead": {
      const x = find.either(c.id);
      return { op: { do: "lead", id: x.id, from: c.from, high: weight({ priority: level(c.priority) }) > 0 }, says: `先做「${"say" in x ? x.say : x.name}」` };
    }
    case "rename_area": { const a = find.area(need(c.id ?? c.area, "id")); const name = named(c.name); return { op: { do: "rename-area", id: a.id, name }, says: `领域「${a.name}」改名为「${name}」` }; }
    case "drop_area": { const a = find.area(need(c.id ?? c.area ?? c.name, "id")); return { op: { do: "drop-area", id: a.id }, says: `解散领域「${a.name}」，项目还在` }; }
    case "set_background": {
      const s = find.space(c.id ?? c.space ?? spaceId);
      const background = clear.has("background") ? "" : need(c.background ?? c.text, "background");
      if (background && s.background && s.id !== spaceId) throw new Unclear(`「${s.name}」已经写了背景，你在这里看不到，不能整段换掉。请用户到那个空间里说`);
      if (background && s.background && seen.background !== s.background) throw new Unclear(`「${s.name}」的背景刚被改过，整段换掉会丢内容。请再说一遍`);
      return { op: { do: "set-background", id: s.id, background }, says: background ? `「${s.name}」的背景改为「${flat(background)}」` : `清空「${s.name}」的背景` };
    }
    case "note_state": {
      const kind = need(c.kind, "kind");
      const { id: state, name } = whichState(kind, c.state);
      return { op: { do: "note-state", kind, state, text: c.text ?? "" }, says: c.text ? `${KINDS[kind]}的「${name}」改写为「${c.text}」` : `${KINDS[kind]}的「${name}」换回原来的说明` };
    }
    case "add_space": { const name = named(c.name); return { op: { do: "space", name }, says: `新建空间「${name}」` }; }
    case "rename_space": { const s = find.space(c.id ?? c.space ?? spaceId); const name = named(c.name); return { op: { do: "rename-space", id: s.id, name }, says: `空间「${s.name}」改名为「${name}」` }; }
    case "space_up": { const s = find.space(c.id ?? c.space ?? spaceId); return { op: { do: "space-up", id: s.id }, says: `空间「${s.name}」往前移一位` }; }
    case "merge_space": {
      const s = find.space(need(c.id, "id"));
      const to = find.space(need(c.space, "space"));
      return { op: { do: "merge-space", id: s.id, into: to.id }, says: `空间「${s.name}」合并到「${to.name}」` };
    }
    case "remove_space": { const s = find.space(need(c.id ?? c.space, "id")); return { op: { do: "remove-space", id: s.id }, says: `删除空间「${s.name}」` }; }
    // 不落到操作上，plan 里先接走了
    case "rearrange": case "undo": throw new Unclear("只能单独用");
    case "add_area": { const name = named(c.name); return { op: { do: "area", spaceId, name }, says: `新建领域「${name}」` }; }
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

export type Plan = { ok: true; wb: Workbench; tell: string; says: string[]; seen: Seen } | { ok: false; why: string };

/** 先在副本上照着做一遍：做得成，返回改好的副本；做不成，说明原因。原来的数据不动。seen 是 AI 答这句话时看到的，不给就当它看到的是现在的 */
export function plan(wb: Workbench, spaceId: string, entryId: string, changes: Change[], now: string, seen = seenOf(wb, spaceId, wb.entries.find((e) => e.id === entryId)?.about)): Plan {
  if (changes.some((c) => c.do === "undo")) return changes.length > 1 ? { ok: false, why: "undo 只能单独用" } : undoFor(wb, spaceId, entryId, now, seen);
  if (!wb.spaces[spaceId]) return { ok: false, why: GONE };
  let cur = wb;
  let again = false;
  const ops: Op[] = [];
  const says: string[] = [];
  try {
    for (const c of changes.flatMap(whole)) {
      if (!cur.spaces[spaceId]) return { ok: false, why: GONE };
      if (c.do === "rearrange") {
        if (turnOf(cur, spaceId, toDay(new Date(now))).length < 2) return { ok: false, why: "能动手的不到两件，没有先后可排" };
        if (!again) says.push("重新排今天的先后");
        again = true;
        continue;
      }
      const { op, says: line } = read(cur, spaceId, tidy(c), seen, toDay(new Date(now)));
      const r = applyFor(cur, entryId, [op], now);
      if (r.refused) return { ok: false, why: `${line}：${r.tell}` };
      ops.push(op);
      const rest = REST.exec(r.tell)?.[1];
      says.push(op.do === "lead" ? r.tell : op.do === "remove-space" ? r.tell.replace(/^已/, "") : rest ? `${line}，${rest}` : line);
      seen = learn(seen, spaceId, cur, r.wb);
      cur = r.wb;
    }
  } catch (e) {
    if (e instanceof Unclear) return { ok: false, why: e.message };
    throw e;
  }
  // 是 AI 替你改的，就写清楚改了什么，一行一处
  const tell = says.join("\n");
  const was = wb.entries.find((e) => e.id === entryId);
  const all = ops.length ? applyFor(wb, entryId, ops, now, tell) : { wb: tellOn(wb, entryId, [was?.undone ? "" : was?.tell, tell].filter(Boolean).join("\n")), tell };
  if ("refused" in all && all.refused) return { ok: false, why: all.tell };
  // 新建空间会跟着过去看；对话里建的，人还留在说话的地方
  const next = all.wb.spaces[wb.activeSpaceId] ? { ...all.wb, activeSpaceId: wb.activeSpaceId } : all.wb;
  return { ok: true, wb: again ? askAgain(next, spaceId, now) : next, tell: all.tell, says, seen };
}

const GONE = "说话的这个空间已经没有了，请用户到现在的空间里接着说";
/** 新建项目时一起说的目标、说明、网址：先建，再写上去 */
const whole = (c: Change): Change[] => {
  const { goal, stop, priority, memo, url } = c;
  if (c.do !== "add_project" || !(goal || stop || priority || memo || url)) return [c];
  return [
    { do: "add_project", name: c.name, kind: c.kind, area: c.area, state: c.state },
    ...(goal || stop || priority || memo ? [{ do: "edit_project" as const, id: c.name, goal, stop, priority, memo }] : []),
    ...(url ? [{ do: "add_link" as const, id: c.name, url }] : []),
  ];
};

/** 让首页再排一次：安排留着先用，排好才换 */
const askAgain = (wb: Workbench, spaceId: string, now: string): Workbench => {
  const plan = planOf(wb, spaceId, toDay(new Date(now))) ?? { day: "", at: "", picks: [], folded: wb.plans?.[spaceId]?.folded };
  return { ...wb, plans: { ...wb.plans, [spaceId]: { ...plan, again: now } } };
};

/** 替用户撤销上一步。别的空间里改的不碰，也不说出来 */
function undoFor(wb: Workbench, spaceId: string, entryId: string, now: string, seen: Seen): Plan {
  const last = wb.changes.at(-1);
  if (!last) return { ok: false, why: "没有可以撤销的改动" };
  if (last.entries.includes(entryId)) return { ok: false, why: "上一步就是这句话改的，请用户点“撤销”" };
  const where = last.before.map((b) => (b.table === "spaces" ? b.id : (b.was ?? wb[b.table][b.id])?.spaceId));
  const here = wb.entries.some((e) => last.entries.includes(e.id) && e.spaceId === spaceId);
  if (!here && where.some((id) => id && id !== spaceId)) return { ok: false, why: "上一步改的是别的空间，请用户到那边撤销，或者按 ⌘Z" };
  const r = apply(wb, { do: "undo" }, now);
  if (r.refused) return { ok: false, why: r.tell };
  const line = r.tell.replace(/^已/, "");
  return { ok: true, wb: tellOn(r.wb, entryId, line), tell: r.tell, says: [line], seen };
}
