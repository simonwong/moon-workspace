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
	holeCols, holeRows = 72, 52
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

// around 是盘上离圆心 r、角度 at 的地方有多亮。朝着人转过来的右边更亮
func around(r, at, turned float64) float64 {
	if r < inner || r > outer {
		return 0
	}
	a := at - math.Round(fastest*math.Pow(inner/r, 1.5))*turned
	streak := noise(r*5, math.Cos(a)*1.8+9, math.Sin(a)*1.8+9)
	toward := math.Pow(1+.3*math.Sqrt(inner/r)*math.Cos(at), 3)
	return 1.7 * math.Pow(inner/r, 1.4) * smooth(inner, inner+.15, r) * smooth(outer, outer-1.4, r) * toward * (.2 + .95*streak)
}

func (v *view) hole() ui.Element {
	start := v.c.Now()
	return ui.Box().Style(s.Size(holeCols*pitch, holeRows*pitch)).AccessHidden(true).Draw(func(p *ui.Painter, box ui.Rect) {
		at := poseS
		if !p.ReduceMotion() {
			at += p.Now().Sub(start).Seconds()
			// 转得慢，一秒 16 次看着就连贯，省电
			p.RepaintAfter(60 * time.Millisecond)
		}
		turned := math.Pi * 2 * at / turnS
		for row := range holeRows {
			y := (float64(row) + .5 - holeRows/2) * pitch / holeUnit
			for col := range holeCols {
				x := (float64(col) + .5 - holeCols/2) * pitch / holeUnit
				far, lit := math.Hypot(x, y), 0.0
				// 盘的背面，光绕过洞，看着翻到了上面
				if y < 0 {
					lit = .85 * smooth(0, -.25, y) * around(inner+(math.Hypot(x, y/arch)-1.06)*2.4, math.Atan2(y/arch, x), turned)
				}
				// 贴着洞的一圈细光
				if math.Abs(far-1.03) < .055 {
					lit = 1
				}
				// 盘本身，近的那一半挡在洞前面
				if y > 0 || far > 1 {
					lit = max(lit, 1.25*around(math.Hypot(x, y/flat), math.Atan2(y/flat, x), turned))
				}
				glow := 0.0
				if far >= 1 {
					glow = .42 * math.Exp((1-far)*1.5)
				}
				g, ink := gate(col, row), dotCore
				if lit < g {
					if glow < g || glow <= .03 {
						continue
					}
					ink = dotHalo
				}
				square(p, float64(box.X)+float64(col)*pitch, float64(box.Y)+float64(row)*pitch, dot, ink)
			}
		}
	})
}
