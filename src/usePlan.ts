import { type RefObject, useEffect, useRef, useState } from "react";
import { toDay } from "./domain/dates";
import { type Plan, type Space, type Workbench, planOf, turnOf, unseenOf } from "./domain/model";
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
/** 等手停下时，多久看一次 */
const LOOK_MS = 200;

/** 每个空间每天第一次看首页时，让 AI 排一次，顺带定太久没动静的收不收，改了空间的背景、手上多了事、你在对话里说重新排，再排一次。排好自己换上。排好之前先照本机的规则。
 *  looking 是首页就在眼前，没被别的盖着 */
export function usePlan(ai: ReturnType<typeof useAssistant>, box: RefObject<Workbench>, space: Space, now: Date, { home, looking }: { home: boolean; looking: boolean }, show: (wb: Workbench) => void) {
  const [busy, setBusy] = useState<string | null>(null);
  /** 排好了，人正在用，等手停下来 */
  const [ready, setReady] = useState<{ spaceId: string; plan: Plan } | null>(null);
  /** 各空间上一次为什么没排成 */
  const [failed, setFailed] = useState<Record<string, string>>({});
  const moved = useRef(0);
  const seen = useRef("");
  seen.current = looking ? space.id : "";
  /** 哪天哪个空间、照哪份背景、多了哪几件已经试过，没排成的不自己再试 */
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
    show({ ...box.current, plans });
  };
  const swap = useRef(use);
  swap.current = use;
  useEffect(() => {
    if (!ready) return;
    const { spaceId, plan } = ready;
    const look = () => {
      if (seen.current === spaceId && !document.hidden && Date.now() - moved.current <= CALM_MS) return;
      setReady(null);
      // 等到了第二天，或者空间没了，就不要了
      if (plan.day === toDay(new Date()) && box.current.spaces[spaceId]) swap.current(spaceId, plan);
    };
    look();
    const timer = setInterval(look, LOOK_MS);
    return () => clearInterval(timer);
  }, [ready]);

  const today = toDay(now);
  const plan = planOf(box.current, space.id, today);
  const more = unseenOf(box.current, space.id, today).map((t) => t.id).sort().join();
  const again = box.current.plans?.[space.id]?.again ?? "";
  const turn = `${space.id} ${today} ${again} ${more} ${space.background ?? ""}`;
  const arrange = async (fresh = false) => {
    const { id } = space;
    tried.current.add(turn);
    setBusy(id);
    setReady(null);
    setFailed(({ [id]: _, ...rest }) => rest);
    try {
      const plan = await ai.arrange(id, fresh);
      if (plan) setReady({ spaceId: id, plan });
    } catch (e) {
      setFailed((f) => ({ ...f, [id]: e instanceof Error ? e.message : String(e) }));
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
  // 对话还没说完，可能还要加，等说完一起排
  const due = home && can && !busy && (!plan || ((plan.background !== space.background || !!more || !!again) && !ai.busy && !ai.waiting)) && !tried.current.has(turn);
  useEffect(() => {
    if (due) void arrange();
  }, [due, turn]);

  return {
    can,
    /** 哪个空间都算：一次只排一个 */
    running: !!busy || !!ready,
    busy: busy === space.id || ready?.spaceId === space.id,
    plan,
    failed: failed[space.id],
    again: () => void arrange(true),
  };
}
export type Planner = ReturnType<typeof usePlan>;
