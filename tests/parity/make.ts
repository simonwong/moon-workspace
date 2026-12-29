/** 给 Go 版的规则出题：同样的操作，这边怎么改、首页怎么说，一步一步写下来，由 internal/domain 的 TestParity 照做一遍再比 */
import { Database } from "bun:sqlite";
import * as fc from "fast-check";
import { readFileSync, readdirSync, writeFileSync } from "node:fs";
import { addDays, stamp as clockText, dateLine, dayText, greet, parseWhen, toDay } from "../../src/domain/dates";
import { type Draft, AWAITS, KINDS, type Kind, STATES, type State } from "../../src/domain/lifecycle";
import { listen } from "../../src/domain/listen";
import { linkName, parseMemo, repoOf, webUrl } from "../../src/domain/memo";
import { type Op, type Workbench, answer, apply, applyFor, ask, digest, empty, isLive, memoriesOf, turnOf, unseenOf } from "../../src/domain/model";
import { diff, fromRows } from "../../src/domain/rows";
import { sample } from "../../src/domain/sample";
import { seed } from "../../src/domain/seed";
import { STAGES } from "../../src/domain/upgrade";
import { allOf, deadline, endedIn, findText, heroLine, homeOf, quietDays, sinceOf, taskGroups, threadOf, todayOf, waitAsk } from "../../src/domain/view";

// 后面还可以给几个数据库、快照或备份的副本：照着打开，再在上面随机改一阵
const [out = "parity.jsonl", runs = "120", seedNo = "1", ...copies] = process.argv.slice(2);
const lines: string[] = [];
const emit = (x: unknown) => lines.push(JSON.stringify(x));
/** 改动里写了 undefined 的是去掉，JSON 里写成 null */
const plain = (op: Op | undefined): unknown => op && ("patch" in op ? { ...op, patch: Object.fromEntries(Object.entries(op.patch).map(([k, v]) => [k, v ?? null])) } : op);

const kinds = Object.keys(KINDS) as Kind[];
const all = STATES.app.map((s) => s.id);
// 名字里带 $ 的，那边套进提议时会串（replace 认 $`），这边不会，不拿来比
const text = fc.string({ minLength: 1, maxLength: 12 }).map((s) => s.replaceAll("$", "钱"));
const n = fc.nat(40);
const draft: fc.Arbitrary<Draft> = fc.record({ say: text, done: text, awaits: fc.option(fc.constantFrom(...(Object.keys(AWAITS) as (keyof typeof AWAITS)[])), { nil: undefined }), ships: fc.option(fc.constant(true as const), { nil: undefined }) });
type Raw = { k: string; a: number; b: number; t: string; d: Draft; to: State; kind: Kind };
const KS = [
  "space", "rename-space", "set-background", "space-up", "merge-space", "remove-space", "area", "rename-area", "drop-area", "project", "project", "edit-project", "set-links", "set-kind", "rank-project", "note-state", "then", "then",
  "task", "task", "sent", "loose", "later", "force", "edit-task", "assign", "note", "accept", "accept", "decline", "defer", "drop-task", "arrived", "finish", "finish", "finish",
  "wait", "set-state", "set-state", "set-state", "pause", "keep", "reopen", "move-space", "lead", "remember", "remember", "edit-memory", "forget", "speak", "speak", "speak", "speak", "undo", "undo", "plan", "plan", "for", "for", "for-again", "digest",
];
const raw: fc.Arbitrary<Raw> = fc.record({ k: fc.constantFrom(...KS), a: n, b: n, t: text, d: draft, to: fc.constantFrom(...all), kind: fc.constantFrom(...kinds) });
const level = (i: number) => ([undefined, "high", "low", "urgent", "medium"] as const)[i % 5];
const pick = <T extends { id: string }>(rows: T[], i: number) => rows[i % Math.max(rows.length, 1)]?.id ?? "none";
const due = (n: number, now: string) => { const to = addDays(toDay(new Date(now)), (n % 9) - 3); return n % 2 ? { text: n % 3 ? "那天" : "那天前", from: n % 4 === 1 ? addDays(to, -2) : to, to } : undefined; };

/** 测试里写过的每一句，都拿来听一遍 */
const said = [...new Set(readdirSync("tests").filter((f) => f.endsWith(".ts")).flatMap((f) => [...readFileSync(`tests/${f}`, "utf8").matchAll(/"((?:[^"\\\n]|\\.)*[\u4e00-\u9fff](?:[^"\\\n]|\\.)*)"/g)].map((m) => JSON.parse(`"${m[1]}"`) as string)))].filter((s) => s.length < 60);

function toOp(wb: Workbench, r: Raw, now: string): Op {
  const spaces = Object.values(wb.spaces);
  const spaceId = pick(spaces, r.a);
  const p = pick(Object.values(wb.projects), r.a);
  const q = wb.projects[p];
  const want: Record<string, string[]> = { accept: ["proposed", "candidate"], decline: ["proposed"], defer: ["open", "waiting", "proposed"], arrived: ["waiting"] };
  const t = pick(Object.values(wb.tasks).filter((x) => (want[r.k] ? want[r.k]!.includes(x.state) : isLive(x))), r.b);
  switch (r.k) {
    case "space": return { do: "space", name: r.t, text: r.t };
    case "rename-space": return { do: "rename-space", id: spaceId, name: r.t };
    case "set-background": return { do: "set-background", id: spaceId, background: r.b % 4 ? r.t : "" };
    case "space-up": return { do: "space-up", id: spaceId };
    case "merge-space": return { do: "merge-space", id: spaceId, into: pick(spaces, r.b) };
    case "remove-space": return { do: "remove-space", id: r.b % 4 ? "none" : spaceId };
    case "area": return { do: "area", spaceId, name: r.t, projectId: p };
    case "rename-area": return { do: "rename-area", id: pick(Object.values(wb.areas), r.a), name: r.t };
    case "drop-area": return { do: "drop-area", id: pick(Object.values(wb.areas), r.a) };
    case "project": return { do: "project", spaceId, name: r.t, kind: r.kind, state: all[r.b % all.length], text: r.t, first: r.b % 2 ? r.d : undefined, areaId: r.b % 3 ? undefined : Object.values(wb.areas).find((x) => x.spaceId === spaceId)?.id };
    case "edit-project": return { do: "edit-project", id: p, patch: r.b % 3 ? { goal: r.t, stop: r.t } : r.b % 2 ? { goal: undefined, areaId: undefined, name: r.t } : { areaId: pick(Object.values(wb.areas), r.b) } };
    case "set-links": return { do: "edit-project", id: p, patch: r.b % 5 ? { links: [{ url: `example.com/${encodeURIComponent(r.t)}` }], memo: `- **${r.t}**` } : { links: [] } };
    case "set-kind": return { do: "edit-project", id: p, patch: { kind: r.kind } };
    case "rank-project": return { do: "edit-project", id: p, patch: { priority: level(r.b) } };
    case "note-state": return { do: "note-state", kind: r.kind, state: r.to, text: r.b % 4 ? r.t : "" };
    case "then": return { do: "edit-task", id: t, patch: { then: r.b % 7 ? r.t : undefined } };
    case "loose": return { do: "task", spaceId, draft: { ...r.d, when: due(r.b, now) }, text: r.t };
    case "task": case "later": case "force": return { do: "task", spaceId: q?.spaceId ?? spaceId, projectId: p, draft: { ...r.d, priority: level(r.b), when: due(r.a + r.b, now) }, text: r.t, later: r.k === "task" ? undefined : r.k === "later" };
    case "sent": return { do: "task", spaceId: q?.spaceId ?? spaceId, projectId: p, draft: r.d, text: r.t, wait: { on: r.d.awaits ? AWAITS[r.d.awaits].on : r.t, days: r.b } };
    case "edit-task": return { do: "edit-task", id: t, patch: r.a % 5 === 4 ? { when: due(r.b, now) } : r.a % 2 ? { priority: level(r.a) } : r.a % 3 ? { done: r.t, owner: "ai" } : { say: r.t } };
    case "assign": return { do: "assign", id: t, projectId: r.b % 4 ? p : undefined };
    case "note": return { do: "note", on: r.b % 2 ? p : t, text: r.t };
    case "accept": case "decline": case "arrived": return { do: r.k, id: t };
    case "defer": case "drop-task": case "finish": return { do: r.k, id: t, text: r.t };
    case "wait": return { do: "wait", id: t, on: r.t, days: r.b, text: r.t };
    case "set-state": return { do: "set-state", id: p, state: r.to, text: r.t };
    case "pause": return { do: "set-state", id: p, state: "paused", text: r.t };
    case "keep": return { do: "keep", id: t };
    case "reopen": return { do: "reopen", id: pick(Object.values(wb.tasks).filter((x) => !isLive(x)), r.a), to: ([undefined, "candidate", "open"] as const)[r.a % 3] };
    case "move-space": return { do: "move-space", id: r.b % 2 ? p : t, spaceId, text: r.t };
    case "lead": return { do: "lead", id: r.b % 2 ? p : t, from: r.a % 3 ? undefined : addDays(toDay(new Date(now)), r.a % 5), high: r.a % 2 > 0 };
    case "remember": return { do: "remember", spaceId, text: r.t };
    case "edit-memory": return { do: "edit-memory", id: pick(Object.values(wb.memories), r.b), text: r.t };
    case "forget": return { do: "forget", id: pick(Object.values(wb.memories), r.b) };
    default: return { do: "undo" };
  }
}
const start = () => {
  let wb = ["工作", "个人"].reduce((w, name) => apply(w, { do: "space", name }, new Date(0).toISOString()).wb, empty());
  const [a, b] = Object.keys(wb.spaces) as [string, string];
  for (const [i, kind] of kinds.entries()) wb = apply(wb, { do: "project", spaceId: i ? b : a, name: kind, kind, text: kind }, new Date(0).toISOString()).wb;
  return wb;
};
const clock = (i: number) => new Date(Date.UTC(2027, 0, 1 + i, 4)).toISOString();

const line = (l: ReturnType<typeof homeOf>["hero"], now: Date) => l && { id: l.id, task: l.task?.id, urgent: !!l.urgent, others: l.others ?? 0, says: l.task || l.ask ? heroLine(l, now) : "", ask: l.ask && { ...l.ask, answers: l.ask.answers.map((a) => ({ label: a.label, quiet: a.quiet, op: plain(a.op), choices: a.choices?.map((c) => ({ label: c.label, op: plain(c.op) })) })) } };
const ids = (ts: { id: string }[]) => ts.map((t) => t.id);
function look(wb: Workbench, now: Date) {
  return Object.values(wb.spaces).map((s) => {
    const h = homeOf(wb, s, now);
    const t = todayOf(wb, s, now);
    return {
      hero: line(h.hero, now), why: h.why, rest: h.rest.map((l) => line(l, now)), out: h.out.map((l) => line(l, now)),
      today: { mood: t.mood, line: t.line, ask: t.ask?.id, first: ids(t.first), forced: t.forced, why: t.why, then: ids(t.then), spare: ids(t.spare), asks: ids(t.asks) },
      groups: taskGroups(wb, s, now).map((g) => [g.id, g.name, ...ids(g.tasks)]),
      all: allOf(wb, s).groups.map((g) => [g.id ?? "", g.name, ...ids(g.projects)]), paused: ids(allOf(wb, s).paused),
      ended: endedIn(wb, s.id).map((x) => [x.id, x.name, x.note, x.at]), thread: ids(threadOf(wb, s.id)), memories: ids(memoriesOf(wb, s.id)),
      unseen: ids(unseenOf(wb, s.id, toDay(now))),
      since: Object.values(wb.projects).filter((p) => p.spaceId === s.id).map((p) => `${sinceOf(p, now)} ${quietDays(wb, p, now)}`),
      tasks: Object.values(wb.tasks).filter((x) => x.spaceId === s.id && isLive(x)).map((x) => `${deadline(x, now)} ${quietDays(wb, x, now)}${x.wait ? ` ${waitAsk(x).say}` : ""}`),
    };
  });
}

let turn = 0;
function walk(first: Workbench, raws: Raw[]) {
  let wb = first;
  const d0 = diff(null, wb);
  emit({ start: d0.put });
  raws.forEach((r, i) => {
    const now = clock(i);
    const at = new Date(now);
    const was = wb;
    const step: Record<string, unknown> = { now };
    const some = Object.values(wb.tasks).filter(isLive);
    if (r.k === "speak") {
      const raw = said[turn++ % said.length]!;
      const about = r.a % 3 ? (r.a % 2 ? pick(Object.values(wb.projects), r.a) : pick(some, r.b)) : undefined;
      // 一半换成眼前有的名字，好让它对得上
      const name = r.b % 2 ? wb.projects[pick(Object.values(wb.projects), r.b)]?.name : some[r.b % Math.max(1, some.length)]?.say;
      const words = r.a % 4 === 1 && name ? name + raw : raw;
      const h = listen(wb, words, at, about);
      Object.assign(step, { hear: words, about, heard: { op: plain(h.op), asTask: plain(h.asTask) } });
      const res = apply(wb, h.op, now);
      Object.assign(step, { op: plain(h.op), tell: res.tell, refused: !!res.refused });
      wb = res.wb;
    } else if (r.k === "plan") {
      const s = pick(Object.values(wb.spaces), r.a);
      const mine = turnOf(wb, s, toDay(at));
      const plan = { day: toDay(at), at: r.b % 2 ? now : clock(i - 1), picks: mine.filter((_, j) => (j + r.b) % 3).reverse().slice(0, 6).map((t, j) => ({ id: t.id, born: t.at, why: j % 2 ? `因为 ${t.say}` : "", ...(j % 3 === 1 && { with: true }) })), ...(r.b % 3 && { folded: mine.slice(0, 2).map((t) => ({ id: t.id, born: t.at })) }), ...(r.b % 4 && { saw: mine.slice(1).map((t) => ({ id: t.id, born: t.at })) }) };
      wb = { ...wb, plans: { ...wb.plans, [s]: plan } };
      Object.assign(step, { plan, space: s });
    } else if (r.k === "for" || r.k === "for-again") {
      const s = wb.activeSpaceId;
      const again = r.k === "for-again" ? wb.entries.at(-1)?.id : undefined;
      const { wb: asked, id } = again ? { wb, id: again } : ask(wb, s, r.t, now, r.a % 2 ? pick(Object.values(wb.projects), r.a) : undefined);
      let probe = asked;
      const ops: Op[] = [];
      for (let j = 0; j < 1 + (r.b % 3); j++) {
        const op = toOp(probe, { ...r, k: KS[(r.a * 7 + r.b * 3 + j * 11) % (KS.length - 13)]!, a: r.a + j }, now);
        if (op.do === "undo") continue;
        ops.push(op);
        probe = apply(probe, op, now).wb;
      }
      const res = applyFor(asked, id, ops, now, r.b % 5 ? undefined : "合起来说");
      wb = answer(res.wb, id, `回答 ${r.t}`, r.b % 4 ? undefined : "断了");
      Object.assign(step, { ask: again ? undefined : r.t, about: again ? undefined : wb.entries.find((e) => e.id === id)!.about, entry: id, ops: ops.map(plain), summary: r.b % 5 ? undefined : "合起来说", reply: `回答 ${r.t}`, cut: r.b % 4 ? undefined : "断了", tell: res.tell, refused: !!res.refused });
    } else if (r.k === "digest") {
      const s = wb.activeSpaceId;
      const dg = r.a % 3 ? { text: r.t, upto: wb.entries.at(-1)?.id ?? "x0", count: r.a } : undefined;
      wb = digest(wb, s, dg as never);
      Object.assign(step, { digest: dg ?? null, space: s });
    } else {
      const op = toOp(wb, r, now);
      const res = apply(wb, op, now);
      Object.assign(step, { op: plain(op), tell: res.tell, refused: !!res.refused });
      wb = res.wb;
    }
    const d = diff(was, wb);
    emit({ ...step, put: d.put, del: d.del, look: look(wb, at), find: r.t.slice(0, 1), found: findText(wb, r.t.slice(0, 1)).map((x) => [x.id, x.name, x.note]) });
  });
}
type Rows = { table: string; id: string; body: string }[];
/** 打开存着的数据，旧版的顺手换成现在的，看换成了什么样、首页怎么说 */
function openRows(rows: Rows): Workbench | undefined {
  let wb: Workbench;
  try {
    wb = fromRows(structuredClone(rows));
  } catch {
    emit({ stored: rows });
    return;
  }
  const at = wb.entries.at(-1)?.at ?? clock(0);
  for (const days of [0, 3, 45]) {
    const now = addDays(toDay(new Date(at)), days) + "T04:00:00.000Z";
    emit({ stored: rows, now, cells: diff(null, wb).put, look: look(wb, new Date(now)) });
  }
  return wb;
}
const some = await fc.sample(fc.array(fc.record({ kind: fc.constantFrom(...kinds), a: n, b: n, t: text, paused: fc.boolean(), note: fc.boolean() }), { maxLength: 12 }), { numRuns: 60, seed: Number(seedNo) });
for (const ps of some) {
  const at = (i: number) => clock(i % 40);
  const rows: Rows = [];
  const add = (table: string, id: string, x: unknown) => rows.push({ table, id, body: JSON.stringify(x) });
  const notes: Record<string, string> = {};
  for (const p of ps) if (p.note) notes[`${p.kind}.${STAGES[p.kind][p.b % STAGES[p.kind].length]}`] = p.t;
  for (const [k, v] of Object.entries({ version: ps.length === 5 ? 3 : 4, activeSpaceId: "x1", seq: 900, digests: {}, notes })) add("meta", k, v);
  add("spaces", "x1", { id: "x1", name: "个人", pos: 0, order: [] });
  ps.forEach((p, i) => {
    const stages = STAGES[p.kind];
    const been = Array.from({ length: 1 + (p.a % 4) }, (_, j) => ({ stage: stages[(p.b + j * p.a) % stages.length]!, at: at(p.a + j), note: j % 2 ? p.t : undefined }));
    add("projects", `x${i + 10}`, { id: `x${i + 10}`, spaceId: "x1", name: p.t, kind: p.kind, stage: been.at(-1)!.stage, since: at(p.a + 4), visits: been, ...(p.paused && { paused: true }) });
    const state = (["open", "done", "waiting", "candidate", "proposed", "declined", "dropped"] as const)[p.b % 7];
    add("tasks", `x${i + 50}`, {
      id: `x${i + 50}`, spaceId: "x1", ...(p.a % 3 && { projectId: `x${i + 10}` }), say: p.t, owner: "me", state, at: at(p.b), fires: [undefined, "submitted", "launched", "shipped", "released", "别的"][p.a % 6],
      ...(["done", "declined", "dropped"].includes(state) && { closedAt: at(p.b + 2) }),
      ...(state === "waiting" && { wait: { on: p.t, until: toDay(new Date(at(p.b + 5))) } }),
    });
  });
  add("entries", "x90", { id: "x90", spaceId: "x1", text: "记一句", at: at(1), reply: "好" });
  add("changes", "c1", { tell: "旧的", at: at(1), before: {} });
  openRows(rows);
}
for (const [i, path] of copies.entries()) {
  let rows: Rows = [];
  if (path.endsWith(".json")) rows = JSON.parse(readFileSync(path, "utf8")).rows;
  else {
    const db = new Database(path);
    for (const table of ["meta", "spaces", "areas", "projects", "tasks", "memories", "entries", "changes"])
      try {
        rows.push(...(db.query(`SELECT id, body FROM ${table} ORDER BY n`).all() as { id: string; body: string }[]).map((r) => ({ table, ...r })));
      } catch {
        // 更早的库没有这张表
      }
    db.close();
  }
  // 最早的空间上还留着这几栏，早就没人用；Go 那边不认，改到那个空间时就不再带着
  rows = rows.map((r) => (r.table === "spaces" ? { ...r, body: JSON.stringify({ ...JSON.parse(r.body), max: undefined, advice: undefined, foldAfterDays: undefined }) } : r));
  const wb = openRows(rows);
  if (wb) for (const rs of await fc.sample(fc.array(raw, { minLength: 60, maxLength: 80, size: "max" }), { numRuns: 6, seed: i })) walk(wb, rs);
}

walk(sample(new Date(clock(0))), await fc.sample(raw, { numRuns: 60, seed: 7 }));
for (const [i, rs] of (await fc.sample(fc.array(raw, { minLength: 30, maxLength: 80, size: "max" }), { numRuns: Number(runs), seed: Number(seedNo) })).entries()) walk(i % 2 ? start() : seed(), rs);

// 每一句都对着自带的数据听一遍，再认一遍日子
let base = seed();
// 各种状态、在等的结果都有几个，说法不同，听成的也不同
const kindsNow = Object.values(base.projects);
kindsNow.forEach((p, i) => { if (i % 3) base = apply(base, { do: "set-state", id: p.id, state: all[i % 4]! }, clock(0)).wb; });
for (const [i, t] of Object.values(base.tasks).filter(isLive).entries()) if (t.awaits && i % 2) base = apply(base, { do: "finish", id: t.id }, clock(0)).wb;
emit({ start: diff(null, base).put });
const home = Object.values(base.projects);
for (const [i, s] of said.entries()) {
  const now = clock(i % 90);
  const about = i % 3 ? undefined : home[i % home.length]!.id;
  for (const words of [s, `${home[i % home.length]!.name}${s}`, `${s}，${home[(i * 7) % home.length]!.name}`]) {
    const h = listen(base, words, new Date(now), about);
    emit({ now, hear: words, about, heard: { op: plain(h.op), asTask: plain(h.asTask) } });
  }
}
for (const [i, s] of [...said, "下下周一到周三", "3 天后交", "2027 年 3 月 5 日前", "月底以前", "周六日", "下个月 3 号", "本周末", "星期三、四", "两周内"].entries())
  for (const day of [3, 40, 361]) { const now = clock(day + (i % 11)); const w = parseWhen(s, new Date(now)); emit({ now, parse: s, when: w && { ...w.when, rest: w.rest }, day: [dayText(toDay(new Date(now)), new Date(clock(0))), dateLine(new Date(now)), greet(new Date(now)), clockText(now, new Date(clock(day))), clock(day)] }); }
for (const s of ["github.com/a/b", "https://www.github.com/a/b/issues", "Example.COM", "http://localhost:3000/x", "localhost:3000", "随便写的", "javascript:alert(1)", "https://a:b@c.com", "a.com:443/x", "https://例子.测试/路径", "https://a.com/x y", "ftp://a.com", "gitlab.com/x", "https://a.com/?q=1#z", "mailto:a@b.com", ""]) { const url = webUrl(s); emit({ web: s, url: url ?? "", repo: url ? repoOf({ url }) ?? "" : "", label: url ? linkName({ url }) : "" }); }
for (const s of ["一段\n\n- 一\n- **二**\n1. 三\n2、四\n不是", "看 https://a.com/x。再看[这里](https://b.com/y)，**重点**和 [坏的](ftp://x)", ...said.slice(0, 40)]) emit({ memo: s, blocks: parseMemo(s) });
writeFileSync(out, lines.join("\n") + "\n");
console.log(`${lines.length} 步，${said.length} 句话`);
