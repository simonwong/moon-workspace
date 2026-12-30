package screen

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 等得久了才出来的点阵黑洞，慢慢转，和点阵的圆同一种点。
// 光怎么弯、盘怎么转的算式改自 AsciiUI 的 Accretion disk，MIT，Md Kasif Uddin：
// https://asciiui.site/animations/accretion-disk/
const (
	holeCols, holeRows = 96, 70
	// unit 是洞的半径，像素。下面的长度都以它为 1
	holeUnit = 38.0
	// 盘从哪到哪
	inner, outer = 1.35, 3.6
	// arch 是翻到洞上面的那一半压扁成多少
	arch = .95
	// 盘边转一圈要多久，秒。越靠里越快，最里面快 6 倍
	turnS, fastest = 30.0, 6.0
	// poseS 是停着的那张画第几秒
	poseS = 8.0
)

// flat 是斜着看过去，盘压扁成多少
var flat = math.Sin(13 * math.Pi / 180)

func hash(x, y, z float64) float64 {
	v := math.Sin(x*127.1+y*311.7+z*74.7) * 43758.5453
	return v - math.Floor(v)
}

// noise 是连续的随机数，0 到 1。盘上一缕一缕的就是它
func noise(x, y, z float64) float64 {
	i, j, k := math.Floor(x), math.Floor(y), math.Floor(z)
	u, v := smooth(0, 1, x-i), smooth(0, 1, y-j)
	layer := func(d float64) float64 {
		return mix(mix(hash(i, j, d), hash(i+1, j, d), u), mix(hash(i, j+1, d), hash(i+1, j+1, d), u), v)
	}
	return mix(layer(k), layer(k+1), smooth(0, 1, z-k))
}

// swirl 是盘上一格，和转到哪没有关系的都先算好。
type swirl struct {
	// most 是最亮能有多亮，turns 是盘边转一圈它转几圈，cos、sin 是它的角度
	most     float64
	turns    int
	cos, sin float64
	// ring 是落在第几圈花纹，off 是过了几成
	ring int
	off  float64
}

// swirlOf 是盘上离圆心 r、角度 at 的一格，weight 是整体亮多少。朝着人转过来的右边更亮。
func swirlOf(r, at, weight float64) (w swirl) {
	if r < inner || r > outer {
		return w
	}
	toward := math.Pow(1+.3*math.Sqrt(inner/r)*math.Cos(at), 3)
	w.most = weight * 1.7 * math.Pow(inner/r, 1.4) * smooth(inner, inner+.15, r) * smooth(outer, outer-1.4, r) * toward
	w.turns = int(math.Round(fastest * math.Pow(inner/r, 1.5)))
	w.sin, w.cos = math.Sincos(at)
	w.ring = int(r * 5)
	w.off = smooth(0, 1, r*5-float64(w.ring))
	return w
}

// holeDot 是一格。arc 是翻到洞上面的，flat 是盘本身
type holeDot struct {
	x, y      float32
	gate      float64
	arc, flat swirl
	// always 是一直亮着的那圈细光，glow 是不亮时也有一点淡淡的光
	always, glow bool
}

// 花纹的随机数，cos、sin 放大以后落在 7 到 11
const streaks = 12

type hole struct {
	dots  []holeDot
	grain [int(outer*5) + 2][streaks][streaks]float64
}

func newHole() *hole {
	h := &hole{}
	for i := range h.grain {
		for j := range streaks {
			for k := range streaks {
				h.grain[i][j][k] = hash(float64(i), float64(j), float64(k))
			}
		}
	}
	for row := range holeRows {
		y := (float64(row) + .5 - holeRows/2) * pitch / holeUnit
		for col := range holeCols {
			x := (float64(col) + .5 - holeCols/2) * pitch / holeUnit
			far := math.Hypot(x, y)
			c := holeDot{x: float32(col) * pitch, y: float32(row) * pitch, gate: gate(col, row), always: math.Abs(far-1.03) < .055}
			// 盘的背面，光绕过洞，看着翻到了上面
			if y < 0 {
				c.arc = swirlOf(inner+(math.Hypot(x, y/arch)-1.06)*2.4, math.Atan2(y/arch, x), .85*smooth(0, -.25, y))
			}
			// 盘本身，近的那一半挡在洞前面
			if y > 0 || far > 1 {
				c.flat = swirlOf(math.Hypot(x, y/flat), math.Atan2(y/flat, x), 1.25)
			}
			glow := .42 * math.Exp((1-far)*1.5)
			c.glow = far >= 1 && glow > .05 && glow >= c.gate
			// 花纹最亮时也不亮的，以后都不用算
			if c.always || c.glow || max(c.arc.most, c.flat.most)*1.15 >= c.gate {
				h.dots = append(h.dots, c)
			}
		}
	}
	return h
}

func (h *hole) paint(p *ui.Painter, box ui.Rect, turned float64) {
	var spin [int(fastest) + 1][2]float64
	for i := range spin {
		spin[i][0], spin[i][1] = math.Sincos(float64(i) * turned)
	}
	lit := func(w *swirl, gate float64) bool {
		if w.most*1.15 < gate || w.most*.2 >= gate {
			return w.most*.2 >= gate
		}
		sin, cos := spin[w.turns][0], spin[w.turns][1]
		y, z := (w.cos*cos+w.sin*sin)*1.8+9, (w.sin*cos-w.cos*sin)*1.8+9
		j, k := int(y), int(z)
		a, b := &h.grain[w.ring], &h.grain[w.ring+1]
		v, u := smooth(0, 1, y-float64(j)), w.off
		near := mix(mix(a[j][k], b[j][k], u), mix(a[j+1][k], b[j+1][k], u), v)
		past := mix(mix(a[j][k+1], b[j][k+1], u), mix(a[j+1][k+1], b[j+1][k+1], u), v)
		return w.most*(.2+.95*mix(near, past, smooth(0, 1, z-float64(k)))) >= gate
	}
	for i := range h.dots {
		c := &h.dots[i]
		switch {
		case c.always || lit(&c.flat, c.gate) || lit(&c.arc, c.gate):
			square(p, float64(box.X+c.x), float64(box.Y+c.y), dot, dotCore)
		case c.glow:
			square(p, float64(box.X+c.x)+.5, float64(box.Y+c.y)+.5, fineDot, dotHalo)
		}
	}
}

func (v *view) hole() ui.Element {
	start, h := v.c.Now(), newHole()
	return ui.Box().Style(s.Size(holeCols*pitch, holeRows*pitch)).AccessHidden(true).Draw(func(p *ui.Painter, box ui.Rect) {
		at := poseS
		if !p.ReduceMotion() {
			at += p.Now().Sub(start).Seconds()
			// 转得慢，一秒 16 次看着就连贯，省电
			p.RepaintAfter(60 * time.Millisecond)
		}
		h.paint(p, box, math.Pi*2*at/turnS)
	})
}
