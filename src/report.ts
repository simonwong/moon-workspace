import { isMyGo } from "mygo-runtime";
import { Desk } from "./mygo";

const MOST = 20;
const told = new Set<string>();

/** 页面里的错误写进日志（帮助 → 显示日志）。同一个只写一次，免得一直出错把日志写满 */
export function report(e: unknown, where = "") {
  // WebKit 的 stack 里只有位置，没有说的是什么错
  const what = [...(e instanceof Error ? [`${e.name}：${e.message}`, e.stack] : [String(e)]), where].filter(Boolean).join("\n");
  if (!isMyGo() || told.has(what) || told.size >= MOST) return;
  told.add(what);
  void Desk.report(what).catch(() => {});
}

export function watchErrors() {
  window.addEventListener("error", (e) => report(e.error ?? e.message));
  window.addEventListener("unhandledrejection", (e) => report(e.reason));
}
