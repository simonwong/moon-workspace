import { isMyGo } from "mygo-runtime";
import { useEffect, useRef, useState } from "react";
import type { Bench } from "./domain/store";
import { type Sync, events, Service } from "./mygo";

/** 有写了一半的字。光标只是停在空的输入框里不算，不然会一直等着，等到两边都改过 */
const typing = () => [document.activeElement, document.getElementById("composer")].some((e) => (e instanceof HTMLInputElement || e instanceof HTMLTextAreaElement) && e.value !== "");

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
    await bench.settled();
    const s = await Service.sync(keep);
    if (s.state === "ok") {
      at.current.gone = true;
      await reopen();
    }
    return s;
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
    restore: async (name: string) => {
      await bench.settled();
      await Service.restore(name);
      at.current.gone = true;
      await reopen();
    },
  };
}
