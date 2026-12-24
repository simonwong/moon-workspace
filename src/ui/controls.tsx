import { useEffect, useLayoutEffect, useRef, useState, type ButtonHTMLAttributes, type ComponentType, type CSSProperties, type ReactNode, type Ref } from "react";
import { Check, ChevronsUpDown, type LucideIcon } from "lucide-react";
import { EASE, isInstant } from "./motion";

interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  ref?: Ref<HTMLButtonElement>;
  tone?: "primary" | "secondary" | "ghost";
  /** 字会换的，写上最长的那个：宽度按它留，换的时候旁边不动 */
  widest?: string;
  /** 按哪个数字等于点它 */
  digit?: number;
}

export function Button({ tone = "secondary", widest, digit, title, children, ...rest }: ButtonProps) {
  const says = [title, digit && `按 ${digit}`].filter(Boolean).join("，");
  return <button type="button" className="btn" data-tone={tone} data-digit={digit} aria-keyshortcuts={digit?.toString()} title={says || undefined} {...rest}>{widest ? <span className="widest" data-widest={widest}>{children}</span> : children}</button>;
}

interface IconButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  label: string;
  icon: LucideIcon;
}

export function IconButton({ label, icon: Icon, ...rest }: IconButtonProps) {
  return (
    <button type="button" className="icon-btn" aria-label={label} title={label} {...rest}>
      <Icon size={16} />
    </button>
  );
}

export interface MenuItem {
  label: string;
  icon?: ComponentType<{ size?: number }>;
  /** 菜单开着时，按这个数字等于选它 */
  digit?: number;
  risk?: boolean;
  /** 几选一时，现在选的是不是它 */
  on?: boolean;
  onSelect: () => void;
}

const ITEM = "[role^=menuitem]";
/** 与 app.css 里菜单的一行、最高、宽、顶栏同值 */
const ROW = 32;
const TALLEST = 320;
const WIDE = 192;
const BAR = 56;
const EDGE = 8;

/** 往哪边长、最多多高：原来那边放不下，就去宽敞的一边，再放不下就在里面滚 */
function roomFor(anchor: HTMLElement, rows: number, up: boolean): { up: boolean; most: number; left: boolean } {
  const a = anchor.getBoundingClientRect();
  const above = a.bottom - BAR - EDGE;
  const below = innerHeight - a.top - EDGE;
  const need = Math.min(rows * ROW + EDGE, TALLEST);
  const flip = need > (up ? above : below) && (up ? below > above : above > below);
  const to = flip ? !up : up;
  return { up: to, most: Math.min(TALLEST, Math.max(to ? above : below, ROW * 2)), left: a.left + WIDE + EDGE > innerWidth };
}
const GROW_MS = 220;
const SHRINK_MS = 140;

interface Box { width: string; height: string; borderRadius: string }

/** 从按钮那一块长成整张菜单，或者缩回去。放到一半又点，就从 now 那样接着走 */
function morph(anchor: HTMLElement, menu: HTMLElement, back: boolean, now: Box | null): Animation {
  const a = anchor.getBoundingClientRect();
  const m = menu.getBoundingClientRect();
  const out = menu.dataset.up ? m.bottom - a.bottom : a.top - m.top;
  const height = a.height + out * 2;
  const radius = Math.min(parseFloat(getComputedStyle(anchor.querySelector("button")!).borderRadius) + out, height / 2);
  const small = { width: `${a.width + out * 2}px`, height: `${height}px`, borderRadius: `${radius}px` };
  const full = { width: `${m.width}px`, height: `${m.height}px`, borderRadius: getComputedStyle(menu).borderRadius };
  return menu.animate([{ ...(now ?? (back ? full : small)) }, back ? small : full], { duration: back ? SHRINK_MS : GROW_MS, easing: EASE, fill: back ? "forwards" : "none" });
}

export function Menu({
  items,
  up: wanted = false,
  children,
}: {
  items: MenuItem[];
  up?: boolean;
  children: (toggle: () => void, open: boolean) => ReactNode;
}) {
  const [phase, setPhase] = useState<"closed" | "open" | "closing">("closed");
  const root = useRef<HTMLDivElement>(null);
  const menu = useRef<HTMLDivElement>(null);
  const [{ up, most, left }, setRoom] = useState({ up: wanted, most: TALLEST, left: false });
  const open = phase === "open";
  const shut = () => setPhase(isInstant() ? "closed" : "closing");
  const midway = useRef<Box | null>(null);

  useLayoutEffect(() => {
    const now = midway.current;
    midway.current = null;
    if (phase === "closed" || isInstant()) return;
    const el = menu.current!;
    const a = morph(root.current!, el, phase === "closing", now);
    if (phase === "closing") a.onfinish = () => setPhase("closed");
    return () => {
      if (a.playState === "running" && el.isConnected) {
        const { width, height, borderRadius } = getComputedStyle(el);
        midway.current = { width, height, borderRadius };
      }
      a.cancel();
    };
  }, [phase]);

  useEffect(() => {
    if (!open) return;
    const first = menu.current?.querySelector<HTMLElement>("[aria-checked=true]") ?? menu.current?.querySelector<HTMLElement>(ITEM);
    first?.focus({ preventScroll: true });
    const away = (e: PointerEvent) => {
      if (!root.current?.contains(e.target as Node)) shut();
    };
    document.addEventListener("pointerdown", away);
    return () => document.removeEventListener("pointerdown", away);
  }, [open]);

  const close = () => {
    shut();
    root.current?.querySelector<HTMLElement>("button")?.focus();
  };

  const onKeyDown = (e: React.KeyboardEvent) => {
    if (!open) return;
    if (e.key === "Escape") {
      e.stopPropagation();
      close();
      return;
    }
    // 先把焦点还给按钮，再由 Tab 自己走到下一个
    if (e.key === "Tab") return close();
    const hit = !e.metaKey && !e.ctrlKey && !e.altKey && menu.current?.querySelector<HTMLElement>(`[data-pick="${CSS.escape(e.key)}"]`);
    if (hit) {
      e.preventDefault();
      return hit.click();
    }
    const all = [...(menu.current?.querySelectorAll<HTMLElement>(ITEM) ?? [])];
    const i = all.indexOf(document.activeElement as HTMLElement);
    const to = { ArrowDown: (i + 1) % all.length, ArrowUp: (i - 1 + all.length) % all.length, Home: 0, End: all.length - 1 }[e.key];
    if (to === undefined) return;
    e.preventDefault();
    all[to]?.focus();
  };

  return (
    <div className="menu-anchor" ref={root} data-open={open || undefined} onKeyDown={onKeyDown}>
      {children(() => {
        if (open) return shut();
        setRoom(roomFor(root.current!, items.length, wanted));
        setPhase("open");
      }, open)}
      {phase !== "closed" && (
        <div className="menu" ref={menu} role="menu" data-up={up || undefined} data-left={left || undefined} data-closing={phase === "closing" || undefined} inert={phase === "closing"}>
          <div className="menu-list" role="none" style={{ maxHeight: most }}>
            {items.map(({ label, icon: Icon, digit, risk, on, onSelect }, i) => (
              <button
                key={`${i} ${label}`}
                type="button"
                role={on === undefined ? "menuitem" : "menuitemradio"}
                aria-checked={on}
                aria-keyshortcuts={digit?.toString()}
                data-pick={digit}
                data-risk={risk}
                style={{ "--i": up ? items.length - 1 - i : i } as CSSProperties}
                onClick={(e) => {
                  // 菜单盖在按钮上，连点两下的第二下不算选
                  if (e.detail > 1) return;
                  // 用键盘选的，焦点还给按钮；用鼠标点的不还，免得留一圈焦点框
                  if (e.detail === 0) close();
                  else shut();
                  onSelect();
                }}
              >
                {Icon && <Icon size={16} />}
                <span title={label}>{label}</span>
                {on && <Check size={16} />}
                {digit !== undefined && <kbd>{digit}</kbd>}
              </button>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}

/** 几选一，选项多或不常改时用；两三个常用的用 Segmented */
export function Select<T extends string | number>({ label, named, shown, items, value, up, placeholder = "", digits, hot, onPick }: {
  label: string;
  /** 旁边没有别的字说明它是什么时，把 label 也写出来 */
  named?: boolean;
  /** 按钮上写别的，不写选中那项的名字 */
  shown?: string;
  items: readonly (readonly [value: T, name: string, icon?: MenuItem["icon"]])[];
  value: T;
  up?: boolean;
  /** 还没选时写什么 */
  placeholder?: string;
  /** 各行从几开始编号，开着时按数字直接选 */
  digits?: number;
  /** 不在打字时，按哪个字母打开它 */
  hot?: string;
  onPick: (value: T) => void;
}) {
  const [, name = placeholder, Icon] = items.find(([v]) => v === value) ?? [];
  return (
    <Menu up={up} items={items.map(([v, text, icon], i) => ({ label: text, icon, digit: digits === undefined ? undefined : digits + i, on: v === value, onSelect: () => v !== value && onPick(v) }))}>
      {(toggle, open) => (
        <button type="button" className="select" aria-label={`${label}：${name}`} data-key={hot} aria-keyshortcuts={hot?.toUpperCase()} aria-haspopup="menu" aria-expanded={open} onClick={toggle}>
          {named && <small>{label}</small>}
          {Icon && <Icon size={16} />}
          <span title={hot ? `按 ${hot.toUpperCase()}` : name}>{shown ?? name}</span>
          <ChevronsUpDown size={14} />
        </button>
      )}
    </Menu>
  );
}
