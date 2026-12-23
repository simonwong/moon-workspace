import { parseWhen, toDay } from "./dates";
import { type Kind, type Move, stageOf } from "./lifecycle";
import { type Op, type Project, type Task, type Workbench, isEnded, isLive, underwayOf } from "./model";

/** 听懂一句话，变成一个操作。只认几种固定说法，听不懂就原样记下来 */
export interface Heard {
  op: Op;
  /** 只是记了一笔时，可以改成一个任务 */
  asTask?: Op;
}

export function listen(wb: Workbench, raw: string, now: Date, about?: string): Heard {
  const text = raw.trim();
  if (!about) {
    const name = /^(?:新建|加|建)(?:一?个)?\s*[「“"]?(.{1,12}?)[」”"]?\s*空间[。！]?$/.exec(text)?.[1];
    if (name) return { op: { do: "space", name, text } };
  }
  const hit = about ? { id: about, word: "" } : findMention(wb, text);
  const p = hit && wb.projects[hit.id];
  const t = hit && wb.tasks[hit.id];
  if (p) return onProject(wb, p, hit.word, text, now, !!about);
  if (t) return onTask(wb, t, hit.word, text);
  const id = finished(wb, text, Object.values(wb.tasks).filter((x) => x.spaceId === wb.activeSpaceId));
  if (id) return { op: { do: "finish", id, text } };
  return { op: capture(wb, text, now) };
}

const squash = (s: string) => s.toLowerCase().replace(/\s+/g, "");
const flat = (s: string) => squash(s).replace(/[。！!~]+$/, "");

export function findMention(wb: Workbench, text: string): { id: string; word: string } | null {
  const hay = squash(text);
  let best: { id: string; word: string; here: boolean } | null = null;
  const offer = (id: string, spaceId: string, words: (string | undefined)[]) => {
    for (const w of words) {
      if (!w || !hay.includes(squash(w))) continue;
      const here = spaceId === wb.activeSpaceId;
      const longer = !best || squash(w).length > squash(best.word).length;
      if (longer || (squash(w).length === squash(best!.word).length && here && !best!.here)) best = { id, word: w, here };
    }
  };
  for (const p of Object.values(wb.projects)) if (!isEnded(p)) offer(p.id, p.spaceId, [p.name, ...(p.aliases ?? []), stageOf(p.kind, p.stage).waits?.about]);
  for (const t of Object.values(wb.tasks)) if (isLive(t)) offer(t.id, t.spaceId, [t.say, ...(t.aliases ?? [])]);
  return best;
}

const NOT_YET = /还没|没有|准备|打算|快要|想要?|什么时候|能不能|[？?]$/;
const DONE = /^(?:已经|都|终于|全部|也)*(?:做完|搞定|完成|弄完|弄好|处理好|换完|换掉|写完)了?$/;
const STOP = /^(?:就|先|都)*(?:停|停了|停掉|停一停|暂停|放下|放一放)(?:吧|了)?$/;
const END = /^(?:就|都)*(?:不做|不做了|不搞了|终止|放弃)(?:吧|了)?$/;
const WAIT = /^(?:先|在)*等(?!级)(.{1,16}?)(?:的?(?:回复|结果|反馈|确认))?$/;

/** 去掉提到的名字和虚词，剩下的正好是“做完了”“先停”才算数；“初始化完成了”只是进展 */
function core(text: string, names: (string | undefined)[]): string {
  let left = squash(text).replace(/[，,。！!、~]/g, "");
  for (const n of names.filter((x) => x).map((x) => squash(x!)).sort((a, b) => b.length - a.length)) left = left.replace(n, "");
  return left.replace(/^(?:的|把|这个|这件事?|那个|项目|任务)+/, "");
}

/** “归档命令写完了”：说的是哪件手上的任务。恰好对上一件才算 */
function finished(wb: Workbench, text: string, among: Task[], names: string[] = []): string | undefined {
  if (NOT_YET.test(flat(text))) return undefined;
  const what = /^(.+?)(?:已经|都|终于|全部|也)*(?:做完|搞定|完成|弄完|弄好|处理好|换完|写完|改完|填好)了?$/.exec(core(text, names))?.[1];
  if (!what || what.length < 2) return undefined;
  const hit = among.filter((t) => t.state === "open" && squash(t.say).includes(what.replace(/^(?:做|写|换|改|填)完?/, "")));
  return hit.length === 1 ? hit[0]!.id : undefined;
}

const heardMove = (p: Project, text: string): Move | undefined => {
  if (NOT_YET.test(flat(text))) return undefined;
  const moves = stageOf(p.kind, p.stage).moves;
  // 否定的说法更长，先认长的
  return moves
    .flatMap((m) => (m.said ?? []).filter((w) => flat(text).includes(w)).map((w) => ({ m, n: w.length })))
    .sort((a, b) => b.n - a.n)[0]?.m;
};

function onProject(wb: Workbench, p: Project, word: string, text: string, now: Date, direct: boolean): Heard {
  const underway = underwayOf(wb, p.id, toDay(now));
  const left = core(text, [word, p.name]);
  if (p.paused && /^(?:重新|继续)?(?:恢复|开始|继续|捡起来)(?:做|了)*$/.test(left)) return { op: { do: "resume", id: p.id, text } };
  const m = heardMove(p, text);
  if (m) return { op: { do: "happen", id: p.id, on: m.on, text } };
  // 手上不止一件时，只说“做完了”分不清是哪件，就只记录
  const done = DONE.test(left) ? (underway.length === 1 ? underway[0]!.id : undefined) : finished(wb, text, underway, [word, p.name]);
  if (done) return { op: { do: "finish", id: done, text } };
  if (DONE.test(left) && underway.length > 1) return { op: { do: "note", on: p.id, text, hint: `手上有 ${underway.length} 件在做，说出是哪件才算完成` } };
  if (STOP.test(left)) return { op: { do: "pause", id: p.id, text } };
  if (END.test(left)) return { op: { do: "end", id: p.id, how: "dropped", text } };

  const into = /(?:移到|放到|归到|归入|挪到)\s*[「“]?(.+?)[」”]?(?:空间|领域)?(?:里|去)?[。！]?$/.exec(text)?.[1];
  const area = into && Object.values(wb.areas).find((a) => a.spaceId === p.spaceId && a.name === into);
  if (area) return { op: { do: "edit-project", id: p.id, patch: { areaId: area.id }, text } };
  const space = into && Object.values(wb.spaces).find((s) => s.name === into && s.id !== p.spaceId);
  if (space) return { op: { do: "move-space", id: p.id, spaceId: space.id, text } };

  const step = /(?:接下来|下一步)(?:要|想|先|该|是)?(?:做|搞)?\s*(.+?)[。！]?$/.exec(text)?.[1];
  const task = (say: string, later?: boolean): Op => ({ do: "task", spaceId: p.spaceId, projectId: p.id, draft: timed(say, now), text, later });
  if (step && !/什么|啥|[？?]$/.test(step)) return { op: task(step, false) };
  // 正问着下一步，直接说的就是下一步
  if (direct && !underway.length && !p.paused && !stageOf(p.kind, p.stage).waits) return { op: task(text) };
  return { op: { do: "note", on: p.id, text }, asTask: task(text) };
}

function onTask(wb: Workbench, t: Task, word: string, text: string): Heard {
  const p = t.projectId ? wb.projects[t.projectId] : undefined;
  const left = core(text, [word, t.say, p?.name, ...(t.aliases ?? [])]);
  const m = p && heardMove(p, text);
  if (m) return { op: { do: "happen", id: p.id, on: m.on, text } };
  if (DONE.test(left)) return { op: { do: "finish", id: t.id, text } };
  if (END.test(left)) return { op: { do: "drop-task", id: t.id, text } };
  if (STOP.test(left) && t.state === "open") return { op: { do: "defer", id: t.id, text } };
  const on = WAIT.exec(left)?.[1];
  if (on) return { op: { do: "wait", id: t.id, on, days: 7, text } };
  return { op: { do: "note", on: t.id, text }, asTask: { do: "task", spaceId: t.spaceId, projectId: t.projectId, draft: { say: text }, text } };
}

const timed = (text: string, now: Date) => {
  const w = parseWhen(text, now);
  const say = (w?.rest || text).replace(/[。！]+$/, "").replace(/^我?(?:需要|想要|想|要|得)\s*/, "") || text;
  return { say, when: w?.when };
};

/** 从一句话里认出是哪类项目；认不出就是任务 */
export function guess(body: string): { kind: Kind; name: string } | null {
  const ongoing = /^我?(?:想要?|要)?(?:持续|一直|坚持|长期)(?:地|做|去)?(.+)$/.exec(body)?.[1]?.trim();
  if (ongoing) return { kind: "ongoing", name: ongoing };
  const name = /^(?:重新)?(?:做|开发|写|搭|上|建)(?:一?[款个])?(.+)$/.exec(body)?.[1]?.trim();
  if (!name) return null;
  if (/(?:app|应用|小程序)$/i.test(name)) return { kind: "app", name };
  if (/(?:网站|站|博客)$/.test(name)) return { kind: "site", name };
  if (/(?:工具|脚本|插件|系统)$/.test(name)) return { kind: "tool", name };
  return null;
}

function capture(wb: Workbench, text: string, now: Date): Op {
  const spaceId = wb.activeSpaceId;
  const body = text.replace(/[。！]+$/, "");
  const made = guess(body);
  if (made) {
    const name = [...made.name].length > 16 ? `${[...made.name].slice(0, 15).join("")}…` : made.name;
    return { do: "project", spaceId, name, kind: made.kind, text, first: made.kind === "ongoing" ? undefined : { say: body } };
  }
  const draft = timed(text, now);
  const idea = !draft.when && /^我?(?:突然|忽然|也|还)*想/.test(body);
  return { do: "task", spaceId, draft: idea ? { say: body } : draft, text, later: idea };
}
