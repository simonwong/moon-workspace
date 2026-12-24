import type { Key, Row } from "../mygo";
import { type Change, type Workbench, empty } from "./model";
import { type Bench4, upgrade } from "./upgrade";

/** 工作台和数据库的行互相转换。改动都会换新对象，所以比引用就知道哪几行要写 */
const TABLES = ["spaces", "areas", "projects", "tasks", "memories"] as const;
const META = ["version", "activeSpaceId", "seq", "digests", "notes"] as const;

/** 改动记录自己没有编号，存的时候给一个 */
const changeIds = new WeakMap<Change, string>();
let lastChange = 0;
const idOf = (c: Change) => {
  let id = changeIds.get(c);
  if (!id) changeIds.set(c, (id = `c${++lastChange}`));
  return id;
};

type Flat = Map<string, { table: string; id: string; value: unknown }>;
function flat(wb: Workbench): Flat {
  const all: Flat = new Map();
  const add = (table: string, id: string, value: unknown) => all.set(`${table}/${id}`, { table, id, value });
  for (const k of META) add("meta", k, wb[k]);
  for (const t of TABLES) for (const [id, x] of Object.entries(wb[t])) add(t, id, x);
  for (const e of wb.entries) add("entries", e.id, e);
  for (const c of wb.changes) add("changes", idOf(c), c);
  return all;
}

export interface Diff { put: Row[]; del: Key[] }

/** 从 from 到 to 要写和要删的行。from 为 null 表示数据库还是空的 */
export function diff(from: Workbench | null, to: Workbench): Diff {
  const a: Flat = from ? flat(from) : new Map();
  const b = flat(to);
  return {
    put: [...b].filter(([k, x]) => !a.has(k) || a.get(k)!.value !== x.value).map(([, { table, id, value }]) => ({ table, id, body: JSON.stringify(value) })),
    del: [...a].filter(([k]) => !b.has(k)).map(([, { table, id }]) => ({ table, id })),
  };
}

/** 打开旧版的数据以后要补写的：哪些行换了样子，哪些没有了。已经是新版的，没有要写的 */
export function catchUp(rows: Row[], wb: Workbench): Diff {
  const now = flat(wb);
  const was = new Map(rows.map((r) => [`${r.table}/${r.id}`, r.body]));
  return {
    put: [...now].flatMap(([k, { table, id, value }]) => { const body = JSON.stringify(value); return was.get(k) === body ? [] : [{ table, id, body }]; }),
    del: rows.filter((r) => !now.has(`${r.table}/${r.id}`)).map(({ table, id }) => ({ table, id })),
  };
}
export const isOld = (rows: Row[]) => rows.some((r) => r.table === "meta" && r.id === "version" && r.body === "4");

/** 行要按写入先后给。第 4 版的顺手换成现在的。内容不完整就报错，不拿残缺的数据继续 */
export function fromRows(rows: Row[]): Workbench {
  const wb = empty();
  const meta: Record<string, unknown> = {};
  for (const { table, id, body } of rows) {
    const value = JSON.parse(body);
    if (table === "meta") meta[id] = value;
    else if (table === "entries") wb.entries.push(value);
    else if (table === "changes") {
      wb.changes.push(value);
      changeIds.set(value, id);
      lastChange = Math.max(lastChange, Number(id.slice(1)));
    } else (wb[table as (typeof TABLES)[number]] as Record<string, unknown>)[id] = value;
  }
  if (meta.version !== 4 && meta.version !== 5) throw new Error(`不认识的数据版本：${meta.version}`);
  Object.assign(wb, meta);
  if (!wb.spaces[wb.activeSpaceId]) throw new Error("数据不完整：找不到当前空间");
  return meta.version === 4 ? upgrade(wb as unknown as Bench4) : wb;
}
