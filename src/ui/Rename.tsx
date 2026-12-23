import { useState } from "react";
import { composing } from "./keys";

/** 就地改名。回车或移开保存，Esc 放弃；空着、没改都不算。改完，焦点回到来的地方 */
export function Rename({ name, label, max, className, onSave, onDone }: { name: string; label: string; max: number; className?: string; onSave: (name: string) => void; onDone: () => void }) {
  const [from] = useState(() => document.activeElement as HTMLElement | null);
  return (
    <input
      className={className}
      autoFocus
      defaultValue={name}
      aria-label={label}
      maxLength={max}
      spellCheck={false}
      onFocus={(e) => e.target.select()}
      onBlur={(e) => {
        const v = e.target.value.trim();
        if (v && v !== name) onSave(v);
        onDone();
      }}
      onKeyDown={(e) => {
        if (composing(e.nativeEvent) || (e.key !== "Enter" && e.key !== "Escape")) return;
        // 不拦住的话，这一下回车还会落到刚拿回焦点的按钮上，又把菜单打开
        e.preventDefault();
        e.stopPropagation();
        if (e.key === "Escape") e.currentTarget.value = name;
        e.currentTarget.blur();
        from?.focus();
      }}
    />
  );
}
