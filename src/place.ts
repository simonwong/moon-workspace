import type { Kind } from "./domain/lifecycle";

export interface Route {
  page: "home" | "tasks" | "all" | "ended" | "mindset" | "spaces" | "settings" | "project" | "task";
  id?: string;
  /** Mindset 先看哪一类 */
  kind?: Kind;
  /** 离开时停在哪：滚到多高，在哪个空间，正搜着什么。返回时照原样 */
  left?: { y: number; space: string; query?: string; /** 搜索结果底下那页滚到多高 */ under?: number };
}

/**
 * 换了一份数据、或者页面的进程没了又重新载入以后，还要记得的：人在哪页，写了一半的话。
 * 退出应用就不留了，下次从首页开始。
 */
export interface Place {
  stack: Route[];
  /** 对话开着没有 */
  chat?: boolean;
  /** 没发出去的话，哪个空间写的归哪个空间 */
  drafts?: Record<string, string>;
  /** 刚恢复过一份备份。undo 是换掉以前留的那份，空的就没有可退回的 */
  restored?: { tell: string; undo: string };
}

const KEY = "moon-place";

export function lastPlace(): Place {
  try {
    const p = JSON.parse(sessionStorage.getItem(KEY) ?? "null") as Place | null;
    if (p?.stack.length) return p;
  } catch {
    // 读不出就从首页开始
  }
  return { stack: [{ page: "home" }] };
}

export function keepPlace(place: Place) {
  try {
    sessionStorage.setItem(KEY, JSON.stringify(place));
  } catch {
    // 记不下就算了，只是少一点方便
  }
}

let still = false;
/** 正在换一份数据：这时说的话、按的键会落到旧的那份上，先都不收 */
export const isStill = () => still;
export function hold(on: boolean) {
  still = on;
  document.getElementById("root")?.toggleAttribute("inert", on);
}
