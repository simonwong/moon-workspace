import { taskGroups } from "../../src/domain/view";
import { type Page, browser } from "./browser";
import { heavy, long, moods, one, rich, worst } from "./data";
import type { Check } from "./run";

/** 月亮和侧边栏：首页永远没有侧边栏，点月亮到全部任务时才出现；月亮和眼睛浮着，但不挡住要看的 */

const PAGE = "document.querySelector('[data-layout]').dataset.layout";
const SIDE = "document.querySelector('.side').dataset.open === 'true'";
const MOON = "(() => { const r = document.querySelector('.moon').getBoundingClientRect(); return { x: r.x + r.width / 2, y: r.y + r.height / 2 }; })()";
const at = (page: string) => `${PAGE} === '${page}' && (${SIDE}) === ${page !== "home"}`;

export async function moon(url: string, ok: Check) {
  await Promise.all([walk(url, ok), narrow(url, ok), ...sets().map(([name, data]) => covered(url, ok, name, data))]);
}

/** 来回切换、停在原处、键盘走通 */
async function walk(url: string, ok: Check) {
  const page = await browser(url, { data: heavy() });
  const { ev, until, key, esc, enter } = page;
  const where = () => ev<{ x: number; y: number }>(MOON);
  try {
    ok("首页没有侧边栏", await ev(at("home")));
    const from = await where();
    await page.at(from.x, from.y);
    ok("点月亮到全部任务，侧边栏出现", await until(at("tasks")));
    const to = await where();
    ok(`月亮原地不动：${JSON.stringify([from, to])}`, Math.hypot(to.x - from.x, to.y - from.y) < 1);
    ok("标着现在在哪一页", (await ev("document.querySelector('.side [aria-current=page]').textContent")) === "全部任务");
    const wb = heavy();
    const all = taskGroups(wb, wb.spaces[wb.activeSpaceId]!, new Date()).flatMap((g) => g.tasks).length;
    ok(`没结束的一件不少：${all}`, all > 50 && (await ev("document.querySelectorAll('.job').length")) === all);
    ok("没有复选框", !(await ev("document.querySelector('main input')")));
    await page.at(from.x, from.y);
    ok("鼠标不挪再点，回首页，侧边栏没了", await until(at("home")));

    await page.moon();
    await ev("scrollTo(0, 900)");
    ok("往下滚，月亮停进顶栏", await until("document.querySelector('.moon').hasAttribute('data-docked')"));
    const docked = await where();
    ok(`停在顶栏中线上：${docked.y}`, Math.abs(docked.y - 28) < 1);
    await page.at(docked.x, docked.y);
    ok("停在顶栏也点得到", (await until(at("home"))) && (await ev("scrollY")) === 0);
    await page.moon();
    ok("再进来停在原处", await until(`${at("tasks")} && scrollY === 900`));

    await ev("document.querySelectorAll('.job')[30].scrollIntoView({ block: 'center' })");
    const y = await ev<number>("scrollY");
    await ev("document.querySelectorAll('.job')[30].click()");
    ok("从清单里打开一件，侧边栏留着，标着从哪来", await until("document.querySelector('.task') && document.querySelector('.side [aria-current=true]')?.textContent === '全部任务'"));
    await page.click("返回");
    ok("返回还在那一行", await until(`${at("tasks")} && Math.abs(scrollY - ${y}) < 2`));

    await page.go("全部项目");
    ok("侧边栏里换到全部项目", await until(at("all")));
    await esc();
    ok("Esc 回首页", await until(at("home")));
    await ev("document.querySelector('.advice .thing').click()");
    ok("从首页打开的任务没有侧边栏", await until(`document.querySelector('.task') && !(${SIDE})`));
    await page.moon();
    ok("在任务页点月亮，回首页", await until(at("home")));

    await ev("document.querySelector('.moon').focus()");
    await enter();
    ok("月亮上按回车也行", await until(at("tasks")));
    ok("焦点还在月亮上", await ev("document.activeElement.className === 'moon'"));
    await key("Tab", 9);
    ok("再按 Tab 就到侧边栏第一项", (await ev("document.activeElement.closest('.side') && document.activeElement.textContent")) === "首页");
    await key("Tab", 9);
    await key("Tab", 9);
    await enter();
    ok("在侧边栏里用键盘换页", await until(at("all")));
    await page.go("首页");
    ok("点侧边栏的首页也回去", await until(at("home")));
    ok("收起以后，Tab 走不到里面", await ev("document.querySelector('.side').inert"));

    await ev("for (let i = 0; i < 7; i++) document.querySelector('.moon').click()");
    await Bun.sleep(300);
    ok("连点七下，页面和侧边栏对得上", await ev(`(${at("home")}) || (${at("tasks")})`));
    await page.go("全部任务");

    const jobs = () => ev<number>("document.querySelectorAll('.job').length");
    const inOpen = await ev<number>("document.querySelectorAll('[data-group=open] .job').length");
    await ev("document.querySelector('[data-group=open] .band').click()");
    ok("点组名收起这一组", await until("document.querySelector('[data-group=open] .band').getAttribute('aria-expanded') === 'false'") && (await jobs()) === all - inOpen);
    await page.moon();
    await page.moon();
    ok("来回切还记得收起了", (await until(at("tasks"))) && (await jobs()) === all - inOpen);
    await ev("document.querySelector('[data-group=open] .band').click()");
    ok("再点又打开", await until(`document.querySelectorAll('.job').length === ${all}`));

    await page.click("工作");
    ok("换空间，还在全部任务，换成那边的", await until(`${at("tasks")} && document.querySelector('.bar [data-on]').textContent === '工作'`));
    ok(`没有报错：${page.errors[0]}`, !page.errors.length);
  } finally {
    await page.quit();
  }
}

/** 最小的窗口，和字放大以后更窄的 */
async function narrow(url: string, ok: Check) {
  const page = await browser(url, { data: worst() });
  try {
    for (const [w, h] of [[720, 520], [480, 640], [360, 480]] as const) {
      await page.size(w, h);
      await page.go("全部任务");
      ok(`${w}×${h} 侧边栏每一项都完整，和内容并排`, await page.until(`(() => {
        const all = [...document.querySelectorAll('.side button')], s = document.querySelector('.side').getBoundingClientRect();
        return s.left === 0 && all.at(-1).getBoundingClientRect().bottom <= innerHeight && all.every((b) => b.scrollWidth <= b.clientWidth) && s.right <= document.querySelector('main .scene').getBoundingClientRect().left + 1 && document.documentElement.scrollWidth <= innerWidth;
      })()`));
      await page.shot(`月亮-${w}`);
      await page.go("首页");
    }
    ok(`窄窗口没有报错：${page.errors[0]}`, !page.errors.length);
  } finally {
    await page.quit();
  }
}

const sets = () => [["难", worst()], ["很长", long()], ["很忙", moods(4)], ["丰富", rich()], ["一件", one()], ["很多", heavy()]] as const;
const SIZES = [[720, 520], [720, 900], [860, 620], [981, 700], [1280, 860], [1920, 1080]] as const;

/** 被盖住的。首页不滚动，什么都不许被盖；清单一进来不许被月亮盖，每样东西都要有一个滚动位置，不被月亮和眼睛盖住。月亮四周还要空 4px */
const COVERED = `(async () => {
  const home = ${PAGE} === "home", root = document.documentElement, max = root.scrollHeight - innerHeight;
  const LEAF = "h1, .words p, .word, .kind, .source, .plan h2, .plan p, .btn, .say, .facts, .tag, .band span, .area h2, .cell strong, .cell small, .cell span span, .paused .pick";
  const marks = [], out = [], eye = document.querySelector(".chat-btn").getBoundingClientRect(), side = document.querySelector(".side").getBoundingClientRect();
  for (const e of document.querySelectorAll("main :is(" + LEAF + ")")) {
    if (e.closest("[data-out]") || !e.checkVisibility()) continue;
    const g = document.createRange();
    g.selectNodeContents(e);
    const host = (e.closest(".say, .facts, .tag, .pick, .clamp, small") ?? e).getBoundingClientRect();
    for (const x of e.matches(".btn, .kind, .tag") ? [e.getBoundingClientRect()] : [...g.getClientRects()].filter((x) => x.top < host.bottom - 2))
      if (x.width > 1) marks.push({ name: (e.textContent || e.className).slice(0, 14), l: Math.max(x.left, host.left), r: Math.min(x.right, host.right), t: x.top + scrollY + 2, b: x.bottom + scrollY - 2 });
  }
  for (const y of home ? [0] : [0, 30, 60, 90, 128, 300].filter((y) => y <= max)) {
    scrollTo(0, y);
    await new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r)));
    const m = document.querySelector(".moon .orb").getBoundingClientRect(), cx = (m.left + m.right) / 2, cy = (m.top + m.bottom) / 2, rad = m.width / 2 + 4;
    for (const k of marks) {
      if (k.t - y < 56 || k.t - y > innerHeight) continue;
      const dx = Math.max(k.l - cx, 0, cx - k.r), dy = Math.max(k.t - y - cy, 0, cy - (k.b - y));
      if (dx * dx + dy * dy < rad * rad) out.push("滚" + y + "被月亮盖：" + k.name);
    }
  }
  scrollTo(0, 0);
  for (const k of marks) {
    const under = k.l < eye.right && k.r > eye.left;
    if (home ? under && k.t < eye.bottom && k.b > eye.top : under && k.b - max > eye.top) out.push("被眼睛盖：" + k.name);
    if (side.width && k.l < side.right) out.push("伸进侧边栏：" + k.name);
  }
  if (home && max > 0) out.push("首页要滚 " + max);
  if (root.scrollWidth > innerWidth) out.push("横着滚");
  if (!marks.length) out.push("什么都没量到");
  return [...new Set(out)].slice(0, 4).join("，");
})()`;

async function covered(url: string, ok: Check, name: string, data: ReturnType<typeof sets>[number][1]) {
  const page: Page = await browser(url, { data });
  try {
    for (const what of ["首页", "全部任务", "全部项目"]) {
      await page.go(what);
      for (const [w, h] of SIZES) {
        await page.size(w, h);
        await page.ev("new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r)))");
        // 月亮换位置要走一小段，走完再量
        await page.until("!document.querySelector('.moon').getAnimations().length");
        const wrong = await page.ev<string>(COVERED);
        ok(`${name} ${what} ${w}×${h}${wrong && `：${wrong}`}`, !wrong);
      }
    }
    ok(`${name} 没有报错：${page.errors[0]}`, !page.errors.length);
  } finally {
    await page.quit();
  }
}
