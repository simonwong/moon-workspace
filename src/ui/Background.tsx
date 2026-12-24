import { Check, Info } from "lucide-react";
import type { ReactNode } from "react";
import type { Task } from "../domain/model";
import { stamp } from "../domain/dates";
import type { Planner } from "../usePlan";
import { Button } from "./controls";

interface Props {
  planner: Planner;
  /** 安排里的那一件，没了就是空的 */
  find: (it: { id: string; born: string }) => Task | undefined;
  /** 还收着没有，再提到就不算了 */
  isTucked: (t: Task) => boolean;
  now: Date;
  /** 正在整理这个空间的对话 */
  tidying: boolean;
  /** 已经压成摘要的有几句 */
  folded: number;
  /** 整理对话为什么没成 */
  stuck?: string;
  onOpen: (id: string) => void;
  onContext: () => void;
}

/** 一件自己在做的事：叫什么，做到哪了 */
function Job({ name, running, why, state, action, children }: { name: string; running: boolean; why?: string; state: string; action?: ReactNode; children?: ReactNode }) {
  return (
    <section>
      <header>
        <h3>{name}</h3>
        {action}
      </header>
      <p role="status">
        {running ? <span className="thinking" aria-hidden="true"><i /><i /><i /></span> : why && <Info size={16} />}
        <span>{running ? state : why ? `没成：${why}` : state}</span>
      </p>
      {children}
    </section>
  );
}

/** 没人问的时候 AI 自己在做什么：排今天的先后，收起旧任务，整理太长的对话 */
export function Background({ planner, find, isTucked, now, tidying, folded, stuck, onOpen, onContext }: Props) {
  const { plan, busy, can, failed } = planner;
  const all = [...(plan?.picks ?? []), ...(plan?.folded ?? []).map((x) => ({ ...x, why: "" }))];
  const rows = all.flatMap(({ id, born, why }) => {
    const t = find({ id, born });
    return t && (why || isTucked(t)) ? [{ id, why: why || "很久没动静，收起了", t }] : [];
  });
  return (
    <div className="background" role="group" aria-label="后台">
      <Job
        name="排今天的先后"
        running={busy}
        why={failed}
        state={busy ? "正在排，排好自己换上" : plan ? `${stamp(plan.at, now)} 排好的` : can ? "今天还没排" : "能做的不到两件，不用排"}
        action={can && <Button tone="ghost" disabled={busy} onClick={planner.again}>{plan || failed ? "重新排" : "现在排"}</Button>}
      >
        {rows.length > 0 && (
          <ol data-old={busy || undefined}>
            {rows.map(({ id, why, t }) => {
              const over = t.state === "done" || t.state === "dropped";
              return (
                <li key={id} data-over={over || undefined}>
                  <button type="button" onClick={() => onOpen(id)}>
                    <b className="clamp" title={t.say}>{t.say}</b>
                    <span>{over ? <><Check size={14} />{t.state === "done" ? "做完了" : "不做了"}</> : why}</span>
                  </button>
                </li>
              );
            })}
          </ol>
        )}
      </Job>
      <Job
        name="整理对话"
        running={tidying}
        why={stuck}
        state={tidying ? "正在把更早的压成摘要" : folded ? `更早的 ${folded} 句已压成摘要` : "对话还不长，不用整理"}
        action={<Button tone="ghost" onClick={onContext}>看上下文</Button>}
      />
    </div>
  );
}
