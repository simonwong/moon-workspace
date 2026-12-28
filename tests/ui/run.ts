import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { build, preview } from "vite";
import { chat } from "./chat";
import { daily } from "./daily";
import { moon } from "./moon";
import { motion } from "./motion";
import { pages } from "./pages";
import { speed } from "./speed";
import { trouble } from "./trouble";
import { views } from "./views";
import { worstCase } from "./worst";

/** 界面检查：后台开一个无界面的浏览器，不弹窗、不抢焦点。截图在 tests/ui/shots */
export type Check = (what: string, pass: boolean) => void;

const parts = { pages, chat, daily, moon, motion, trouble, worst: worstCase, views };
const only = process.argv.slice(2);
// 查的是打包以后的页面，和装上的一样快，内容安全策略也在
const out = mkdtempSync(join(tmpdir(), "moon-dist-"));
await build({ build: { outDir: out, emptyOutDir: true }, logLevel: "silent" });
const server = await preview({ build: { outDir: out }, preview: { port: 0, strictPort: false }, logLevel: "silent" });
const url = server.resolvedUrls!.local[0]!;
let failed = 0;
let passed = 0;
const run = async (name: string, part: (url: string, ok: Check) => Promise<void>) => {
  const ok: Check = (what, pass) => {
    if (pass) passed++;
    else {
      failed++;
      console.log(`没过  ${name}：${what}`);
    }
  };
  await part(url, ok).catch((e) => {
    failed++;
    console.log(`没跑完  ${name}：${e instanceof Error ? e.stack : e}`);
  });
};
const wanted = (name: string) => !only.length || only.includes(name);
await Promise.all(Object.entries(parts).filter(([n]) => wanted(n)).map(([n, part]) => run(n, part)));
// 量速度时不能有别的在跑
if (wanted("speed")) await run("speed", speed);
await server.close();
rmSync(out, { recursive: true, force: true });
console.log(`${passed} 条过了，${failed} 条没过`);
process.exit(failed ? 1 : 0);
