import { useLayoutEffect, useRef } from "react";
import { isInstant, loop, spring } from "./motion";

/** 最快时拉长多少。拉长多少就薄多少，看着像同一团东西 */
const STRETCH = 0.16;
const FAST = 400;

/** 哪边还有没露出来的，哪边就淡出 */
const FADE = 28;
function edges(el: HTMLElement) {
  el.toggleAttribute("data-more-left", el.scrollLeft > 1);
  el.toggleAttribute("data-more-right", el.scrollLeft + el.clientWidth < el.scrollWidth - 1);
}

/** 几选一，立即生效。选中的底块带着弹性滑过去；字重不变，切换时两边不会被挤动 */
export function Segmented<T extends string>({ label, items, value, onPick, nav = false }: {
  label: string;
  /** busy 是那边正忙着，名字右上角有个点 */
  items: { id: T; name: string; busy?: boolean }[];
  value: T;
  onPick: (id: T) => void;
  /** 换的是页面，不是选项 */
  nav?: boolean;
}) {
  const root = useRef<HTMLDivElement>(null);
  const thumb = useRef<HTMLSpanElement>(null);
  const slide = useRef<ReturnType<typeof slider> | null>(null);

  useLayoutEffect(() => {
    slide.current = slider(thumb.current!);
    return () => {
      slide.current?.stop();
      slide.current = null;
    };
  }, []);

  useLayoutEffect(() => {
    const el = root.current!;
    const place = () => {
      const on = el.querySelector<HTMLElement>("[data-on]");
      if (on) slide.current?.to(on.offsetLeft, on.offsetWidth);
      edges(el);
    };
    place();
    const resize = new ResizeObserver(place);
    for (const b of el.querySelectorAll("button")) resize.observe(b);
    return () => resize.disconnect();
  });

  // 放不下时，选中的那个要看得到
  useLayoutEffect(() => {
    const el = root.current!;
    const on = el.querySelector<HTMLElement>("[data-on]");
    if (!on || el.scrollWidth <= el.clientWidth) return;
    const [left, right] = [on.offsetLeft - FADE, on.offsetLeft + on.offsetWidth + FADE - el.clientWidth];
    if (el.scrollLeft > left) el.scrollLeft = left;
    else if (el.scrollLeft < right) el.scrollLeft = right;
    edges(el);
  }, [value]);

  return (
    <div ref={root} className="segmented" onScroll={(e) => edges(e.currentTarget)} role={nav ? "navigation" : "group"} aria-label={label}>
      <span className="thumb" ref={thumb} aria-hidden="true" />
      {items.map((x) => {
        const on = x.id === value;
        return (
          <button
            key={x.id}
            type="button"
            data-on={on || undefined}
            aria-current={nav && on ? "page" : undefined}
            aria-pressed={nav ? undefined : on}
            onClick={() => onPick(x.id)}
          >
            {x.name}
            {x.busy && <i title="正在忙" />}
          </button>
        );
      })}
    </div>
  );
}

function slider(el: HTMLElement) {
  let [x, vx, toX, w, vw, toW] = [0, 0, 0, 0, 0, 0];
  let placed = false;
  const draw = () => {
    const s = 1 + Math.min(Math.abs(vx) / FAST, 1) * STRETCH;
    el.style.width = `${w}px`;
    el.style.transform = `translateX(${x}px) scale(${s}, ${1 / s})`;
  };
  const run = loop((dt) => {
    [x, vx] = spring(x, vx, toX, 190, 24, dt);
    [w, vw] = spring(w, vw, toW, 190, 24, dt);
    const busy = Math.abs(toX - x) + Math.abs(toW - w) > 0.1 || Math.abs(vx) + Math.abs(vw) > 4;
    if (!busy) [x, vx, w, vw] = [toX, 0, toW, 0];
    draw();
    return busy;
  });
  return {
    to(left: number, width: number) {
      if (left === toX && width === toW) return;
      [toX, toW] = [left, width];
      // 第一次出现时直接就位，之后才滑
      if (!placed || isInstant()) {
        placed = true;
        run.stop();
        [x, vx, w, vw] = [toX, 0, toW, 0];
        draw();
      } else run.wake();
    },
    stop: run.stop,
  };
}
