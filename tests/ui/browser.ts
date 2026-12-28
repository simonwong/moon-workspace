import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { Glob, spawn } from "bun";

/** 开一个看不见的 Chromium，用 CDP 操作。每次都是新的用户文件夹，互不影响 */
const SHOTS = join(import.meta.dir, "shots");

function chromium(): string {
  if (process.env.CHROMIUM) return process.env.CHROMIUM;
  const root = join(process.env.HOME!, "Library/Caches/ms-playwright");
  const found = [...new Glob("chromium_headless_shell-*/*/{chrome-headless-shell,headless_shell}").scanSync(root)].sort().at(-1);
  if (!found) throw new Error("没有找到无界面的 Chromium：运行 bunx playwright install chromium-headless-shell，或用 CHROMIUM 指定");
  return join(root, found);
}

/** 首页建议先做的那件 */
export const FIRST = "document.querySelector('.advice .thing')?.textContent";

export type Page = Awaited<ReturnType<typeof browser>>;

export async function browser(url: string, { dark = false, data, still = false }: { dark?: boolean; data?: unknown; still?: boolean } = {}) {
  const dir = mkdtempSync(join(tmpdir(), "moon-ui-"));
  const proc = spawn([chromium(), "--remote-debugging-port=0", `--user-data-dir=${dir}`, "--hide-scrollbars", "about:blank"], { stdout: "ignore", stderr: "pipe" });
  let said = "";
  const text = new TextDecoder();
  for await (const part of proc.stderr) {
    said += text.decode(part);
    if (said.includes("DevTools listening")) break;
  }
  const port = said.match(/127\.0\.0\.1:(\d+)/)?.[1];
  if (!port) throw new Error(`浏览器没有打开：${said}`);
  let tab: { webSocketDebuggerUrl: string } | undefined;
  while (!tab) tab = ((await (await fetch(`http://127.0.0.1:${port}/json`)).json()) as { type: string; webSocketDebuggerUrl: string }[]).find((t) => t.type === "page");
  const ws = new WebSocket(tab.webSocketDebuggerUrl);
  await new Promise((r) => (ws.onopen = r));

  /** 页面自己报的错，跑完要是空的 */
  const errors: string[] = [];
  const waiting = new Map<number, (r: any) => void>();
  const heard = new Map<string, (params: any) => void>();
  ws.onmessage = (m) => {
    const d = JSON.parse(String(m.data));
    if (d.id) waiting.get(d.id)?.(d.result ?? d);
    else if (heard.has(d.method)) heard.get(d.method)!(d.params);
    else if (d.method === "Runtime.exceptionThrown") errors.push(d.params.exceptionDetails.exception?.description ?? d.params.exceptionDetails.text);
    else if (d.method === "Runtime.consoleAPICalled" && d.params.type === "error") errors.push(d.params.args.map((a: any) => a.value ?? a.description).join(" "));
    else if (d.method === "Log.entryAdded" && d.params.entry.level === "error") errors.push(d.params.entry.text);
  };
  let n = 0;
  const send = (method: string, params: object = {}) => new Promise<any>((r) => { waiting.set(++n, r); ws.send(JSON.stringify({ id: n, method, params })); });
  const ev = async <T = any>(expression: string): Promise<T> => {
    const r = await send("Runtime.evaluate", { expression, returnByValue: true, awaitPromise: true });
    if (r.exceptionDetails) throw new Error(`${r.exceptionDetails.exception?.description}\n${expression}`);
    return r.result?.value;
  };
  /** 等到成立，最多两秒 */
  const until = async (expression: string) => {
    for (let i = 0; i < 40; i++) {
      if (await ev(`!!(${expression})`)) return true;
      await Bun.sleep(50);
    }
    return false;
  };
  const size = (width: number, height: number) => send("Emulation.setDeviceMetricsOverride", { width, height, deviceScaleFactor: 1, mobile: false });
  const button = (name: string) => `[...document.querySelectorAll("button,a.btn,[role=button]")].filter((b) => b.checkVisibility({ visibilityProperty: true })).find((b) => (b.getAttribute("aria-label") || b.textContent).trim().includes(${JSON.stringify(name)}))`;

  const page = {
    errors, send, ev, until, size,
    on: (method: string, f: (params: any) => void) => void heard.set(method, f),
    async at(x: number, y: number) {
      for (const type of ["mousePressed", "mouseReleased"]) await send("Input.dispatchMouseEvent", { type, x, y, button: "left", clickCount: 1 });
      await Bun.sleep(260);
    },
    /**
     * 用真的鼠标点。等它停稳、那个位置也露出来了再点：菜单还在长的时候，没长到的地方点下去算点在外面。
     * 一直被盖住就照样点下去，和人一样点不到。
     */
    click: (name: string) => page.press(button(name), name),
    async press(what: string, name = what) {
      if (!(await until(what))) throw new Error(`没有「${name}」这个按钮`);
      const spot = () => ev<{ x: number; y: number; bare: boolean } | null>(`(() => { const e = ${what}; if (!e) return null; e.scrollIntoView({ block: "nearest" }); const r = e.getBoundingClientRect(), x = r.x + r.width / 2, y = r.y + r.height / 2; return { x, y, bare: e.contains(document.elementFromPoint(x, y)) }; })()`);
      let last = await spot();
      for (let i = 0; i < 40; i++) {
        await Bun.sleep(30);
        const now = await spot();
        const still = now && last && Math.hypot(now.x - last.x, now.y - last.y) < 0.5;
        last = now;
        if (still && now.bare) break;
      }
      if (!last) throw new Error(`「${name}」点之前不见了`);
      await page.at(last.x, last.y);
    },
    /** 点月亮。首页点了到全部任务，别处点了回首页 */
    moon: () => page.press("document.querySelector('.moon')", "月亮"),
    /** 去侧边栏里的一页。首页没有侧边栏，先点月亮叫出来 */
    async go(name: string) {
      const side = "document.querySelector('.side[data-open=true]')";
      for (let i = 0; i < 2 && !(await ev(`!!${side}`)); i++) await page.moon();
      await page.press(`${side}?.querySelector('[title="${name}"]')`, name);
    },
    has: (name: string) => ev<boolean>(`!!${button(name)}`),
    async key(key: string, code: number, modifiers = 0) {
      const text = key === "Enter" ? "\r" : undefined;
      for (const type of ["keyDown", "keyUp"]) await send("Input.dispatchKeyEvent", { type, key, code: key, windowsVirtualKeyCode: code, modifiers, ...(type === "keyDown" && text ? { text } : {}) });
      await Bun.sleep(260);
    },
    enter: () => page.key("Enter", 13),
    esc: () => page.key("Escape", 27),
    cmd: (k: string) => page.key(k, k.toUpperCase().charCodeAt(0), 4),
    async type(t: string) {
      await send("Input.insertText", { text: t });
      await Bun.sleep(60);
    },
    async say(t: string) {
      await page.type(t);
      await page.enter();
    },
    async open() {
      await send("Page.navigate", { url });
      await until("document.querySelector('#root > *')");
      await Bun.sleep(300);
    },
    async shot(name: string, full = false) {
      await Bun.sleep(500);
      const clip = full ? { x: 0, y: 0, ...(await ev<{ width: number; height: number }>("({ width: innerWidth, height: document.documentElement.scrollHeight })")), scale: 1 } : undefined;
      const r = await send("Page.captureScreenshot", { format: "png", captureBeyondViewport: full, clip });
      await Bun.write(join(SHOTS, `${name}.png`), Buffer.from(r.data, "base64"));
    },
    async quit() {
      ws.close();
      proc.kill();
      await proc.exited;
      rmSync(dir, { recursive: true, force: true });
    },
  };

  await Promise.all(["Page.enable", "Runtime.enable", "Log.enable"].map((m) => send(m)));
  await send("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value: dark ? "dark" : "light" }, { name: "prefers-reduced-motion", value: still ? "reduce" : "no-preference" }] });
  // 只放第一次，重开以后要看到的是自己存的
  if (data) await send("Page.addScriptToEvaluateOnNewDocument", { source: `if (!localStorage.getItem("workbench.v4")) localStorage.setItem("workbench.v4", ${JSON.stringify(JSON.stringify(data))})` });
  await size(1280, 860);
  await page.open();
  return page;
}
