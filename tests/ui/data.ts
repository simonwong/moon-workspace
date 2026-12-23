import { type Op, type Workbench, apply, empty } from "../../src/domain/model";

/** 从空的开始一步步做出来，和真用出来的一样 */
export function build(at = new Date()) {
  let wb: Workbench = empty();
  const day = (n: number) => new Date(at.getTime() - n * 86_400_000).toISOString();
  return {
    run(days: number, op: Op): string {
      const r = apply(wb, op, day(days));
      if (r.refused) throw new Error(r.tell);
      const ids = (w: Workbench) => [w.spaces, w.areas, w.projects, w.tasks].flatMap((t) => Object.keys(t));
      const had = new Set(ids(wb));
      wb = r.wb;
      return ids(wb).find((id) => !had.has(id)) ?? "";
    },
    get wb() { return wb; },
  };
}

/** 刚建好，什么都没有 */
export function blank(): Workbench {
  const b = build();
  const id = b.run(0, { do: "space", name: "个人" });
  return { ...b.wb, activeSpaceId: id };
}

/** 用了几年：很多项目、很多任务、很多原话 */
export function heavy(): Workbench {
  const b = build();
  const space = b.run(900, { do: "space", name: "个人" });
  b.run(900, { do: "space", name: "工作", max: 5 });
  const areas = Array.from({ length: 8 }, (_, i) => b.run(890, { do: "area", spaceId: space, name: `领域 ${i + 1}` }));
  for (let i = 0; i < 120; i++) {
    const p = b.run(880 - i * 7, { do: "project", spaceId: space, areaId: areas[i % 8], name: `项目 ${i + 1}`, kind: (["app", "site", "ongoing"] as const)[i % 3]!, text: `想做第 ${i + 1} 个项目`, first: { say: `项目 ${i + 1} 的第一步` } });
    for (let k = 0; k < 12; k++) b.run(Math.max(0, 870 - i * 7 - k), { do: "task", spaceId: space, projectId: p, draft: { say: `候选 ${k + 1}` }, later: true });
    for (let k = 0; k < 15; k++) b.run(Math.max(0, 860 - i * 7 - k * 2), { do: "note", on: p, text: `第 ${k + 1} 次进展：做完了一部分，剩下的明天接着做` });
    if (i % 4 === 0) b.run(Math.max(0, 800 - i * 6), { do: "end", id: p, how: "completed" });
  }
  for (let i = 0; i < 80; i++) b.run(i % 20, { do: "task", spaceId: space, draft: { say: `零碎的事 ${i + 1}` } });
  return { ...b.wb, activeSpaceId: space };
}

/** 又长又没有空格的字，看会不会撑破 */
export function long(): Workbench {
  const b = build();
  const word = "Pneumonoultramicroscopicsilicovolcanoconiosis".repeat(3);
  const text = "这是一个特别长的名字，长到一行放不下，会换行，也可能把旁边的按钮挤走，所以要看看它到底怎么办";
  const space = b.run(30, { do: "space", name: "一个名字很长很长的空间" });
  b.run(30, { do: "space", name: "Another Very Long Space" });
  const area = b.run(30, { do: "area", spaceId: space, name: text.slice(0, 24) });
  const p = b.run(20, { do: "project", spaceId: space, areaId: area, name: text, kind: "app", text, first: { say: `${text}，${text}`, done: `${word} ${text}` } });
  b.run(10, { do: "task", spaceId: space, projectId: p, draft: { say: word }, later: true });
  b.run(10, { do: "project", spaceId: space, name: word, kind: "site", text: word, first: { say: word } });
  b.run(5, { do: "task", spaceId: space, draft: { say: text } });
  b.run(1, { do: "note", on: p, text: `${word} ${text}` });
  return { ...b.wb, activeSpaceId: space };
}
