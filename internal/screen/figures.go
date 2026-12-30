package screen

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 点阵图标，只用在“设置”。实心是在用，空心是没在用。和点阵的圆同一种点，格子见 grain.go。

// figureTall 是 37 格，图从正中看上下才一样
const figureTall = 37 * pitch

// edge 是到边的距离，里面是负的，单位像素
type edgeOf func(x, y float64) float64

type layer struct {
	d edgeOf
	// line 只画最外一圈，不然是实心
	line bool
	// area 是明暗按哪一块算：左 上 右 下。不写就按整张
	area *[4]float64
	// clear 是挖出来的记号、细的插脚和线，周围不分明暗才看得清
	clear edgeOf
}

type shape struct {
	w float64
	// flat 是细的图形，不分明暗
	flat   bool
	layers []layer
	// kept 是台历的 30 天，最后一格是今天
	kept []bool
}

func ball(cx, cy, r float64) edgeOf {
	return func(x, y float64) float64 { return math.Hypot(x-cx, y-cy) - r }
}

func rod(ax, ay, bx, by, r float64) edgeOf {
	return func(x, y float64) float64 { return segment(point{x, y}, point{ax, ay}, point{bx, by}) - r }
}

func block(l, t, r, b, round float64) edgeOf {
	return func(x, y float64) float64 {
		qx, qy := math.Abs(x-(l+r)/2)-(r-l)/2+round, math.Abs(y-(t+b)/2)-(b-t)/2+round
		return math.Hypot(max(qx, 0), max(qy, 0)) + min(max(qx, qy), 0) - round
	}
}

func joined(all ...edgeOf) edgeOf {
	return func(x, y float64) float64 {
		out := math.Inf(1)
		for _, d := range all {
			out = min(out, d(x, y))
		}
		return out
	}
}

func overlap(all ...edgeOf) edgeOf {
	return func(x, y float64) float64 {
		out := math.Inf(-1)
		for _, d := range all {
			out = max(out, d(x, y))
		}
		return out
	}
}

func without(a, b edgeOf) edgeOf {
	return func(x, y float64) float64 { return max(a(x, y), -b(x, y)) }
}

// twins 是双子座的记号。没接入时，右边那半是空的。
func twins(on bool) shape {
	const w, mid, r, deep, h = 108.0, 54.0, 104.0, 20.0, float64(figureTall)
	arc := func(cy float64) edgeOf {
		return overlap(func(x, y float64) float64 { return math.Abs(math.Hypot(x-mid, y-cy)-r) - 8 }, block(0, 0, w, h, 0))
	}
	sign := joined(arc(deep-r), arc(h-deep+r), block(20, 16, 40, h-16, 0), block(68, 16, 88, h-16, 0))
	if on {
		return shape{w: w, flat: true, layers: []layer{{d: sign}}}
	}
	return shape{w: w, flat: true, layers: []layer{
		{d: overlap(sign, func(x, _ float64) float64 { return x - 52 })},
		{d: overlap(sign, func(x, _ float64) float64 { return 56 - x }), line: true},
	}}
}

// puff 是一朵云，左边和底边对齐，u 是半宽。右边收一点点，不然最外一列只剩三个点凸出来。
func puff(left, bottom, u float64) edgeOf {
	x, y := left+u*.98, bottom-u*.66
	return joined(
		rod(x-.68*u, y+.36*u, x+.67*u, y+.36*u, .3*u),
		ball(x-.52*u, y+.04*u, .38*u), ball(x+.1*u, y-.2*u, .48*u), ball(x+.62*u, y+.16*u, .34*u),
	)
}

// cloud 的 split 是两边都改过：两朵一样大，哪份都没有先被当成对的。
func cloud(state string) shape {
	const h = float64(figureTall)
	one := puff(0, h, 80)
	switch state {
	case "split":
		return shape{w: 184, layers: []layer{{d: puff(0, h, 50), area: &[4]float64{0, 45, 100, h}}, {d: puff(84, 66, 50), area: &[4]float64{84, 0, 184, 66}}}}
	case "off":
		return shape{w: 160, layers: []layer{{d: one, line: true}}}
	case "on":
		return shape{w: 160, layers: []layer{{d: one}}}
	}
	mark := joined(block(80, 36, 92, 72, 0), block(80, 80, 92, 92, 0))
	return shape{w: 160, layers: []layer{{d: without(one, mark), clear: mark}}}
}

// plug 是一个插头，插脚朝上。
func plug() shape {
	body := joined(block(0, 28, 84, 56, 4), block(0, 28, 84, 88, 32))
	thin := joined(block(16, 0, 28, 32, 0), block(56, 0, 68, 32, 0), block(36, 84, 48, figureTall, 0))
	return shape{w: 84, layers: []layer{{d: joined(body, thin), clear: thin}}}
}

// calendar 是台历，一天一格。kept 有 30 项，最后一项是今天。
func calendar(kept []bool) shape { return shape{w: 29 * pitch, kept: kept} }

// dense 是一点有多密。浅色下点比底暗，受光的左上疏；深色下反过来，右下疏。
// 一个图标只有一道过渡，不分块算，免得里面碎；最外一圈总是实的，轮廓才清楚。
func (f shape) dense(l layer, x, y float64, dark bool) float64 {
	if f.flat || l.d(x, y) > -pitch || l.clear != nil && l.clear(x, y) < 5*pitch {
		return 1
	}
	a := [4]float64{0, 0, f.w, figureTall}
	if l.area != nil {
		a = *l.area
	}
	away := ((x-a[0])/(a[2]-a[0])-.5)*.64 + ((y-a[1])/(a[3]-a[1])-.5)*.77
	if !dark {
		away = -away
	}
	// 刚开始变疏时是隔很远才缺一个点，像坏点，不如还是实的
	if d := 1 - .72*smooth(0, .55, away); d < .9 {
		return d
	}
	return 1
}

// speck 是一个点，light、dark 说哪种外观下有它。
type speck struct {
	x, y              int
	line, light, dark bool
}

func (f shape) specks() (out []speck) {
	put := func(x, y int, line bool) { out = append(out, speck{x, y, line, true, true}) }
	if f.kept != nil {
		// 上面是台历的头，下面 6 × 5 天，一天 4 × 4 个点。留了的实心，没留的正中一小块，今天还没留是空心一格
		for y := 4; y < 12; y++ {
			for x := range 29 {
				if y >= 7 || !(x >= 6 && x <= 8 || x >= 20 && x <= 22) {
					put(x, y, false)
				}
			}
		}
		for _, x := range []int{7, 21} {
			for y := 1; y < 6; y++ {
				put(x, y, false)
			}
		}
		for i, on := range f.kept {
			for a := range 16 {
				x, y := a%4, a/4
				middle := x%3 > 0 && y%3 > 0
				if on || middle != (i == len(f.kept)-1) {
					put(i%6*5+x, i/6*5+13+y, !on)
				}
			}
		}
	}
	mid := func(c int) float64 { return (float64(c) + .5) * pitch }
	for y := 0; float64(y)*pitch < figureTall; y++ {
		for x := 0; float64(x)*pitch < f.w; x++ {
			for _, l := range f.layers {
				in := func(x, y int) bool { return l.d(mid(x), mid(y)) < 0 }
				if !in(x, y) {
					continue
				}
				if l.line {
					if !(in(x+1, y) && in(x-1, y) && in(x, y+1) && in(x, y-1)) {
						put(x, y, true)
					}
					continue
				}
				g := gate(x, y)
				if p := (speck{x, y, false, f.dense(l, mid(x), mid(y), false) >= g, f.dense(l, mid(x), mid(y), true) >= g}); p.light || p.dark {
					out = append(out, p)
				}
			}
		}
	}
	return out
}

// figure 画一个点阵图标。状态变了会淡入。as 还没问到时是空的：位置留着，不先闪一下“没在用”。
func figure(as func() string, of func(as string) shape) {
	ui.Box().AccessHidden(true).Style(s.Height(figureTall), s.Shrink(0), s.MarginTop(16), s.MarginBottom(40)).Children(func() {
		ui.DynamicOn(as, func(as string) {
			if as == "" {
				return
			}
			f := of(as)
			all := f.specks()
			ui.Box().Style(s.Size(float32(f.w), figureTall), s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)), ui.Animate(&ui.Transition{Opacity: true, Animation: timing(fadeFor, 0), ExitDuration: -1})).Draw(func(p *ui.Painter, r ui.Rect) {
				for _, c := range all {
					if p.Theme().Dark && !c.dark || !p.Theme().Dark && !c.light {
						continue
					}
					ink := dotCore
					if c.line {
						ink = fgTertiary
					}
					square(p, float64(r.X)+float64(c.x)*pitch, float64(r.Y)+float64(c.y)*pitch, dot, ink)
				}
			})
		})
	})
}
