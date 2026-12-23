import { isMyGo } from "mygo-runtime";
import { useEffect, useRef, useState } from "react";
import type { Bench } from "./domain/store";
import { type Sync, events, Service } from "./mygo";
import { hold } from "./place";

/** 要人管的：两边都改过，或者一个小时了还没同步成。断一会儿网不算 */
export const isStuck = (s: Sync, now: Date) => s.state === "split" || (s.state === "failed" && !!s.since && now.getTime() - Date.parse(s.since) > 60 * 60_000);

/**
 * 有写了一半的字，换了数据就没了。光标只是停在空的输入框里不算，不然会一直等着，等到两边都改过。
 * 没发出去的话和搜索的字另有地方记着，光标不在里面就不用等
 */
const typing = () => [...document.querySelectorAll<HTMLInputElement | HTMLTextAreaElement>("main :is(input, textarea), .chat :is(input, textarea), .seek input")]
  .some((e) => e.value !== "" && (e === document.activeElement || !e.matches("#composer, .seek input")));

/**
 * 和 iCloud 保持一致。改完由 Go 自己写出去；这里管收：回到窗口和每分钟看一次，
 * 别的 Mac 更新了就等手上没事时换上。两边都改过不换，交给人选。
 */
export function useSync(bench: Bench, reopen: () => Promise<void>, busy: boolean) {
  /** null 是还没问到，或者在浏览器里 */
  const [state, setState] = useState<Sync | null>(null);
  const at = useRef({ busy, working: false, gone: false });
  at.current.busy = busy;

  /** 换数据前先存完，换完重新打开 */
  const swap = async (keep: string): Promise<Sync> => {
    hold(true);
    try {
      await bench.settled();
      const s = await Service.sync(keep);
      if (s.state !== "ok") return s;
      at.current.gone = true;
      await reopen();
      return s;
    } finally {
      if (!at.current.gone) hold(false);
    }
  };

  const look = async () => {
    const me = at.current;
    if (me.working || me.gone) return;
    me.working = true;
    try {
      let s = await Service.sync("");
      if (s.state === "newer" && !me.busy && !typing()) s = await swap("newer");
      setState(s);
    } catch {
      // 有改动没存上，底下已经有提示；下一轮再看
    } finally {
      me.working = false;
    }
  };
  const latest = useRef(look);
  latest.current = look;

  // 新的那份摆好了，才接着收
  useEffect(() => hold(false), []);
  useEffect(() => {
    if (!isMyGo()) return;
    const go = () => void latest.current();
    go();
    const timer = setInterval(go, 60_000);
    window.addEventListener("focus", go);
    const off = events.synced.on(setState);
    return () => {
      clearInterval(timer);
      window.removeEventListener("focus", go);
      off();
    };
  }, []);

  return {
    state,
    look,
    turn: async (on: boolean) => setState(await Service.setSync(on)),
    /** 两边都改过，留哪一份 */
    keep: async (which: "mine" | "theirs") => setState(await swap(which)),
    /** 不再等一台 Mac：它的文件读不出，一直挡着 */
    forget: async (device: string) => setState(await Service.forget(device)),
    /** 换回一份备份。done 收到换掉以前留的那份叫什么 */
    restore: async (name: string, done: (undo: string) => void) => {
      hold(true);
      try {
        await bench.settled();
        done(await Service.restore(name));
        at.current.gone = true;
        await reopen();
      } finally {
        if (!at.current.gone) hold(false);
      }
    },
  };
}
