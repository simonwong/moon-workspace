import { ArrowUp, Check, Info, Square, Undo2 } from "lucide-react";
import { type CSSProperties, type ReactNode, useEffect, useLayoutEffect, useRef, useState } from "react";
import { stamp } from "../domain/dates";
import type { Talk } from "../ai/talk";
import type { Entry } from "../domain/model";
import { Button } from "./controls";
import { Eyes, type Mood } from "./Eyes";
import { Segmented } from "./Segmented";
import { composing } from "./keys";
import { EASE, finish, isInstant } from "./motion";

/** 面板里看哪一样：说过的话，还是 AI 自己在做的事 */
export type Side = "talk" | "back";

const GAP = 60 * 60_000;
const GROW_MS = 220;

interface Props {
  open: boolean;
  /** 在哪个空间说 */
  space: string;
  /** 上次没发出去的话，各空间存各的 */
  drafts?: Record<string, string>;
  onDrafts: (drafts: Record<string, string>) => void;
  onOpen: (open: boolean) => void;
  side: Side;
  onSide: (side: Side) => void;
  /** 今天的安排，接了 AI 才有，才能切换 */
  background?: ReactNode;
  /** AI 自己正忙着 */
  dreaming?: boolean;
  thread: Entry[];
  now: Date;
  placeholder: string;
  /** 最后一句还能做什么：撤销、改为任务 */
  actions?: ReactNode;
  /** 正在回答哪一句 */
  live?: { id: string; talk: Talk };
  /** 正在回答：发送换成停止，字先留着 */
  busy?: boolean;
  /** 先不能说：AI 在答别处的 */
  held?: boolean;
  /** 收起的时候，入口上看得出 AI 在做什么 */
  mood: Exclude<Mood, "open">;
  /** 旁边正说着一句，见 Notices */
  telling: boolean;
  /** 没接 AI 时的提示 */
  hint?: ReactNode;
  /** 换掉整个面板的内容：看上下文 */
  sheet?: ReactNode;
  /** 说下一句会带上多少，接了 AI 才有 */
  meter?: ReactNode;
  onDecide: (yes: boolean) => void;
  onStop: () => void;
  /** 没听成就返回原因，字留在输入框里 */
  onSubmit: (text: string) => string | undefined;
}

/** 入口现在的样子，用话说一遍 */
const SAYS: Record<Exclude<Mood, "open">, string> = {
  rest: "对话",
  think: "对话，正在想",
  write: "对话，正在回答",
  work: "对话，正在改",
  ask: "对话，等你确认",
  news: "对话，有新的回答",
  failed: "对话，没有答上",
  dream: "对话，AI 正在整理",
  off: "对话，没接 AI",
};

/** 一句话的回应：AI 说了什么、要不要点头、工作台改了什么 */
function Response({ entry, talk, onDecide }: { entry: Entry; talk?: Talk; onDecide: (yes: boolean) => void }) {
  const reply = talk ? talk.text : entry.reply;
  return (
    <>
      {reply && <div className="reply">{reply}</div>}
      {(entry.tell || entry.undone) && (
        <small>
          {entry.undone ? <Undo2 size={16} /> : <Check size={16} />}
          <span>{entry.undone ? "已撤销" : entry.tell}</span>
        </small>
      )}
      {talk?.state === "asking" && (
        <>
          <ul className="changes">
            {talk.changes.map((c, i) => <li key={i} style={{ "--i": i } as CSSProperties}>{c}</li>)}
          </ul>
          <div className="decide">
            <Button tone="primary" onClick={() => onDecide(true)}>采纳</Button>
            <Button tone="ghost" onClick={() => onDecide(false)}>不用</Button>
          </div>
        </>
      )}
      {/* 第一个字正好落在三个点的位置；还在说的时候，发送键是停止 */}
      {talk?.state === "running" && !talk.text && <span className="thinking" role="status" aria-label="正在回答"><i /><i /><i /></span>}
      {talk?.state === "failed" && <small role="alert"><Info size={16} /><span>{talk.why}</span></small>}
      {!talk && entry.cut && !entry.undone && <small><Info size={16} /><span>{entry.cut}</span></small>}
      {!talk && !entry.tell && !entry.undone && !entry.reply && !entry.cut && <small><Info size={16} /><span>没有回答</span></small>}
    </>
  );
}

/**
 * 右下角常驻的按钮，点开在它上方展开对话。只占内容需要的高度，不挤动页面；
 * 点外面就收起。面板一直在页面里，没发出去的字不会丢。
 */
export function Chat({ open, space, drafts: kept = {}, onDrafts, onOpen, side: wanted, onSide, background, dreaming, thread, now, placeholder, actions, live, busy, held, mood, telling, hint, sheet, meter, onDecide, onStop, onSubmit }: Props) {
  const [drafts, setDrafts] = useState(kept);
  useEffect(() => onDrafts(drafts), [drafts]);
  const text = drafts[space] ?? "";
  // 发出去的话可能把人带到新空间，要清的仍是说它的那个
  const setText = (to: string) => setDrafts((all) => ({ ...all, [space]: to }));
  const side = background ? wanted : "talk";
  const [no, setNo] = useState({ space, why: "" });
  const refused = no.space === space ? no.why : "";
  const setRefused = (why: string) => setNo({ space, why });
  const root = useRef<HTMLDivElement>(null);
  const panel = useRef<HTMLDivElement>(null);
  const list = useRef<HTMLDivElement>(null);
  const input = useRef<HTMLTextAreaElement>(null);
  /** 面板此刻画出来有多高，正在长的时候也是 */
  const height = useRef(0);
  const growing = useRef<Animation>(undefined);

  useLayoutEffect(() => {
    const el = input.current;
    if (!el) return;
    el.style.height = "auto";
    el.style.height = `${Math.min(el.scrollHeight, 132)}px`;
  }, [text, space, !!sheet]);

  // 换了空间，输入框是新的一个；光标原来在里面就还在里面
  useLayoutEffect(() => {
    if (open && document.activeElement === document.body) input.current?.focus();
  }, [space]);

  useEffect(() => {
    const el = panel.current!;
    const seen = new ResizeObserver(() => void (height.current = el.offsetHeight));
    seen.observe(el);
    return () => seen.disconnect();
  }, []);

  // 多了一句，面板从眼前的高度长过去；还没长完又多一句，从半路接着长
  useLayoutEffect(() => {
    const el = panel.current;
    if (!el) return;
    if (list.current) list.current.scrollTop = list.current.scrollHeight;
    growing.current?.cancel();
    const [from, to] = [height.current, el.offsetHeight];
    if (!open || !from || from === to || isInstant()) return;
    growing.current = el.animate([{ height: `${from}px` }, { height: `${to}px` }], { duration: GROW_MS, easing: EASE });
  }, [thread.length, thread.at(-1)?.undone, !!actions, refused, open, live?.talk.state, !!sheet, side, dreaming]);

  // 从上下文回来，说过的话早就在那儿了，不再弹一遍
  useLayoutEffect(() => finish(list.current?.getAnimations({ subtree: true }) ?? []), [!!sheet, side]);

  // 回答一段段长出来时跟到最下面；自己往上翻了就不拽回来
  useLayoutEffect(() => {
    const el = list.current;
    if (el && el.scrollHeight - el.scrollTop - el.clientHeight < 64) el.scrollTop = el.scrollHeight;
  }, [live?.talk.text]);

  useEffect(() => {
    if (!open) return;
    input.current?.focus();
    const away = (e: PointerEvent) => {
      if (!root.current?.contains(e.target as Node)) onOpen(false);
    };
    document.addEventListener("pointerdown", away);
    return () => document.removeEventListener("pointerdown", away);
  }, [open, !!sheet]);

  const send = () => {
    if (!text.trim() || busy || held) return;
    onSide("talk");
    const why = onSubmit(text);
    setRefused(why ?? "");
    if (why === undefined) setText("");
  };

  return (
    <div className="chat" ref={root}>
      <div className="chat-panel" id="chat-panel" ref={panel} role="dialog" aria-label="对话" data-open={open} inert={!open}>
        {sheet || <>
        {background && (
          <Segmented
            label="看什么"
            items={[{ id: "talk", name: "对话" }, { id: "back", name: "今天的安排", busy: dreaming }]}
            value={side}
            onPick={onSide}
          />
        )}
        {side === "back" ? background : (thread.length > 0 || refused) && (
          <div className="thread" ref={list} role="log">
            {thread.map((e, i) => {
              const before = thread[i - 1];
              return (
                <div key={e.id} className="turn" data-undone={e.undone}>
                  {(!before || Date.parse(e.at) - Date.parse(before.at) > GAP) && <time dateTime={e.at}>{stamp(e.at, now)}</time>}
                  <p>{e.text}</p>
                  <Response entry={e} talk={live?.id === e.id ? live.talk : undefined} onDecide={(yes) => { onDecide(yes); input.current?.focus(); }} />
                </div>
              );
            })}
            {/* 点完按钮就没了，光标回到输入框，接着说 */}
            {actions && <div className="chat-actions" onClick={() => input.current?.focus()}>{actions}</div>}
            {refused && <small role="alert"><Info size={16} /><span>{refused}</span></small>}
          </div>
        )}
        {side === "talk" && hint}
        <form
          className="composer"
          onSubmit={(e) => {
            e.preventDefault();
            send();
          }}
        >
          {/* 每个空间一个，撤销打字时不会带出别的空间写的 */}
          <textarea
            key={space}
            ref={input}
            id="composer"
            rows={1}
            value={text}
            placeholder={placeholder}
            aria-label={placeholder}
            onChange={(e) => {
              setText(e.target.value);
              setRefused("");
            }}
            onKeyDown={(e) => {
              // 中文输入法选词时的回车不能当成发送
              if (composing(e.nativeEvent)) return;
              if (e.key === "Enter" && !e.shiftKey) {
                e.preventDefault();
                send();
              }
            }}
          />
          {meter}
          {busy ? (
            <button type="button" key="stop" className="send" aria-label="停止" title="停止" onClick={() => { onStop(); input.current?.focus(); }}>
              <Square size={12} fill="currentColor" />
            </button>
          ) : (
            <button type="submit" key="send" className="send" aria-label="发送" disabled={!text.trim() || held}>
              <ArrowUp size={16} />
            </button>
          )}
        </form>
        </>}
      </div>
      <button
        type="button"
        id="chat-button"
        className="chat-btn"
        aria-label={open ? "关闭对话" : SAYS[mood]}
        title={open ? "关闭" : `${SAYS[mood]} ⌘N`}
        aria-expanded={open}
        aria-controls="chat-panel"
        onClick={() => onOpen(!open)}
      >
        <Eyes mood={open ? "open" : mood} telling={telling} />
      </button>
    </div>
  );
}
