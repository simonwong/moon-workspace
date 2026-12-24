import { describe, expect, test } from "bun:test";
import { linkName, parseMemo, webUrl } from "../src/domain/memo";
import { type Op, type Workbench, apply, empty } from "../src/domain/model";

const NOW = "2026-12-24T02:00:00.000Z";
const made = () => {
  const a = apply(empty(), { do: "space", name: "个人" }, NOW).wb;
  const b = apply(a, { do: "project", spaceId: a.activeSpaceId, name: "网站", kind: "site" }, NOW).wb;
  return { wb: b, id: Object.keys(b.projects)[0]! };
};
const edit = (wb: Workbench, id: string, patch: Extract<Op, { do: "edit-project" }>["patch"]) => apply(wb, { do: "edit-project", id, patch }, NOW);

describe("链接", () => {
  test("只认网页地址，省了 https 的补上", () => {
    expect(webUrl(" github.com/a/b ")).toBe("https://github.com/a/b");
    expect(webUrl("http://localhost:5173/x")).toBe("http://localhost:5173/x");
    expect(webUrl("example.com:8080/x")).toBe("https://example.com:8080/x");
    for (const bad of ["", "随便写的", "a b.com", "javascript:alert(1)", "file:///etc/passwd", "data:text/html,x", "https://me:pw@example.com", "ftp://a.com", "https://"]) expect(webUrl(bad)).toBeUndefined();
  });
  test("没起名字也看得出是哪儿", () => {
    expect(linkName({ url: "https://github.com/moon/web/tree/main" })).toBe("仓库 moon/web");
    expect(linkName({ url: "https://www.example.com/a" })).toBe("example.com");
    expect(linkName({ url: "https://github.com/a/b", name: "仓库" })).toBe("仓库");
  });
  test("存进项目：不是网址、重复、太多的都说原因；能撤销", () => {
    const { wb, id } = made();
    const r = edit(wb, id, { links: [{ url: "github.com/a/b", name: " 仓库 " }] });
    expect(r.wb.projects[id]!.links).toEqual([{ url: "https://github.com/a/b", name: "仓库" }]);
    expect(r.tell).toBe("链接已保存");
    expect(edit(r.wb, id, { links: [{ url: "javascript:alert(1)" }] })).toMatchObject({ refused: true });
    expect(edit(r.wb, id, { links: [{ url: "a.com" }, { url: "https://a.com/" }] }).tell).toBe("已经有这个链接了");
    expect(edit(r.wb, id, { links: Array.from({ length: 13 }, (_, i) => ({ url: `a${i}.com` })) }).tell).toContain("最多");
    const gone = edit(r.wb, id, { links: [] });
    expect([gone.tell, gone.wb.projects[id]!.links]).toEqual(["链接已删除", undefined]);
    expect(apply(gone.wb, { do: "undo" }, NOW).wb.projects[id]!.links).toHaveLength(1);
  });
});

describe("备注", () => {
  test("认得链接、列表、加粗，别的照原样", () => {
    expect(parseMemo("**先看**这里 https://a.com/x。\n\n- 一\n- [二](https://b.com)\n1. 甲\n\n2 < 3 <b>")).toEqual([
      { line: [{ text: "先看", bold: true }, { text: "这里 " }, { text: "https://a.com/x", url: "https://a.com/x" }, { text: "。" }] },
      { list: "•", items: [[{ text: "一" }], [{ text: "二", url: "https://b.com/" }]] },
      { list: "1.", items: [[{ text: "甲" }]] },
      { line: [{ text: "2 < 3 <b>" }] },
    ]);
  });
  test("不能点的地址就是普通的字；写到一半的记号也照显示", () => {
    for (const t of ["[点我](javascript:alert(1))", "**没写完", "[空的]()", "a*b*c"]) expect(parseMemo(t)).toEqual([{ line: [{ text: t }] }]);
  });
  test("怎么写，字都不会丢", () => {
    const bits = ["**", "粗", "[x](https://a.com)", "https://b.com/c,", " ", "- ", "1. ", "\n", "字", "(", ")", "]"];
    for (let i = 0; i < 3000; i++) {
      const text = Array.from({ length: 12 }, (_, k) => bits[(i * 7 + k * k * 13 + ((i * (k + 3)) >> 2)) % bits.length]).join("");
      const shown = parseMemo(text).flatMap((b) => (b.list ? b.items : [b.line])).flat().map((s) => s.text).join("");
      const words = (s: string) => [...s].filter((c) => /[粗字xb]/.test(c)).join("");
      expect(words(shown)).toBe(words(text.replace(/\]\(https:\/\/a\.com\)/g, "]")));
    }
  });
  test("存进项目：太长不收，清空就没有，旧项目没有备注照常", () => {
    const { wb, id } = made();
    expect(wb.projects[id]!.memo).toBeUndefined();
    const r = edit(wb, id, { memo: "  记一下  " });
    expect([r.tell, r.wb.projects[id]!.memo]).toEqual(["备注已保存", "记一下"]);
    expect(edit(r.wb, id, { memo: "长".repeat(5001) }).refused).toBe(true);
    expect(edit(r.wb, id, { memo: " " }).wb.projects[id]!.memo).toBeUndefined();
  });
});
