import { useLayoutEffect, useRef } from "react";
import { MOVE_MS, isStill, loop, spring } from "./motion";

/**
 * 点阵背景。位置都从页面上量：
 * - [data-orb]：圆点，宽度的一半是半径，data-density 是疏密，data-current 是今天那件，data-form 是别的形状（见 FORMS）。
 * - [data-clear]：文字区，值是淡出的宽度；data-band 表示整行都让开，data-up 表示一直让到顶，data-down 一直让到底。
 *
 * 点阵会回应指针，三件事都很轻，停手就静下来：
 * - 大圆的受光面转向指针；
 * - 指针压到圆上，整个圆朝它偏一点，走了再弹回来；
 * - 划过光晕，沿路的点变密，一秒多后变回去。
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
  form: keyof typeof FORMS | null;
}
interface Clear {
  x: number;
  y: number;
  w: number;
  h: number;
  fade: number;
}
interface Scene {
  w: number;
  h: number;
  orbs: Orb[];
  clears: Clear[];
  colors: [halo: string, core: string, accent: string];
  dark: boolean;
}

/** 圆以外的形状：几根胖线段（两端一样就是球）拼在一起，单位是宽度的一半 */
type Part = readonly [ax: number, ay: number, bx: number, by: number, r: number];
const FORMS = {
  cloud: [[-0.7, 0.36, 0.7, 0.36, 0.3], [-0.52, 0.04, -0.52, 0.04, 0.38], [0.14, -0.2, 0.14, -0.2, 0.48], [0.64, 0.16, 0.64, 0.16, 0.34]],
} satisfies Record<string, readonly Part[]>;
const BALL: readonly Part[] = [[0, 0, 0, 0, 1]];
const partsOf = (o: Orb) => (o.form ? FORMS[o.form] as readonly Part[] : BALL);

const bayer2 = (x: number, y: number) => (x / 2 + y * y * 0.75) % 1;
const BAYER = Array.from({ length: 64 }, (_, i) => {
  const x = i % 8;
  const y = i >> 3;
  return (
    bayer2(x >> 2, y >> 2) / 16 + bayer2(x >> 1, y >> 1) / 4 + bayer2(x, y)
  );
});

const clamp01 = (n: number) => Math.min(1, Math.max(0, n));
const smooth = (a: number, b: number, v: number) => {
  const t = clamp01((v - a) / (b - a));
  return t * t * (3 - 2 * t);
};
/** 光晕多宽，到这里收尽；大圆封顶，不然会铺到标题和下面的小圆上。比 FAINT 还淡的不画，边上才不会剩零散的点 */
const spread = (r: number) => Math.min(24 + r * 1.4, 96);
const FAINT = 0.03;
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
  const css = getComputedStyle(document.documentElement);
  const color = (name: string) => css.getPropertyValue(name).trim();
  const orbs = [...root.querySelectorAll<HTMLElement>("[data-orb]")]
    .map((el): Orb => {
      const b = el.getBoundingClientRect();
      const r = b.width / 2;
      // 只有几个点大的，不对齐格子就会一个一个样；最小的正好一个点
      const at = (v: number) => (r < PITCH ? (Math.floor(v / PITCH) + 0.5) * PITCH : r < 12 ? Math.round(v / PITCH) * PITCH : v);
      return {
        id: el.dataset.orb ?? "",
        x: at(b.left - base.left + b.width / 2),
        y: at(b.top - base.top + b.height / 2),
        r,
        density: Number(el.dataset.density),
        current: el.dataset.current === "true",
        linked: el.dataset.linked === "true",
        form: (el.dataset.form as Orb["form"]) ?? null,
      };
    })
    .filter((o) => o.r > 0);
  const clears = [...root.querySelectorAll<HTMLElement>("[data-clear]")].map((el): Clear => {
    const b = el.getBoundingClientRect();
    const band = el.dataset.band !== undefined;
    const top = el.dataset.up !== undefined ? 0 : b.top - base.top;
    return {
      x: band ? 0 : b.left - base.left,
      y: top,
      w: band ? base.width : b.width,
      h: (el.dataset.down !== undefined ? base.height : b.bottom - base.top) - top,
      fade: Number(el.dataset.clear),
    };
  });
  return {
    w: Math.round(base.width),
    h: Math.round(base.height),
    orbs,
    clears,
    colors: [color("--dot-halo"), color("--dot-core"), color("--accent")],
    dark: css.colorScheme === "dark",
  };
}

/** 每个格子一份 */
interface Cells {
  n: number;
  x: Float32Array;
  y: Float32Array;
  /** 当光晕时有多密。当圆面时现算，见 shade */
  d: Float32Array;
  gate: Float32Array;
  /** 靠着哪个圆（连线上的是 -1），离它的边多远，里面是负的 */
  orb: Int16Array;
  edge: Float32Array;
  heat: Float32Array;
}

/** 从线段上最近的一点指过来 */
function off(x: number, y: number, ax: number, ay: number, bx: number, by: number): [number, number] {
  const dx = bx - ax;
  const dy = by - ay;
  const t = clamp01(((x - ax) * dx + (y - ay) * dy) / (dx * dx + dy * dy || 1));
  return [x - ax - dx * t, y - ay - dy * t];
}

/** 离形状的边多远，里面是负的 */
function edgeOf(o: Orb, qx: number, qy: number): number {
  if (!o.form) return Math.hypot(qx, qy) - o.r;
  let e = Infinity;
  for (const [ax, ay, bx, by, r] of partsOf(o)) e = Math.min(e, Math.hypot(...off(qx / o.r, qy / o.r, ax, ay, bx, by)) - r);
  return e * o.r;
}

/**
 * 圆面上一点有多密，圆越大明暗越明显。
 * 浅色下点比底暗，受光的地方疏；深色下点比底亮，反过来，背光的地方疏。
 */
function shade(o: Orb, qx: number, qy: number, light: { x: number; y: number }, dark: boolean): number {
  // 几块叠着时，照到的是最靠前的那块
  let nx = 0;
  let ny = 0;
  let nz = 0;
  let front = -1;
  for (const [ax, ay, bx, by, r] of partsOf(o)) {
    const [px, py] = off(qx / o.r, qy / o.r, ax, ay, bx, by);
    const up = r * r - px * px - py * py;
    if (up <= front) continue;
    front = up;
    nx = px / r;
    ny = py / r;
    nz = Math.sqrt(Math.max(0, up)) / r;
  }
  const lz = Math.sqrt(Math.max(0, 1 - light.x * light.x - light.y * light.y));
  const lit = nx * light.x + ny * light.y + nz * lz;
  const thin = dark ? smooth(-0.8, 0.15, -lit) : smooth(0.35, 1, lit);
  return o.density * (1 - 0.66 * thin * smooth(30, 80, o.r));
}

function raster(s: Scene): Cells {
  const cols = Math.ceil(s.w / PITCH);
  const max = cols * Math.ceil(s.h / PITCH);
  const x = new Float32Array(max);
  const y = new Float32Array(max);
  const d = new Float32Array(max);
  const gate = new Float32Array(max);
  const orb = new Int16Array(max);
  const far = new Float32Array(max);
  const chain = s.orbs.filter((o) => o.linked);
  let n = 0;

  for (let cy = 0; cy * PITCH < s.h; cy++) {
    const py = (cy + 0.5) * PITCH;
    for (let cx = 0; cx * PITCH < s.w; cx++) {
      const px = (cx + 0.5) * PITCH;
      let v = 0;
      let on = -1;
      let dist = 0;
      let inside = false;
      for (let i = 0; i < s.orbs.length; i++) {
        const o = s.orbs[i]!;
        const qx = px - o.x;
        const qy = py - o.y;
        const halo = spread(o.r);
        const limit = o.r + halo;
        if (qx > limit || qx < -limit || qy > limit || qy < -limit) continue;
        const edge = edgeOf(o, qx, qy);
        const glow = (0.18 + 0.32 * o.density) * clamp01(1 - edge / halo) ** 1.8;
        if (edge >= 0 && (inside || glow <= v)) continue;
        v = glow;
        on = i;
        dist = edge;
        inside = edge < 0;
      }
      if (!inside) {
        for (let i = 1; i < chain.length; i++) {
          if (segment(px, py, chain[i - 1]!, chain[i]!) < PITCH * 0.6) v = Math.max(v, 0.8);
        }
        if (v < FAINT) continue;
        for (const c of s.clears) {
          const mx = Math.max(c.x - px, px - c.x - c.w, 0);
          const my = Math.max(c.y - py, py - c.y - c.h, 0);
          v *= smooth(0, c.fade, Math.hypot(mx, my));
        }
        v *= smooth(52, 90, py);
        if (v < FAINT) continue;
      }
      x[n] = px;
      y[n] = py;
      d[n] = v;
      gate[n] = BAYER[(cy % 8) * 8 + (cx % 8)]! + 0.008;
      orb[n] = on;
      far[n] = dist;
      n++;
    }
  }
  return { n, x, y, d, gate, orb, edge: far, heat: new Float32Array(n) };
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
    let v = c.d[i]! + c.heat[i]! * WARM * smooth(0, 0.12, c.d[i]!);
    let half = DOT / 2;
    const inside = o && b && c.edge[i]! < 0;
    if (inside) {
      v = shade(o, x - o.x, y - o.y, light, s.dark);
      half *= clamp01(1 - (c.edge[i]! + o.r * tight) / PITCH);
      x += b.x;
      y += b.y;
    }
    if (v * (1 + PACK * tight) < c.gate[i]!) continue;
    const left = snap(x - PITCH / 2 + DOT / 2 - half);
    const top = snap(y - PITCH / 2 + DOT / 2 - half);
    layers[inside ? (o.current ? 2 : 1) : 0].rect(left, top, snap(half * 2), snap(half * 2));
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
/** 收紧 1%，点变密百分之几，圆和它的光晕一样 */
const PACK = 13;
/** 划过光晕：多宽、最多变密多少、几秒凉下来 */
const WAKE = 48;
const WARM = 0.55;
const COOL_S = 1.2;

/** 往前走一小段时间。返回还有没有东西在动 */
function advance(s: Scene, c: Cells, bodies: Body[], dt: number, hand: Hand | null, from: Hand | null): boolean {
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
  const cool = Math.exp((-3 * dt) / COOL_S);
  for (let i = 0; i < c.n; i++) {
    const was = c.heat[i]!;
    let h = was * cool;
    if (hand) {
      const q = segment(c.x[i]!, c.y[i]!, from ?? hand, hand) / WAKE;
      if (q < 1) h = Math.max(h, (1 - q * q) ** 2);
    }
    // 快凉透了就直接归零，不然会剩一点冻在画面上
    if (h < 0.02) h = 0;
    c.heat[i] = h;
    // 和存进去的比：存的是单精度，直接拿 h 比永远不相等，会一直重画
    if (c.heat[i] !== was) busy = true;
  }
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
    const resize = new ResizeObserver(() => f.sync(false));
    resize.observe(root);
    const theme = new MutationObserver(() => f.sync(false));
    theme.observe(document.documentElement, { attributeFilter: ["data-theme"] });
    const move = (e: PointerEvent) => e.pointerType !== "touch" && f.point(e);
    const leave = () => f.point(null);
    root.addEventListener("pointermove", move, { passive: true });
    root.addEventListener("pointerleave", leave);
    return () => {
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
  let from: Hand | null = null;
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
      }));
      if (t >= 1) morph = null;
      show(t < 1 ? { ...to, orbs } : to);
      return true;
    }
    if (!scene || !cells || document.hidden) return false;
    const turning = turn(dt);
    const moving = advance(scene, cells, bodies, dt, hand, from);
    from = hand;
    paint(canvas, scene, cells, bodies, light);
    return turning || moving;
  });

  return {
    sync(animate: boolean) {
      const to = measure(root);
      const key = JSON.stringify(to);
      const still = isStill();
      const done = pulsed > played && performance.now() - pulsed < 500 && !still && !document.hidden;
      if (key !== target) {
        target = key;
        const was = scene;
        morph = null;
        if (animate && was && !still && !done && !document.hidden) {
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
      hand = e && box ? { x: e.clientX - box.left, y: e.clientY - box.top } : null;
      from ??= hand;
      if (!hand) from = null;
      live.wake();
    },
    stop: live.stop,
  };
}
