import { todayOf } from "../../src/domain/view";
import { type Page, browser } from "./browser";
import { one, worst } from "./data";
import type { Check } from "./run";

/** 撑破的、跑出窗口的、省略了又看不到全文的、伸到窗口外面的菜单 */
const LOOK = `(() => {
  const name = (e) => ((e.className?.baseVal ?? e.className) || e.tagName) + "「" + e.textContent.slice(0, 14) + "」";
  const all = [...document.querySelectorAll("main *, header *, .chat *, .notices *")].filter((e) => e.checkVisibility({ visibilityProperty: true }) && !e.closest(".dots, .week, .sr"));
  const box = (e) => e.getBoundingClientRect();
  const wide = all.filter((e) => box(e).width && (box(e).right > innerWidth + 1 || box(e).left < -1) && !e.closest(".segmented")).map((e) => "出窗 " + name(e));
  const menu = all.filter((e) => e.matches(".menu") && (box(e).bottom > innerHeight + 1 || box(e).top < 0)).map((e) => "菜单被切 " + name(e));
  const cut = all.filter((e) => [...e.childNodes].some((n) => n.nodeType === 3 && n.data.trim()) && e.clientWidth > 0 && e.scrollWidth > e.clientWidth + 1)
    .flatMap((e) => (getComputedStyle(e).overflowX === "visible" ? ["撑破 " + name(e)] : e.closest("[title]") ? [] : ["省略了没有全文 " + name(e)]));
  return [...wide, ...menu, ...cut].slice(0, 3).join(", ");
})()`;

/** 真会出现、但最难摆的内容，每页走一遍，菜单都点开 */
export async function worstCase(url: string, ok: Check) {
  await Promise.all([["大", 1280, 860], ["小", 720, 520], ["宽", 2560, 1300]].map(([s, w, h]) => hard(url, ok, s as string, w as number, h as number)).concat(single(url, ok), oneScreen(url, ok)));
}

/** 首页正好一屏：不滚动，看得见的都是整个的，没露出来的都数在“还有几件”里 */
async function oneScreen(url: string, ok: Check) {
  const full = worst();
  const quiet = Object.values(full.spaces).find((s) => s.name === "不提议")!.id;
  const of = (id: string) => todayOf(full, full.spaces[id]!, new Date());
  await Promise.all([full.activeSpaceId, quiet].map(async (id) => {
    const page = await browser(url, { data: { ...full, activeSpaceId: id } });
    const { asks, then, more } = of(id);
    try {
      for (const [w, h] of [[720, 520], [1280, 520], [1600, 520], [720, 860], [1000, 640], [1280, 700], [1280, 760], [1280, 860], [2560, 1300]] as const) {
        await page.size(w, h);
        await Bun.sleep(150);
        const at = `${full.spaces[id]!.name} ${w}×${h}`;
        const look = () => page.ev<[number, string, number, string, boolean]>(`(() => {
          const foot = document.querySelector(".plan-foot").getBoundingClientRect();
          const all = [...document.querySelectorAll(".words > *, .plan section:not([data-out]) *")].filter((e) => e.getBoundingClientRect().bottom > foot.top + 1 || e.getBoundingClientRect().right > innerWidth);
          return [document.documentElement.scrollHeight - innerHeight, foot.bottom > innerHeight ? "底边" : all.slice(0, 2).map((e) => e.textContent.slice(0, 12)).join(), document.querySelectorAll(".plan section:not([data-out])").length, document.querySelector(".plan-foot").textContent, !!document.querySelector(".advice[data-out]")];
        })()`);
        let seen = await look();
        // 电脑忙的时候，刚换大小还没排完，再等一下看
        if (seen[0] || seen[1]) { await Bun.sleep(600); seen = await look(); }
        const [over, cut, shown, foot, less] = seen;
        ok(`首页 ${at} 不滚动`, over === 0);
        ok(`首页 ${at} 没有压到底边${cut && `：${cut}`}`, !cut);
        const left = more + asks.length - shown + (less ? then.length : 0);
        ok(`首页 ${at} 收起来的数得对：露出 ${shown}，写着 ${foot}`, foot === (left ? `还有 ${left} 件` : "全部项目") && (!asks.length || shown > 0));
      }
    } finally {
      await page.quit();
    }
  }));
}

async function hard(url: string, ok: Check, size: string, w: number, h: number) {
  const page = await browser(url, { data: worst(), dark: size === "小" });
  const { click, ev, esc, open, type } = page;
  const step = steps(page, `难${size}`, ok);
  const all = async () => { await open(); await click("更多"); await click("全部项目"); };
  try {
    await page.size(w, h);
    await open();
    await step("首页", async () => {});
    ok(`难${size} 并排的标题在同一条线上`, await ev("(() => { const rows = new Map(); for (const s of document.querySelectorAll('.plan section:not([data-out])')) { const y = Math.round(s.getBoundingClientRect().top); rows.set(y, [...(rows.get(y) ?? []), s.querySelector('h2').getBoundingClientRect().top]); } return [...rows.values()].every((r) => Math.max(...r) - Math.min(...r) < 0.5); })()"));
    await step("全部", all, true);
    await step("领域菜单", () => click("customer-feedback-from-enterprise的更多操作"));
    await step("新建项目", async () => { await all(); await click("新建项目"); await type("一个名字"); await click("领域："); });
    await step("暂停的", async () => { await all(); await click("停了三年"); }, true);
    ok(`难${size} 暂停的项目看得出是暂停`, (await ev<string>("document.querySelector('.cols h3').textContent")) === "已暂停。" && (await page.has("恢复")));
    await step("项目", async () => { await all(); await ev("document.querySelector('.cell').click()"); }, true);
    ok(`难${size} 隔年的日期写了年份`, await ev("/20\\d\\d 年/.test(document.querySelector('.project-path').textContent)"));
    await step("项目菜单", async () => { await ev("scrollTo(0, 0)"); await click("更多操作"); });
    await step("原话", async () => { await esc(); await click("看原话"); }, true);
    await step("任务", () => click("回复 bartholomew"), true);
    await step("任务菜单", () => click("更多操作"));
    await step("已结束", async () => { await open(); await click("更多"); await click("已结束"); }, true);
    await step("空间", async () => { await click("更多"); await click("管理空间"); }, true);
    await step("空间菜单", () => click("家里的更多操作"));
    await step("搜索", async () => { await esc(); await click("搜索"); await type("的"); });
    ok(`难${size} 搜索框不压住空间切换`, await ev("document.querySelector('.seek').getBoundingClientRect().left >= document.querySelector('.bar .segmented').getBoundingClientRect().right"));
    await step("最后一个空间", async () => { await esc(); await esc(); await ev("[...document.querySelectorAll('.bar .segmented button')].at(-1).click()"); await Bun.sleep(400); }, true);
    ok(`难${size} 选中的空间看得到`, await ev("(() => { const a = document.querySelector('.bar [data-on]').getBoundingClientRect(); const b = document.querySelector('.bar .segmented').getBoundingClientRect(); return a.left >= b.left - 1 && a.right <= b.right + 1; })()"));
    await step("对话", async () => { await click("对话"); await type("第一行\n第二行 https://example.com/workspaces/acme/projects/q3-launch/docs/9f8e7d6c5b4a?tab=comments\n第三行"); await page.enter(); });
    ok(`难${size} 没有报错${page.errors.length ? `：${page.errors[0]}` : ""}`, page.errors.length === 0);
  } finally {
    await page.quit();
  }
}

async function single(url: string, ok: Check) {
  const page = await browser(url, { data: one() });
  const { click, ev } = page;
  const step = steps(page, "一件", ok);
  try {
    await step("首页", async () => {});
    await step("全部", async () => { await click("更多"); await click("全部项目"); });
    await step("项目", () => ev("document.querySelector('.cell').click()"));
    await step("空间", async () => { await click("更多"); await click("管理空间"); });
    await step("搜不到", async () => { await click("搜索"); await page.type("没有的"); });
  } finally {
    await page.quit();
  }
}

const steps = (page: Page, set: string, ok: Check) => async (name: string, go: () => Promise<unknown>, full = false) => {
  await go();
  await page.shot(`${set}-${name}`, full);
  const wrong = await page.ev<string>(LOOK);
  ok(`${set} ${name}${wrong && `：${wrong}`}`, !wrong);
};
