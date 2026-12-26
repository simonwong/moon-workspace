import { sample } from "../../src/domain/sample";
import { browser } from "./browser";
import type { Check } from "./run";
import { blank } from "./data";
import { inWindow } from "./window";

/** 出了事也不能是一片白 */
export async function trouble(url: string, ok: Check) {
  // 数据里有页面看不懂的东西：在等的任务没写等到哪天
  const data = sample();
  const id = Object.keys(data.tasks).find((t) => data.tasks[t]!.projectId)!;
  const odd = { ...data, activeSpaceId: data.tasks[id]!.spaceId, tasks: { ...data.tasks, [id]: { ...data.tasks[id]!, state: "waiting", wait: undefined } } };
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

  // iCloud 里的没读到，不拿自带的内容顶上
  const waiting = await browser(url);
  try {
    await waiting.ev("localStorage.clear()");
    await waiting.send("Page.addScriptToEvaluateOnNewDocument", { source: inWindow(sample(), { wait: 10, empty: "还在从 iCloud 下载" }) });
    await waiting.open();
    ok("新 Mac 等 iCloud 时说清楚", await waiting.until("document.querySelector('.failed')?.textContent.includes('还在从 iCloud 下载')"));
    ok("没点以前什么也不写", !(await waiting.ev("go.calls.includes('Service.Save')")));
    await waiting.shot("等 iCloud");
    await waiting.click("不等了");
    ok("说了不等才开始", await waiting.until("document.querySelector('.bar')"));
    ok("标明是自带的内容", await waiting.ev("go.calls.includes('Service.Seeded')"));
  } finally {
    await waiting.quit();
  }

  // 等得久了：黑洞出来，那句话不挪；要求减弱动态时停着不转
  await Promise.all([false, true].map(async (still) => {
    const page = await browser(url, { still, dark: still });
    try {
      await page.send("Page.addScriptToEvaluateOnNewDocument", { source: inWindow(sample(), { wait: 9000 }) });
      await page.open();
      const line = "JSON.stringify(document.querySelector('.opening p').getBoundingClientRect().y)";
      ok("慢了先说正在打开", await page.until("document.querySelector('.opening p')?.textContent === '正在打开…'"));
      const before = await page.ev(line);
      ok("还没等久不画黑洞", !(await page.ev("document.querySelector('.opening canvas')")));
      await Bun.sleep(1500);
      ok("等久了画黑洞", await page.until("document.querySelector('.opening canvas')"));
      ok("黑洞出来，那句话不挪", (await page.ev(line)) === before);
      await page.size(720, 520);
      await page.shot(still ? "等 iCloud 黑洞深小窗" : "等 iCloud 黑洞小窗");
      ok("最小的窗口也放得下", await page.ev("document.querySelector('.opening canvas').getBoundingClientRect().top >= 0"));
      const drawn = "document.querySelector('.opening canvas').toDataURL()";
      const one = await page.ev<string>(drawn);
      await Bun.sleep(500);
      ok(still ? "减弱时黑洞不转" : "黑洞在转", ((await page.ev(drawn)) === one) === still);
      ok(`等的时候没有报错：${page.errors[0]}`, !page.errors.length);
    } finally {
      await page.quit();
    }
  }));

  const win = await browser(url);
  const { ev, until, click, type, say, cmd, esc } = win;
  try {
    await win.send("Page.addScriptToEvaluateOnNewDocument", { source: inWindow(sample(), { wait: 60 }) });
    await win.open();
    await until("document.querySelector('.bar')");
    // 存不上：说出来，退出时拦一下，自己再试
    await ev("void (go.broken = '磁盘满了')");
    await cmd("n");
    await say("番茄钟 存不上的那句");
    ok("没存上会说", await until("document.querySelector('.trouble')?.textContent.includes('磁盘满了')"));
    await esc();
    await click("加上结束时的提示音");
    await click("放回候选");
    await until("document.querySelector('.notice:not(.trouble)')");
    await Bun.sleep(300);
    ok("刚做的事和没存上的叠着，都看得全", await ev("(() => { const [n, t] = ['.notice:not(.trouble)', '.trouble'].map((s) => document.querySelector(s).getBoundingClientRect()); return n.bottom <= t.top && Math.abs(n.right - t.right) < 1 && n.left >= 0; })()"));
    await win.shot("没存上又改了一处");
    ok("告诉 Go 有没存上的", await ev("go.calls.includes('Desk.Unsaved')"));
    await ev("fromGo('command', 'unsaved')");
    ok("退出时说清会丢", await until("document.querySelector('.trouble')?.textContent.includes('仍要退出')"));
    ok("没点就不退", !(await ev("go.calls.includes('Desk.Leave')")));
    await win.shot("没存上要退出");
    await ev("void (go.broken = '')");
    await Bun.sleep(4000);
    ok("自己又存了一次", await until("!document.querySelector('.trouble')"));

    // 别的 Mac 更新了：写了一半的话还在，人还在原来那页
    await esc();
    await click("番茄钟");
    await cmd("n");
    await type("写了一半的话");
    await ev("document.querySelector('#composer').blur()");
    await ev("void (go.newer = true, dispatchEvent(new Event('focus')))");
    ok("换上了那边的", await until("!go.newer"));
    await Bun.sleep(400);
    ok("写了一半的话没丢", (await ev<string>("document.querySelector('#composer').value")) === "写了一半的话");
    ok("还在原来那页", await ev("!!document.querySelector('.project-head')"));
    ok("换完又能点", !(await ev("document.querySelector('#root').inert")));
    // 页面的进程没了，重新载入
    await win.open();
    ok("重新载入后话还在", await until("document.querySelector('#composer')?.value === '写了一半的话'"));
    ok("重新载入后还在原来那页", await ev("!!document.querySelector('.project-head')"));
    ok(`窗口里没有报错${win.errors.length ? `：${win.errors[0]}` : ""}`, win.errors.length === 0);
  } finally {
    await win.quit();
  }
}
