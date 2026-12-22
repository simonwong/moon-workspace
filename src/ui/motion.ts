import { type RefObject, useLayoutEffect, useRef } from "react";

/** 与 tokens.css 的 --move、--ease-out 同值 */
export const MOVE_MS = 320;
export const EASE = "cubic-bezier(0.22, 1, 0.36, 1)";
const SHIFT = 16;

export const isStill = () => window.matchMedia("(prefers-reduced-motion: reduce)").matches;

/**
 * 一步弹簧，按秒算，掉帧不改变手感。返回新的位置和速度。
 * 阻尼比 = damping / (2 * sqrt(stiffness))：1 不过头，0.8 略过一点就停。
 */
export function spring(at: number, v: number, to: number, stiffness: number, damping: number, dt: number): [at: number, v: number] {
  // 拆成小步，慢的那几帧也不会算飞
  for (let left = dt; left > 0; left -= STEP) {
    const h = Math.min(STEP, left);
    v += ((to - at) * stiffness - v * damping) * h;
    at += v * h;
  }
  return [at, v];
}
const STEP = 1 / 240;

/** 每帧跑一次 step，返回 false 就停；停着的时候再叫才重新开始，平时不占电 */
export function loop(step: (dt: number, now: number) => boolean) {
  let frame = 0;
  let last = 0;
  const tick = (now: number) => {
    const dt = last ? Math.min((now - last) / 1000, 0.05) : 1 / 60;
    last = now;
    frame = step(dt, now) ? requestAnimationFrame(tick) : 0;
  };
  return {
    wake() {
      if (frame) return;
      last = 0;
      frame = requestAnimationFrame(tick);
    },
    stop() {
      cancelAnimationFrame(frame);
      frame = 0;
    },
  };
}

/**
 * at 变了，里面的文字就顺着方向进来：往右切，从右边进。
 * 只动 [data-clear] 里面的东西，不动它本身，点阵量到的位置才不会偏。
 */
export function useSlideIn(root: RefObject<HTMLElement | null>, at: number) {
  const last = useRef(at);
  useLayoutEffect(() => {
    const from = last.current;
    last.current = at;
    if (from === at || !root.current) return;
    const still = isStill();
    const x = still ? 0 : Math.sign(at - from) * SHIFT;
    for (const el of root.current.querySelectorAll("[data-clear] > *, .plan-foot > *"))
      el.animate([{ opacity: 0, transform: `translateX(${x}px)` }, { opacity: 1, transform: "none" }], { duration: MOVE_MS, easing: EASE });
  }, [at]);
}
