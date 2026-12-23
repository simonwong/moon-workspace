import { sample } from "../../src/domain/sample";
import { browser } from "./browser";
import type { Check } from "./run";
import { blank } from "./data";

/** 出了事也不能是一片白 */
export async function trouble(url: string, ok: Check) {
  // 数据里有页面看不懂的东西：阶段对不上
  const data = sample();
  const id = Object.keys(data.projects)[0]!;
  const odd = { ...data, activeSpaceId: data.projects[id]!.spaceId, projects: { ...data.projects, [id]: { ...data.projects[id]!, stage: "没有这个阶段" } } };
  const broken = await browser(url, { data: odd });
  try {
    ok("页面出错时有说明", await broken.until("document.querySelector('.failed h1')?.textContent === '页面出错了'"));
    await broken.shot("出错");
    ok("能重新载入", await broken.has("重新载入"));
    ok("出错时不动存着的数据", (await broken.ev<string>("localStorage.getItem('workbench.v4')")) === JSON.stringify(odd));
  } finally {
    await broken.quit();
  }

  const fresh = await browser(url, { data: blank() });
  try {
    await fresh.click("说一件");
    ok("空的首页能直接说", await fresh.ev("document.querySelector('.chat-panel').dataset.open === 'true' && document.activeElement.id === 'composer'"));
    await fresh.say("买一盆薄荷");
    await fresh.esc();
    ok("说完就有要做的", !(await fresh.ev<string>("document.querySelector('main h1').textContent")).includes("没有要做的"));
  } finally {
    await fresh.quit();
  }
}
