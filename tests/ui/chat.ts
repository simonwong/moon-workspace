import { sample } from "../../src/domain/sample";
import { browser } from "./browser";
import type { Check } from "./run";
import { inWindow } from "./window";

/** 对话：打开收起、说一句、撤销、换空间、重开。没接 AI，听的是固定说法 */
export async function chat(url: string, ok: Check) {
  await Promise.all([withAI(url, ok), drafts(url, ok), ...[false, true].map(async (dark) => {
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
  })]);
}

/** 接了 AI：答到一半断了、改了几处、换了空间，都接得住。答什么是排好的，不碰网络 */
async function withAI(url: string, ok: Check) {
  const page = await browser(url);
  const { ev, until, click, say, has } = page;
  const thread = () => ev<string>("document.querySelector('.thread')?.innerText ?? ''");
  const next = (...turns: object[]) => ev(`void (go.ai = ${JSON.stringify(turns)})`);
  const call = (name: string, args: object) => ({ functionCall: { id: `c${Math.random()}`, name, args } });
  const text = (t: string) => ({ parts: [{ text: t }], end: "STOP" });
  const typing = () => ev<boolean>("document.activeElement.id === 'composer'");
  const list = { parts: [call("change_many", { changes: [{ do: "add_task", say: "买牛奶" }, { do: "add_task", say: "买面包" }] })], end: "STOP" };
  try {
    await page.send("Page.addScriptToEvaluateOnNewDocument", { source: inWindow(sample(), { wait: 60, connected: true }) });
    await page.open();
    await until("document.querySelector('.bar')");
    await Bun.sleep(400);
    await click("对话");

    await next({ parts: [call("change", { do: "add_task", say: "买牛奶" })], end: "STOP" }, { parts: [{ text: "说到一半" }], end: "SAFETY" });
    await say("买牛奶");
    ok("改完才断：说清没答完", await until("document.querySelector('.thread')?.innerText.includes('审核拦下了')"));
    ok("说出来的还在", (await thread()).includes("说到一半"));
    ok("改了的能撤销，也能重试", (await has("撤销")) && (await has("重试")));
    ok("改过的不能再记一遍", !(await has("直接记下")));
    await page.shot("对话AI-改完才断");
    await next(text("现在说完了。"));
    await click("重试");
    ok("重试只把话说完", await until("document.querySelector('.thread')?.innerText.includes('现在说完了')"));
    ok("没有再改一遍", (await thread()).split("加独立任务「买牛奶」").length === 2);
    await click("撤销");
    ok("撤得掉", (await thread()).includes("已撤销"));

    await next(list, text("好了。"));
    await say("都排上");
    ok("列出清单", await until("document.querySelector('.changes')"));
    await click("采纳");
    ok("采纳后光标回到输入框", await typing());
    ok("照着改了", await until("document.querySelector('.thread')?.innerText.includes('加独立任务「买面包」')"));

    await next({ status: 404, message: "现在的型号用不了了，去设置换一个型号" });
    await say("在吗");
    ok("型号没了给路走", (await until("document.querySelector('.thread')?.innerText.includes('换一个型号')")) && (await has("去设置")));

    // 换到别的空间：那边的事写明白，不让这里的话把它打断
    await next({ parts: "这一句说得很慢，好让人来得及换到别的空间看一眼。".repeat(3).match(/.{1,2}/g)!.map((t) => ({ text: t })), end: "STOP" });
    await say("慢慢说");
    await click("工作");
    await click("对话");
    ok("那边还在答，这里说一声", await until("document.querySelector('.chat-hint')?.textContent.includes('「个人」还在回答')"));
    await page.type("这边的事");
    ok("这时不能发", await ev("document.querySelector('.send').disabled"));
    await page.shot("对话AI-别的空间在答");
    ok("那边答完就能发了", await until("!document.querySelector('.chat-hint')") && !(await ev("document.querySelector('.send').disabled")));
    await ev("document.querySelector('#composer').select()");
    await page.type(" ");
    await page.esc();

    // 清单在别的空间等着，打开对话就到那边去
    await click("个人");
    await click("对话");
    await next(list);
    await say("再排一次");
    await until("document.querySelector('.changes')");
    await click("工作");
    await click("对话");
    ok("打开对话就到等你确认的那边", await until("document.querySelector('.chat-panel').dataset.open === 'true' && document.querySelector('.changes')"));
    await click("不用");
    ok("不用后光标也在输入框", await typing());
    ok(`没有报错${page.errors.length ? `：${page.errors[0]}` : ""}`, page.errors.length === 0);
  } finally {
    await page.quit();
  }
}

/** 没发出去的话各空间存各的：不跟着换空间走，也就不会记错地方 */
async function drafts(url: string, ok: Check) {
  const page = await browser(url, { data: sample() });
  const { ev, click, type, say, esc, enter, until } = page;
  const draft = () => ev<string>("document.querySelector('#composer').value");
  const thread = () => ev<string>("document.querySelector('.thread')?.innerText ?? ''");
  const onComposer = () => ev<boolean>("document.activeElement.id === 'composer'");
  const to = async (space: string) => {
    await esc();
    await click(space);
    await click("对话");
  };
  try {
    await click("对话");
    await type("周末去看展");
    await to("工作");
    ok(`换到没写过的空间，框是空的：${await draft()}`, (await draft()) === "");
    ok("换过来光标在输入框", await onComposer());
    await ev("document.execCommand('undo')");
    ok(`撤销打字也不带出别的空间的：${await draft()}`, (await draft()) === "");
    await type("周五前把合同发出去");
    await to("个人");
    ok(`换回来还是这边写的：${await draft()}`, (await draft()) === "周末去看展");
    await page.open();
    ok(`重新载入，这边的还在：${await draft()}`, (await draft()) === "周末去看展");
    await to("工作");
    ok(`重新载入，那边的也在：${await draft()}`, (await draft()) === "周五前把合同发出去");
    await enter();
    ok("发出去，记在写它的空间", (await thread()).includes("合同") && (await draft()) === "");
    await to("个人");
    ok("另一边没多出这句，自己的草稿也没动", !(await thread()).includes("合同") && (await draft()) === "周末去看展");
    // 一句话就换了空间：清掉的是说它的那边，光标留着接着说
    await ev("document.querySelector('#composer').select()");
    await say("新建一个副业空间");
    ok("到了新空间，框是空的", (await until("document.querySelector('.segmented [data-on]')?.textContent === '副业'")) && (await draft()) === "");
    ok("光标还在输入框", await onComposer());
    await to("个人");
    ok(`说过的不留在原来那边：${await draft()}`, (await draft()) === "");
    ok(`草稿这里没有报错${page.errors.length ? `：${page.errors[0]}` : ""}`, page.errors.length === 0);
  } finally {
    await page.quit();
  }
}
