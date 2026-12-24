import { parseWhen, toDay } from "./dates";
import { type Kind, type Move, stageOf } from "./lifecycle";
import { type Op, type Priority, type Project, type Task, type Workbench, isEnded, isLive, underwayOf } from "./model";

/** 听懂一句话，变成一个操作。只认几种固定说法，听不懂就原样记下来 */
export interface Heard {
  op: Op;
  /** 只是记了一笔时，可以改成一个任务 */
  asTask?: Op;
}

const SPACE = /^(?:新建(?:一?个(?!人))?\s*|(?:加|建)一?个(?!人)\s*|(?:加|建)\s*(?=[「“"]))[「“"]?(.{1,12}?)[」”"]?\s*空间[。！]?$/;

export function listen(wb: Workbench, raw: string, now: Date, about?: string): Heard {
  const text = raw.trim();
  if (!about) {
    const name = SPACE.exec(text)?.[1];
    if (name) return { op: { do: "space", name, text } };
  }
  // 点了名又说到阶段变化的项目。说了两个就分不清先改哪个；只有一个，话里再提到别的也是说它
  const moved = Object.values(wb.projects).filter((x) => !isEnded(x) && squash(x.name).length > 1 && mentions(text, [x.name, ...(x.aliases ?? [])]) && heardMove(x, text, []));
  if (moved.length > 1) return { op: note(about ?? moved[0]!.id, text, "一句里说了两个项目，分开说才会照着改") };
  if (moved[0] && moved[0].id !== about) return onProject(wb, moved[0], "", text, now, false);
  const hit = about ? { id: about, word: "" } : findMention(wb, text);
  const p = hit && wb.projects[hit.id];
  const t = hit && wb.tasks[hit.id];
  if (p && about) {
    // 在这一页说的，点的却是别的项目的名，又听得明白要做什么，就算那个项目的
    const other = mentions(text, [p.name, ...(p.aliases ?? [])]) ? null : findMention(wb, text, 2);
    const q = other && wb.projects[other.id];
    const heard = q && q.id !== p.id ? onProject(wb, q, other!.word, text, now, false) : null;
    if (heard && heard.op.do !== "note") return heard;
  }
  if (p) return onProject(wb, p, hit.word, text, now, !!about);
  if (t) return onTask(wb, t, hit.word, text, now);
  const id = finished(wb, text, Object.values(wb.tasks).filter((x) => x.spaceId === wb.activeSpaceId));
  if (id) return { op: { do: "finish", id, text } };
  return capture(wb, text, now);
}

const squash = (s: string) => s.toLowerCase().replace(/\s+/g, "");
const flat = (s: string) => squash(s).replace(/[。！!~]+$/, "");

/** 话里提没提到这个名字。英文名要整词，单个字的名字只认开头，免得“去图书馆”算成项目「书」 */
function mentions(text: string, words: (string | undefined)[]): string | undefined {
  const hay = text.toLowerCase();
  return words.find((w) => {
    const chars = [...squash(w ?? "")];
    if (!chars.length) return false;
    if (chars.length < 2 && !hay.startsWith(chars[0]!)) return false;
    const body = chars.map((c) => c.replace(/[\\^$.*+?()[\]{}|/-]/g, "\\$&")).join("\\s*");
    return new RegExp(`${/[a-z0-9]/.test(chars[0]!) ? "(?<![a-z0-9])" : ""}${body}${/[a-z0-9]/.test(chars.at(-1)!) ? "(?![a-z0-9])" : ""}`).test(hay);
  });
}

export function findMention(wb: Workbench, text: string, least = 1): { id: string; word: string } | null {
  let best: { id: string; word: string; here: boolean } | null = null;
  const offer = (id: string, spaceId: string, words: (string | undefined)[]) => {
    for (const w of words) {
      if (!w || squash(w).length < least || !mentions(text, [w])) continue;
      const here = spaceId === wb.activeSpaceId;
      const longer = !best || squash(w).length > squash(best.word).length;
      if (longer || (squash(w).length === squash(best!.word).length && here && !best!.here)) best = { id, word: w, here };
    }
  };
  for (const p of Object.values(wb.projects)) {
    if (isEnded(p)) continue;
    // 光说“审核”也知道是它，但得是这句话开头说的
    const topic = stageOf(p.kind, p.stage).waits?.about;
    const lead = squash(text).replace(/^(?:商店|苹果|谷歌|app)+/, "");
    offer(p.id, p.spaceId, [p.name, ...(p.aliases ?? []), topic && lead.startsWith(topic) ? topic : undefined]);
  }
  for (const t of Object.values(wb.tasks)) if (isLive(t)) offer(t.id, t.spaceId, [t.say, ...(t.aliases ?? [])]);
  return best;
}

const ASKING = /[？?]$|(?:吗|呢|嘛|么|了没|没有)$|什么|怎么|为什么|要不要|能不能|是不是|会不会|该不该|多少|谁来/;
const NOT_YET = /还没|没有|准备|打算|快要|想要?|如果|要是|希望|应该|可能|差不多/;
const VERB = "[做弄换写改填买订交寄办修画录剪发搞洗装拍读看学考还取拿送打理查测]";
const ENDED = `(?:搞定|完成|(?:处理|整理|准备|安排)(?:完|好)|${VERB}(?:完|好|掉)|done|ok)`;
const DONE = new RegExp(`^(?:已经?|都|终于|全部|也|今天|刚刚?|昨天)*${ENDED}了?$`);
const STOP = /^(?:就|先|都)*(?:停|停了|停掉|停更|停更了|停一停|暂停|放下|放一放|放放|往后放放?|往后推推?|不(?:做|弄|搞|管)了?(?<=先不.{1,2}))(?:吧|了)?$/;
const END = /^(?:就|都)*(?:不做|不做了|不搞了|终止|放弃|取消|不用了|不要了|不需要了)(?:吧|了)?$/;
const WAIT = /^(?:先|在|还在)*等(?!级|一下|会|下|不及|等|我|到|着|于|有空)(.{1,16}?)(?:的?(?:回复|结果|反馈|确认|消息))?$/;
const TIME = "今天|昨天|前天|刚刚|刚才|刚|早上|上午|中午|下午|晚上|昨晚|上周|这两天|最近";

/** 去掉提到的名字和虚词，剩下的正好是“做完了”“先停”才算数；“初始化完成了”只是进展 */
function core(text: string, names: (string | undefined)[]): string {
  let left = squash(text).replace(/[，,。！!、~]/g, "");
  for (const n of names.filter((x) => x).map((x) => squash(x!)).sort((a, b) => b.length - a.length)) left = left.replace(n, "");
  return left.replace(new RegExp(`^(?:的|把|这个|这件事?|那个|项目|任务|${TIME})+`), "");
}

/** “归档命令写完了”“交了房租”：说的是哪件手上的任务。恰好对上一件才算 */
function finished(wb: Workbench, text: string, among: Task[], names: string[] = []): string | undefined {
  if (NOT_YET.test(flat(text)) || ASKING.test(flat(text))) return undefined;
  const left = core(text, names);
  const open = among.filter((t) => t.state === "open");
  const [, verb, thing] = new RegExp(`^(?:已经?|都|终于)*(${VERB})(?:完|好|掉)?了(.{2,})$`).exec(left) ?? [];
  const exact = verb && open.filter((t) => [verb + thing, thing].includes(squash(t.say)));
  if (exact && exact.length === 1) return exact[0]!.id;
  const what = new RegExp(`^(.+?)(?:已经?|都|终于|全部|也)*${ENDED}了?$`).exec(left)?.[1];
  if (!what || what.length < 2) return undefined;
  const hit = open.filter((t) => squash(t.say).includes(what.replace(/^(?:做|写|换|改|填)完?/, "")));
  return hit.length === 1 ? hit[0]!.id : undefined;
}

const FILLER = new RegExp(`^(?:已经?|都|终于|又|再次?|也|还是?|就|老是|总是|经常|偶尔|突然|成功|正式|${TIME}|一.{1,4}就|审核|商店|苹果|谷歌|搜索引擎|google|百度|appstore|流量|效果|这批|改动|这版|新版|版本|v?\\d+(?:\\.\\d+)*版?|(?:用户|有人|客户)(?:都|反馈|说)*|挺|很|比较|非常|开始|先|做|的|被|给|[「」“”"：:])`);
const TAIL = /(?:了|啦|咯|掉|回来|来|严重|频繁|好几次|一版|一轮|一下|的|[「」“”"])$/;
const strip = (s: string, by: RegExp) => { for (let was = ""; was !== s; ) { was = s; s = s.replace(by, ""); } return s; };

/** 说到了哪个阶段事件。得是一小句里除了名字和虚词只剩那个词，“提交了截图”“竞品上架了”都不算 */
function heardMove(p: Project, text: string, names: (string | undefined)[]): Move | undefined {
  if (/其实/.test(text) || ASKING.test(flat(text).replace(/没有通过$/, ""))) return undefined;
  const stage = stageOf(p.kind, p.stage);
  const known = [p.name, ...(p.aliases ?? []), ...names, stage.waits?.about].flatMap((n) => (n ? [squash(n)] : [])).sort((a, b) => b.length - a.length);
  let best: { m: Move; n: number } | undefined;
  for (const part of squash(text).split(/[，,。！!；;、~]|但是|不过/)) {
    let left = part;
    for (const n of known) left = left.replace(n, "");
    for (const m of stage.moves) {
      // 由你决定的事，说“先维护着吧”也算；已经发生的事说“吧”是在猜
      const chosen = ["steady", "iterate", "resume"].includes(m.on);
      for (const w of m.said ?? []) {
        const at = left.lastIndexOf(w);
        if (at < 0 || (best && best.n >= w.length)) continue;
        const after = chosen ? left.slice(at + w.length).replace(/着?吧$/, "") : left.slice(at + w.length);
        if (!strip(after, TAIL) && !strip(left.slice(0, at), FILLER)) best = { m, n: w.length };
      }
    }
  }
  return best?.m;
}

const HELLO = /^(?:你好|您好|hi|hello|嗨|在吗|谢谢.{0,2}|多谢|感谢|哈+|嗯+|哦+|好的?|好吧|行|可以|知道了|收到|早|早上好|晚上好|晚安|再见|辛苦了?|test|测试|\d+|[^\p{L}\p{N}]+)$/iu;
const LATER = /不知道|没想好|没时间|没空|没心情|再说|不想|好累|好烦|累死/;
/** 不是一件要做的事：在问、在打招呼、在说状态。返回要补的那句说明 */
function idle(text: string): string | null {
  const s = flat(text);
  if (HELLO.test(s)) return "";
  if (ASKING.test(s)) return "要回答问题，得先在设置里接上 AI";
  return LATER.test(s) || /^等(?:一下|会儿?|下)/.test(s) ? "" : null;
}
const note = (on: string | undefined, text: string, hint?: string): Op => ({ do: "note", on, text, ...(hint ? { hint } : {}) });

function onProject(wb: Workbench, p: Project, word: string, text: string, now: Date, direct: boolean): Heard {
  // 已经结束的，只把话记下
  if (isEnded(p)) return { op: note(p.id, text) };
  const underway = underwayOf(wb, p.id, toDay(now));
  const left = core(text, [word, p.name]);
  if (p.paused && /^(?:重新|继续)?(?:恢复|开始|继续|捡起来)(?:做|了)*$/.test(left)) return { op: { do: "resume", id: p.id, text } };
  const task = (say: string, later?: boolean): Op => ({ do: "task", spaceId: p.spaceId, projectId: p.id, draft: timed(say, now), text, later });
  const m = heardMove(p, text, [word]);
  if (m) return { op: { do: "happen", id: p.id, on: m.on, text } };
  // 手上不止一件时，只说“做完了”分不清是哪件，就只记录
  const done = DONE.test(left) ? (underway.length === 1 ? underway[0]!.id : undefined) : finished(wb, text, underway, [word, p.name]);
  if (done) return { op: { do: "finish", id: done, text } };
  if (DONE.test(left) && underway.length > 1) return { op: note(p.id, text, `手上有 ${underway.length} 件在做，说出是哪件才算完成`) };
  // 说的是项目，指它手上最前面那件
  const lead = underway.length > 0 && heardLead(p.id, left, text, now);
  if (lead) return { op: lead };
  if (STOP.test(left)) return { op: { do: "pause", id: p.id, text } };
  if (END.test(left)) return { op: { do: "end", id: p.id, how: "dropped", text } };

  const [, before = "", into] = /^(.*?)(?:移到|放到|归到|归入|挪到)\s*[「“]?(.+?)[」”]?(?:空间|领域)?(?:里|去)?[。！]?$/.exec(text) ?? [];
  // “雨声的广告放到工作里”挪的是广告，不是项目
  if (into && !core(before, [word, p.name])) {
    const area = Object.values(wb.areas).find((a) => a.spaceId === p.spaceId && a.name === into);
    if (area) return { op: { do: "edit-project", id: p.id, patch: { areaId: area.id }, text } };
    const space = Object.values(wb.spaces).find((s) => s.name === into && s.id !== p.spaceId);
    if (space) return { op: { do: "move-space", id: p.id, spaceId: space.id, text } };
  }

  const step = /(?:接下来|下一步)(?:要|想|先|该|是)?(?:做|搞)?\s*(.+?)[。！]?$/.exec(text)?.[1];
  if (step && idle(step) === null && !/啥|还没|不动|不做|交给|^等/.test(step)) return { op: task(step, false) };
  const why = idle(text);
  if (why !== null) return { op: note(p.id, text, why) };
  // 正问着下一步，直接说的就是下一步
  if (direct && !underway.length && !p.paused && !stageOf(p.kind, p.stage).waits) return { op: task(text) };
  return { op: note(p.id, text), asTask: task(text) };
}

const LEVELS: [RegExp, Priority | undefined][] = [
  [/^(?:现在|这个)?(?:很急|加急|(?:很|特别)?紧急|优先级?(?:调|改|设|提)?(?:到|为|成)?紧急)了?$/, "urgent"],
  [/^(?:现在|这个)?优先级?(?:调|改|设|提)?(?:到|为|成)?高了?$/, "high"],
  [/^(?:不急|不着急|优先级?(?:调|改|设|降)?(?:到|为|成)?最?低)了?$/, "low"],
  [/^优先级?(?:调|改|设)?(?:到|为|成|回)?(?:中|普通|正常)$/, "medium"],
  [/^(?:去掉|不要|不设|取消|清掉|清空)优先级$/, undefined],
];

/** “先做它”“它优先级最高”，前面可以带一个日子：“明天先做它” */
function heardLead(id: string, left: string, text: string, now: Date): Op | undefined {
  const w = parseWhen(left, now);
  const from = w && left.startsWith(w.when.text) ? w : undefined;
  const m = /^(?:现在|这个|就|要|得|还是|接下来)*(?:先(?:做|搞|弄)|(最急|最要紧|最重要|最优先|优先级?(?:调|改|设|提)?(?:到|为|成|是)?最高))(?:这件|这个|它)?(?:吧|了)?$/.exec(from ? from.rest : left);
  return m ? { do: "lead", id, ...(from && { from: from.when.from }), ...(m[1] && { high: true }), text } : undefined;
}

function onTask(wb: Workbench, t: Task, word: string, text: string, now: Date): Heard {
  const p = t.projectId ? wb.projects[t.projectId] : undefined;
  if (!isLive(t)) return { op: note(t.id, text) };
  const left = core(text, [word, t.say, p?.name, ...(t.aliases ?? [])]);
  const m = p && !isEnded(p) && heardMove(p, text, [word, t.say]);
  if (m) return { op: { do: "happen", id: p.id, on: m.on, text } };
  const off = /^(?:不用|不|别)(.{0,2}?)了?$/.exec(left)?.[1];
  if (DONE.test(left)) return { op: { do: "finish", id: t.id, text } };
  if (END.test(left) || (off !== undefined && (!off ? /了$/.test(left) : off !== "急" && t.say.includes(off)))) return { op: { do: "drop-task", id: t.id, text } };
  if (STOP.test(left) && t.state === "open") return { op: { do: "defer", id: t.id, text } };
  const lead = heardLead(t.id, left, text, now);
  if (lead) return { op: lead };
  const level = LEVELS.find(([r]) => r.test(left));
  if (level) return { op: { do: "edit-task", id: t.id, patch: { priority: level[1] }, text } };
  const day = /^(?:(?:推迟|推|改|延后?|延期|提前|挪)到(.+)|(.+?)再(?:做|弄|说|处理|换|办))$/.exec(left);
  const when = day && parseWhen((day[1] ?? day[2])!, now);
  if (when && !when.rest) return { op: { do: "edit-task", id: t.id, patch: { when: when.when }, text } };
  const on = /再|有空|就/.test(left) ? undefined : WAIT.exec(left)?.[1];
  if (on) return { op: { do: "wait", id: t.id, on, days: 7, text } };
  const why = idle(text);
  if (why !== null) return { op: note(t.id, text, why) };
  return { op: note(t.id, text), asTask: p && isEnded(p) ? undefined : { do: "task", spaceId: t.spaceId, projectId: t.projectId, draft: timed(text, now), text } };
}

const timed = (text: string, now: Date) => {
  const asked = text.replace(/^(?:提醒我|记得|别忘了?)\s*/, "");
  const w = parseWhen(asked, now);
  // “要求退款”“想法整理成文档”“得到反馈”的头一个字不是虚词
  const say = (w?.rest || asked).replace(/[。！]+$/, "").replace(/^我?(?:需要|想要|想(?![法念好起到象])|要(?![求账是不紧点害闻领么])|得(?![到力出意分体了])|记得)\s*/, "") || text;
  return { say, when: w?.when };
};

/** 从一句话里认出是哪类项目；认不出就是任务 */
export function guess(body: string): { kind: Kind; name: string } | null {
  const ongoing = /^我?(?:想要?|要)?(?:持续|一直|坚持|长期)(?:地|做|去)?([做学练写跑读更运研经维养拍画发记背健锻减冥].+)$/.exec(body)?.[1]?.trim();
  if (ongoing) return { kind: "ongoing", name: ongoing };
  const [, one, rest] = /^(?:重新)?(?:做|开发|写|搭建?|建|上(?=一?个))(一?[款个])?(.+)$/.exec(body) ?? [];
  const name = rest?.trim();
  if (!name || /去|给|上传|问|票/.test(name)) return null;
  // 没说“一个”的，得短，而且不是“写完……”“建议……”
  if (!one && ([...name].length > 8 || /^[完好了过到议]/.test(name))) return null;
  if (/(?:app|应用|小程序)$/i.test(name)) return { kind: "app", name };
  if (/(?:网站|站|博客)$/.test(name) && !/(?:铁|车|油|电)站$/.test(name)) return { kind: "site", name };
  if (/(?:工具|脚本|插件|系统)$/.test(name)) return { kind: "tool", name };
  return null;
}

function capture(wb: Workbench, text: string, now: Date): Heard {
  const spaceId = wb.activeSpaceId;
  const body = text.replace(/[。！]+$/, "");
  const draft = timed(text, now);
  const asTask: Op = { do: "task", spaceId, draft, text };
  const why = idle(text);
  if (why !== null) return { op: note(undefined, text, why), asTask };
  const past = new RegExp(`${ENDED}了$`).test(flat(text)) || /^已经/.test(text);
  if (past && !/^(?:要|得|该|今晚|明)|把.*掉了$/.test(text)) return { op: note(undefined, text, "没对上正在做的任务"), asTask };
  // “今天的会取消了”是在说一件事变了，“把垃圾倒了”“该交房租了”才是要做的
  if (/了$/.test(flat(text)) && !/把|该|要|得|别忘/.test(text)) return { op: note(undefined, text), asTask };
  const made = guess(body);
  if (made) {
    const name = [...made.name].length > 16 ? `${[...made.name].slice(0, 15).join("")}…` : made.name;
    return { op: { do: "project", spaceId, name, kind: made.kind, text, first: made.kind === "ongoing" ? undefined : { say: body } } };
  }
  const idea = !draft.when && /^我?(?:突然|忽然|也|还)*想(?![法念好])/.test(body);
  return { op: { do: "task", spaceId, draft: idea ? { say: body } : draft, text, later: idea } };
}
