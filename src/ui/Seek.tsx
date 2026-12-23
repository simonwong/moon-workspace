import { Search } from "lucide-react";
import { useEffect, useLayoutEffect, useRef } from "react";
import { IconButton } from "./controls";
import { composing } from "./keys";

const WIDE = 240;
const NARROW = 160;

interface Props {
  open: boolean;
  query: string;
  onOpen: () => void;
  onQuery: (q: string) => void;
  onClose: () => void;
}

/** 顶栏的放大镜，点开自己变宽成输入框。没写字就点到别处，收回去 */
export function Seek({ open, query, onOpen, onQuery, onClose }: Props) {
  const root = useRef<HTMLDivElement>(null);
  const input = useRef<HTMLInputElement>(null);
  /** 用键盘收起的，焦点还给放大镜 */
  const close = () => {
    onClose();
    root.current?.querySelector("button")?.focus();
  };

  // 窗口窄时别压到中间的空间切换
  useLayoutEffect(() => {
    if (!open) return;
    const el = root.current!;
    const place = () => {
      const middle = el.closest(".bar")!.querySelector(".segmented")!.getBoundingClientRect().right;
      const room = el.getBoundingClientRect().right - middle - 24;
      el.style.setProperty("--seek", `${Math.max(NARROW, Math.min(WIDE, room))}px`);
    };
    place();
    window.addEventListener("resize", place);
    return () => window.removeEventListener("resize", place);
  }, [open]);

  useEffect(() => {
    if (open) input.current?.focus({ preventScroll: true });
  }, [open]);

  return (
    <div className="seek" ref={root} data-open={open} role="search">
      <IconButton
        label={open ? "搜索" : "搜索 ⌘F"}
        icon={Search}
        tabIndex={open ? -1 : 0}
        aria-expanded={open}
        // 开着的时候点放大镜，光标不离开输入框
        onMouseDown={(e) => open && e.preventDefault()}
        onClick={() => !open && onOpen()}
      />
      <input
        ref={input}
        type="text"
        value={query}
        placeholder="项目、任务或原话"
        aria-label="搜索项目、任务或原话"
        inert={!open}
        spellCheck={false}
        onChange={(e) => onQuery(e.target.value)}
        onBlur={() => !query.trim() && onClose()}
        onKeyDown={(e) => {
          if (e.key !== "Escape" || composing(e.nativeEvent)) return;
          e.stopPropagation();
          close();
        }}
      />
    </div>
  );
}
