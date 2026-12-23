import { sample } from "../../src/domain/sample";
import { type Page, browser } from "./browser";
import type { Check } from "./run";
import { blank, heavy, long } from "./data";

/** 整页横向撑出去的，或者字跑出自己那一格的。用省略号或自己能滚的不算 */
const SPILL = `(() => {
  const name = (e) => (e.className?.baseVal ?? e.className) || e.tagName;
  const all = [...document.querySelectorAll("main *, header *")].filter((e) => e.checkVisibility({ visibilityProperty: true }));
  const wide = document.documentElement.scrollWidth > innerWidth ? all.filter((e) => e.getBoundingClientRect().right > innerWidth + 1) : [];
  const text = all.filter((e) => [...e.childNodes].some((n) => n.nodeType === 3 && n.data.trim()) && e.clientWidth > 0 && getComputedStyle(e).overflowX === "visible" && !e.closest(".week") && e.scrollWidth > e.clientWidth + 1);
  return [...wide, ...text].slice(0, 3).map((e) => name(e) + "「" + e.textContent.slice(0, 12) + "」").join(", ");
})()`;

/** 每一页都走一遍，看有没有撑破 */
async function tour(page: Page, name: string, ok: Check) {
  const look = async (what: string) => {
    await page.shot(`${name}-${what}`);
    const spill = await page.ev<string>(SPILL);
    ok(`${name} ${what} 的字没有撑破${spill && `：${spill}`}`, !spill);
  };
  await look("首页");
  for (const p of ["全部项目", "已结束", "管理空间"]) {
    await page.click("更多");
    await page.click(p);
    await look(p);
  }
  await page.click("搜索");
  await page.type("项目");
  await look("搜索");
  await page.esc();
  await page.esc();
}

export async function pages(url: string, ok: Check) {
  const sets = { 示例: sample(), 空的: blank(), 很长: long(), 很多: heavy() };
  await Promise.all(Object.entries(sets).map(async ([name, data], i) => {
    const page = await browser(url, { data, dark: i % 2 === 1 });
    try {
      await tour(page, name, ok);
      if (name === "示例" || name === "很长") {
        await page.click("更多");
        await page.click("全部项目");
        await page.ev("document.querySelector('.cell').click()");
        ok(`${name} 打开了项目页`, await page.until("document.querySelector('.project-head')"));
        await page.shot(`${name}-项目`);
        const spill = await page.ev<string>(SPILL);
        ok(`${name} 项目页的字没有撑破${spill && `：${spill}`}`, !spill);
        await page.click("近一年");
        await page.shot(`${name}-近一年`);
      }
      await page.size(720, 520);
      await page.open();
      await tour(page, `${name}小窗`, ok);
      ok(`${name} 页面没有报错${page.errors.length ? `：${page.errors[0]}` : ""}`, page.errors.length === 0);
    } finally {
      await page.quit();
    }
  }));
}
