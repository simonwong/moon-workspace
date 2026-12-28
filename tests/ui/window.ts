import type { Workbench } from "../../src/domain/model";
import { diff } from "../../src/domain/rows";

/** 装作在真窗口里：Go 那边每问一次隔 wait 毫秒才答，AI 一段段地说。密钥填 good 才对。
 *  页面开之前放进去，不碰真的数据、钥匙串和网络 */
export function inWindow(data: Workbench, { wait = 600, connected = false, empty = "", plan = null, fold = [], command = "/Applications/Moon Workspace.app/Contents/MacOS/moon-workspace" }: { wait?: number; connected?: boolean; /** 库是空的，iCloud 又没读到的原因 */ empty?: string; /** AI 排的今天：[任务里的几个字, 理由, 和第一件一起做] */ plan?: [string, string, true?][] | null; /** 它要收起的：任务里的几个字 */ fold?: string[]; /** 外面的 AI 要启动的程序 */ command?: string } = {}): string {
  const day = (n: number) => new Date(Date.now() - n * 86_400_000).toISOString();
  const backups = Array.from({ length: 12 }, (_, i) => ({ name: `b${i}`, at: day(i), kind: "daily" }));
  return `(() => {
  const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
  const heard = {};
  const on = (name, f) => { (heard[name] ??= new Set()).add(f); return () => heard[name].delete(f); };
  let linked = ${connected}, model = "", rev = ${empty ? 0 : 1};
  // 测试里拨的开关：存不上的原因、别的 Mac 更新了、叫过哪些
  // ai 里排着 AI 接下来几轮怎么答，每轮 { parts, end } 或 { status, message }；没排就说那句现成的
  // plan 是它排的今天：一串 [任务里的几个字, 理由]；没给就排不成。asked 是问过几次
  // copied 是放进剪贴板的，answered 是答给外面的 AI 的
  const go = (globalThis.go = { broken: "", newer: false, calls: [], ai: [], told: [], sent: "", plan: ${JSON.stringify(plan)}, fold: ${JSON.stringify(fold)}, asked: 0, copied: null, answered: [] });
  const sync = { state: "ok", from: "", at: ${JSON.stringify(day(0))}, why: "", since: "", bad: "" };
  const answers = {
    "Service.Load": () => ({ rev, rows: ${JSON.stringify(diff(null, data).put)}, waiting: rev ? "" : ${JSON.stringify(empty)} }),
    "Service.Save": () => { if (go.broken) throw new Error(go.broken); return { rev: ++rev, conflict: false }; },
    "Service.Backups": () => ${JSON.stringify(backups)},
    "Service.Rescue": () => [],
    "Service.BackupTrouble": () => "",
    "Service.Model": () => model,
    "Service.SetModel": (id) => { model = id; },
    "Service.Sync": (keep) => {
      if (!go.newer) return sync;
      if (keep === "newer") go.newer = false;
      return { ...sync, state: keep === "newer" ? "ok" : "newer" };
    },
    "Service.SetSync": (v) => Object.assign(sync, { state: v ? "ok" : "off" }),
    "Service.Talk": () => "",
    "Door.Command": () => ${JSON.stringify(command)},
    "Door.Copy": (text) => { go.copied = text; },
    "Door.Answer": (id, ok, body) => { go.answered.push({ id, ok, body }); },
    "Desk.Who": () => "Simon",
    "Gemini.Connected": () => linked,
    "Gemini.Shared": () => true,
    "Gemini.Connect": (key) => { if (key !== "good") throw new Error("Google 不认这个密钥。检查有没有复制完整，或者重新建一个。"); linked = true; },
    "Gemini.Disconnect": () => { linked = false; },
    "Gemini.Models": () => [{ id: "gemini-helium", name: "Gemini Helium" }, { id: "gemini-3.5-flash-lite", name: "Gemini 3.5 Flash-Lite" }],
  };
  const callWith = async (method, args) => { go.calls.push(method); if (method === "Desk.Tell") go.told.push(args); await sleep(${wait}); return answers[method]?.(...args); };
  globalThis.mygo = { call: (m, ...a) => callWith(m, a), callWith, on, once: on, preferences: { reduceTransparency: false }, windowActive: true, locale: "zh-CN", dir: "ltr" };
  // 装作 Go 那边发来一件事，比如菜单栏里选了哪个命令
  globalThis.fromGo = (name, ...a) => heard[name]?.forEach((f) => f(...a));
  const real = globalThis.fetch;
  globalThis.fetch = async (to, init) => {
    const url = String(to?.url ?? to);
    if (!url.startsWith("ai://")) return real(to, init);
    const body = String(init?.body ?? (await to.text?.()) ?? "");
    const sorting = body.includes("挑出今天最该先做的几件");
    if (sorting) { go.asked++; go.sent = body; }
    const idOf = (say) => new RegExp("\\\\[(x\\\\d+)\\\\]「[^」]*" + say).exec(body)?.[1] ?? "没有";
    const sorted = () => ({ parts: [{ text: JSON.stringify({ picks: go.plan.map(([say, why, along]) => ({ with: along, id: idOf(say), why })), fold: go.fold.map(idOf) }) }], end: "STOP" });
    const turn = !sorting ? go.ai.shift() : go.plan ? sorted() : { status: 503, message: "忙" };
    if (turn?.status) return new Response(JSON.stringify({ error: { code: turn.status, message: turn.message } }), { status: turn.status, headers: { "content-type": "application/json" } });
    const parts = turn?.parts ?? "先补隐私政策里的联系邮箱。它挡着提交审核，补完当天就能送审；其余两件都可以等，这周之内看一眼就行，不急着今天做。".match(/.{1,4}/gs).map((text) => ({ text }));
    const finish = turn ? turn.end : "STOP";
    const text = new TextEncoder();
    return new Response(new ReadableStream({ async start(c) {
      await sleep(${wait} * 2);
      for (const [i, t] of parts.entries()) {
        const end = i === parts.length - 1;
        c.enqueue(text.encode("data: " + JSON.stringify({ candidates: [{ content: { role: "model", parts: [t] }, ...(end && finish ? { finishReason: finish } : {}) }], ...(end ? { usageMetadata: { promptTokenCount: 3000, candidatesTokenCount: 40, totalTokenCount: 3040 } } : {}) }) + "\\n\\n"));
        await sleep(60);
      }
      c.close();
    } }), { headers: { "content-type": "text/event-stream" } });
  };
})();`;
}
