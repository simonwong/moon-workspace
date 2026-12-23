import { sample } from "../../src/domain/sample";
import { browser } from "./browser";
import type { Check } from "./run";

/** 对话：打开收起、说一句、撤销、换空间、重开。没接 AI，听的是固定说法 */
export async function chat(url: string, ok: Check) {
  await Promise.all([false, true].map(async (dark) => {
    const page = await browser(url, { data: sample(), dark });
    const { ev, click, type, say, esc, cmd, size } = page;
    const shot = (name: string) => page.shot(`对话${dark ? "深" : ""}-${name}`);
    const open = () => ev<boolean>("document.querySelector('.chat-panel').dataset.open === 'true'");
    const thread = () => ev<string>("document.querySelector('.thread')?.innerText ?? ''");
    const draft = () => ev<string>("document.querySelector('#composer').value");
    try {
      await click("对话");
      ok("点眼睛打开", await open());
      ok("光标直接在输入框", await ev("document.activeElement.id === 'composer'"));
      await shot("空的");
      await say("番茄钟 要加一个雪天的场景");
      ok("回了话", (await thread()).includes("撤销"));
      ok("页面上不重复提示", !(await ev("!!document.querySelector('.notice')")));
      await click("改为任务");
      ok("改为任务后只显示一遍", (await thread()).split("雪天").length === 2);
      await say("读书笔记站 搜索写完了");
      await click("撤销");
      ok("撤销标出来", (await thread()).includes("已撤销"));
      await shot("撤销");

      await type("没说完的话");
      await page.at(300, 780);
      ok("点外面收起", !(await open()));
      await cmd("n");
      ok("⌘N 打开", await open());
      ok("没发的字还在", (await draft()) === "没说完的话");
      await cmd("z");
      ok("正在打字时 ⌘Z 不碰工作台", !(await ev("!!document.querySelector('.notice')")));
      await esc();
      ok("Esc 收起", !(await open()));
      ok("焦点回到眼睛", await ev("document.activeElement.id === 'chat-button'"));

      await click("番茄钟");
      ok("进了项目页", await ev("!!document.querySelector('.project-head')"));
      await cmd("n");
      ok("换页后提示跟着变", (await ev<string>("document.querySelector('#composer').placeholder")).includes("番茄钟"));
      await esc();
      ok("Esc 只收对话，不返回", await ev("!!document.querySelector('.project-head')"));

      await click("工作");
      await click("对话");
      ok("看不到别的空间的对话", !(await thread()).includes("雪天"));
      await esc();
      await click("个人");
      await click("对话");
      await ev("document.querySelector('#composer').select()");
      for (let i = 0; i < 9; i++) await say(`番茄钟 第 ${i} 条进展，写得长一点看看会不会换行，再长一点点`);
      ok("高度有上限", await ev("document.querySelector('.chat-panel').offsetHeight <= 560"));
      ok("停在最后一句", await ev("(() => { const t = document.querySelector('.thread'); return t.scrollHeight - t.scrollTop - t.clientHeight < 2; })()"));
      await size(720, 520);
      await shot("小窗");
      ok("最小窗口放得下", await ev("(() => { const r = document.querySelector('.chat-panel').getBoundingClientRect(); return r.top >= 56 && r.left >= 0; })()"));
      await size(1280, 860);
      await esc();

      await cmd("z");
      ok("不在打字时 ⌘Z 撤销工作台", await page.until("document.querySelector('.notice')"));
      await cmd("f");
      ok("⌘F 搜索", await ev("!!document.querySelector('.seek[data-open=true] input:focus')"));
      await page.open();
      await click("对话");
      ok("重开后对话还在", (await thread()).includes("第 7 条"));
      ok(`没有报错${page.errors.length ? `：${page.errors[0]}` : ""}`, page.errors.length === 0);
    } finally {
      await page.quit();
    }
  }));
}
