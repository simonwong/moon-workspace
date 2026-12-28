import { z } from "zod";
import { toDay } from "../domain/dates";
import { linkName } from "../domain/memo";
import { type Project, type Task, type Workbench, byPlan, isEnded, isLive, memoriesOf, orderedIn, turnOf } from "../domain/model";
import { spacesOf } from "../domain/view";

const TASKS = ["open", "candidate", "waiting", "proposed", "done", "dropped"];
const PROJECTS = ["build", "iterate", "care", "paused", "completed", "dropped"];
/** 照 docs/api.md 的“查”：list 列出来，get 看全文。现在给 MCP 用，参数的说明在 internal/outside/server.go，两处要一起改 */
const List = z.strictObject({
  type: z.enum(["space", "area", "project", "task", "memory"]),
  space_id: z.string().optional(),
  area_id: z.string().optional(),
  project_id: z.string().optional(),
  state: z.array(z.string()).optional(),
  query: z.string().optional(),
});
const Get = z.strictObject({ ids: z.array(z.string()).min(1).max(10) });
const MOST = 50;

export type Answer = { ok: true; body: unknown } | { ok: false; why: string };
const no = (why: string): Answer => ({ ok: false, why });
/** 没写的栏不带 */
const cut = (x: Record<string, unknown>) => Object.fromEntries(Object.entries(x).filter(([, v]) => v !== undefined && v !== ""));

const taskShort = (t: Task) => cut({
  id: t.id, title: t.say, state: t.state === "declined" ? "dropped" : t.state, project_id: t.projectId, space_id: t.spaceId,
  priority: t.priority, due: t.when, wait_for: t.wait?.on, wait_until: t.wait?.until,
});
const taskFull = (t: Task) => cut({ ...taskShort(t), done_when: t.done, then: t.then, first_from: t.first && toDay(new Date(t.first)), owner: t.owner });
const projectShort = (p: Project) => cut({ id: p.id, name: p.name, kind: p.kind, state: p.state, space_id: p.spaceId, area_id: p.areaId, priority: p.priority });
const projectFull = (p: Project) => cut({ ...projectShort(p), goal: p.goal, stop_when: p.stop, memo: p.memo, links: p.links?.map((l) => ({ url: l.url, name: linkName(l) })) });

/** 能动手的照应用排的先后，再是别的没结束的，要紧的在前，最后是结束了的，新的在前 */
function tasksIn(wb: Workbench, spaceId: string, now: Date): Task[] {
  const today = toDay(now);
  const turn = turnOf(wb, spaceId, today);
  const first = new Set(turn);
  const rest = Object.values(wb.tasks).filter((t) => t.spaceId === spaceId && !first.has(t));
  return [...turn, ...rest.filter(isLive).sort(byPlan(today)), ...rest.filter((t) => !isLive(t)).sort((a, b) => (b.closedAt ?? "").localeCompare(a.closedAt ?? ""))];
}
function projectsIn(wb: Workbench, spaceId: string): Project[] {
  return [...orderedIn(wb, spaceId).flatMap((id) => wb.projects[id] ?? []), ...Object.values(wb.projects).filter((p) => p.spaceId === spaceId && isEnded(p)).sort((a, b) => b.since.localeCompare(a.since))];
}

export function look(wb: Workbench, tool: string, args: string, now: Date): Answer {
  let raw: unknown;
  try { raw = JSON.parse(args); } catch { return no("参数不是 JSON"); }
  if (tool === "get") {
    const q = Get.safeParse(raw);
    if (!q.success) return no(z.prettifyError(q.error));
    return { ok: true, body: { items: q.data.ids.map((id) => full(wb, id) ?? { id, why: "没有这个编号" }) } };
  }
  if (tool !== "list") return no(`没有 ${tool} 这个工具`);
  const q = List.safeParse(raw);
  if (!q.success) return no(z.prettifyError(q.error));
  const { type, space_id, area_id, project_id, query } = q.data;
  const state = q.data.state?.length ? q.data.state : undefined;
  // 用不上的条件不能悄悄不管，不然 AI 会把全部当成筛过的
  const known = type === "task" ? TASKS : type === "project" ? PROJECTS : [];
  const idle = [state && !known.length && "state", area_id && !known.length && "area_id", project_id && type !== "task" && "project_id"].filter(Boolean);
  if (idle.length) return no(`列 ${type} 时不能写 ${idle.join("、")}`);
  const odd = state?.filter((s) => !known.includes(s));
  if (odd?.length) return no(`${type} 没有 ${odd.join("、")} 这个状态，有的是：${known.join("、")}`);
  const from = spacesOf(wb).filter((s) => !space_id || s.id === space_id);
  if (!from.length) return no(`没有 ${space_id} 这个空间`);
  const has = (name: string) => !query || name.toLowerCase().includes(query.trim().toLowerCase());
  const items = from.flatMap((s): Record<string, unknown>[] => {
    switch (type) {
      case "space": return has(s.name) ? [{ id: s.id, name: s.name }] : [];
      case "area": return Object.values(wb.areas).filter((a) => a.spaceId === s.id && has(a.name)).map((a) => ({ id: a.id, name: a.name, space_id: s.id }));
      case "memory": return memoriesOf(wb, s.id).filter((m) => has(m.text)).map((m) => ({ id: m.id, text: m.text, space_id: s.id }));
      case "project": return projectsIn(wb, s.id).filter((p) => (state ? state.includes(p.state) : !isEnded(p)) && (!area_id || p.areaId === area_id) && has(p.name)).map(projectShort);
      case "task": return tasksIn(wb, s.id, now)
        .filter((t) => (state ? state.includes(t.state === "declined" ? "dropped" : t.state) : isLive(t)) && (!project_id || t.projectId === project_id) && (!area_id || wb.projects[t.projectId ?? ""]?.areaId === area_id) && has(t.say))
        .map(taskShort);
    }
  });
  return { ok: true, body: { total: items.length, items: items.slice(0, MOST) } };
}

function full(wb: Workbench, id: string): Record<string, unknown> | undefined {
  const s = wb.spaces[id];
  if (s?.id) return cut({ type: "space", id, name: s.name, background: s.background });
  const p = wb.projects[id], t = wb.tasks[id], a = wb.areas[id], m = wb.memories[id];
  const x = p ?? t ?? a ?? m;
  // 编号写成 constructor 这类，找到的不是一行数据
  if (!x?.id) return undefined;
  if (p) return { type: "project", ...projectFull(p) };
  if (t) return { type: "task", ...taskFull(t) };
  if (a) return { type: "area", id, name: a.name, space_id: a.spaceId };
  return { type: "memory", id, text: m!.text, space_id: m!.spaceId };
}
