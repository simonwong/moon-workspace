import { useLayoutEffect, useRef, useState } from "react";
import { type Span, parseMemo } from "../domain/memo";
import { Button } from "./controls";
import { composing } from "./keys";

const Spans = ({ of }: { of: Span[] }) => (
  <>{of.map((s, i) => (s.url ? <a key={i} href={s.url} target="_blank" rel="noreferrer">{s.text}</a> : s.bold ? <strong key={i}>{s.text}</strong> : s.text))}</>
);

/** 一段说明：平时按样子排好，点一下就改。离开就保存，Esc 放弃 */
export function Memo({ label, value, hint, max, onSave }: { label: string; value?: string; hint: string; max: number; onSave: (v: string) => string | undefined }) {
  const [editing, setEditing] = useState(false);
  const input = useRef<HTMLTextAreaElement>(null);
  const button = useRef<HTMLButtonElement>(null);
  const back = useRef(false);
  const fit = () => {
    const el = input.current!;
    el.style.height = "auto";
    el.style.height = `${el.scrollHeight}px`;
  };
  useLayoutEffect(() => {
    if (!editing) {
      if (back.current) button.current?.focus();
      back.current = false;
      return;
    }
    fit();
    const { length } = input.current!.value;
    input.current!.setSelectionRange(length, length);
  }, [editing]);
  const save = () => {
    const v = input.current!.value.trim();
    // 太长没存上的，写的留着
    if (v !== (value ?? "") && onSave(v) !== undefined) return;
    setEditing(false);
  };
  /** 换掉选中的字，光标停在 at。走浏览器自己的输入，⌘Z 才退得回去 */
  const put = (text: string, at: number) => {
    const el = input.current!;
    const { selectionStart: from } = el;
    document.execCommand("insertText", false, text);
    el.setSelectionRange(from + at, from + at);
  };
  const onKeyDown = (e: React.KeyboardEvent<HTMLTextAreaElement>) => {
    if (composing(e.nativeEvent)) return;
    const el = e.currentTarget;
    const { selectionStart: from, selectionEnd: to, value: text } = el;
    if (e.key === "Escape") {
      e.stopPropagation();
      back.current = true;
      setEditing(false);
    } else if (e.key === "Enter" && (e.metaKey || e.ctrlKey)) {
      e.preventDefault();
      back.current = true;
      save();
    } else if (e.key.toLowerCase() === "b" && (e.metaKey || e.ctrlKey)) {
      e.preventDefault();
      const chosen = text.slice(from, to);
      put(`**${chosen}**`, chosen ? chosen.length + 4 : 2);
    } else if (e.key === "Enter" && from === to) {
      // 列表里回车，下一行接着是列表；空的那行再回车，列表就完了
      const line = text.slice(text.lastIndexOf("\n", from - 1) + 1, from);
      const m = /^(\s*)(?:([-*•])|(\d{1,3})([.、]))\s+(.*)$/.exec(line);
      if (!m) return;
      e.preventDefault();
      if (!m[5]) {
        el.setSelectionRange(from - line.length, from);
        return put("", 0);
      }
      const next = `\n${m[1]}${m[2] ?? `${Number(m[3]) + 1}${m[4]}`} `;
      put(next, next.length);
    }
  };
  if (editing)
    return (
      <div className="memo-edit">
        <textarea ref={input} autoFocus rows={4} maxLength={max} defaultValue={value} aria-label={label} placeholder={hint} onInput={fit} onBlur={save} onKeyDown={onKeyDown} />
        <small>行首写“- ”是列表，⌘B 加粗，网址自己变成链接</small>
      </div>
    );
  if (!value) return <button ref={button} type="button" className="pick editable" data-empty="true" aria-label={`${label}：没有写，点按修改`} onClick={() => setEditing(true)}>{hint}</button>;
  return (
    <div
      className="memo"
      onClick={(e) => {
        // 点链接、选字的，不是要改
        if (!(e.target as HTMLElement).closest("a, button") && getSelection()?.isCollapsed !== false) setEditing(true);
      }}
    >
      {parseMemo(value).map((b, i) =>
        b.list === undefined ? <p key={i}><Spans of={b.line} /></p>
        : b.list === "•" ? <ul key={i}>{b.items.map((x, k) => <li key={k}><Spans of={x} /></li>)}</ul>
        : <ol key={i}>{b.items.map((x, k) => <li key={k}><Spans of={x} /></li>)}</ol>)}
      <Button ref={button} tone="ghost" aria-label={`修改${label}`} onClick={() => setEditing(true)}>修改</Button>
    </div>
  );
}
