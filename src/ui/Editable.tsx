import { useState } from "react";

/** 点一下就能改的一句话。回车或移开保存，Esc 放弃 */
export function Editable({ value, label, hint, start = false, onSave }: { value?: string; label: string; hint: string; /** 一出现就在改 */ start?: boolean; onSave: (v: string) => void }) {
  const [editing, setEditing] = useState(start);
  if (!editing)
    return (
      <button type="button" className="pick editable" data-empty={!value} aria-label={`${label}，点按修改`} onClick={() => setEditing(true)}>
        {value || hint}
      </button>
    );
  return (
    <input
      className="editable-input"
      autoFocus
      defaultValue={value}
      placeholder={hint}
      aria-label={label}
      onBlur={(e) => {
        const v = e.target.value.trim();
        if (v !== (value ?? "")) onSave(v);
        setEditing(false);
      }}
      onKeyDown={(e) => {
        if (e.nativeEvent.isComposing) return;
        if (e.key === "Enter") e.currentTarget.blur();
        if (e.key === "Escape") {
          e.stopPropagation();
          e.currentTarget.value = value ?? "";
          e.currentTarget.blur();
        }
      }}
    />
  );
}
