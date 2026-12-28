import { type Page, FIRST, browser } from "./browser";
import { many, moods, rich } from "./data";
import { type Workbench, apply } from "../../src/domain/model";
import { sample } from "../../src/domain/sample";
import type { Check } from "./run";
import { inWindow } from "./window";

/** 五个视图和 Mindset 各自该做到的：首页由 AI 排、项目详情能看能改、任务写得了做完以后 */

const H1 = "document.querySelector('main h1')?.textContent";
const NOTICE = "(document.querySelector('.notice')?.textContent ?? '')";
const SIDE = "document.querySelector('.chat-panel .segmented [data-on]')?.textContent";
const BACK = "(document.querySelector('.background')?.textContent ?? '')";
const EYES = "document.getElementById('chat-button').getAttribute('aria-label')";
const FOOT = "document.querySelector('.plan-foot').textContent";

async function on(url: string, ok: Check, what: string, set: Parameters<typeof inWindow>[1] | Workbench | null, walk: (page: Page) => Promise<void>, stored = rich) {
  const data = set && "tasks" in set ? set : rich();
  const page = await browser(url, set && !("tasks" in set) ? {} : { data });
  try {
    if (set && !("tasks" in set)) {
      await page.send("Page.addScriptToEvaluateOnNewDocument", { source: inWindow(stored(), set) });
      await page.open();
      await page.until("document.querySelector('main h1')");
    }
    await walk(page);
    ok(`${what}没有报错：${page.errors[0]}`, !page.errors.length);
  } catch (e) {
    ok(`${what}走到一半：${e instanceof Error ? e.stack : e}`, false);
  } finally {
    await page.quit();
  }
}

/** 除了代码和文件的位置，换一家时哪儿都不该动 */
const REST = "JSON.stringify([...document.querySelectorAll('.settings > li, .mcp > *, .mcp header > *, .mcp dt')].map((e) => { const r = e.getBoundingClientRect(); return [r.x, r.y, r.width, r.height].map(Math.round); }).concat(document.documentElement.scrollHeight, scrollY))";

/** 写了背景的，重开以后也不用重排 */
const known = () => { const wb = rich(); return apply(wb, { do: "set-background", id: wb.activeSpaceId, background: "晚上才有时间" }, new Date().toISOString()).wb; };

export async function views(url: string, ok: Check) {
  await Promise.all([
    // AI 自己排好，直接换上
    on(url, ok, "AI 排今天", { wait: 60, connected: true, plan: [["录第 11 期", "停了两个多月，先录一期接上"], ["给自行车打气", "五分钟就能做完", true]] }, async ({ ev, until, click, shot, open, say }) => {
      ok(`AI 排的那件在最前面：${await ev(FIRST)}`, await until(`${FIRST} === '录第 11 期'`));
      ok("写着它为什么排在这里", await ev("document.querySelector('.advice').textContent.includes('停了两个多月，先录一期接上')"));
      ok(`能一起做的说在一句里：${await ev("document.querySelector('.advice').textContent")}`, await ev("document.querySelector('.advice').textContent.endsWith('给自行车打气可以一起做。')"));
      ok("别的停在上面也看得到理由", await ev("[...document.querySelectorAll('.thing')].some((t) => t.title === '五分钟就能做完')"));
      ok(`打过招呼：${await ev(H1)}`, await ev(`/^(早上好|下午好|晚上好|夜深了)，Simon，$/.test(${H1})`));
      ok("首页不标优先级", !(await ev("document.querySelector('main .level')")));
      ok("首页不滚动", (await ev("document.documentElement.scrollHeight - innerHeight")) === 0);
      await shot("视图-首页");
      ok(`首页脚下只有项目的入口：${await ev(FOOT)}`, !(await ev<string>(FOOT)).includes("排"));
      await open();
      await until(`${FIRST} === '录第 11 期'`);
      await Bun.sleep(500);
      ok("重开以后还是它，不再问一遍", (await ev("go.asked")) === 0);
      await ev("void (go.plan = [['修好手机', '不修就没人能用']])");
      await click("对话");
      ok("平时点开是对话", await ev(`${SIDE} === '对话' && document.activeElement.id === 'composer'`));
      await click("今天的安排");
      ok(`只写什么时候排的、排了哪几件：${await ev(BACK)}`, await until(`${BACK}.startsWith('今天') && ${BACK}.includes('录第 11 期停了两个多月') && ${BACK}.includes('给自行车打气五分钟就能做完')`));
      await shot("视图-安排");
      await click("重新排");
      ok("点了重新排，排好就换", await until(`${FIRST} === '修好手机上地图拖不动的问题'`));
      await ev("void (go.plan = null)");
      await click("重新排");
      ok(`没排成，在那一页说原因：${await ev(BACK)}`, (await until(`${BACK}.startsWith('没排成：')`)) && !(await ev(NOTICE)));
      ok("没排成，原来的还在", (await ev(FIRST)) === "修好手机上地图拖不动的问题");
      await shot("视图-安排没成");
      await say("在吗");
      ok("在安排那边说话，就回到对话", await until(`${SIDE} === '对话' && document.querySelector('.thread')?.innerText.includes('在吗')`));
      await click("今天的安排");
      await click("修好手机上地图");
      ok("点一件就打开它", await until("document.querySelector('.task') && document.querySelector('.chat-panel').dataset.open === 'false'"));
    }, known),
    // 挑了十件就说十件；放不下的收进“还有几件”，从不滚动。旧的那两件只收它说的
    on(url, ok, "AI 挑十件", { wait: 60, connected: true, plan: ["修好手机", "录第 11 期", "给 40 个", "给自行车", "把旧照片", "续一年", "回小林", "整理书架", "订体检", "写一篇"].map((s, i) => [s, `第 ${i + 1} 个理由`, ...(i === 1 ? [true] as const : [])] as [string, string, true?]), fold: ["修台灯"] }, async (page) => {
      const { ev, until, click, shot } = page;
      const things = "[...document.querySelectorAll('.advice .thing')].filter((t) => t.checkVisibility())";
      ok(`说了十件：${await ev(`${things}.length`)}`, await until(`${things}.length === 10`));
      ok(`没挑的数在还有几件里：${await ev(FOOT)}`, await ev(`${FOOT}.startsWith('还有 1 件')`));
      await shot("视图-十件");
      for (const [w, h] of [[1280, 860], [1280, 700], [720, 520], [720, 860], [2560, 1300]] as const) {
        await page.size(w, h);
        await until("document.querySelector('.plan-foot').getBoundingClientRect().bottom <= innerHeight");
        const [n, cut, over, gap] = await ev<number[]>(`[${things}.length, document.querySelectorAll('.advice [data-more][data-out]').length, document.documentElement.scrollHeight - innerHeight, document.querySelector('.plan-foot').getBoundingClientRect().top - document.querySelector('.words').getBoundingClientRect().bottom]`);
        ok(`十件 ${w}×${h} 放得下：说了 ${n}，收了 ${cut}，离底边 ${gap}`, n! + cut! === 10 && n! > 0 && over === 0 && gap! >= 0 && (await ev(`${FOOT}.startsWith('还有 ${1 + cut!} 件')`)));
        if (w === 720) await shot(`视图-十件${h}`);
      }
      await page.size(1280, 860);
      await click("对话");
      await click("今天的安排");
      ok("收起的旧任务单独列，不编号", await until("document.querySelector('.background section')?.textContent === '很久没动静，先收起了修台灯' && document.querySelectorAll('.background ol li').length === 10"));
      ok("对话没什么要整理的，就不提", !(await ev("document.querySelector('.background footer')")));
      await shot("视图-安排收起");
      await click("修台灯");
      ok("点它就打开", await until("document.querySelector('.task')?.textContent.includes('已收起')"));
      await click("更多");
      await click("全部项目");
      ok("只收它说的那件", await until("[...document.querySelectorAll('.row')].some((r) => r.textContent === '已收起修台灯') && [...document.querySelectorAll('.row')].some((r) => r.textContent.startsWith('独立任务') && r.textContent.includes('学吉他'))"));
      await click("更多");
      await click("管理空间");
      ok("空间里没有要调的了", await until("document.querySelector('.spaces') && !document.querySelector('.spaces .select')"));
      await shot("视图-管理空间");
    }, many),
    // 月亮照今天有多满变圆，做完一件就瘦
    ...([["可以歇一歇", 0], ["很悠闲", 0.22], ["不算忙", 0.5], ["有点忙", 0.78], ["很忙", 1]] as const).map(([word, phase], i) =>
      on(url, ok, `心情 ${word}`, moods(i as 0), async (page) => {
        const { ev, until, click } = page;
        const said = () => ev<string>("document.querySelector('.sky').title + document.querySelector('.sky').dataset.phase");
        ok(`${word}，月亮亮 ${phase}：${await said()}`, (await said()).includes(word) && (await said()).endsWith(String(phase)));
        ok("有事可做就不念叨忙不忙", (await ev<boolean>("!!document.querySelector('.mood')")) === !i);
        await page.shot(`视图-心情${i}`);
        if (i !== 3) return;
        await page.ev("document.querySelector('.advice .thing').focus()");
        await page.enter();
        ok("句子里的事能用键盘点开", await until("document.querySelector('.task')"));
        await page.ev("document.activeElement.blur()");
        await page.key("1", 49);
        await click("返回");
        ok(`做完一件，月亮瘦一圈：${await said()}`, await until("document.querySelector('.sky').dataset.phase === '0.5'"));
      })),
    // 人正在动，就先不换；手一停自己换上，不用点头
    on(url, ok, "AI 排好时人在用", { wait: 300, connected: true, plan: [["录第 11 期", "先录一期接上"]] }, async (page) => {
      const { ev, until } = page;
      const before = await ev<string>(FIRST);
      ok(`在排的时候，眼睛说得出来：${await ev(EYES)}`, await until(`${EYES}.includes('正在整理')`));
      let held = true;
      for (let i = 0; i < 25; i++) {
        await page.send("Input.dispatchMouseEvent", { type: "mouseMoved", x: 300 + i, y: 700 });
        await Bun.sleep(100);
        held &&= (await ev(FIRST)) === before;
      }
      ok("人在动的时候不挪", held && before !== "录第 11 期" && (await ev("go.asked")) === 1);
      ok("也不给按钮", !(await page.has("换上")) && !(await ev<string>(FOOT)).includes("排"));
      await page.shot("视图-正在排");
      ok("手一停，自己换上", (await until(`${FIRST} === '录第 11 期'`)) || (await until(`${FIRST} === '录第 11 期'`)));
      ok(`换好了眼睛就歇着：${await ev(EYES)}`, await until(`${EYES} === '对话'`));
    }),
    // 它在忙的时候点开，看到的就是它在忙什么
    on(url, ok, "点开正在忙的眼睛", { wait: 900, connected: true, plan: [["录第 11 期", "先录一期接上"]] }, async (page) => {
      const { ev, until, click } = page;
      await until(`${EYES}.includes('正在整理')`);
      await click("对话，AI 正在整理");
      ok(`直接到今天的安排：${await ev(BACK)}`, (await ev(SIDE)) === "今天的安排" && (await ev<string>(BACK)) === "正在排今天的先后，排好自己换上");
      await page.shot("视图-安排正在排");
      ok("面板开着，排好就换", await until(`${FIRST} === '录第 11 期'`));
      await page.cmd("n");
      ok("⌘N 总是对话", await until(`${SIDE} === '对话'`));
    }),
    // 写了背景，AI 看得到，今天也照新的重排一次
    on(url, ok, "空间的背景", { wait: 60, connected: true, plan: [["录第 11 期", "先录一期接上"]] }, async (page) => {
      const { ev, until, click, shot } = page;
      const rested = () => ev("(document.activeElement.blur(), new Promise((r) => setTimeout(r, 2300)))");
      await until(`${FIRST} === '录第 11 期'`);
      ok("没写背景，就不提", (await ev("go.asked")) === 1 && !(await ev<string>("go.sent")).includes("这个空间的背景\\n"));
      await click("更多");
      await click("管理空间");
      await click("个人的背景");
      await page.type("晚上才有时间\n- 先把地图修好");
      await page.key("Enter", 13, 4);
      ok(`存下了，排成列表：${await ev(NOTICE)}`, await until(`${NOTICE}.includes('「个人」的背景已保存') && document.querySelector('.spaces .memo li').textContent === '先把地图修好'`));
      await shot("视图-背景");
      await ev("void (go.plan = [['修好手机', '背景里说先修它']])");
      await click("返回");
      await rested();
      ok("回到首页，照新的背景重排", (await until(`${FIRST} === '修好手机上地图拖不动的问题'`)) && (await ev("go.asked")) === 2 && (await ev<string>("go.sent")).includes("先把地图修好"));
      await Bun.sleep(500);
      ok("只重排一次", (await ev("go.asked")) === 2);
    }),
    // 排好以后在对话里加了事，等说完自己重排一次；网址写进项目的链接
    on(url, ok, "排好以后又加了事", { wait: 60, connected: true, plan: [["录第 11 期", "先录一期接上"]] }, async (page) => {
      const { ev, until, click, say, esc } = page;
      await until(`${FIRST} === '录第 11 期'`);
      const changes = [{ do: "add_task", say: "给房东回电话", later: false }, { do: "add_task", say: "寄合同", later: false }, { do: "add_link", id: "候鸟地图", url: "atlas-beta.example.com" }];
      await ev(`void (go.plan = [['给房东回电话', '对方在等'], ['录第 11 期', '先录一期接上']], go.ai.push({ parts: [{ functionCall: { id: 'c1', name: 'change_many', args: ${JSON.stringify({ changes })} } }], end: 'STOP' }, { parts: [{ text: '记下了' }], end: 'STOP' }))`);
      await click("对话");
      await say("要给房东回电话，还要寄合同，候鸟地图的网址是 atlas-beta.example.com");
      ok("没点头以前不重排", (await until("document.querySelectorAll('.changes li').length === 3")) && (await ev("go.asked")) === 1);
      // 首页的提议上也有“采纳”，要点的是清单里那个
      await ev("document.querySelector('.decide button').click()");
      ok("说完就重排", await until("go.asked === 2"));
      ok("告诉它多了哪几件、早先怎么排的", (await ev<string>("go.sent")).includes("排好以后手上多了 [x") && (await ev<string>("go.sent")).includes("今天早先排的"));
      ok("排今天时不发链接", !(await ev<string>("go.sent")).includes("atlas-beta.example.com"));
      await esc();
      await ev("(document.activeElement.blur(), new Promise((r) => setTimeout(r, 2300)))");
      ok(`新加的排进去了：${await ev(FIRST)}`, await until(`${FIRST} === '给房东回电话'`));
      await Bun.sleep(500);
      ok("加了两件也只重排一次", (await ev("go.asked")) === 2);
      await click("更多");
      await click("全部项目");
      await click("候鸟地图");
      ok("网址在项目的链接里", await until("[...document.querySelectorAll('main a')].some((a) => a.href.includes('atlas-beta.example.com')) || document.querySelector('main').textContent.includes('atlas-beta.example.com')"));
      await page.shot("视图-让 AI 加链接");
    }),
    // 自动排不成，照自己的规则，不打扰
    on(url, ok, "AI 没排成", { wait: 60, connected: true }, async ({ ev, until, click }) => {
      await until("go.asked > 0");
      ok("用自己的规则排，也说得出凭什么", (await until(`${FIRST} === '修好手机上地图拖不动的问题'`)) && (await ev("document.querySelector('.advice').textContent.includes('你标了高')")));
      await Bun.sleep(1500);
      ok("自己排不成不出提示", !(await ev(NOTICE)));
      await click("对话");
      await click("今天的安排");
      ok("写着没成的原因，可以重新排", await until(`${BACK}.startsWith('没排成：') && ${BACK}.includes('重新排')`));
    }),
    // 没接 AI 的，不问，也不露出按钮
    on(url, ok, "没接 AI", { wait: 60 }, async ({ ev, until, click, open }) => {
      await ev("localStorage.setItem('moon-plans', JSON.stringify({ x1: { day: '2000-01-01', at: '', picks: [], folded: [] } }))");
      await open();
      ok("断开以后，AI 以前定的收不收不再算", await until("localStorage.getItem('moon-plans') === null"));
      await Bun.sleep(800);
      ok("没接 AI 就不发东西、不给按钮", (await ev("go.asked")) === 0 && !(await ev<string>(FOOT)).includes("排"));
      await click("对话");
      ok("没有安排可看，就不给切换", !(await ev(SIDE)));
    }),
    on(url, ok, "项目详情", null, async (page) => {
      const { ev, until, click, shot, cmd, key } = page;
      await click("候鸟地图");
      ok("标题是项目名", await until(`${H1} === '候鸟地图'`));
      ok("四栏都在", (await ev("[...document.querySelectorAll('.cols section')].map((s) => s.querySelector('h2').textContent).join()")) === "做完了 36 件,现在,在等,接下来");
      await shot("视图-项目");
      ok("链接在浏览器里开", await ev("[...document.querySelectorAll('.links a')].length === 4 && [...document.querySelectorAll('.links a')].every((a) => a.target === '_blank')"));

      await click("改链接");
      await page.say("example.org/new 新的地方");
      ok("加了一个链接", await until("document.querySelector('.links').textContent.includes('新的地方')"));
      await page.say("不是网址");
      ok("认不出网址要说", await until("document.querySelector('.links .why')?.textContent.includes('没认出网址')"));
      await click("删掉搜索后台");
      ok("删得掉", await until("!document.querySelector('.links').textContent.includes('搜索后台')"));
      await page.esc();
      ok("收起以后还在这页", (await until("document.querySelectorAll('.links a').length === 4")) && (await ev(H1)) === "候鸟地图");

      await click("加一件");
      await page.say("画一张海报");
      await page.say("印二十份");
      ok("一件接一件地加", await until("['画一张海报', '印二十份'].every((s) => document.querySelector('[data-col=later]').textContent.includes(s) || document.querySelector('[data-col=later]').textContent.includes('还有'))"));
      await page.esc();
      await click("还有 5 件");
      ok("展开以后都看得到", await until("['画一张海报', '印二十份'].every((s) => document.querySelector('[data-col=later]').textContent.includes(s))"));

      await ev("document.activeElement.blur()");
      await key("p", 35);
      ok("按 P 改项目优先级", await until("[...document.querySelectorAll('.menu [role=menuitemradio]')].map((b) => b.textContent).join() === '没定0,紧急1,高2,中3,低4'"));
      await key("4", 21);
      ok("说清名下没定的跟着走", await until(`${NOTICE}.includes('没定优先级的任务跟着它')`));
      await cmd("z");

      await click("修改说明");
      await ev("document.querySelector('.memo-edit textarea').select()");
      await page.type("- 第一条");
      await page.enter();
      await page.type("第二条");
      await key("Enter", 13, 4);
      ok("说明改好了，排成列表", await until("[...document.querySelectorAll('.memo li')].map((l) => l.textContent).join() === '第一条,第二条'"));

      await ev("scrollTo(0, 0)");
      await click("状态：");
      await click("完结");
      ok("状态里能完结", await until("document.querySelector('.cols h3').textContent === '项目已完结。'"));
      await cmd("z");
      await click("Mindset：");
      ok("点状态旁边的图标，就到这个类型", await until(`${H1} === 'Mindset' && document.querySelector('.segmented [aria-pressed=true]').textContent === '站点'`));
    }),
    on(url, ok, "Mindset", null, async (page) => {
      const { ev, until, click, cmd } = page;
      await click("更多");
      await click("Mindset");
      await until(`${H1} === 'Mindset'`);
      const node = (name: string) => `[...document.querySelectorAll('.nodes li')].find((l) => l.querySelector('h2').textContent === '${name}')`;
      for (const [kind, first] of [["APP", "开发"], ["工具", "开发"], ["长期", "开发"], ["站点", "开发"]] as const) {
        await click(kind);
        ok(`${kind}从${first}开始，每个状态都有说明`, (await until(`document.querySelector('.nodes h2').textContent === '${first}'`)) && (await ev("[...document.querySelectorAll('.nodes li')].every((l) => l.querySelector('.editable').textContent.length > 4)")));
      }
      ok("写着现在有哪些项目在这个状态", await ev(`${node("迭代")}.textContent.includes('候鸟地图')`));
      const was = await ev<string>(`${node("迭代")}.querySelector('.editable').textContent`);
      await click("迭代的说明");
      await ev("document.activeElement.select()");
      await page.type("一次只改一页，改完就停");
      await page.enter();
      ok("说明能改写", await until(`${node("迭代")}.querySelector('.editable').textContent === '一次只改一页，改完就停'`));
      await page.shot("视图-Mindset");
      await click("换回原来的");
      ok("换得回来", await until(`${node("迭代")}.querySelector('.editable').textContent === ${JSON.stringify(was)}`));
      await cmd("z");
      ok("也能撤销", await until(`${node("迭代")}.querySelector('.editable').textContent === '一次只改一页，改完就停'`));
      await page.open();
      ok("重开还在这一页，改的也在", (await until(`${H1} === 'Mindset'`)) && (await ev<string>("document.querySelector('.nodes').textContent")).includes("一次只改一页"));
    }),
    on(url, ok, "做完以后", null, async (page) => {
      const { ev, until, click } = page;
      await click("给自行车打气");
      await click("做完以后");
      await page.type("骑去换链条");
      await page.enter();
      ok(`记下了做完以后：${await ev(NOTICE)}`, await until(`${NOTICE}.includes('做完它就接着这件')`));
      await page.shot("视图-任务");
      await ev("document.activeElement.blur()");
      await page.key("1", 49);
      ok(`做完时说接着哪件：${await ev(NOTICE)}`, await until(`${NOTICE}.includes('骑去换链条')`));
      await click("更多");
      await click("全部项目");
      ok("接着那件已经在做", await until("[...document.querySelectorAll('.row')].some((r) => r.textContent.startsWith('独立任务') && r.textContent.includes('骑去换链条'))"));
    }),
    // 让外面的 AI 看：三家的配置照抄就能用
    on(url, ok, "设置里的 MCP", { wait: 60, connected: true }, async (page) => {
      const { ev, until, click } = page;
      const code = "document.querySelector('.mcp pre').textContent";
      const command = "/Applications/Moon Workspace.app/Contents/MacOS/moon-workspace";
      const json = { mcpServers: { "moon-workspace": { command, args: ["mcp"] } } };
      const toml = `[mcp_servers.moon-workspace]\ncommand = "${command}"\nargs = ["mcp"]`;
      await click("更多");
      await click("设置");
      ok("看得到配置", await until(code));
      await page.shot("视图-MCP", true);
      for (const [w, h] of [[1280, 860], [720, 520]] as const) {
        await page.size(w, h);
        await ev("scrollTo(0, 1e6)");
        await Bun.sleep(200);
        const rest = await ev(REST);
        for (const [name, user, project] of [["agy", "~/.gemini/config/mcp_config.json", ".agents/mcp_config.json"], ["Codex", "~/.codex/config.toml", ".codex/config.toml"], ["Claude Code", "~/.claude.json", ".mcp.json"]] as const) {
          await click(name);
          const seen = await ev<string>(code);
          ok(`${name} 的配置：${seen}`, name === "Codex" ? seen === toml : JSON.stringify(JSON.parse(seen)) === JSON.stringify(json));
          ok(`${name} 的两个位置`, (await ev("[...document.querySelectorAll('.mcp dd')].map((d) => d.textContent).join()")) === `${user},项目文件夹/${project}`);
          await click("复制");
          ok(`复制的就是看到的：${name}`, (await until("document.querySelector('.mcp header').textContent.includes('已复制')")) && (await ev("go.copied")) === seen);
          ok(`换到 ${name}，${w}×${h} 别处不动`, (await ev(REST)) === rest);
        }
        ok(`${w}×${h} 不横着滚`, await ev("document.documentElement.scrollWidth === innerWidth"));
      }
      await ev("fromGo('asked', { id: 'q1', tool: 'list', args: JSON.stringify({ type: 'space' }) })");
      ok("外面来问，所有空间都看得到", await until("go.answered.some((a) => a.id === 'q1' && a.ok && a.body.includes('个人') && a.body.includes('工作'))"));
    }, sample),
  ]);
}
