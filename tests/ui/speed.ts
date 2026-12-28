import { browser } from "./browser";
import { heavy } from "./data";
import type { Check } from "./run";

/** 点下去到画出来最多多久。超过 100 毫秒人就觉得慢，这里再宽一点，免得机器忙时误报 */
const MOST = 150;

/** 用了几年以后还快不快 */
export async function speed(url: string, ok: Check) {
  const page = await browser(url, { data: heavy() });
  /** 做一件事，等它画出来，要多少毫秒 */
  const time = (doing: string) => page.ev<number>(`new Promise((done) => {
    const t = performance.now();
    ${doing};
    requestAnimationFrame(() => setTimeout(() => done(Math.round(performance.now() - t)), 0));
  })`);
  const button = (name: string) => `[...document.querySelectorAll("button")].find((b) => (b.getAttribute("aria-label") || b.textContent).includes("${name}")).click()`;
  const took: Record<string, number> = {};
  const all = async (name: string, doing: string, undo?: () => Promise<void>) => {
    const three = [];
    for (let i = 0; i < 3; i++) {
      three.push(await time(doing));
      await Bun.sleep(400);
      await undo?.();
    }
    took[name] = three.sort((a, b) => a - b)[1]!;
  };
  try {
    const moon = "document.querySelector('.moon').click()";
    await all("点月亮到全部任务", moon, page.moon);
    await page.go("已结束");
    await all("全部项目", "document.querySelector('.side [title=全部项目]').click()", () => page.go("已结束"));
    await all("点月亮回首页", moon, () => page.go("已结束"));
    await page.go("首页");
    await page.click("搜索");
    await all("搜索一个字", `(() => { const e = document.querySelector(".seek input"); Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value").set.call(e, e.value + "进"); e.dispatchEvent(new Event("input", { bubbles: true })); })()`);
    await page.esc();
    await page.esc();
    await page.click("对话");
    await all("打一个字", `(() => { const e = document.querySelector("#composer"); Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, "value").set.call(e, e.value + "字"); e.dispatchEvent(new Event("input", { bubbles: true })); })()`);
    await page.esc();
    await all("回答一件", `document.querySelector(".words .answers .btn, .plan .answers .btn").click()`, () => page.cmd("z"));
    for (const [name, ms] of Object.entries(took)) ok(`数据很多时，${name}用了 ${ms} 毫秒`, ms <= MOST);
    if (process.env.TIMES) console.log(took);
  } finally {
    await page.quit();
  }
}
