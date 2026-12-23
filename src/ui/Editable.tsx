import { useLayoutEffect, useRef, useState } from "react";
import { composing } from "./keys";

/** 点一下就能改的一句话，改的时候字的大小、换行和占的地方都不变。回车或移开保存，Esc 放弃 */
export function Editable({ value, label, hint, start = false, onSave }: { value?: string; label: string; hint: string; /** 一出现就在改 */ start?: boolean; onSave: (v: string) => void }) {
  const [editing, setEditing] = useState(start);
  const input = useRef<HTMLTextAreaElement>(null);
  const fit = () => {
    const el = input.current!;
    el.style.height = "auto";
    el.style.height = `${el.scrollHeight}px`;
  };
  useLayoutEffect(() => {
    if (!editing) return;
    fit();
    input.current!.setSelectionRange(input.current!.value.length, input.current!.value.length);
  }, [editing]);
  if (!editing)
    return (
      <button type="button" className="pick editable" data-empty={!value} aria-label={`${label}，点按修改`} onClick={() => setEditing(true)}>
        {value || hint}
      </button>
    );
  return (
    <textarea
      ref={input}
      className="pick editable editable-input"
      autoFocus
      rows={1}
      defaultValue={value}
      placeholder={hint}
      aria-label={label}
      onInput={fit}
      onBlur={(e) => {
        const v = e.target.value.trim().replace(/\s*\n\s*/g, " ");
        if (v !== (value ?? "")) onSave(v);
        setEditing(false);
      }}
      onKeyDown={(e) => {
        if (composing(e.nativeEvent)) return;
        if (e.key === "Enter") {
          e.preventDefault();
          e.currentTarget.blur();
        }
        if (e.key === "Escape") {
          e.stopPropagation();
          e.currentTarget.value = value ?? "";
          e.currentTarget.blur();
        }
      }}
    />
  );
}
