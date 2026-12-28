import { memo, useMemo } from "react";

/**
 * 点阵图标，只用在“设置”。实心是在用，空心是没在用。
 *
 * 每个图标是一个函数，收状态，还一个 Shape；`Icon` 把它量成 4px 一格、3px 一点的 SVG，
 * 和 DotField 是同一种点。没有画布，也没有计时器。
 */

/** 到边的距离，里面是负的，单位像素 */
type Edge = (x: number, y: number) => number;
interface Layer {
  d: Edge;
  /** line 只画最外一圈 */
  fill: "solid" | "line";
  /** 明暗按哪一块算：左 上 右 下。不写就按整张 */
  area?: readonly [number, number, number, number];
  /** 挖出来的记号、细的插脚和线，周围不分明暗才看得清 */
  clear?: Edge;
}
export interface Shape {
  w: number;
  /** 细的图形不分明暗 */
  flat?: boolean;
  layers: Layer[];
  /** 台历的 30 天，最后一格是今天 */
  kept?: boolean[];
}
type Ink = "core" | "line" | "light" | "dark";

const H = 112;
const PITCH = 4;
const DOT = 3;

const ball = (cx: number, cy: number, r: number): Edge => (x, y) => Math.hypot(x - cx, y - cy) - r;
const bar = (ax: number, ay: number, bx: number, by: number, r: number): Edge => (x, y) => {
  const dx = bx - ax;
  const dy = by - ay;
  const t = Math.min(1, Math.max(0, ((x - ax) * dx + (y - ay) * dy) / (dx * dx + dy * dy || 1)));
  return Math.hypot(x - ax - dx * t, y - ay - dy * t) - r;
};
const box = (l: number, t: number, r: number, b: number, round = 0): Edge => (x, y) => {
  const qx = Math.abs(x - (l + r) / 2) - (r - l) / 2 + round;
  const qy = Math.abs(y - (t + b) / 2) - (b - t) / 2 + round;
  return Math.hypot(Math.max(qx, 0), Math.max(qy, 0)) + Math.min(Math.max(qx, qy), 0) - round;
};
const join = (...ds: Edge[]): Edge => (x, y) => Math.min(...ds.map((d) => d(x, y)));
const both = (...ds: Edge[]): Edge => (x, y) => Math.max(...ds.map((d) => d(x, y)));
const cut = (a: Edge, b: Edge): Edge => (x, y) => Math.max(a(x, y), -b(x, y));

/** 双子座的记号。没接入时，右边那半是空的 */
export function gemini(connected: boolean): Shape {
  const w = 108;
  const mid = w / 2;
  const R = 104;
  const deep = 20;
  const arc = (cy: number) => both((x, y) => Math.abs(Math.hypot(x - mid, y - cy) - R) - 8, box(0, 0, w, H));
  const sign = join(arc(deep - R), arc(H - deep + R), box(20, 16, 40, H - 16), box(68, 16, 88, H - 16));
  if (connected) return { w, flat: true, layers: [{ d: sign, fill: "solid" }] };
  return { w, flat: true, layers: [{ d: both(sign, (x) => x - 52), fill: "solid" }, { d: both(sign, (x) => 56 - x), fill: "line" }] };
}

/** 一朵云，左边和底边对齐，u 是半宽 */
function puff(left: number, bottom: number, u: number): Edge {
  const x = left + u * 0.98;
  const y = bottom - u * 0.66;
  return join(
    bar(x - 0.68 * u, y + 0.36 * u, x + 0.68 * u, y + 0.36 * u, 0.3 * u),
    ball(x - 0.52 * u, y + 0.04 * u, 0.38 * u),
    ball(x + 0.1 * u, y - 0.2 * u, 0.48 * u),
    ball(x + 0.62 * u, y + 0.16 * u, 0.34 * u),
  );
}

/** split 是两边都改过：两朵一样大，哪份都没有先被当成对的 */
export function cloud(state: "on" | "off" | "failed" | "split"): Shape {
  if (state === "split") {
    return { w: 184, layers: [{ d: puff(0, H, 50), fill: "solid", area: [0, 45, 100, H] }, { d: puff(84, 66, 50), fill: "solid", area: [84, 0, 184, 66] }] };
  }
  const one = puff(0, H, 80);
  if (state === "off") return { w: 160, layers: [{ d: one, fill: "line" }] };
  if (state === "on") return { w: 160, layers: [{ d: one, fill: "solid" }] };
  const mark = join(box(80, 36, 92, 72), box(80, 80, 92, 92));
  return { w: 160, layers: [{ d: cut(one, mark), clear: mark, fill: "solid" }] };
}

/** 一个插头，插脚朝上 */
export function plug(): Shape {
  const body = join(box(0, 28, 84, 56, 4), box(0, 28, 84, 88, 32));
  const thin = join(box(16, 0, 28, 32), box(56, 0, 68, 32), box(36, 84, 48, H));
  return { w: 84, layers: [{ d: join(body, thin), clear: thin, fill: "solid" }] };
}

/** 台历，一天一格。kept 有 30 项，最后一项是今天 */
export const calendar = (kept: boolean[]): Shape => ({ w: 92, layers: [], kept });

const bayer2 = (x: number, y: number) => (x / 2 + y * y * 0.75) % 1;
const BAYER = Array.from({ length: 64 }, (_, i) => {
  const x = i % 8;
  const y = i >> 3;
  return bayer2(x >> 2, y >> 2) / 16 + bayer2(x >> 1, y >> 1) / 4 + bayer2(x, y);
});
const smooth = (a: number, b: number, v: number) => {
  const t = Math.min(1, Math.max(0, (v - a) / (b - a)));
  return t * t * (3 - 2 * t);
};

/**
 * 一点有多密。浅色下点比底暗，受光的左上疏；深色下反过来，右下疏。
 * 一个图标只有一道过渡，不分块算，免得里面碎；最外一圈总是实的，轮廓才清楚。
 */
function shade(s: Shape, l: Layer, x: number, y: number, dark: boolean): number {
  if (s.flat || l.d(x, y) > -PITCH || (l.clear && l.clear(x, y) < 12)) return 1;
  const [a, t, r, b] = l.area ?? [0, 0, s.w, H];
  const away = ((x - a) / (r - a) - 0.5) * 0.64 + ((y - t) / (b - t) - 0.5) * 0.77;
  return 1 - 0.72 * smooth(0, 0.55, dark ? away : -away);
}

/** 上面是台历的头，下面 6 × 5 格，一格 3 × 3 个点。留了的实心，没留的一个点，今天还没留是空心一格 */
function days(kept: boolean[], put: (k: Ink, x: number, y: number) => void) {
  for (let y = 3; y < 8; y++) for (let x = 0; x < 23; x++) if (!(y < 5 && [4, 5, 6, 16, 17, 18].includes(x))) put("core", x, y);
  for (const x of [5, 17]) for (let y = 1; y < 4; y++) put("core", x, y);
  kept.forEach((on, i) => {
    const x = (i % 6) * 4;
    const y = Math.floor(i / 6) * 4 + 9;
    for (let a = 0; a < 9; a++) {
      const middle = a === 4;
      if (on || (i === kept.length - 1 ? !middle : middle)) put(on ? "core" : "line", x + (a % 3), y + Math.floor(a / 3));
    }
  });
}

/** 深浅外观不一样的点分开放，由样式选，换外观不用重画 */
function dots(s: Shape): Record<Ink, string> {
  const path = { core: "", line: "", light: "", dark: "" };
  const put = (k: Ink, x: number, y: number) => void (path[k] += `M${x * PITCH} ${y * PITCH}h${DOT}v${DOT}h-${DOT}z`);
  if (s.kept) days(s.kept, put);
  const mid = (c: number) => (c + 0.5) * PITCH;
  const within = (l: Layer, x: number, y: number) => l.d(mid(x), mid(y)) < 0;
  for (let y = 0; y * PITCH < H; y++) {
    for (let x = 0; x * PITCH < s.w; x++) {
      for (const l of s.layers) {
        if (!within(l, x, y)) continue;
        if (l.fill === "line") {
          if (!(within(l, x + 1, y) && within(l, x - 1, y) && within(l, x, y + 1) && within(l, x, y - 1))) put("line", x, y);
          continue;
        }
        const gate = BAYER[(y % 8) * 8 + (x % 8)]! + 0.008;
        const light = shade(s, l, mid(x), mid(y), false) >= gate;
        const dark = shade(s, l, mid(x), mid(y), true) >= gate;
        if (light && dark) put("core", x, y);
        else if (light) put("light", x, y);
        else if (dark) put("dark", x, y);
      }
    }
  }
  return path;
}

/** 状态变了会淡入：把 key 设成状态。还没问到状态时传 null，位置留着，不先闪一下“没在用” */
export const Icon = memo(function Icon({ shape }: { shape: Shape | null }) {
  const path = useMemo(() => shape && dots(shape), [shape]);
  return (
    <div className="figure" aria-hidden="true">
      {shape && path && (
        <svg viewBox={`0 0 ${shape.w} ${H}`} width={shape.w} height={H}>
          {(Object.keys(path) as Ink[]).map((k) => path[k] && <path key={k} data-ink={k} d={path[k]} />)}
        </svg>
      )}
    </div>
  );
});
