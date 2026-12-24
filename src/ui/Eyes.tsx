import { useEffect, useRef } from "react";
import { isStill, redrawn, spring } from "./motion";

/**
 * 对话入口：一双点阵的眼睛，和 DotField 同一种点（4px 一格、3px 一点）。
 * 平时半睁着不动；指针靠近就睁开看过来；左边说着一句时，睁开看着那句；换状态就是眨一次眼。画面不变就不画。
 */
export type Mood = "rest" | "think" | "write" | "work" | "ask" | "news" | "failed" | "dream" | "off" | "open";
/** alert 不是状态，是平时有人靠近，或者旁边正说着一句 */
type Pose = Mood | "alert";
type Point = { x: number; y: number };
type Cell = readonly [x: number, y: number, size: number, tone: Tone];
type Tone = keyof typeof INKS;

const INKS = { halo: "--dot-halo", core: "--dot-core", accent: "--accent", mute: "--fg-tertiary" };
const COLS = 16;
const ROWS = 11;
const PITCH = 4;
const DOT = 3;
const WIDTH = COLS * PITCH;
const HEIGHT = ROWS * PITCH;

/** 眼睛每行多宽 */
const EYE = [3, 5, 7, 7, 7, 5, 3];
const WIDE = [3, 5, 7, 7, 7, 7, 7, 5, 3];
/** 两只眼睛各从哪一列开始 */
const LEFT = [0, 9];
/** 眨眼时合在哪一行 */
const LID = 7;
/** 一次眨眼：合上、停一下、睁开 */
const DOWN = 80;
const HOLD = 40;
const UP = 130;
/** 平时和靠近之间只抬眼皮，不眨 */
const LIFT = 200;
/** 忙着的状态，画面多久变一次 */
const THINK = 640;
const WRITE = 120;
const WORK = 110;
const SORT = 520;
/** 梦里三行长短不一的，一步步排成最长的在上面，停两拍再来 */
const SORTS = [[4, 6, 10], [4, 10, 6], [10, 4, 6], [10, 6, 4], [10, 6, 4], [10, 6, 4]] as const;
/** 正在写的那行字，0 是空格 */
const LINE = "11110111111011110111011111011110";
/** 转圈的外圈，从正上方起顺时针 */
const RING = [[3, 0], [4, 0], [5, 1], [6, 2], [6, 3], [6, 4], [5, 5], [4, 6], [3, 6], [2, 6], [1, 5], [0, 4], [0, 3], [0, 2], [1, 1], [2, 0]] as const;
/** 眼睛弯成记号的：从哪一行起，每行怎么画 */
const GLYPHS = {
  news: { top: 5, rows: ["..###..", ".##.##.", "##...##"], tone: "core" },
  failed: { top: 4, rows: ["#...#", ".#.#.", "..#..", ".#.#.", "#...#"], tone: "core" },
  dream: { top: 8, rows: ["#.....#", ".#####."], tone: "core" },
  off: { top: 7, rows: ["#.....#", ".#####."], tone: "mute" },
  open: { top: 5, rows: ["#.....#", ".#...#.", "..#.#..", "...#..."], tone: "core" },
} satisfies Record<string, { top: number; rows: string[]; tone: Tone }>;

/** 指针进到多近才看，走多远才不看 */
const NEAR = 96;
const AWAY = 128;

const clamp = (v: number, a: number, b: number) => Math.min(b, Math.max(a, v));
const ease = (t: number) => 1 - (1 - clamp(t, 0, 1)) ** 3;
const calm = (p: Pose): p is "rest" | "alert" => p === "rest" || p === "alert";

interface Frame {
  cells: Cell[];
  /** 多少毫秒后画面才会变。Infinity 就是不用再画 */
  next: number;
}

/** 停在一个状态里的样子。t 是在这个状态里多久了；look 是视线，单位是格；wake 是眼皮抬到哪，0 半睁，1 全睁 */
function pose(p: Pose, look: Point, t: number, wake = p === "alert" ? 1 : 0): Frame {
  const cells: Cell[] = [];
  let next = Infinity;
  const put = (x: number, y: number, size: number, tone: Tone) => {
    if (size > 0.02 && y >= 0 && y < ROWS) cells.push([x, y, size, tone]);
  };
  /** lid 是眼皮盖到哪一行，px、py 是瞳孔离正中多远 */
  const eyes = (rows: number[], top: number, lid: number, px: number, py: number, white: Tone) => {
    const mid = (rows.length - 1) / 2;
    for (const left of LEFT) {
      rows.forEach((w, r) => {
        const y = top + r;
        const open = clamp(y + 1 - lid, 0, 1);
        for (let c = (7 - w) / 2; c < (7 + w) / 2; c++) {
          const on = clamp(2 - Math.abs(c - 3 - px), 0, 1) * clamp(2 - Math.abs(r - mid - py), 0, 1);
          if (on < 1) put(left + c, y, open, white);
          put(left + c, y, open * on, "core");
        }
      });
    }
  };
  switch (p) {
    case "rest": case "alert":
      eyes(EYE, 2, 5 - 3 * wake, look.x * wake, 1 - wake + look.y * wake, "halo");
      break;
    case "think": {
      // 抬眼看着头顶轮流亮的三个点
      const at = [0, 1, 2, 1][Math.floor(t / THINK) % 4]!;
      next = THINK - (t % THINK);
      for (let i = 0; i < 3; i++) for (const [x, y] of [[0, 0], [1, 0], [0, 1], [1, 1]] as const) put(3 + i * 4 + x, y, 1, i === at ? "core" : "halo");
      eyes(EYE, 4, 0, at - 1, -2, "halo");
      break;
    }
    case "write": {
      // 垂眼看着正在写的那一行，写满了往上推
      const n = Math.floor(t / WRITE);
      const at = n % COLS;
      const row = Math.floor(n / COLS);
      next = WRITE - (t % WRITE);
      const ink = (r: number, x: number) => LINE[(r * COLS + x) % LINE.length] === "1";
      for (let x = 0; x < COLS; x++) {
        if (ink(row + 1, x)) put(x, 8, 1, "halo");
        if (x <= at && ink(row, x)) put(x, 10, 1, "core");
      }
      eyes(EYE, 0, 3, at < 5 ? -1 : at > 10 ? 1 : 0, 1, "halo");
      break;
    }
    case "work": {
      // 盯住不动，外圈在转
      const n = Math.floor(t / WORK) % RING.length;
      next = WORK - (t % WORK);
      for (const left of LEFT) {
        RING.forEach(([x, y], i) => put(left + x, 2 + y, 1, (i - n + RING.length) % RING.length < 9 ? "core" : "halo"));
        for (let i = 0; i < 9; i++) put(left + 2 + (i % 3), 4 + Math.floor(i / 3), 1, "core");
      }
      break;
    }
    case "ask":
      // 睁到最大，整只变蓝，看着你
      eyes(WIDE, 1, 0, look.x / 2, look.y / 2, "accent");
      break;
    default: {
      const { top, rows, tone } = GLYPHS[p];
      for (const left of LEFT) rows.forEach((line, r) => [...line].forEach((c, i) => c === "#" && put(left + (7 - line.length) / 2 + i, top + r, 1, tone)));
      if (p === "dream") {
        // 闭着眼，头顶上在排先后
        SORTS[Math.floor(t / SORT) % SORTS.length]!.forEach((w, r) => { for (let x = 0; x < w; x++) put(3 + x, r * 2, 1, w === 10 ? "core" : "halo"); });
        next = SORT - (t % SORT);
      }
      if (p === "news") for (const [x, y] of [[14, 1], [15, 1], [14, 2], [15, 2]] as const) put(x, y, 1, "accent");
    }
  }
  return { cells, next };
}

/** 从 from 换到 to 已经过了 since 毫秒。was 是换的时候 from 播到哪了 */
function blink(from: Pose, to: Pose, since: number, was: number, look: Point): Frame {
  if (calm(from) && calm(to) && since < LIFT) {
    const k = ease(since / LIFT);
    return { ...pose(to, look, 0, to === "alert" ? k : 1 - k), next: 0 };
  }
  if (from === to || since >= DOWN + HOLD + UP) return pose(to, look, since);
  // 合上时还是原来的样子，睁开已经是新的
  const before = since < DOWN;
  const shut = clamp(before ? since / DOWN : 1 - ease((since - DOWN - HOLD) / UP), 0, 1);
  const lid = LID * shut;
  const cells = pose(before ? from : to, look, before ? was : 0).cells
    .filter(([, y]) => shut < 1 && y + 1 > lid)
    .map(([x, y, s, c]): Cell => [x, y, s * clamp(y + 1 - lid, 0, 1), c]);
  if (shut > 0.6) for (const left of LEFT) for (let i = 0; i < 7; i++) cells.push([left + i, Math.round(lid), 1, to === "ask" ? "accent" : "core"]);
  return { cells, next: 0 };
}

function paint(canvas: HTMLCanvasElement, cells: Cell[]) {
  const dpr = window.devicePixelRatio || 1;
  if (canvas.width !== WIDTH * dpr) {
    canvas.width = WIDTH * dpr;
    canvas.height = HEIGHT * dpr;
  }
  const ctx = canvas.getContext("2d")!;
  const css = getComputedStyle(canvas);
  const ink = Object.fromEntries(Object.entries(INKS).map(([tone, name]) => [tone, css.getPropertyValue(name)])) as Record<Tone, string>;
  const snap = (v: number) => Math.round(v * dpr) / dpr;
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  ctx.clearRect(0, 0, WIDTH, HEIGHT);
  for (const [x, y, size, tone] of cells) {
    const d = snap(DOT * size);
    const pad = (DOT - d) / 2;
    ctx.fillStyle = ink[tone];
    ctx.fillRect(snap(x * PITCH + pad), snap(y * PITCH + pad), d, d);
  }
}

/** 放在按钮里。指针和键盘焦点都从那个按钮上看 */
export function Eyes({ mood, telling = false }: { mood: Mood; telling?: boolean }) {
  const canvas = useRef<HTMLCanvasElement>(null);
  const set = useRef<(m: Mood, telling: boolean) => void>(undefined);

  useEffect(() => {
    const el = canvas.current!;
    const button = el.parentElement!;
    const theme = new MutationObserver(() => wake());
    let base: Mood = "rest";
    let near = false;
    let tell = false;
    let focus = false;
    let from: Pose = "rest";
    let to: Pose = "rest";
    let at = -1e9;
    let was = 0;
    const look = { x: 0, y: 0 };
    const v = { x: 0, y: 0 };
    let aim = { x: 0, y: 0 };
    let frame = 0;
    let timer = 0;
    let last = 0;

    const draw = () => {
      frame = 0;
      // rAF 给的时间比定时器早一点，用它会多画一次
      const now = performance.now();
      if (document.hidden) {
        last = 0;
        return;
      }
      const still = isStill();
      let moving = false;
      if (still) {
        look.x = look.y = 0;
        from = to;
      } else {
        const dt = last ? Math.min((now - last) / 1000, 0.05) : 1 / 60;
        for (const a of ["x", "y"] as const) {
          if (Math.abs(aim[a] - look[a]) < 0.02 && Math.abs(v[a]) < 0.2) {
            look[a] = aim[a];
            v[a] = 0;
            continue;
          }
          [look[a], v[a]] = spring(look[a], v[a], aim[a], 320, 34, dt);
          moving = true;
        }
      }
      const f = still ? { ...pose(to, look, 0), next: Infinity } : blink(from, to, Math.max(0, now - at), was, look);
      paint(el, f.cells);
      if (moving || f.next === 0) {
        last = now;
        frame = requestAnimationFrame(draw);
      } else {
        last = 0;
        if (f.next < Infinity) timer = window.setTimeout(wake, f.next + 1);
      }
    };
    const wake = () => {
      clearTimeout(timer);
      frame ||= requestAnimationFrame(draw);
    };
    const go = () => {
      const want: Pose = base === "rest" && (near || focus || tell) ? "alert" : base;
      if (want === to) return;
      const now = performance.now();
      const gone = now - at;
      if (from !== to && calm(from) && calm(to) && calm(want) && gone < LIFT) {
        // 眼皮抬到一半又放下，从当时的位置接着走
        at = now - LIFT * (1 - Math.cbrt(ease(gone / LIFT)));
      } else if (from !== to && gone < DOWN && want !== from) {
        // 正在合眼，睁开时直接是最新的
        to = want;
        return wake();
      } else {
        was = gone;
        at = now;
      }
      from = to;
      to = want;
      wake();
    };
    const turn = (x: number, y: number) => {
      if (x === aim.x && y === aim.y) return;
      aim = { x, y };
      wake();
    };
    const point = (e: PointerEvent | null) => {
      const b = button.getBoundingClientRect();
      const gap = e ? Math.hypot(Math.max(b.left - e.clientX, 0, e.clientX - b.right), Math.max(b.top - e.clientY, 0, e.clientY - b.bottom)) : Infinity;
      near = gap < (near ? AWAY : NEAR);
      // 忙着的时候不理指针；平时和等你点头时才看过来
      if (e && near && (base === "rest" || base === "ask")) {
        const dx = e.clientX - b.left - b.width / 2;
        const dy = e.clientY - b.top - b.height / 2;
        // 视线停在整格上，指针小幅移动时不用重画；横竖合计两格，瞳孔不会被眼眶切掉
        const far = Math.hypot(dx, dy) < 12 ? 0 : 2 / (Math.abs(dx) + Math.abs(dy));
        const x = Math.round(dx * far);
        turn(x, Math.sign(dy) * Math.min(2 - Math.abs(x), Math.round(Math.abs(dy * far))));
      } else rest();
      go();
    };
    /** 没人靠近时看哪：说着一句就看着它，不然看正前方 */
    const rest = () => turn(tell && base === "rest" ? -2 : 0, 0);
    const away = () => point(null);
    const onFocus = () => {
      focus = button.matches(":focus-visible");
      go();
    };
    const onBlur = () => {
      focus = false;
      go();
    };
    set.current = (m, t) => {
      base = m;
      tell = t;
      if (!near || (m !== "rest" && m !== "ask")) rest();
      go();
    };
    window.addEventListener("pointermove", point, { passive: true });
    document.documentElement.addEventListener("pointerleave", away);
    const fresh = redrawn(() => {
      el.width = 0;
      wake();
    });
    button.addEventListener("focus", onFocus);
    button.addEventListener("blur", onBlur);
    theme.observe(document.documentElement, { attributeFilter: ["data-theme"] });
    wake();
    return () => {
      cancelAnimationFrame(frame);
      clearTimeout(timer);
      window.removeEventListener("pointermove", point);
      document.documentElement.removeEventListener("pointerleave", away);
      fresh();
      button.removeEventListener("focus", onFocus);
      button.removeEventListener("blur", onBlur);
      theme.disconnect();
    };
  }, []);
  useEffect(() => set.current?.(mood, telling), [mood, telling]);

  return <canvas ref={canvas} style={{ width: WIDTH, height: HEIGHT }} aria-hidden="true" />;
}
