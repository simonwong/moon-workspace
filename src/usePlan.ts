import { type RefObject, useEffect, useRef, useState } from "react";
import { toDay } from "./domain/dates";
import { type Plan, type Space, type Workbench, planOf, turnOf } from "./domain/model";
import { isStale } from "./domain/view";
import type { useAssistant } from "./ai/useAssistant";

/** 今天的安排只记在这台 Mac，见 model.ts 的 Plan。丢了也不要紧，再排一次 */
const KEY = "moon-plans";
export function keptPlans(): Record<string, Plan> {
  try {
    return JSON.parse(localStorage.getItem(KEY) ?? "{}");
  } catch {
    return {};
  }
}
/** 手停下这么久，才在眼前换先后，免得正要点的那件忽然挪走 */
const CALM_MS = 2000;

/** 每个空间每天第一次看首页时，让 AI 排一次，顺带定太久没动静的收不收。改了空间的背景，再排一次。排好之前先照本机的规则 */
export function usePlan(ai: ReturnType<typeof useAssistant>, box: RefObject<Workbench>, space: Space, now: Date, home: boolean, show: (wb: Workbench) => void) {
  const [busy, setBusy] = useState<string | null>(null);
  /** 排好了，可是人正在用，等点头再换 */
  const [ready, setReady] = useState<{ spaceId: string; plan: Plan } | null>(null);
  const moved = useRef(0);
  const looking = useRef("");
  looking.current = home ? space.id : "";
  /** 哪天哪个空间、照哪份背景已经试过，没排成的不自己再试 */
  const tried = useRef(new Set<string>());
  useEffect(() => {
    const on = () => void (moved.current = Date.now());
    const kinds = ["pointermove", "pointerdown", "keydown", "wheel"] as const;
    for (const k of kinds) addEventListener(k, on, { passive: true });
    return () => kinds.forEach((k) => removeEventListener(k, on));
  }, []);

  const use = (spaceId: string, plan: Plan) => {
    const plans = { ...box.current.plans, [spaceId]: plan };
    try {
      localStorage.setItem(KEY, JSON.stringify(plans));
    } catch {
      // 记不下，下次打开再排
    }
    setReady(null);
    show({ ...box.current, plans });
  };
  const today = toDay(now);
  const turn = `${space.id} ${today} ${space.background ?? ""}`;
  const plan = planOf(box.current, space.id, today);
  /** asked 是人点的，排好就换 */
  const arrange = async (asked: boolean): Promise<string | undefined> => {
    const { id } = space;
    tried.current.add(turn);
    setBusy(id);
    setReady(null);
    try {
      const plan = await ai.arrange(id);
      if (!plan || !box.current.spaces[id]) return;
      if (asked || looking.current !== id || document.hidden || Date.now() - moved.current > CALM_MS) use(id, plan);
      else setReady({ spaceId: id, plan });
    } catch (e) {
      return e instanceof Error ? e.message : String(e);
    } finally {
      setBusy(null);
    }
  };
  // 不接 AI 了，它以前定的收不收也不再算
  useEffect(() => {
    if (ai.connected !== false || !Object.keys(box.current.plans ?? {}).length) return;
    localStorage.removeItem(KEY);
    show({ ...box.current, plans: {} });
  }, [ai.connected]);
  /** 只有一件能做，就没有先后可排，除非要定它收不收 */
  const doable = turnOf(box.current, space.id, today);
  const can = !!ai.connected && (doable.length > 1 || doable.some((t) => isStale(box.current, t, now)));
  const due = home && can && !busy && (!plan || plan.background !== space.background) && !tried.current.has(turn);
  useEffect(() => {
    if (due) void arrange(false);
  }, [due, turn]);

  return {
    can,
    busy: busy === space.id,
    made: !!plan,
    ready: ready?.spaceId === space.id && ready.plan.day === today ? () => use(ready.spaceId, ready.plan) : undefined,
    again: () => arrange(true),
  };
}
export type Planner = ReturnType<typeof usePlan>;
