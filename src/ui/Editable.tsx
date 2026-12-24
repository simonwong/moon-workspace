import { useLayoutEffect, useRef, useState } from "react";
import { composing } from "./keys";

interface Props {
  value?: string;
  /** 平时显示的和改的时候不一样，写在这里 */
  shown?: string;
  label: string;
  hint: string;
  max?: number;
  /** 一出现就在改 */
  start?: boolean;
  /** 不行就返回原因，留在这里接着改 */
  check?: (v: string) => string | undefined;
  onSave: (v: string) => void;
}

/** 点一下就能改的一句话，改的时候字的大小、换行和占的地方都不变。回车或移开保存，Esc 放弃 */
export function Editable({ value, shown = value, label, hint, max, start = false, check, onSave }: Props) {
  const [editing, setEditing] = useState(start);
  const [why, setWhy] = useState<string>();
  const input = useRef<HTMLTextAreaElement>(null);
  const button = useRef<HTMLButtonElement>(null);
  /** 用键盘改完的，焦点还给这句话；点到别处的，焦点已经在别处了 */
  const back = useRef(false);
  const fit = () => {
    const el = input.current!;
    el.style.height = "auto";
    el.style.height = `${el.scrollHeight}px`;
  };
  useLayoutEffect(() => {
    if (!editing) {
      if (back.current) button.current!.focus();
      back.current = false;
      return;
    }
    fit();
    input.current!.setSelectionRange(input.current!.value.length, input.current!.value.length);
  }, [editing]);
  const close = () => {
    setWhy(undefined);
    setEditing(false);
  };
  const save = () => {
    const v = input.current!.value.trim().replace(/\s*\n\s*/g, " ");
    if (v === (value ?? "")) return close();
    const no = check?.(v);
    if (no) return setWhy(no);
    onSave(v);
    close();
  };
  if (!editing)
    return (
      <button ref={button} type="button" className="pick editable" data-empty={!shown} aria-label={`${label}：${shown || "没有写"}，点按修改`} onClick={() => setEditing(true)}>
        {shown || hint}
      </button>
    );
  return (
    <>
      <textarea
        ref={input}
        className="pick editable editable-input"
        autoFocus
        rows={1}
        maxLength={max}
        defaultValue={value}
        placeholder={hint}
        aria-label={label}
        aria-invalid={!!why}
        onInput={() => {
          fit();
          setWhy(undefined);
        }}
        onBlur={save}
        onKeyDown={(e) => {
          if (composing(e.nativeEvent)) return;
          if (e.key === "Enter") {
            e.preventDefault();
            back.current = true;
            save();
          }
          if (e.key === "Escape") {
            e.stopPropagation();
            back.current = true;
            close();
          }
        }}
      />
      {why && <span className="why" role="alert">{why}</span>}
    </>
  );
}
