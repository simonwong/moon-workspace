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
  for (const p of ["全部项目", "Mindset", "已结束", "管理空间"]) {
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

/** 全部项目那页顶上：建一个领域，再建一个项目归进去，然后在项目页改类型 */
async function create(page: Page, ok: Check) {
  const pick = async (label: string, item: string) => {
    await page.click(`${label}：`);
    const [x, y] = await page.ev<[number, number]>(`(() => { const r = [...document.querySelectorAll(".menu [role^=menuitem]")].find((b) => b.textContent === ${JSON.stringify(item)}).getBoundingClientRect(); return [r.x + r.width / 2, r.y + r.height / 2]; })()`);
    await page.at(x, y);
  };
  await page.open();
  await page.click("更多");
  await page.click("全部项目");
  await page.click("新建领域");
  await page.type("试验田");
  ok("建领域时只填名称", !(await page.has("类型：")) && !(await page.has("领域：")));
  await page.shot("示例-新建领域");
  await page.enter();
  ok("领域建好了", await page.until("[...document.querySelectorAll('.area h2')].some((h) => h.textContent === '试验田')"));
  ok("建好以后表单收起", await page.until("!document.querySelector('.new-form') && document.activeElement.textContent === '新建领域'"));
  await page.click("新建项目");
  await page.esc();
  ok("Esc 只收起表单，不离开这页", await page.until("!document.querySelector('.new-form') && document.querySelector('.create')"));
  await page.shot("示例-新建入口");
  await page.click("新建项目");
  await page.type("装书架");
  await page.click("类型：");
  ok("类型里没有领域", (await page.ev<string>("[...document.querySelectorAll('.menu [role^=menuitem]')].map((b) => b.textContent).join()")) === "APP,站点,工具,长期,其他");
  await page.shot("示例-新建项目");
  await page.esc();
  await pick("类型", "其他");
  await pick("领域", "试验田");
  await page.click("新建");
  ok("项目建在选的领域里", await page.until("[...document.querySelectorAll('.area')].find((a) => a.querySelector('h2')?.textContent === '试验田')?.textContent.includes('装书架')"));
  await page.click("装书架");
  await page.until("document.querySelector('.chips')");
  await pick("类型", "站点");
  ok("项目页能改类型，阶段跟着换", await page.until("document.querySelector('.path')?.textContent.includes('等收录')"));
  await pick("领域", "无");
  ok("项目页能移出领域", await page.until("document.querySelector('[aria-label^=领域]')?.textContent === '领域'"));
  await page.shot("示例-改类型");
}

/** 一个项目同时做两件，改优先级，最前面的跟着换 */
async function parallel(page: Page, ok: Check) {
  const h1 = () => page.ev<string>("document.querySelector('main h1').textContent");
  /** 项目页上“现在”那件 */
  const now = () => page.ev<string>("document.querySelector('.cols h3').textContent");
  const back = async () => { await page.click("返回"); await Bun.sleep(300); };
  // 重新载入会留在原来那页，这里要从首页开始
  await page.ev("sessionStorage.clear()");
  await page.open();
  ok(`首页最前面是优先级高的那件：${await h1()}`, (await h1()) === "先加上结束时的提示音。");
  ok("首页写着还有几件在进行", await page.ev("document.querySelector('.words .source').textContent.includes('另有 1 件进行中')"));
  ok("首页不标优先级", !(await page.ev("document.querySelector('main .level')")));
  await page.click("番茄钟");
  await page.shot("示例-并行-项目");
  ok("项目页列出同时进行的", await page.ev("document.querySelector('.also').textContent.includes('同时在做写上架要用的介绍')"));
  await page.click("写上架要用的介绍");
  await page.ev("document.activeElement.blur()");
  await page.key("p", 35);
  ok("按 P 打开优先级，五档带数字", await page.until("[...document.querySelectorAll('.menu [role=menuitemradio]')].map((b) => b.textContent).join() === '没定0,紧急1,高2,中3,低4'"));
  await page.shot("示例-优先级菜单");
  await page.key("2", 19);
  ok("后标高的排在先标的后面，提示说得出跟谁排", await page.until("document.querySelector('.notice')?.textContent.includes('排在「加上结束时的提示音」后面')"));
  await page.shot("示例-并行-任务");
  await page.click("先做这件");
  await back();
  ok(`说了先做，就排到最前：${await now()}`, (await now()) === "先写上架要用的介绍。" && (await page.ev("document.querySelector('.hero-note').textContent.includes('你说过先做它')")));
  await page.click("试试深色的图标");
  await page.click("开始");
  await back();
  ok("开始另一件，手上的都还在", (await now()) === "先写上架要用的介绍。" && (await page.ev("['加上结束时的提示音优先级高', '试试深色的图标优先级低'].every((s) => document.querySelector('.also').textContent.includes(s))")));
  await page.click("完成");
  ok(`做完一件，轮到下一件：${await now()}`, await page.until("document.querySelector('.cols h3').textContent === '先加上结束时的提示音。'"));
  await back();
  await page.click("给自行车打气");
  const blue = () => page.ev<string>("document.querySelector('.orb.sky').dataset.current");
  ok("不是最前面那件，任务页的圆不是蓝的", (await blue()) !== "true");
  await page.size(720, 520);
  ok("小窗口的任务页看得到按钮", await page.until("(() => { const r = document.querySelector('.task .answers').getBoundingClientRect(); return r.top > 0 && r.bottom <= innerHeight; })()"));
  await page.shot("示例-任务小窗");
  await page.size(1280, 860);
  await page.ev("document.activeElement.blur()");
  await page.key("s", 1);
  ok("按 S 打开状态", await page.until("[...document.querySelectorAll('.menu [role=menuitemradio]')].map((b) => b.textContent).join() === '候选1,进行中2,等待中3,已完成4,已放弃5'"));
  await page.shot("示例-状态菜单");
  await page.key("3", 20);
  ok("选了等待中，就能写等谁", await page.until("document.querySelector('dl').textContent.includes('在等对方')"));
  await page.click("状态：等待中");
  await page.click("进行中");
  ok("等到了，回到进行中", await page.until("document.querySelector('[data-key=s]').textContent === '进行中'"));
  await page.click("优先级：没定");
  await page.click("高");
  await page.click("先做这件");
  ok("说了先做就变蓝", await page.until("document.querySelector('.orb.sky').dataset.current === 'true'"));
  await back();
  ok(`独立任务也能先做：${await h1()}`, (await h1()) === "先给自行车打气。" && (await page.ev("document.querySelector('.words .source').textContent")) === "独立任务");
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
      }
      if (name === "示例") await parallel(page, ok);
      if (name === "示例") await create(page, ok);
      await page.size(720, 520);
      await page.open();
      await tour(page, `${name}小窗`, ok);
      ok(`${name} 页面没有报错${page.errors.length ? `：${page.errors[0]}` : ""}`, page.errors.length === 0);
    } finally {
      await page.quit();
    }
  }));
}
