import { sample } from "../../src/domain/sample";
import { type Page, browser } from "./browser";
import type { Check } from "./run";
import { inWindow } from "./window";

/** 界面里的动画最长多久 */
const LONGEST = 300;

/** 每帧记下正在放的动画：动什么、连等带放多久。一直循环的不算 */
const WATCH = `window.__seen = new Map(); (() => {
  const look = () => {
    for (const a of document.getAnimations()) {
      const t = a.effect.getComputedTiming();
      // 时间还是 0 的，是这一帧刚冒出来、还没画的；马上会被放完的也在里面
      if (t.endTime === Infinity || a.playState !== "running" || !(a.currentTime > 0)) continue;
      const props = a.transitionProperty ? [a.transitionProperty] : [...new Set(a.effect.getKeyframes().flatMap((k) => Object.keys(k)))].filter((k) => !["offset", "computedOffset", "easing", "composite"].includes(k));
      const who = a.effect.target;
      window.__seen.set((who.className?.baseVal ?? who.className) + "|" + (a.animationName ?? "") + "|" + props, { end: t.endTime, props });
    }
    requestAnimationFrame(look);
  };
  look();
})()`;
type Seen = [string, { end: number; props: string[] }][];

/** 做一件事，看它引出了哪些动画 */
async function seen(page: Page, act: () => Promise<unknown>): Promise<Seen> {
  await Bun.sleep(400);
  await page.ev("window.__seen.clear()");
  await act();
  await Bun.sleep(100);
  return page.ev<Seen>("[...window.__seen]");
}
const names = (s: Seen) => s.map(([k]) => k).join("；");
const width = (page: Page) => page.ev<number>("document.querySelector('.menu')?.getBoundingClientRect().width ?? 0");

/** 动效的规矩：键盘引出的直接到位，鼠标引出的不超过 0.3 秒，半路能掉头，系统要求减弱时只剩淡入 */
export async function motion(url: string, ok: Check) {
  const inside = async (still: boolean) => {
    const page = await browser(url, { still });
    await page.send("Page.addScriptToEvaluateOnNewDocument", { source: inWindow(sample(), { wait: 0, connected: true }) });
    await page.open();
    await page.until("document.querySelector('.scene h1')");
    await page.ev(WATCH);
    return page;
  };
  const focus = (name: string) => (p: Page) => p.ev(`[...document.querySelectorAll("button")].find((b) => (b.getAttribute("aria-label") || b.textContent).includes("${name}")).focus()`);

  const keys = async () => {
    const page = await inside(false);
    try {
      const did: [string, () => Promise<unknown>][] = [
        ["⌘F 打开搜索", () => page.cmd("f")],
        ["Esc 收起搜索", () => page.esc()],
        ["⌘N 打开对话", () => page.cmd("n")],
        ["Esc 收起对话", () => page.esc()],
        ["回车点月亮，侧边栏出来", async () => { await page.ev("document.querySelector('.moon').focus()"); await page.enter(); }],
        ["回车在侧边栏里换页", async () => { await page.ev("document.querySelector('.side [title=全部项目]').focus()"); await page.enter(); }],
        ["回车打开菜单", async () => { await focus("更多操作")(page); await page.enter(); }],
        ["Esc 收起菜单", () => page.esc()],
        ["空格打开菜单", async () => { await focus("更多操作")(page); await page.key(" ", 32); }],
        ["又收起菜单", () => page.esc()],
        ["Esc 回首页", () => page.esc()],
        ["菜单栏里打开设置", () => page.ev("fromGo('command', 'settings')")],
        ["菜单栏里打开对话", () => page.ev("fromGo('command', 'chat')")],
      ];
      for (const [name, act] of did) {
        // 设置页的图标等状态问到了才换样子，那一下淡入不是按键引出的
        const s = (await seen(page, act)).filter(([k]) => !k.startsWith("|fade"));
        ok(`${name}没有直接到位：${names(s)}`, !s.length);
      }
      ok("键盘走完一圈，对话是开着的", await page.ev("document.querySelector('.chat-panel').dataset.open === 'true'"));
      ok(`键盘走一圈没有报错：${page.errors[0]}`, !page.errors.length);
    } finally {
      await page.quit();
    }
  };

  const mouse = async (still: boolean) => {
    const page = await inside(still);
    const all: Seen = [];
    const step = async (name: string, act: () => Promise<unknown>, moves = true) => {
      const s = await seen(page, act);
      if (moves) ok(`${still ? "减弱时" : ""}${name}一点过渡都没有`, s.length > 0);
      all.push(...s);
    };
    try {
      await step("点开搜索", () => page.click("搜索"));
      await step("收起搜索", () => page.at(300, 780));
      await step("点月亮", page.moon);
      await step("换页", () => page.go("全部项目"), false);
      await step("点开菜单", () => page.click("更多操作"));
      await step("收起菜单", () => page.at(700, 780));
      await step("回首页", page.moon);
      await step("打开项目", () => page.click("番茄钟"));
      await step("换空间", () => page.click("工作"));
      await step("打开对话", () => page.click("对话"));
      ok(`${still ? "减弱时" : ""}打开对话，光标在输入框`, await page.ev("document.activeElement.id === 'composer'"));
      await step("问一句", async () => { await page.say("先做哪件"); await page.until("document.querySelector('.reply')?.textContent.endsWith('今天做。')"); });
      await step("看上下文", () => page.click("上下文"));
      await page.shot(`动效-上下文${still ? "-减弱" : ""}`);
      if (still) {
        const moved = all.filter(([, a]) => a.props.some((p) => !["opacity", "color", "backgroundColor", "background-color", "visibility"].includes(p)));
        ok(`减弱时还在挪：${names(moved)}`, !moved.length);
      } else {
        const slow = all.filter(([, a]) => a.end > LONGEST);
        ok(`超过 ${LONGEST} 毫秒：${slow.map(([k, a]) => `${k} ${a.end}`).join("；")}`, !slow.length);
        const again = await seen(page, () => page.click("回到对话"));
        ok(`从上下文回来，旧的话又弹了一遍：${names(again)}`, !again.some(([k]) => /\|(open|pop)\|/.test(k)));
        await page.click("上下文，已用");
        // 指着看各类占多少，数字直接换
        const hover = await seen(page, () => page.ev("document.querySelector('.parts button').dispatchEvent(new PointerEvent('pointerover', { bubbles: true }))"));
        ok("指着一类时，写的是那一类", await page.ev("document.querySelector('.tally').innerText.includes('说明')"));
        ok("指着一类时数字还在滚", !names(hover).includes("digit"));
        await page.shot("动效-指着一类");
        await page.at(300, 780);

        await page.click("示例官网改版");
        // 菜单长到一半就点外面，从半路缩回去，不先跳到全开
        await Bun.sleep(400);
        const path = await page.ev<number[]>(`new Promise((done) => {
          const at = [], t0 = performance.now();
          let shut = false;
          document.querySelector(".chips .menu-anchor button").click();
          const look = () => {
            const t = performance.now() - t0;
            if (t > 40 && !shut) { shut = true; document.body.dispatchEvent(new PointerEvent("pointerdown", { bubbles: true })); }
            const menu = document.querySelector(".menu");
            if (menu) at.push(Math.round(menu.getBoundingClientRect().width));
            if (t < 400) requestAnimationFrame(look); else done(at);
          };
          requestAnimationFrame(look);
        })`);
        const top = path.indexOf(Math.max(...path));
        ok(`半路收起的菜单跳了一下：${path}`, path.length > 4 && Math.max(...path) < 192 && path.slice(top).every((w, i, a) => !i || w <= a[i - 1]!));
        ok("半路收起以后，菜单没了", (await width(page)) === 0);
      }
      ok(`用鼠标走一圈没有报错：${page.errors[0]}`, !page.errors.length);
    } finally {
      await page.quit();
    }
  };
  await Promise.all([keys(), mouse(false), mouse(true)]);
}
