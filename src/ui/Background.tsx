import { Check, ChevronRight, Info } from "lucide-react";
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
  /** 对话为什么没整理成 */
  stuck?: string;
  onOpen: (id: string) => void;
  onContext: () => void;
}

const Dots = () => <span className="thinking" aria-hidden="true"><i /><i /><i /></span>;

/** 没人问的时候 AI 自己做了什么。主要是今天的先后：第几件、哪件、为什么；收起的旧任务另列。整理对话那句有事才说 */
export function Background({ planner, find, isTucked, now, tidying, folded, stuck, onOpen, onContext }: Props) {
  const { plan, busy, can, failed } = planner;
  const picks = (plan?.picks ?? []).flatMap((x) => { const t = find(x); return t ? [{ t, why: x.why }] : []; });
  const tucked = (plan?.folded ?? []).flatMap((x) => { const t = find(x); return t && isTucked(t) ? [t] : []; });
  const say = busy ? "正在排今天的先后，排好自己换上"
    : failed ? `没排成：${failed}`
    : plan ? stamp(plan.at, now)
    : can ? "今天还没排，先照优先级和日期来"
    : "能做的不到两件，不用排";
  const tidy = tidying ? "正在把更早的对话压成摘要" : stuck ? `对话没整理成：${stuck}` : folded ? `更早的 ${folded} 句对话已压成摘要` : "";
  return (
    <div className="background" role="group" aria-label="今天的安排">
      <header>
        <p role="status">{busy ? <Dots /> : failed && <Info size={16} />}<span>{say}</span></p>
        {can && (plan || !busy) && <Button tone="ghost" disabled={busy} onClick={planner.again}>{plan || failed ? "重新排" : "现在排"}</Button>}
      </header>
      {picks.length > 0 && (
        <ol data-old={busy || undefined}>
          {picks.map(({ t, why }) => {
            const over = t.state === "done" || t.state === "dropped";
            return (
              <li key={t.id} data-over={over || undefined}>
                <button type="button" onClick={() => onOpen(t.id)}>
                  <b className="clamp" title={t.say}>{t.say}</b>
                  <span>{over ? <><Check size={14} />{t.state === "done" ? "做完了" : "不做了"}</> : why}</span>
                  <ChevronRight size={16} />
                </button>
              </li>
            );
          })}
        </ol>
      )}
      {tucked.length > 0 && (
        <section data-old={busy || undefined}>
          <h3>很久没动静，先收起了</h3>
          <ul>
            {tucked.map((t) => <li key={t.id}><button type="button" onClick={() => onOpen(t.id)}><b className="clamp" title={t.say}>{t.say}</b><ChevronRight size={16} /></button></li>)}
          </ul>
        </section>
      )}
      {tidy && (
        <footer>
          <p role="status">{tidying ? <Dots /> : stuck && <Info size={16} />}<span>{tidy}</span></p>
          <Button tone="ghost" onClick={onContext}>看上下文</Button>
        </footer>
      )}
    </div>
  );
}
