import { addDays, dayText, toDay } from "../../src/domain/dates";
import type { Workbench } from "../../src/domain/model";
import { type Page, FIRST, browser } from "./browser";
import { build } from "./data";
import type { Check } from "./run";

/** 每天都会碰到的来来回回：键盘、返回、改名、改日期、跳过提议、放大字号 */

function days(): Workbench {
  const b = build();
  const home = b.run(90, { do: "space", name: "个人" });
  const work = b.run(90, { do: "space", name: "工作" });
  const solo = b.run(80, { do: "area", spaceId: home, name: "独立开发" });
  b.run(80, { do: "area", spaceId: home, name: "写作" });
  b.run(20, { do: "project", spaceId: home, name: "记账", kind: "tool", areaId: solo, first: { say: "定好分类" } });
  b.run(20, { do: "project", spaceId: home, name: "记账", kind: "site", first: { say: "写介绍" } });
  const album = b.run(5, { do: "project", spaceId: home, name: "相册", kind: "app" });
  b.run(5, { do: "task", spaceId: home, projectId: album, draft: { say: "提交相册到商店审核", awaits: "review", ships: true }, wait: { on: "商店审核", days: 2 } });
  b.run(70, { do: "task", spaceId: home, draft: { say: "修台灯" } });
  b.run(2, { do: "task", spaceId: home, draft: { say: "买牛奶" } });
  b.run(1, { do: "task", spaceId: home, draft: { say: "寄快递" } });
  for (let i = 0; i < 30; i++) b.run(10, { do: "project", spaceId: home, areaId: solo, name: `小工具 ${i + 1}`, kind: "other", first: { say: "先想一想" } });
  b.run(3, { do: "project", spaceId: work, name: "季度汇报", kind: "other", first: { say: "收集数字" } });
  return { ...b.wb, activeSpaceId: home };
}

/** 过了日子的：独立任务过了 5 天，项目里的过了 2 天，手上还有别的 */
function late(): Workbench {
  const b = build();
  const ago = (n: number) => { const day = addDays(toDay(new Date()), -n); return { text: dayText(day), from: day, to: day }; };
  const home = b.run(90, { do: "space", name: "个人" });
  const p = b.run(20, { do: "project", spaceId: home, name: "记账", kind: "tool", first: { say: "定好分类" } });
  b.run(19, { do: "task", spaceId: home, projectId: p, draft: { say: "写介绍", when: ago(2) }, later: false });
  b.run(9, { do: "task", spaceId: home, draft: { say: "续签证", when: ago(5) } });
  b.run(1, { do: "task", spaceId: home, draft: { say: "寄快递" } });
  return { ...b.wb, activeSpaceId: home };
}

/** 只有一条提议，没有别的可换 */
function lone(): Workbench {
  const b = build();
  const home = b.run(9, { do: "space", name: "个人" });
  b.run(8, { do: "project", spaceId: home, name: "小店", kind: "app" });
  return { ...b.wb, activeSpaceId: home };
}

const NOTICE = "document.querySelector('.notice')?.textContent ?? ''";
/** 提示紧挨着眼睛的左边，只有一行时中线对齐，没出窗口 */
const BESIDE = "(() => { const [n, e] = ['.notice', '.chat-btn'].map((s) => document.querySelector(s).getBoundingClientRect()); return n.left >= 0 && e.left - n.right >= 4 && e.left - n.right <= 12 && Math.abs(n.top + n.bottom - e.top - e.bottom) < 2; })()";
const FOCUS = "(document.activeElement.getAttribute('aria-label') || document.activeElement.textContent)";

async function on(url: string, data: Workbench, ok: Check, walk: (page: Page, all: () => Promise<void>) => Promise<void>) {
  const page = await browser(url, { data });
  try {
    await walk(page, async () => {
      await page.click("更多");
      await page.until("document.querySelector('.menu:not([inert])')"); // 首页脚下也有个“全部项目”，等菜单开了再点
      await page.click("全部项目");
      if (!(await page.until("document.querySelector('.cell')"))) throw new Error("没到全部项目那页");
    });
    ok(`页面没有报错${page.errors[0] ?? ""}`, !page.errors.length);
  } catch (e) {
    ok(`走到一半：${e instanceof Error ? e.stack : e}`, false);
  } finally {
    await page.quit();
  }
}

export async function daily(url: string, ok: Check) {
  await Promise.all([
    // 键盘
    on(url, days(), ok, async (page, all) => {
      const { ev, key, until, click, esc } = page;
      await all();
      await click("寄快递");
      const digit = await ev<string>("[...document.querySelectorAll('.task .btn')].map((b) => b.dataset.digit).join()");
      ok(`按钮写着自己的数字：${digit}`, digit.startsWith("1,2") && (await ev("document.querySelector('[data-digit=\"1\"]').title === '按 1'")));
      await ev("document.querySelector('.segmented [aria-pressed]').focus()");
      await key("1", 49);
      ok("焦点在切换上时，数字不当回答", (await ev<string>("document.querySelector('[data-key=s]').textContent")) === "进行中");
      await ev("document.getElementById('chat-button').click()");
      await until("document.querySelector('.chat-panel').dataset.open === 'true'");
      await ev("document.activeElement.blur()");
      await key("1", 49);
      ok("对话开着时，数字不当回答", (await ev<string>("document.querySelector('[data-key=s]').textContent")) === "进行中");
      await esc();
      await ev("document.activeElement.blur()");
      await key("1", 49);
      ok(`数字 1 就是第一个按钮：${await ev(NOTICE)}`, await until(`(${NOTICE}).includes('已完成「')`));
      await page.cmd("z");
      ok("撤销回来", await until(`(${NOTICE}).includes('撤销')`));

      await all();
      await click("新建项目");
      await page.type("写到一半");
      await esc();
      ok("Esc 收起表单，焦点回到按钮", await until(`${FOCUS} === '新建项目'`));
      await click("更多");
      await key("End", 35);
      ok(`End 到最后一项：${await ev(FOCUS)}`, (await ev(FOCUS)) === "管理空间");
      await key("Home", 36);
      ok("Home 到第一项", (await ev(FOCUS)) === "全部项目");
      await key("Tab", 9);
      ok("Tab 收起菜单", await until("!document.querySelector('.menu:not([inert])')"));
      await click("更多");
      await click("管理空间");
      await click("个人的更多操作");
      await key("Enter", 13);
      await page.type("工作");
      await page.enter();
      ok(`重名说得出原因：${await ev(NOTICE)}`, await until(`(${NOTICE}).includes('已经有同名的空间')`));
      ok(`改完焦点回到菜单按钮：${await ev(FOCUS)}`, (await ev(FOCUS)) === "个人的更多操作");
      await ev("document.querySelector('.new-space input').focus()");
      await page.type("副业");
      await esc();
      ok("写着字按 Esc，字还在、也没离开", await ev("document.querySelector('.new-space input')?.value === '副业'"));
      await ev("document.querySelector('.new-space input').focus()");
      await page.enter();
      ok("建好后输入框清空", await until("[...document.querySelectorAll('.spaces h2')].some((h) => h.textContent === '副业') && document.querySelector('.new-space input').value === ''"));
      await page.shot("日常-空间");
    }),

    // 返回、滚动、搜索、跨空间
    on(url, days(), ok, async (page, all) => {
      const { ev, until, click, esc, cmd } = page;
      await all();
      await ev("scrollTo(0, 700)");
      const y = await ev<number>("scrollY");
      await ev("[...document.querySelectorAll('.cell')].find((c) => c.getBoundingClientRect().top > 100).click()");
      await until("document.querySelector('.project-head')");
      ok("打开后从顶上看起", (await ev("scrollY")) === 0);
      await click("返回");
      ok(`返回时还在原来的高度：${await ev("scrollY")}/${y}`, y > 200 && (await until(`Math.abs(scrollY - ${y}) < 2`)));

      await cmd("f");
      await page.type("季度");
      ok("搜索时从顶上看起", await until("document.querySelector('.lines') && scrollY === 0"));
      ok("读屏报得出找到几个", await ev("document.querySelector('main [role=status]').textContent === '找到 1 个'"));
      await page.shot("日常-搜索");
      await click("季度汇报");
      const space = () => ev<string>("document.querySelector('.bar [data-on]').textContent");
      ok("打开别的空间的项目，就在那个空间", (await until("document.querySelector('.project-head')")) && (await space()) === "工作");
      await click("返回");
      ok("返回到搜索结果", (await until("document.querySelector('.lines')")) && (await ev("document.querySelector('.seek input').value")) === "季度" && (await space()) === "个人");
      await click("返回");
      ok("再返回只收起搜索，底下那页没动", (await until("document.querySelector('.area')")) && Math.abs((await ev<number>("scrollY")) - y) < 2);
      await cmd("f");
      await page.type("记账");
      await esc();
      ok("Esc 也只收起搜索", (await until("!document.querySelector('.lines')")) && (await page.has("新建项目")));
      ok(`焦点还给放大镜：${await ev(FOCUS)}`, (await ev<string>(FOCUS)).startsWith("搜索"));
      await cmd("f");
      await page.type("季度");
      await click("季度汇报");
      await until("document.querySelector('.project-head')");
      await ev("scrollTo(0, 0)");
      await page.key("1", 49);
      await until(`${NOTICE} !== ''`);
      ok("提示在眼睛旁边，同一排", await ev(BESIDE));
      await page.shot("日常-提示");
      // 指着它就不收，移开以后自己收回去
      const spot = await ev<{ x: number; y: number }>("(() => { const r = document.querySelector('.notice').getBoundingClientRect(); return { x: r.x + 60, y: r.y + 20 }; })()");
      await page.send("Input.dispatchMouseEvent", { type: "mouseMoved", ...spot });
      await Bun.sleep(7000);
      ok("指着提示，它不收", await ev("!!document.querySelector('.notice:not([data-leaving])')"));
      await page.send("Input.dispatchMouseEvent", { type: "mouseMoved", x: 400, y: 300 });
      await Bun.sleep(2500);
      ok("移开以后，说完自己收回去", await until("!document.querySelector('.notice')"));
      await page.cmd("z");
      ok(`收回以后照样能撤销：${await ev(NOTICE)}`, await until(`(${NOTICE}).startsWith('已撤销：')`));
    }),

    // 项目和任务上的改动
    on(url, days(), ok, async (page, all) => {
      const { ev, until, click } = page;
      await all();
      ok("收起的任务单列", await ev("[...document.querySelectorAll('.row')].some((r) => r.textContent === '已收起修台灯')"));
      await click("修台灯");
      ok(`说得出收起多久：${await ev("document.querySelector('.source').textContent")}`, (await ev<string>("document.querySelector('.source').textContent")).includes("已收起，70 天没动静"));
      await page.shot("日常-收起");
      await click("继续");
      ok("继续以后不再收起", await until("document.querySelector('[data-key=s]').textContent === '进行中' && !document.querySelector('.source').textContent.includes('已收起')"));
      await click("日期");
      await page.type("随便写的");
      await page.enter();
      ok("看不懂的日子留在原处说原因", await until("document.querySelector('.task .why')?.textContent.startsWith('没看懂这个日子')"));
      await page.shot("日常-日期看不懂");
      await ev("document.activeElement.select()");
      await page.type("3 天后");
      await page.enter();
      ok(`改了日期：${await ev(NOTICE)}`, await until(`(${NOTICE}).startsWith('日期已改为')`));
      ok(`焦点回到那一行：${await ev(FOCUS)}`, (await ev<string>(FOCUS)).startsWith("日期："));
      await click("更多操作");
      const menu = await ev<string>("[...document.querySelectorAll('.menu [role^=menuitem]')].map((b) => b.textContent).join()");
      ok("同名的项目分得清", menu.includes("归入 记账（独立开发）") && menu.includes("归入 记账（站点）") && menu.includes("归入 相册"));
      ok("已经在最前面的，不再给“先做这件”", !menu.includes("先做这件") && !menu.includes("排到"));
      await page.esc();
      await click("状态：进行中");
      await click("等待中");
      await click("在等：对方");
      await ev("document.activeElement.select()");
      await page.type("修理铺");
      await page.enter();
      ok("等谁可以改", await until("document.querySelector('dl').textContent.includes('在等修理铺回访')"));
      await page.shot("日常-等待");

      await all();
      await click("相册");
      await click("更多操作");
      const items = await ev<string>("[...document.querySelectorAll('.menu [role^=menuitem]')].map((b) => b.textContent).join()");
      ok(`换状态不在菜单里，在“状态”那一栏：${items}`, !items.includes("维护") && items.includes("设定停止条件") && !items.includes("暂停"));
      await page.esc();
      await click("项目名称：");
      await ev("document.activeElement.select()");
      await page.type("旧照片");
      await page.shot("日常-改名");
      await page.enter();
      ok("项目改名", await until("document.querySelector('main h1').textContent === '旧照片'"));
      await click("状态：");
      await ev("scrollTo(0, 60)");
      await click("暂停");
      ok("滚下去也看得到提示", await ev("(() => { const r = document.querySelector('.notice').getBoundingClientRect(); return document.elementFromPoint(r.x + 30, r.y + 14)?.closest('.notice') !== null; })()"));
      await page.size(720, 520);
      ok("小窗口里也在眼睛旁边", await ev(BESIDE));
      await page.shot("日常-提示-小窗");
    }),

    // 过了日子的，一次问一件；日子只由你改
    on(url, late(), ok, async (page) => {
      const { ev, until, click } = page;
      const words = () => ev<string>("document.querySelector('.stage, main').textContent");
      ok(`正在问的不占最前面，手上的照样能做：${await ev(FIRST)}`, (await ev(FIRST)) === "写介绍");
      ok("问过得最久的那件，说清还有几件", (await words()).includes("续签证：做完了吗？") && (await words()).includes("另有 1 件也过了日子") && !(await words()).includes("写介绍：做完了吗"));
      const inside = "[...document.querySelectorAll('.plan .btn')].every((b) => { const r = b.getBoundingClientRect(), s = b.closest('section').getBoundingClientRect(); return r.width > 0 && r.right <= s.right + 1 && r.bottom <= innerHeight; })";
      ok("四个回答都在格子里", await ev(inside));
      await page.shot("日常-过期");
      await click("改日子");
      await until("document.querySelector('.menu')");
      ok("改日子的选择都看得到", await ev("(() => { const items = [...document.querySelectorAll('.menu [role^=menuitem]')]; return items.length >= 4 && items.every((b) => { const r = b.getBoundingClientRect(); return r.top >= 0 && r.bottom <= innerHeight && document.elementFromPoint(r.x + r.width / 2, r.y + r.height / 2)?.closest('.menu') !== null; }); })()"));
      await page.shot("日常-过期改日子");
      await click("下周一");
      ok(`改好了说得出哪天：${await ev(NOTICE)}`, await until(`(${NOTICE}).startsWith('日期已改为')`));
      // 周五到周日改成下周一，三天内就到，照规则还是它在最前面
      const front = [5, 6, 0].includes(new Date().getDay()) ? "续签证" : "定好分类";
      ok(`接着问下一件，它让出最前面，轮到${front}：${await ev(FIRST)}`, await until(`document.querySelector('main').textContent.includes('写介绍：做完了吗？') && (${FIRST}) === '${front}'`));
      await click("还在做");
      ok(`还在做，说几天后再问：${await ev(NOTICE)}`, (await until(`(${NOTICE}).includes('3 天后再问')`)) && (await until("!document.querySelector('main').textContent.includes('做完了吗')")));
      await page.cmd("z");
      ok("撤销以后又问", await until("document.querySelector('main').textContent.includes('写介绍：做完了吗？')"));
      await click("寄快递");
      await click("更多操作");
      await click("先做这件");
      ok(`说了先做：${await ev(NOTICE)}`, await until(`(${NOTICE}).includes('接下来先做「寄快递」')`));
      await click("返回");
      ok("说了先做，首页就是它，也说得出凭什么", await until(`(${FIRST}) === '寄快递' && document.querySelector('main').textContent.includes('你说过先做它')`));
      for (const [w, h] of [[720, 520], [480, 640]] as const) {
        await page.size(w, h);
        ok(`${w}×${h} 四个回答也在格子里`, await until(inside));
        await page.shot(`日常-过期${w}`);
      }
    }),

    // 提议跳过以后有路可走；字放大到只剩三百多宽
    on(url, lone(), ok, async (page) => {
      const { ev, until, click, has, size } = page;
      ok("没有别的可换，就叫跳过", (await has("跳过")) && !(await has("换一件")));
      await click("跳过");
      ok("跳过以后让你说", await until("document.querySelector('.words .btn')?.textContent === '说下一步'"));
      await page.shot("日常-说下一步");
      await click("说下一步");
      ok("先到那个项目，再打开对话", (await until("document.querySelector('.project-head') && document.querySelector('.chat-panel').dataset.open === 'true'")));
      await page.say("画三张草图");
      ok("说的就是它的下一步", await until("document.querySelector('.cols h3').textContent === '先画三张草图。'"));
    }),
    on(url, days(), ok, async (page, all) => {
      const { ev, click, size } = page;
      const wide = () => ev<string>("(() => { const out = [...document.querySelectorAll('main *, header *')].filter((e) => e.checkVisibility({ visibilityProperty: true }) && !e.closest('.sr, .segmented') && e.getBoundingClientRect().right > innerWidth + 1); return document.documentElement.scrollWidth > innerWidth || out.length ? out.slice(0, 2).map((e) => e.className + '「' + e.textContent.slice(0, 10) + '」').join() || '整页' : ''; })()");
      for (const [w, h] of [[640, 430], [360, 260]] as const) {
        await size(w, h);
        await page.open();
        const look = async (what: string) => {
          const spill = await wide();
          ok(`放大到 ${w}×${h}，${what}不用横着滚${spill && `：${spill}`}`, !spill);
          await page.shot(`日常-放大${w}-${what}`);
        };
        await look("首页");
        ok(`放大到 ${w}×${h}，首页每一件都看得到`, !(await ev("document.querySelector('.plan [data-out]')")));
        await all();
        await look("全部");
        await click("相册");
        await look("项目");
        await click("更多");
        await click("Mindset");
        await look("Mindset");
        await all();
        await click("寄快递");
        await look("任务");
        await click("更多");
        await click("管理空间");
        await look("空间");
        await ev("sessionStorage.clear()");
      }
    }),

    // 拖窗口高矮时不忽然跳
    on(url, days(), ok, async (page) => {
      let last = 0;
      const jumps: string[] = [];
      for (let h = 520; h <= 900; h += 10) {
        await page.size(1280, h);
        const top = await page.ev<number>("document.querySelector('.plan').getBoundingClientRect().top");
        if (last && Math.abs(top - last) > 14) jumps.push(`${h}：${Math.round(top - last)}`);
        last = top;
      }
      ok(`窗口高矮变 10，下面最多挪 14${jumps.length ? `，跳了 ${jumps.join("，")}` : ""}`, !jumps.length);
    }),
  ]);
}
