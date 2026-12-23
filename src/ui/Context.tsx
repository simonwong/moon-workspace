import { ChevronLeft, Info, Plus, X } from "lucide-react";
import { type CSSProperties, useEffect, useRef, useState } from "react";
import type { Meter } from "../ai/useAssistant";
import { MAX_MEMORIES, type Digest, type Memory } from "../domain/model";
import { Button, IconButton } from "./controls";
import { Editable } from "./Editable";

/** 从左到右的次序不变，对话放最后：它长了就往空的地方长，压缩了就退回来 */
const PARTS = [["guide", "说明"], ["bench", "工作台"], ["memory", "记忆"], ["chat", "对话"]] as const;
type Part = (typeof PARTS)[number][0];
const COLS = 40;
const DOTS = COLS * 8;
const RIPPLE_MS = 120;

const inK = (n: number) => `${(n / 1000).toFixed(1)}K`;
export const usedOf = (m: Meter) => PARTS.reduce((s, [k]) => s + m.load[k], 0);

/** 每个点属于哪一类。有内容的至少占一个点，看得到 */
function ownersOf(m: Meter): (Part | null)[] {
  const out: (Part | null)[] = [];
  for (const [k] of PARTS) {
    const n = m.load[k] > 0 ? Math.max(1, Math.round((m.load[k] / m.limit) * DOTS)) : 0;
    for (let i = 0; i < n && out.length < DOTS; i++) out.push(k);
  }
  while (out.length < DOTS) out.push(null);
  return out;
}

/** 数字变了的那一位滑进来：变大从下面来，变小从上面来。没变的不动 */
function Roll({ text, up, hidden }: { text: string; up: boolean; hidden: boolean }) {
  const all = [...text];
  return (
    <span className="roll" data-up={up} data-hidden={hidden || undefined} aria-hidden="true">
      {all.map((c, i) => <span key={`${all.length - i}${c}`} style={{ "--i": i } as CSSProperties}>{c}</span>)}
    </span>
  );
}

/** 换了主人的点依次变过去，像一道波 */
function Field({ meter, hot, onHot, pressed }: { meter: Meter; hot: Part | null; onHot: (p: Part | null) => void; pressed: number }) {
  const owners = ownersOf(meter);
  const key = owners.map((o) => o?.[0] ?? "-").join("");
  const last = useRef({ key, owners, was: owners, turn: 0 });
  if (last.current.key !== key) last.current = { key, owners, was: last.current.owners, turn: last.current.turn + 1 };
  const { was, turn } = last.current;
  const moved = owners.flatMap((o, i) => (o !== was[i] ? [i] : []));
  const from = moved[0] ?? 0;
  const span = (moved.at(-1) ?? 0) - from || 1;
  return (
    <div className="field" key={`press-${pressed}`} data-press={pressed > 0 || undefined} aria-hidden="true" onPointerLeave={() => onHot(null)}>
      {owners.map((o, i) => {
        const swap = o !== was[i];
        return (
          <i
            key={swap ? `${i}-${turn}` : i}
            data-part={o ?? undefined}
            data-was={swap ? was[i] ?? "none" : undefined}
            data-dim={(hot !== null && o !== hot) || undefined}
            style={swap ? ({ "--wait": `${Math.round(((i - from) / span) * RIPPLE_MS)}ms` } as CSSProperties) : undefined}
            onPointerEnter={() => onHot(o)}
          />
        );
      })}
    </div>
  );
}

interface Props {
  meter: Meter;
  memories: Memory[];
  digest?: Digest;
  squeezing: boolean;
  /** 刚删了一条之类，可以撤销 */
  undo?: { tell: string; run: () => void };
  onBack: () => void;
  onSqueeze: () => Promise<string | undefined>;
  onRestore: () => void;
  /** 做不成就返回原因 */
  onRemember: (text: string) => string | undefined;
  onEdit: (id: string, text: string) => string | undefined;
  onForget: (id: string) => string | undefined;
}

/** 说下一句会带上什么：各占多少，记住了什么，更早的压成了什么 */
export function Context({ meter, memories, digest, squeezing, undo, onBack, onSqueeze, onRestore, onRemember, onEdit, onForget }: Props) {
  const [hot, setHot] = useState<Part | null>(null);
  const [draft, setDraft] = useState("");
  const [why, setWhy] = useState("");
  const [pressed, setPressed] = useState(0);
  const root = useRef<HTMLDivElement>(null);
  const used = usedOf(meter);
  const roll = useRef({ used, up: true });
  if (roll.current.used !== used) roll.current = { used, up: used > roll.current.used };

  useEffect(() => root.current?.focus({ preventScroll: true }), []);

  const squeeze = async () => {
    setWhy("");
    const failed = await onSqueeze();
    setWhy(failed ?? "");
    if (failed === undefined) setPressed((n) => n + 1);
  };
  const tryTo = (r: string | undefined) => {
    setWhy(r ?? "");
    return r === undefined;
  };

  return (
    <div className="context" ref={root} tabIndex={-1} role="group" aria-label="上下文">
      <header>
        <IconButton label="回到对话" icon={ChevronLeft} onClick={onBack} />
        <h2>上下文</h2>
        {meter.foldable > 0 || squeezing || !digest ? (
          <Button disabled={squeezing || !meter.foldable} onClick={() => void squeeze()}>{squeezing ? "正在压缩" : "压缩对话"}</Button>
        ) : (
          <Button tone="ghost" onClick={onRestore}>恢复原文</Button>
        )}
      </header>

      <p className="tally">
        <span className="sr">{`${hot ? PARTS.find(([k]) => k === hot)![1] : "一共"}约 ${inK(hot ? meter.load[hot] : used)}，上限 ${inK(meter.limit)}`}</span>
        {/* 用量变了才滚；指着看各类占多少，来回划很快，直接换 */}
        <strong className="stack"><Roll text={inK(used)} up={roll.current.up} hidden={!!hot} />{hot && <span aria-hidden="true">{inK(meter.load[hot])}</span>}</strong>
        <span aria-hidden="true">{hot ? PARTS.find(([k]) => k === hot)![1] : `共 ${meter.limit / 1000}K token，满了自动压缩`}</span>
      </p>
      <Field meter={meter} hot={hot} onHot={setHot} pressed={pressed} />
      <ul className="parts" onPointerLeave={() => setHot(null)}>
        {PARTS.map(([k, name]) => (
          <li key={k}>
            <button type="button" data-on={hot === k || undefined} aria-label={`${name}，约 ${inK(meter.load[k])}`} onPointerEnter={() => setHot(k)} onFocus={() => setHot(k)} onBlur={() => setHot(null)}>
              <i data-part={k} />
              {name}
            </button>
          </li>
        ))}
      </ul>

      <section>
        <h3>记忆</h3>
        <ul className="memories">
          {memories.map((m) => (
            <li key={m.id}>
              <Editable value={m.text} label="记忆" hint="" onSave={(v) => tryTo(v ? onEdit(m.id, v) : onForget(m.id))} />
              <IconButton label={`删除「${m.text}」`} title="删除" icon={X} onClick={() => tryTo(onForget(m.id))} />
            </li>
          ))}
        </ul>
        {memories.length < MAX_MEMORIES && (
          <form
            onSubmit={(e) => {
              e.preventDefault();
              if (draft.trim() && tryTo(onRemember(draft))) setDraft("");
            }}
          >
            <input value={draft} maxLength={200} placeholder={memories.length ? "再记一条" : "记一条，比如常用的技术栈"} aria-label="新的记忆" onChange={(e) => { setDraft(e.target.value); setWhy(""); }} />
            <button type="submit" className="icon-btn" aria-label="记住" title="记住" disabled={!draft.trim()}><Plus size={16} /></button>
          </form>
        )}
      </section>

      {digest && (
        <section>
          <h3>{`更早的 ${digest.count} 句，已压成摘要`}</h3>
          <p>{digest.text || "没有值得留下的内容。"}</p>
        </section>
      )}

      {why ? <p className="context-note" role="alert"><Info size={16} /><span>{why}</span></p>
        : undo && <p className="context-note" role="status"><span>{undo.tell}</span><Button tone="ghost" onClick={undo.run}>撤销</Button></p>}
    </div>
  );
}

/** 输入框里的小圆环：用了多少。点开看详情 */
export function Ring({ meter, onOpen }: { meter: Meter; onOpen: () => void }) {
  const p = Math.min(1, usedOf(meter) / meter.limit);
  const name = `上下文，已用 ${Math.round(p * 100)}%`;
  return (
    <button type="button" className="icon-btn ring" aria-label={name} title={name} onClick={onOpen}>
      <svg width="16" height="16" viewBox="0 0 16 16" aria-hidden="true">
        <circle cx="8" cy="8" r="6" />
        <circle cx="8" cy="8" r="6" pathLength="1" style={{ strokeDashoffset: 1 - p }} />
      </svg>
    </button>
  );
}
