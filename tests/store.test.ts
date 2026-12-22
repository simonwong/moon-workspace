import { expect, test } from "bun:test";
import { type Workbench, apply } from "../src/domain/model";
import { fromRows } from "../src/domain/rows";
import { seed } from "../src/domain/seed";
import { type Backend, type Trouble, openWith } from "../src/domain/store";

/** 内存里的数据库，行为和 Go 那边一致 */
function memory() {
  const rows = new Map<string, { table: string; id: string; body: string }>();
  const db = { rev: 0, broken: "", writes: 0 };
  const backend: Backend = {
    load: async () => ({ rev: db.rev, rows: [...rows.values()] }),
    save: async (rev, put, del) => {
      await Bun.sleep(1);
      if (db.broken) throw new Error(db.broken);
      if (rev !== db.rev) return { rev: 0, conflict: true };
      for (const k of del) rows.delete(`${k.table}/${k.id}`);
      for (const r of put) rows.set(`${r.table}/${r.id}`, r);
      db.writes++;
      return { rev: ++db.rev, conflict: false };
    },
  };
  return { db, backend, stored: () => fromRows([...rows.values()]) };
}
const say = (wb: Workbench, text: string) => apply(wb, { do: "note", text }, new Date().toISOString()).wb;
const texts = (wb: Workbench) => wb.entries.slice(-3).map((e) => e.text);
const settle = () => Bun.sleep(20);

test("第一次打开把原来的数据搬进去，以后只认数据库", async () => {
  const m = memory();
  const mine = say(seed(), "搬家前说的");
  expect((await openWith(m.backend, () => mine, () => {})).initial).toBe(mine);
  const again = await openWith(m.backend, () => { throw new Error("不该再搬"); }, () => {});
  expect(again.initial).toEqual(JSON.parse(JSON.stringify(mine)));
});

test("搬不进去就打不开，不假装成功", async () => {
  const m = memory();
  m.db.broken = "磁盘满了";
  expect(openWith(m.backend, seed, () => {})).rejects.toThrow("磁盘满了");
});

test("连着改几次，最后一次一定存上", async () => {
  const m = memory();
  const b = await openWith(m.backend, seed, () => {});
  let wb = b.initial;
  for (const t of ["一", "二", "三"]) b.save((wb = say(wb, t)));
  await settle();
  expect(texts(m.stored())).toEqual(["一", "二", "三"]);
  expect(m.db.writes).toBe(3);
});

test("没存上会说出来，重试补上所有改动", async () => {
  const m = memory();
  const seen: (Trouble | null)[] = [];
  const b = await openWith(m.backend, seed, (t) => seen.push(t));
  m.db.broken = "磁盘满了";
  let wb = b.initial;
  for (const t of ["一", "二"]) { b.save((wb = say(wb, t))); await settle(); }
  expect(seen.at(-1)).toEqual({ why: "磁盘满了" });
  m.db.broken = "";
  b.retry();
  await settle();
  expect(seen.at(-1)).toBeNull();
  expect(texts(m.stored()).slice(-2)).toEqual(["一", "二"]);
});

test("别处改过就停下，不盖掉那边的", async () => {
  const m = memory();
  let told: Trouble | null = null;
  const a = await openWith(m.backend, seed, () => {});
  const b = await openWith(m.backend, seed, (t) => (told = t));
  a.save(say(a.initial, "先存的"));
  await settle();
  b.save(say(b.initial, "后存的"));
  await settle();
  b.retry();
  await settle();
  expect(told as Trouble | null).toBe("conflict");
  expect(texts(m.stored()).at(-1)).toBe("先存的");
});

test("换数据以前等得到都存完，存不上就说", async () => {
  const m = memory();
  const b = await openWith(m.backend, seed, () => {});
  let wb = b.initial;
  for (const t of ["一", "二"]) b.save((wb = say(wb, t)));
  await b.settled();
  expect(texts(m.stored()).slice(-2)).toEqual(["一", "二"]);
  m.db.broken = "磁盘满了";
  b.save((wb = say(wb, "三")));
  expect(b.settled()).rejects.toThrow("还没存上");
});
