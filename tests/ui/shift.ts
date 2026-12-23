import { mkdirSync, rmSync } from "node:fs";
import { join } from "node:path";
import { $ } from "bun";
import { build, preview } from "vite";
import { sample } from "../../src/domain/sample";
import { type Page, browser } from "./browser";
import { worst } from "./data";
import { inWindow } from "./window";

/** 量位移：放慢网络和 CPU、关缓存，走一遍加载和主要操作，记下每次谁动了，录成视频。
 *  bun tests/ui/shift.ts before|after，结果在 tests/ui/shots/shift */
const label = process.argv[2] ?? "now";
const out = join(import.meta.dir, "shots/shift", label);
rmSync(out, { recursive: true, force: true });
mkdirSync(out, { recursive: true });

const WATCH = `(() => {
  window.__shifts = [];
  const path = (n) => { const e = n?.nodeType === 1 ? n : n?.parentElement; const one = (x) => x ? x.tagName.toLowerCase() + [...x.classList].slice(0, 3).map((c) => "." + c).join("") : ""; return [e?.parentElement?.parentElement, e?.parentElement, e].map(one).filter(Boolean).join(" > "); };
  const flash = (r) => { const d = document.createElement("i"); d.style.cssText = "position:fixed;z-index:999;pointer-events:none;outline:3px solid red;transition:opacity 1s;left:" + r.x + "px;top:" + r.y + "px;width:" + r.width + "px;height:" + r.height + "px"; document.documentElement.append(d); requestAnimationFrame(() => requestAnimationFrame(() => (d.style.opacity = 0))); setTimeout(() => d.remove(), 1000); };
  const round = (r) => [r.x, r.y, r.width, r.height].map(Math.round);
  new PerformanceObserver((l) => { for (const e of l.getEntries()) {
    window.__shifts.push({ t: Math.round(e.startTime), step: window.__step ?? "加载", since: Math.round(e.startTime - (window.__at ?? 0)), value: e.value, asked: e.hadRecentInput, sources: e.sources.map((s) => ({ node: path(s.node), press: !!(s.node?.nodeType === 1 ? s.node : s.node?.parentElement)?.closest("a, button, input, textarea"), from: round(s.previousRect), to: round(s.currentRect) })) });
    e.sources.forEach((s) => flash(s.currentRect));
  } }).observe({ type: "layout-shift", buffered: true });
})()`;

/** 这两个是自己在变大，浮在上面，不挤别人 */
const GROWS = /div\.menu( > div\.menu-list)?$|div\.tools > ::before$/;
interface Shift { t: number; step: string; since: number; value: number; asked: boolean; sources: { node: string; press: boolean; from: number[]; to: number[] }[] }

const dist = join(out, "dist");
await build({ build: { outDir: dist, emptyOutDir: true }, logLevel: "silent" });
const server = await preview({ build: { outDir: dist }, preview: { port: 0, strictPort: false }, logLevel: "silent" });
const url = server.resolvedUrls!.local[0]!;

type Step = [name: string, go: (p: Page) => Promise<unknown>, wait?: number];
const menu = (item: string): Step => [`到${item}`, async (p) => { await p.click("更多"); await p.click(item); }];
const hover = (what: string, selector: string): Step => [`悬停${what}`, (p) => p.ev<[number, number]>(`(() => { const e = document.querySelector(${JSON.stringify(selector)}); e.scrollIntoView({ block: "nearest" }); const r = e.getBoundingClientRect(); return [r.x + r.width / 2, Math.min(r.y + r.height / 2, innerHeight - 40)]; })()`).then(([x, y]) => p.send("Input.dispatchMouseEvent", { type: "mouseMoved", x, y }))];
const press = (name: string): Step => [`点${name}`, (p) => p.click(name)];
const esc: Step = ["Esc", (p) => p.esc()];
const flows: Record<string, Step[]> = {
  首页: [["搜索", (p) => p.click("搜索")], ["打字", (p) => p.type("项目")], esc, esc, ["换空间", (p) => p.click("工作")], ["换回来", (p) => p.click("个人")], press("更多"), esc],
  回答: [["回答第一件", (p) => p.key("1", 49)], ["撤销", (p) => p.cmd("z")]],
  全部: [menu("全部项目"), hover("一个项目", ".cell"), press("新建领域"), ["填满领域名", (p) => p.type("一二三四五六七八九十甲乙")], esc, press("新建项目"), press("类型："), esc, esc],
  项目: [["打开项目", (p) => p.click("番茄钟")], press("近一年"), hover("一周", ".week:nth-child(40)"), press("生命周期"), press("看原话"), press("更多操作"), esc],
  其他: [menu("已结束"), menu("管理空间"), ["打开空间的菜单", (p) => p.click("工作的更多操作")], ["改名", (p) => p.ev("[...document.querySelectorAll('.menu button')].find((b) => b.textContent === '改名').click()")], esc],
  难: [menu("全部项目"), ["打开项目", (p) => p.ev("document.querySelector('.cell').click()")], ["改目标", (p) => p.click("目标，点按修改")], ["不改了", (p) => p.esc()], ["近一年", async (p) => { await p.ev("scrollTo(0, 0)"); await p.click("近一年"); }], ...[12, 49, 47, 30].map((n) => hover(`第 ${n} 周`, `.week:nth-child(${n})`)), ["移开", (p) => p.send("Input.dispatchMouseEvent", { type: "mouseMoved", x: 5, y: 300 })]],
  设置: [["马上打开设置", async (p) => { await p.click("更多"); await p.click("设置"); }, 2500], ["填错密钥", async (p) => { await p.ev("document.querySelector('.new-space input').focus()"); await p.type("bad"); await p.enter(); }, 1800], ["改对", async (p) => { await p.ev("document.querySelector('.new-space input').select()"); await p.type("good"); await p.enter(); }, 2600]],
  回话: [["打开", (p) => p.click("对话")], ["问一句", (p) => p.say("先做哪件"), 5000]],
  对话: [["打开", (p) => p.click("对话")], ["说一句", (p) => p.say("番茄钟 要加一个雪天的场景")], ["再说一句", (p) => p.say("番茄钟 又写完了一段，这句话写得长一点，看看两行的时候会怎么样，前面的会不会跳")], ["写两行", (p) => p.type("第一行\n第二行\n第三行")], ["收起", (p) => p.esc()]],
};

async function record(flow: string, steps: Step[], width: number, height: number) {
  const name = `${flow}-${width}`;
  const real = flow === "设置" || flow === "回话";
  const page = await browser(url, { data: flow === "难" ? worst() : sample() });
  const frames: { at: number; data: string }[] = [];
  try {
    await page.size(width, height);
    await page.send("Network.enable");
    await page.send("Network.setCacheDisabled", { cacheDisabled: true });
    await page.send("Network.emulateNetworkConditions", { offline: false, latency: 562.5, downloadThroughput: (1.6e6 / 8) * 0.9, uploadThroughput: (750e3 / 8) * 0.9 });
    await page.send("Emulation.setCPUThrottlingRate", { rate: 4 });
    await page.send("Page.addScriptToEvaluateOnNewDocument", { source: WATCH });
    if (real) await page.send("Page.addScriptToEvaluateOnNewDocument", { source: inWindow(sample(), { connected: flow === "回话" }) });
    page.on("Page.screencastFrame", (f) => { frames.push({ at: f.metadata.timestamp, data: f.data }); void page.send("Page.screencastFrameAck", { sessionId: f.sessionId }); });
    await page.send("Page.startScreencast", { format: "jpeg", quality: 80 });
    await page.send("Page.navigate", { url });
    for (let i = 0; i < 8 && !(await page.until("document.querySelector('.app')")); i++);
    // 设置要赶在 Go 答完以前打开，才看得到东西一件件到
    await Bun.sleep(flow === "设置" ? 0 : 3000);
    for (const [step, go, wait = 1100] of steps) {
      await page.ev(`(window.__step = ${JSON.stringify(step)}, window.__at = performance.now(), 0)`);
      try { await go(page); } catch (e) { console.log(`走不下去  ${name} ${step}：${(e as Error).message.split("\n")[0]}`); }
      await Bun.sleep(wait);
    }
    const shifts = (await page.ev<Shift[]>("window.__shifts")).filter((s) => !s.sources.every((x) => GROWS.test(x.node)));
    await page.send("Page.stopScreencast");
    await video(name, frames);
    return { name, shifts };
  } finally {
    await page.quit();
  }
}

async function video(name: string, frames: { at: number; data: string }[]) {
  const dir = join(out, name);
  mkdirSync(dir);
  await Promise.all(frames.map((f, i) => Bun.write(join(dir, `${i}.jpg`), Buffer.from(f.data, "base64"))));
  await Bun.write(join(dir, "list"), frames.map((f, i) => `file '${i}.jpg'\nduration ${Math.max(0.01, (frames[i + 1]?.at ?? f.at + 0.5) - f.at)}`).join("\n"));
  await $`ffmpeg -y -loglevel error -f concat -i ${join(dir, "list")} -vf ${"fps=30,pad=ceil(iw/2)*2:ceil(ih/2)*2"} -c:v libx264 -preset veryfast -threads 2 -crf 20 -pix_fmt yuv420p -movflags +faststart ${join(out, `${name}.mp4`)}`;
  rmSync(dir, { recursive: true });
}

/** 和 Chrome 一样算：一组里相隔不到 1 秒、总长不过 5 秒，取最大的一组 */
function cls(shifts: Shift[]) {
  let best = 0, sum = 0, first = 0, last = -1e9;
  for (const s of shifts.filter((x) => !x.asked)) {
    if (s.t - last > 1000 || s.t - first > 5000) { sum = 0; first = s.t; }
    sum += s.value;
    last = s.t;
    best = Math.max(best, sum);
  }
  return best;
}

const jobs = [[720, 520], [1440, 900]].flatMap(([w, h]) => Object.entries(flows).map(([f, s]) => () => record(f, s, w!, h!)));
const found: Awaited<ReturnType<typeof record>>[] = [];
// 一次开四个，多了会互相拖慢
await Promise.all(Array.from({ length: 4 }, async () => { for (let j = jobs.shift(); j; j = jobs.shift()) found.push(await j()); }));
await server.close();
rmSync(dist, { recursive: true });
found.sort((a, b) => a.name.localeCompare(b.name, "zh"));
const row = (r: (typeof found)[number]) => `| ${r.name} | ${cls(r.shifts.filter((s) => s.step === "加载")).toFixed(4)} | ${cls(r.shifts).toFixed(4)} | ${r.shifts.length} | ${r.shifts.filter((s) => s.sources.some((x) => x.press)).length} | ${r.shifts.filter((s) => s.asked).length} |`;
const each = (r: (typeof found)[number]) => `\n## ${r.name}\n\n${r.shifts.map((s) => `- **${s.step}** +${s.since}ms ${s.value.toFixed(4)}${s.asked ? " 刚操作过" : ""}\n${s.sources.map((x) => `  - ${x.press ? "可点 " : ""}\`${x.node}\` ${x.from} → ${x.to}`).join("\n")}`).join("\n")}`;
const report = ["| 哪里 | 加载 CLS | 全程 CLS | 次数 | 动到可点的 | 刚操作过的 |", "| --- | --- | --- | --- | --- | --- |", ...found.map(row), ...found.map(each)].join("\n");
await Bun.write(join(out, "report.md"), report);
console.log(report);
process.exit(0);
