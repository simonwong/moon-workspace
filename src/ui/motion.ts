import { type RefObject, useLayoutEffect, useRef } from "react";
import { flushSync } from "react-dom";

/** 与 tokens.css 的 --move、--ease-out 同值 */
export const MOVE_MS = 260;
export const EASE = "cubic-bezier(0.22, 1, 0.36, 1)";
const SHIFT = 16;

/** 系统开了“减弱动态效果” */
export const isStill = () => window.matchMedia("(prefers-reduced-motion: reduce)").matches;

/** 眼前这一下是键盘按出来的 */
let keyed = false;
/** 该不该直接到位：键盘按出来的变化一天几百次，等动画只会显得慢 */
export const isInstant = () => keyed || isStill();

/** 键盘引出的变化，还没画出来就先放完 */
function settle() {
  keyed = false;
  finish(document.getAnimations());
}

/** 刚冒出来的直接放完。已经在放的不动，一直循环的也不动 */
export function finish(all: Animation[]) {
  for (const a of all) if (Number(a.currentTime ?? 0) < 1 && a.effect?.getComputedTiming().endTime !== Infinity) a.finish();
}

function onKey(e: KeyboardEvent) {
  // 在输入框里打字、回车说一句，不算命令：气泡和面板照常长出来
  const typing = e.target instanceof HTMLElement && e.target.matches("input, textarea");
  if (typing && !e.metaKey && !e.ctrlKey && e.key !== "Escape") return;
  // 按钮上的空格，松开才算按下
  if (e.type === "keyup" && e.key !== " ") return;
  keyed = true;
  requestAnimationFrame(settle);
}
window.addEventListener("keydown", onKey, true);
window.addEventListener("keyup", onKey, true);

/** 菜单栏和它的快捷键不经过页面的键盘事件，在这里做，一样直接到位 */
export function atOnce(change: () => void) {
  keyed = true;
  flushSync(change);
  settle();
}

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

/**
 * 系统会收回放在后台的画布，睡眠醒来、显卡进程重启以后也会空着，而且不告诉页面。
 * 所以窗口回到眼前、和每过一分钟，都重画一遍。返回的函数用来停下。
 */
export function redrawn(draw: () => void): () => void {
  const again = () => void (document.hidden || draw());
  const timer = setInterval(again, 60_000);
  window.addEventListener("focus", again);
  document.addEventListener("visibilitychange", again);
  return () => {
    clearInterval(timer);
    window.removeEventListener("focus", again);
    document.removeEventListener("visibilitychange", again);
  };
}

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
    if (from === at || !root.current || keyed) return;
    const start: Keyframe = isStill() ? { opacity: 0 } : { opacity: 0, transform: `translateX(${Math.sign(at - from) * SHIFT}px)` };
    for (const el of root.current.querySelectorAll("[data-clear] > *, .plan-foot > *")) el.animate([start, {}], { duration: MOVE_MS, easing: EASE });
  }, [at]);
}
