import { memo, useMemo } from "react";

/**
 * 点阵图标，只用在“设置”和“管理空间”。实心是在用，空心是没在用。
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
  tone?: "core" | "line";
  /** 明暗按哪一块算：左 上 右 下。不写就按整张 */
  area?: readonly [number, number, number, number];
  /** 挖出来的记号，周围不分明暗才看得清 */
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

/** 台历，一天一格。kept 有 30 项，最后一项是今天 */
export const calendar = (kept: boolean[]): Shape => ({ w: 92, layers: [], kept });

function briefcase(empty: boolean): Shape {
  const body = box(0, 28, 132, H, 10);
  const handle = cut(box(40, 8, 92, 40, 8), box(48, 16, 84, 60, 2));
  const belt = join(box(0, 64, 56, 68), box(76, 64, 132, 68), cut(box(56, 56, 76, 76), box(60, 60, 72, 72)));
  const whole = join(body, handle);
  return { w: 132, layers: [{ d: empty ? whole : cut(whole, belt), fill: empty ? "line" : "solid" }] };
}

function person(empty: boolean): Shape {
  const body = both(box(0, 60, 108, 180, 44), (_, y) => y - H);
  return { w: 108, layers: [ball(54, 26, 26), body].map((d) => ({ d, fill: empty ? "line" : "solid" })) };
}

const plus: Shape = { w: 76, layers: [{ d: join(box(28, 36, 48, H), box(0, 64, 76, 84)), fill: "line" }] };

/** 一个字，墨迹从系统字体上量来 */
function letter(ch: string, empty: boolean): Shape | null {
  const S = 160;
  const canvas = document.createElement("canvas");
  canvas.width = canvas.height = S;
  const c = canvas.getContext("2d", { willReadFrequently: true })!;
  c.font = `600 112px -apple-system, "PingFang SC", sans-serif`;
  c.fillText(ch, 16, 120);
  const px = c.getImageData(0, 0, S, S).data;
  const ink = (x: number, y: number) => (x < 0 || y < 0 || x >= S || y >= S ? 0 : px[(Math.floor(y) * S + Math.floor(x)) * 4 + 3]! / 255);
  let l = S;
  let t = S;
  let r = 0;
  let b = 0;
  for (let y = 0; y < S; y++) {
    for (let x = 0; x < S; x++) {
      if (ink(x, y) <= 0.5) continue;
      l = Math.min(l, x);
      r = Math.max(r, x + 1);
      t = Math.min(t, y);
      b = Math.max(b, y + 1);
    }
  }
  if (r <= l) return null;
  // 墨迹撑满高度；“一”这种扁的不硬撑
  const k = Math.max((b - t) / H, (r - l) / 120);
  const top = H - (b - t) / k;
  const near = [-1.3, 0, 1.3];
  const d: Edge = (x, y) => {
    let sum = 0;
    for (const dx of near) for (const dy of near) sum += ink(l + (x + dx) * k, t + (y + dy - top) * k);
    return 0.48 - sum / 9;
  };
  // 笔画只有三个点宽，掏空就糊了，所以没东西的空间用浅墨
  return { w: Math.ceil((r - l) / k / PITCH) * PITCH, flat: true, layers: [{ d, fill: "solid", tone: empty ? "line" : "core" }] };
}

const letters = (name: string) => [...name.toUpperCase()].filter((c) => /[\p{L}\p{N}]/u.test(c));
const drawn = (name: string) => name === "工作" || name === "个人";

/** 空间的图标用哪个字：第一个字，和前面的空间撞了就往后挑一个没用过的。null 是没有字可用 */
export function letterOf(name: string, before: string[]): string | null {
  const used = new Set<string | null>();
  before.filter((n) => !drawn(n)).forEach((n, i, all) => used.add(letterOf(n, all.slice(0, i))));
  const mine = letters(name);
  return mine.find((c) => !used.has(c)) ?? mine[0] ?? null;
}

/** “工作”“个人”有自己的图标，别的用名字里的一个字。before 是排在前面的空间 */
export function spaceShape(name: string, before: string[], empty: boolean): Shape {
  if (name === "工作") return briefcase(empty);
  if (name === "个人") return person(empty);
  const ch = letterOf(name, before);
  return (ch && letter(ch, empty)) || plus;
}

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
        if (light && dark) put(l.tone ?? "core", x, y);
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
