import { useLayoutEffect, useRef } from "react";
import { BAYER, smooth } from "./DotField";
import { isStill, redrawn } from "./motion";

/**
 * 等得久了才出来的点阵黑洞，慢慢转，和 DotField 同一种点（4px 一格、3px 一点）。
 * 光怎么弯、盘怎么转的算式改自 AsciiUI 的 Accretion disk，MIT，Md Kasif Uddin：
 * https://asciiui.site/animations/accretion-disk/
 */
const COLS = 72;
const ROWS = 52;
const PITCH = 4;
const DOT = 3;
const WIDTH = COLS * PITCH;
const HEIGHT = ROWS * PITCH;

/** 洞的半径，像素。下面的长度都以它为 1 */
const UNIT = 38;
/** 盘从哪到哪 */
const INNER = 1.35;
const OUTER = 3.6;
/** 斜着看过去，盘压扁成多少；翻到洞上面的那一半又是多少 */
const FLAT = Math.sin((13 * Math.PI) / 180);
const ARCH = 0.95;
/** 盘边转一圈要多久。越靠里越快，最里面快 6 倍 */
const TURN_S = 30;
const FASTEST = 6;
/** 多久画一次。转得慢，一秒 16 次看着就连贯，省电 */
const EVERY = 60;
/** 停着的那张画第几秒 */
const POSE_S = 8;

const mix = (a: number, b: number, t: number) => a + (b - a) * t;
const hash = (x: number, y: number, z: number) => {
  const s = Math.sin(x * 127.1 + y * 311.7 + z * 74.7) * 43758.5453;
  return s - Math.floor(s);
};
/** 连续的随机数，0 到 1。盘上一缕一缕的就是它 */
function noise(x: number, y: number, z: number): number {
  const [i, j, k] = [Math.floor(x), Math.floor(y), Math.floor(z)];
  const [u, v] = [smooth(0, 1, x - i), smooth(0, 1, y - j)];
  const layer = (d: number) => mix(mix(hash(i, j, d), hash(i + 1, j, d), u), mix(hash(i, j + 1, d), hash(i + 1, j + 1, d), u), v);
  return mix(layer(k), layer(k + 1), smooth(0, 1, z - k));
}

/** 盘上离圆心 r、角度 at 的地方有多亮。朝着人转过来的右边更亮 */
function disc(r: number, at: number, turned: number): number {
  if (r < INNER || r > OUTER) return 0;
  const a = at - Math.round(FASTEST * (INNER / r) ** 1.5) * turned;
  const streak = noise(r * 5, Math.cos(a) * 1.8 + 9, Math.sin(a) * 1.8 + 9);
  const toward = (1 + 0.3 * Math.sqrt(INNER / r) * Math.cos(at)) ** 3;
  return 1.7 * (INNER / r) ** 1.4 * smooth(INNER, INNER + 0.15, r) * smooth(OUTER, OUTER - 1.4, r) * toward * (0.2 + 0.95 * streak);
}

function paint(canvas: HTMLCanvasElement, seconds: number) {
  const dpr = window.devicePixelRatio || 1;
  if (canvas.width !== Math.round(WIDTH * dpr)) {
    canvas.width = Math.round(WIDTH * dpr);
    canvas.height = Math.round(HEIGHT * dpr);
  }
  const ctx = canvas.getContext("2d");
  if (!ctx) return;
  const turned = (Math.PI * 2 * seconds) / TURN_S;
  const halo = new Path2D();
  const core = new Path2D();
  for (let row = 0; row < ROWS; row++) {
    const v = ((row + 0.5 - ROWS / 2) * PITCH) / UNIT;
    for (let col = 0; col < COLS; col++) {
      const u = ((col + 0.5 - COLS / 2) * PITCH) / UNIT;
      const far = Math.hypot(u, v);
      let lit = 0;
      // 盘的背面，光绕过洞，看着翻到了上面
      if (v < 0) lit = 0.85 * smooth(0, -0.25, v) * disc(INNER + (Math.hypot(u, v / ARCH) - 1.06) * 2.4, Math.atan2(v / ARCH, u), turned);
      // 贴着洞的一圈细光
      if (Math.abs(far - 1.03) < 0.055) lit = 1;
      // 盘本身，近的那一半挡在洞前面
      if (v > 0 || far > 1) lit = Math.max(lit, 1.25 * disc(Math.hypot(u, v / FLAT), Math.atan2(v / FLAT, u), turned));
      const glow = far < 1 ? 0 : 0.42 * Math.exp((1 - far) * 1.5);
      const gate = BAYER[(row % 8) * 8 + (col % 8)]! + 0.008;
      if (lit >= gate) core.rect(col * PITCH, row * PITCH, DOT, DOT);
      else if (glow >= gate && glow > 0.03) halo.rect(col * PITCH, row * PITCH, DOT, DOT);
    }
  }
  const css = getComputedStyle(canvas);
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  ctx.clearRect(0, 0, WIDTH, HEIGHT);
  ctx.fillStyle = css.getPropertyValue("--dot-halo");
  ctx.fill(halo);
  ctx.fillStyle = css.getPropertyValue("--dot-core");
  ctx.fill(core);
}

export function Hole() {
  const ref = useRef<HTMLCanvasElement>(null);
  useLayoutEffect(() => {
    const canvas = ref.current!;
    const start = performance.now();
    const draw = () => paint(canvas, POSE_S + (isStill() ? 0 : (performance.now() - start) / 1000));
    draw();
    const timer = setInterval(() => void (document.hidden || isStill() || draw()), EVERY);
    // 停着的那张也要跟着换深浅色
    const theme = new MutationObserver(draw);
    theme.observe(document.documentElement, { attributeFilter: ["data-theme"] });
    const rest = redrawn(draw);
    return () => {
      clearInterval(timer);
      theme.disconnect();
      rest();
    };
  }, []);
  return <canvas ref={ref} aria-hidden="true" style={{ width: WIDTH, height: HEIGHT }} />;
}
