import { isMyGo } from "mygo-runtime";
import { type RefObject, useEffect } from "react";
import { look } from "./ai/look";
import type { Workbench } from "./domain/model";
import { Door, events } from "./mygo";
import { report } from "./report";

/** 外面的 AI 经 MCP 来问，照现在的工作台回答 */
export function useOutside(box: RefObject<Workbench>) {
  useEffect(() => {
    if (!isMyGo()) return;
    return events.asked.on(async (q) => {
      let r: ReturnType<typeof look>;
      try {
        r = look(box.current, q.tool, q.args, new Date());
      } catch (e) {
        // 原因写进日志，不告诉外面：里面可能有这台 Mac 上的位置
        report(e, "MCP");
        r = { ok: false, why: "工作台出错了，这次没有看成" };
      }
      await Door.answer(q.id, r.ok, r.ok ? JSON.stringify(r.body) : r.why);
    });
  }, []);
}
