import { useLayoutEffect, useRef } from "react";
import { MOVE_MS, isInstant, isStill, loop, redrawn, spring } from "./motion";

/**
 * 点阵画的圆。位置从页面上量：[data-orb] 的宽度一半是半径，data-density 是疏密，data-current 是最前面那件，
 * data-phase 是像月亮那样亮了几成，不写就是全亮，data-linked 的连成一串。圆外面什么都没有，只小小地用。
 *
 * 点阵会回应指针，两件事都很轻，停手就静下来：
 * - 大圆的受光面转向指针；
 * - 指针压到圆上，整个圆朝它偏一点，走了再弹回来。
 * 做完一件（pulse），最亮的那个圆呼吸一次。
 * 圆是一个整体：里面的点从不各走各的。收紧时点也不动，只是边上一圈变小、里面变密。
 */

const PITCH = 4;
const DOT = 3;

interface Hand {
  x: number;
  y: number;
}
interface Orb extends Hand {
  id: string;
  r: number;
  density: number;
  current: boolean;
  linked: boolean;
  phase: number;
}
interface Scene {
  w: number;
  h: number;
  orbs: Orb[];
  colors: [halo: string, core: string, accent: string];
  dark: boolean;
}

const bayer2 = (x: number, y: number) => (x / 2 + y * y * 0.75) % 1;
/** 每格要多密才点亮，8×8 一轮 */
export const BAYER = Array.from({ length: 64 }, (_, i) => {
  const x = i % 8;
  const y = i >> 3;
  return (
    bayer2(x >> 2, y >> 2) / 16 + bayer2(x >> 1, y >> 1) / 4 + bayer2(x, y)
  );
});

const clamp01 = (n: number) => Math.min(1, Math.max(0, n));
export const smooth = (a: number, b: number, v: number) => {
  const t = clamp01((v - a) / (b - a));
  return t * t * (3 - 2 * t);
};
/** 没有指针时光从左上来。大圆转向指针时最多斜到 LEAN */
const LIGHT = { x: -0.5025, y: -0.603 };
const LEAN = 0.78;

function segment(px: number, py: number, a: Hand, b: Hand): number {
  const bx = b.x - a.x;
  const by = b.y - a.y;
  const t = clamp01(((px - a.x) * bx + (py - a.y) * by) / (bx * bx + by * by || 1));
  return Math.hypot(px - a.x - bx * t, py - a.y - by * t);
}

function measure(root: HTMLElement): Scene {
  const base = root.getBoundingClientRect();
  // 月亮停进顶栏时整个缩小了，照没缩的大小画
  const scale = base.width / root.offsetWidth || 1;
  const css = getComputedStyle(root);
  const color = (name: string) => css.getPropertyValue(name).trim();
  const orbs = [...root.querySelectorAll<HTMLElement>("[data-orb]")]
    .map((el): Orb => {
      const b = el.getBoundingClientRect();
      return {
        id: el.dataset.orb ?? "",
        x: (b.left - base.left + b.width / 2) / scale,
        y: (b.top - base.top + b.height / 2) / scale,
        r: b.width / 2 / scale,
        density: Number(el.dataset.density),
        current: el.dataset.current === "true",
        linked: el.dataset.linked === "true",
        phase: Number(el.dataset.phase ?? 1),
      };
    })
    .filter((o) => o.r > 0);
  return {
    w: Math.round(base.width / scale),
    h: Math.round(base.height / scale),
    orbs,
    colors: [color("--dot-halo"), color("--dot-core"), color("--accent")],
    dark: css.colorScheme === "dark",
  };
}

/** 连线有多密 */
const LINE = 0.8;
/** 每个格子一份 */
interface Cells {
  n: number;
  x: Float32Array;
  y: Float32Array;
  gate: Float32Array;
  /** 靠着哪个圆（连线上的是 -1），离圆心多远 */
  orb: Int16Array;
  len: Float32Array;
}

/**
 * 圆面上一点有多密，圆越大明暗越明显。
 * 浅色下点比底暗，受光的地方疏；深色下点比底亮，反过来，背光的地方疏。
 */
function shade(o: Orb, qx: number, qy: number, light: { x: number; y: number }, dark: boolean): number {
  const nx = qx / o.r;
  const ny = qy / o.r;
  const nz = Math.sqrt(Math.max(0, 1 - nx * nx - ny * ny));
  const lz = Math.sqrt(Math.max(0, 1 - light.x * light.x - light.y * light.y));
  const lit = nx * light.x + ny * light.y + nz * lz;
  const thin = dark ? smooth(-0.8, 0.15, -lit) : smooth(0.35, 1, lit);
  return o.density * (1 - 0.66 * thin * smooth(30, 80, o.r));
}

/** 月亮斜着缺，像傍晚天上那样 */
const TILT = { x: Math.cos(0.35), y: Math.sin(0.35) };
/** 没亮的那面留一层淡淡的点，看得出还是个整圆 */
const DARK_SIDE = 0.12;
function isLit(o: Orb, qx: number, qy: number): boolean {
  if (o.phase >= 1) return true;
  if (o.phase <= 0) return false;
  const across = (qx * TILT.x + qy * TILT.y) / o.r;
  const along = (qy * TILT.x - qx * TILT.y) / o.r;
  return across > (1 - 2 * o.phase) * Math.sqrt(Math.max(0, 1 - along * along));
}

function raster(s: Scene): Cells {
  const cols = Math.ceil(s.w / PITCH);
  const max = cols * Math.ceil(s.h / PITCH);
  const x = new Float32Array(max);
  const y = new Float32Array(max);
  const gate = new Float32Array(max);
  const orb = new Int16Array(max);
  const far = new Float32Array(max);
  // 照眼睛看到的次序连：先从上到下，同一排的从左到右
  const chain = s.orbs.filter((o) => o.linked).sort((a, b) => (Math.abs(a.y - b.y) > 24 ? a.y - b.y : a.x - b.x));
  // 只连同一排的：竖着连会从字上穿过去
  const links = chain.flatMap((o, i): [Orb, Orb][] => (i && Math.abs(o.y - chain[i - 1]!.y) < 24 ? [[chain[i - 1]!, o]] : []));
  let n = 0;

  for (let cy = 0; cy * PITCH < s.h; cy++) {
    const py = (cy + 0.5) * PITCH;
    // 项目多时页面很长，一行只看够得着的圆
    const near = s.orbs.flatMap((o, i) => (Math.abs(py - o.y) <= o.r ? [{ o, i }] : []));
    if (!near.length && !links.length) continue;
    for (let cx = 0; cx * PITCH < s.w; cx++) {
      const px = (cx + 0.5) * PITCH;
      let on = -1;
      let dist = 0;
      for (const { o, i } of near) {
        const len = Math.hypot(px - o.x, py - o.y);
        if (len < o.r) [on, dist] = [i, len];
      }
      if (on < 0 && !links.some(([a, b]) => segment(px, py, a, b) < PITCH * 0.6)) continue;
      x[n] = px;
      y[n] = py;
      gate[n] = BAYER[(cy % 8) * 8 + (cx % 8)]! + 0.008;
      orb[n] = on;
      far[n] = dist;
      n++;
    }
  }
  return { n, x, y, gate, orb, len: far };
}

function paint(canvas: HTMLCanvasElement, s: Scene, c: Cells, bodies: Body[], light: { x: number; y: number }) {
  const dpr = window.devicePixelRatio || 1;
  const pw = Math.round(s.w * dpr);
  const ph = Math.round(s.h * dpr);
  if (canvas.width !== pw || canvas.height !== ph) {
    canvas.width = pw;
    canvas.height = ph;
  }
  const ctx = canvas.getContext("2d");
  if (!ctx) return;
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  ctx.clearRect(0, 0, s.w, s.h);
  const layers = [new Path2D(), new Path2D(), new Path2D()] as const;
  // 对齐到实际的像素，动着的点也是利落的方块
  const snap = (v: number) => Math.round(v * dpr) / dpr;
  for (let i = 0; i < c.n; i++) {
    const o = s.orbs[c.orb[i]!];
    const b = bodies[c.orb[i]!];
    const tight = b ? b.s : 0;
    let x = c.x[i]!;
    let y = c.y[i]!;
    let v = LINE;
    let half = DOT / 2;
    let layer = 0;
    if (o && b) {
      const lit = isLit(o, x - o.x, y - o.y);
      if (lit) layer = o.current ? 2 : 1;
      v = lit ? shade(o, x - o.x, y - o.y, light, s.dark) : DARK_SIDE * o.density;
      half *= clamp01(1 - (c.len[i]! - o.r * (1 - tight)) / PITCH);
      x += b.x;
      y += b.y;
    }
    if (v * (1 + PACK * tight) < c.gate[i]!) continue;
    const left = snap(x - PITCH / 2 + DOT / 2 - half);
    const top = snap(y - PITCH / 2 + DOT / 2 - half);
    layers[layer]!.rect(left, top, snap(half * 2), snap(half * 2));
  }
  layers.forEach((path, i) => {
    ctx.fillStyle = s.colors[i]!;
    ctx.fill(path);
  });
}

/** 圆此刻偏了多少（像素）、收紧了多少（半径的几分之几），各带速度 */
interface Body extends Hand {
  s: number;
  vx: number;
  vy: number;
  vs: number;
}
/** 指针压着：整个圆最多朝它偏几像素。离圆边 NEAR 远就没感觉了 */
const TUG = 2;
const NEAR = 24;
/** 做完一件往里收的初速，最紧时大约收 3.4% */
const BREATH = 0.85;
/** 偏和收共用的弹簧，略过一点就停 */
const PULL = 130;
const DRAG = 16;
/** 收紧 1%，点变密百分之几 */
const PACK = 13;
/** 往前走一小段时间。返回还有没有东西在动 */
function advance(s: Scene, bodies: Body[], dt: number, hand: Hand | null): boolean {
  let busy = false;
  s.orbs.forEach((o, i) => {
    const b = bodies[i]!;
    const qx = hand ? hand.x - o.x : 0;
    const qy = hand ? hand.y - o.y : 0;
    const len = Math.hypot(qx, qy);
    const pull = hand ? (TUG * (1 - smooth(o.r, o.r + NEAR, len))) / Math.max(len, o.r / 2) : 0;
    // 收紧的量是比例，乘上半径才和像素能比
    const to = { x: qx * pull, y: qy * pull, s: 0 };
    const off = Math.hypot(to.x - b.x, to.y - b.y) + Math.abs(b.s) * o.r;
    if (off + (Math.hypot(b.vx, b.vy) + Math.abs(b.vs) * o.r) / 10 < 0.1) {
      Object.assign(b, to, { vx: 0, vy: 0, vs: 0 });
      return;
    }
    [b.x, b.vx] = spring(b.x, b.vx, to.x, PULL, DRAG, dt);
    [b.y, b.vy] = spring(b.y, b.vy, to.y, PULL, DRAG, dt);
    [b.s, b.vs] = spring(b.s, b.vs, to.s, PULL, DRAG, dt);
    busy = true;
  });
  return busy;
}

/** 刚做完一件。换到哪一页就由哪一页的点阵接着放，没接住就算了 */
let pulsed = -Infinity;
export const pulse = () => void (pulsed = performance.now());

/**
 * 每个圆点从哪变到哪。先认同一个项目；认不出的，接着原来在那个位置的圆点变，
 * 所以换空间时圆点不会闪一下重画。剩下的旧圆点原地淡出。
 */
function pair(from: Orb[], to: Orb[]): [Orb, Orb][] {
  const left = new Set(from);
  const take = (same: (a: Orb) => boolean) => {
    const a = [...left].find(same);
    if (a) left.delete(a);
    return a;
  };
  const byId = to.map((o) => take((a) => a.id === o.id));
  const pairs = to.map((o, i): [Orb, Orb] => [
    byId[i] ?? take((a) => Math.hypot(a.x - o.x, a.y - o.y) < o.r) ?? { ...o, r: o.r * 0.6, density: 0 },
    o,
  ]);
  const gone = [...left].map((a): [Orb, Orb] => [a, { ...a, r: a.r * 0.6, density: 0, linked: false }]);
  return [...gone, ...pairs];
}

const mix = (a: number, b: number, t: number) => a + (b - a) * t;

export function DotField() {
  const ref = useRef<HTMLCanvasElement>(null);
  const field = useRef<ReturnType<typeof create> | null>(null);

  useLayoutEffect(() => field.current?.sync(true));

  useLayoutEffect(() => {
    const canvas = ref.current!;
    const root = canvas.parentElement!;
    const f = (field.current = create(canvas, root));
    f.sync(false);
    const rest = redrawn(f.redraw);
    const resize = new ResizeObserver(() => f.sync(false));
    resize.observe(root);
    const theme = new MutationObserver(() => f.sync(false));
    theme.observe(document.documentElement, { attributeFilter: ["data-theme"] });
    const move = (e: PointerEvent) => e.pointerType !== "touch" && f.point(e);
    const leave = () => f.point(null);
    root.addEventListener("pointermove", move, { passive: true });
    root.addEventListener("pointerleave", leave);
    return () => {
      rest();
      resize.disconnect();
      theme.disconnect();
      root.removeEventListener("pointermove", move);
      root.removeEventListener("pointerleave", leave);
      f.stop();
      field.current = null;
    };
  }, []);

  return <canvas ref={ref} className="dots" aria-hidden="true" />;
}

function create(canvas: HTMLCanvasElement, root: HTMLElement) {
  let scene: Scene | null = null;
  let cells: Cells | null = null;
  let bodies: Body[] = [];
  let target = "";
  let morph: { pairs: [Orb, Orb][]; to: Scene; at: number } | null = null;
  let hand: Hand | null = null;
  /** 放过的是哪一次 */
  let played = -Infinity;
  const light = { ...LIGHT, vx: 0, vy: 0 };

  const show = (s: Scene) => {
    scene = s;
    cells = raster(s);
    bodies = s.orbs.map(() => ({ x: 0, y: 0, s: 0, vx: 0, vy: 0, vs: 0 }));
    paint(canvas, s, cells, bodies, light);
  };
  /** 最亮的那个，没有就最大的 */
  const sun = (s: Scene) => s.orbs.find((o) => o.current) ?? [...s.orbs].sort((a, b) => b.r - a.r)[0];

  /** 受光面转向指针。小圆看不出明暗，不算 */
  const turn = (dt: number): boolean => {
    const o = scene && sun(scene);
    if (!o || o.r <= 30) return false;
    let to = LIGHT;
    if (hand) {
      const qx = hand.x - o.x;
      const qy = hand.y - o.y;
      const far = Math.max(Math.hypot(qx, qy), o.r * 2);
      to = { x: (qx / far) * LEAN, y: (qy / far) * LEAN };
    }
    if (Math.hypot(to.x - light.x, to.y - light.y) + Math.hypot(light.vx, light.vy) < 0.004) return false;
    [light.x, light.vx] = spring(light.x, light.vx, to.x, 60, 12, dt);
    [light.y, light.vy] = spring(light.y, light.vy, to.y, 60, 12, dt);
    return true;
  };

  const live = loop((dt, now) => {
    if (morph) {
      const { pairs, to, at } = morph;
      const t = clamp01((now - at) / MOVE_MS);
      const e = 1 - (1 - t) ** 3;
      const orbs = pairs.map(([a, o]) => ({
        ...o,
        x: mix(a.x, o.x, e),
        y: mix(a.y, o.y, e),
        r: mix(a.r, o.r, e),
        density: mix(a.density, o.density, e),
        phase: mix(a.phase, o.phase, e),
      }));
      if (t >= 1) morph = null;
      show(t < 1 ? { ...to, orbs } : to);
      return true;
    }
    if (!scene || !cells || document.hidden) return false;
    const turning = turn(dt);
    const moving = advance(scene, bodies, dt, hand);
    paint(canvas, scene, cells, bodies, light);
    return turning || moving;
  });

  return {
    sync(animate: boolean) {
      const to = measure(root);
      const key = JSON.stringify(to);
      const still = isStill();
      // 月亮要跟着瘦一圈的，慢慢变过去就够了，不再呼吸
      const waning = !!scene && sun(to)?.phase !== sun(scene)?.phase;
      const done = pulsed > played && performance.now() - pulsed < 500 && !waning && !still && !document.hidden;
      if (key !== target) {
        target = key;
        const was = scene;
        morph = null;
        if (animate && was && !isInstant() && !done && !document.hidden) {
          morph = { pairs: pair(was.orbs, to.orbs), to, at: performance.now() };
          live.wake();
        } else {
          show(to);
        }
      }
      const o = done && sun(to);
      if (o) {
        played = pulsed;
        bodies[to.orbs.indexOf(o)]!.vs = BREATH;
        live.wake();
      }
    },
    point(e: PointerEvent | null) {
      if (isStill()) return;
      const box = e && root.getBoundingClientRect();
      const scale = box ? box.width / root.offsetWidth || 1 : 1;
      hand = e && box ? { x: (e.clientX - box.left) / scale, y: (e.clientY - box.top) / scale } : null;
      live.wake();
    },
    /** 画布可能已经空了：丢掉旧的，照现在的样子重画 */
    redraw() {
      if (!scene || !cells || morph) return;
      canvas.width = 0;
      paint(canvas, scene, cells, bodies, light);
    },
    stop: live.stop,
  };
}
