package screen

import (
	"math"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 点阵画的圆，只小小地用。它会回应指针，两件事都很轻，停手就静下来：
//   - 大圆的受光面转向指针；
//   - 指针压到圆上，整个圆朝它偏一点，走了再弹回来。
//
// 做完一件，最亮的那个圆呼吸一次。圆是一个整体：里面的点从不各走各的。
// 收紧时点也不动，只是边上一圈变小、里面变密。

const (
	pitch = 4.0
	dot   = 3.0
)

type point struct{ x, y float64 }

// orb 是一个圆。phase 是像月亮那样亮了几成，1 是全亮；current 是最前面那件；linked 的连成一串。
type orb struct {
	id string
	point
	r, density, phase float64
	current, linked   bool
}

func bayer2(x, y int) float64 {
	return math.Mod(float64(x)/2+float64(y*y)*.75, 1)
}

// bayer 是每格要多密才点亮，8×8 一轮
var bayer = func() (out [64]float64) {
	for i := range out {
		x, y := i%8, i>>3
		out[i] = bayer2(x>>2, y>>2)/16 + bayer2(x>>1, y>>1)/4 + bayer2(x, y)
	}
	return out
}()

func gate(col, row int) float64 { return bayer[(row%8)*8+col%8] + .008 }

func clamp01(v float64) float64 { return max(0, min(1, v)) }
func smooth(a, b, v float64) float64 {
	t := clamp01((v - a) / (b - a))
	return t * t * (3 - 2*t)
}
func mix(a, b, t float64) float64 { return a + (b-a)*t }

// spring 走一步弹簧，按秒算，掉帧不改变手感。
// 阻尼比 = damping / (2 * sqrt(stiffness))：1 不过头，0.8 略过一点就停。
func spring(at, v *float64, to, stiffness, damping, dt float64) {
	// 拆成小步，慢的那几帧也不会算飞
	const step = 1.0 / 240
	for left := dt; left > 0; left -= step {
		h := min(step, left)
		*v += ((to-*at)*stiffness - *v*damping) * h
		*at += *v * h
	}
}

// frameTime 是这一帧走了几秒。停久了再走，只算一小步
func frameTime(f ui.Frame) float64 { return min(f.Delta.Seconds(), .05) }

// 没有指针时光从左上来。大圆转向指针时最多斜到 lean
var sunlight = point{-.5025, -.603}

const (
	lean = .78
	// line 是连线有多密，darkSide 是没亮的那面留的一层淡淡的点，看得出还是个整圆
	lineDense = .8
	darkSide  = .12
	// 指针压着：整个圆最多朝它偏几像素。离圆边 near 远就没感觉了
	tug  = 2.0
	near = 24.0
	// breath 是做完一件往里收的初速，最紧时大约收 3.4%
	breath = .85
	// 偏和收共用的弹簧，略过一点就停
	pull = 130.0
	drag = 16.0
	// pack 是收紧 1%，点变密百分之几
	pack = 13.0
)

func segment(p, a, b point) float64 {
	bx, by := b.x-a.x, b.y-a.y
	d := bx*bx + by*by
	if d == 0 {
		d = 1
	}
	t := clamp01(((p.x-a.x)*bx + (p.y-a.y)*by) / d)
	return math.Hypot(p.x-a.x-bx*t, p.y-a.y-by*t)
}

// shade 是圆面上一点有多密，圆越大明暗越明显。
// 浅色下点比底暗，受光的地方疏；深色下点比底亮，反过来，背光的地方疏。
func (o orb) shade(q, light point, dark bool) float64 {
	nx, ny := q.x/o.r, q.y/o.r
	nz := math.Sqrt(max(0, 1-nx*nx-ny*ny))
	lz := math.Sqrt(max(0, 1-light.x*light.x-light.y*light.y))
	lit := nx*light.x + ny*light.y + nz*lz
	thin := smooth(.35, 1, lit)
	if dark {
		thin = smooth(-.8, .15, -lit)
	}
	return o.density * (1 - .66*thin*smooth(30, 80, o.r))
}

// 月亮斜着缺，像傍晚天上那样
var tilt = point{math.Cos(.35), math.Sin(.35)}

func (o orb) lit(q point) bool {
	if o.phase >= 1 || o.phase <= 0 {
		return o.phase >= 1
	}
	across, along := (q.x*tilt.x+q.y*tilt.y)/o.r, (q.y*tilt.x-q.x*tilt.y)/o.r
	return across > (1-2*o.phase)*math.Sqrt(max(0, 1-along*along))
}

// cell 是一格。on 是靠着哪个圆（连线上的是 -1），far 是离圆心多远。
type cell struct {
	point
	gate, far float64
	on        int
}

// body 是圆此刻偏了多少（像素）、收紧了多少（半径的几分之几），各带速度。
type body struct{ x, y, s, vx, vy, vs float64 }

type field struct {
	v     *view
	el    ui.Element
	w, h  float64
	orbs  []orb
	cells []cell
	// bodies 和 orbs 一一对应
	bodies []body
	light  point
	vlight point
	hand   *point
	// 正在变形：从哪变到哪，什么时候开始的
	pairs [][2]orb
	to    []orb
	at    time.Time
	loop  *ui.FrameLoop
}

// dots 在 host 里铺一层点阵，画 orbs 给的几个圆。在 host 的 Children 里调。
func (v *view) dots(host ui.Element, orbs func() []orb) *field {
	f := &field{v: v, light: sunlight}
	f.el = ui.Box().Style(s.Position(s.Absolute), s.Insets(0)).PassThrough(true).Draw(f.paint)
	f.loop = ui.OnFrame(f.step)
	first := true
	ui.WatchFunc(orbs, func(to, _ []orb) {
		f.sync(to, !first)
		first = false
	}, slices.Equal)
	seen := v.s.Pulse.Peek()
	ui.Watch(v.s.Pulse.Get, func(n, _ int) {
		// 正要跟着瘦一圈的，慢慢变过去就够了，不再呼吸
		if o := f.sun(f.orbs); n != seen && o >= 0 && !v.still() && len(f.pairs) == 0 {
			f.bodies[o].vs = breath
			f.loop.Start()
		}
		seen = n
	})
	host.OnPointerMove(func(x, y float32) {
		if !v.still() {
			f.hand = &point{float64(x), float64(y)}
			f.loop.Start()
		}
	})
	host.OnHover(func(in bool) {
		if !in && f.hand != nil {
			f.hand = nil
			f.loop.Start()
		}
	})
	return f
}

// sun 是最亮的那个，没有就最大的
func (f *field) sun(all []orb) int {
	best := -1
	for i, o := range all {
		if o.current {
			return i
		}
		if best < 0 || o.r > all[best].r {
			best = i
		}
	}
	return best
}

func (f *field) sync(to []orb, animate bool) {
	was := f.orbs
	f.pairs = nil
	if animate && len(was) > 0 && !f.v.instant() {
		f.pairs, f.to, f.at = pair(was, to), to, f.v.c.Now()
		f.loop.Start()
		return
	}
	f.show(to)
}

func (f *field) show(all []orb) {
	f.orbs, f.cells = all, nil
	f.bodies = make([]body, len(all))
	f.el.Repaint()
}

// pair 说每个圆点从哪变到哪。先认同一个；认不出的，接着原来在那个位置的圆点变，
// 所以换空间时圆点不会闪一下重画。剩下的旧圆点原地淡出。
func pair(from, to []orb) [][2]orb {
	left := slices.Clone(from)
	take := func(same func(orb) bool) *orb {
		i := slices.IndexFunc(left, same)
		if i < 0 {
			return nil
		}
		a := left[i]
		left = slices.Delete(left, i, i+1)
		return &a
	}
	was := make([]*orb, len(to))
	for i, o := range to {
		was[i] = take(func(a orb) bool { return a.id == o.id })
	}
	out := [][2]orb{}
	for i, o := range to {
		a := was[i]
		if a == nil {
			a = take(func(a orb) bool { return math.Hypot(a.x-o.x, a.y-o.y) < o.r })
		}
		if a == nil {
			small := o
			small.r, small.density = o.r*.6, 0
			a = &small
		}
		out = append(out, [2]orb{*a, o})
	}
	var gone [][2]orb
	for _, a := range left {
		small := a
		small.r, small.density, small.linked = a.r*.6, 0, false
		gone = append(gone, [2]orb{a, small})
	}
	return append(gone, out...)
}

func (f *field) step(now ui.Frame) bool {
	dt := frameTime(now)
	if len(f.pairs) > 0 {
		t := clamp01(float64(now.Now.Sub(f.at)) / float64(moveFor))
		if t >= 1 {
			f.pairs = nil
			f.show(f.to)
			return true
		}
		e := 1 - math.Pow(1-t, 3)
		all := make([]orb, len(f.pairs))
		for i, p := range f.pairs {
			a, o := p[0], p[1]
			o.x, o.y, o.r = mix(a.x, o.x, e), mix(a.y, o.y, e), mix(a.r, o.r, e)
			o.density, o.phase = mix(a.density, o.density, e), mix(a.phase, o.phase, e)
			all[i] = o
		}
		f.show(all)
		return true
	}
	turning, moving := f.turn(dt), f.advance(dt)
	f.el.Repaint()
	return turning || moving
}

// turn 让受光面转向指针。小圆看不出明暗，不算
func (f *field) turn(dt float64) bool {
	i := f.sun(f.orbs)
	if i < 0 || f.orbs[i].r <= 30 {
		return false
	}
	o, to := f.orbs[i], sunlight
	if f.hand != nil {
		qx, qy := f.hand.x-o.x, f.hand.y-o.y
		far := max(math.Hypot(qx, qy), o.r*2)
		to = point{qx / far * lean, qy / far * lean}
	}
	if math.Hypot(to.x-f.light.x, to.y-f.light.y)+math.Hypot(f.vlight.x, f.vlight.y) < .004 {
		return false
	}
	spring(&f.light.x, &f.vlight.x, to.x, 60, 12, dt)
	spring(&f.light.y, &f.vlight.y, to.y, 60, 12, dt)
	return true
}

// advance 往前走一小段时间。返回还有没有东西在动
func (f *field) advance(dt float64) (busy bool) {
	for i, o := range f.orbs {
		b := &f.bodies[i]
		tx, ty := 0.0, 0.0
		if f.hand != nil {
			qx, qy := f.hand.x-o.x, f.hand.y-o.y
			l := math.Hypot(qx, qy)
			k := tug * (1 - smooth(o.r, o.r+near, l)) / max(l, o.r/2)
			tx, ty = qx*k, qy*k
		}
		// 收紧的量是比例，乘上半径才和像素能比
		off := math.Hypot(tx-b.x, ty-b.y) + math.Abs(b.s)*o.r
		if off+(math.Hypot(b.vx, b.vy)+math.Abs(b.vs)*o.r)/10 < .1 {
			*b = body{x: tx, y: ty}
			continue
		}
		spring(&b.x, &b.vx, tx, pull, drag, dt)
		spring(&b.y, &b.vy, ty, pull, drag, dt)
		spring(&b.s, &b.vs, 0, pull, drag, dt)
		busy = true
	}
	return busy
}

func (f *field) raster(w, h float64) {
	f.w, f.h = w, h
	f.cells = []cell{}
	// 照眼睛看到的次序连：先从上到下，同一排的从左到右。只连同一排的：竖着连会从字上穿过去
	var chain []orb
	for _, o := range f.orbs {
		if o.linked {
			chain = append(chain, o)
		}
	}
	slices.SortFunc(chain, func(a, b orb) int {
		d := a.x - b.x
		if math.Abs(a.y-b.y) > 24 {
			d = a.y - b.y
		}
		return int(math.Copysign(1, d))
	})
	var links [][2]point
	for i := 1; i < len(chain); i++ {
		if math.Abs(chain[i].y-chain[i-1].y) < 24 {
			links = append(links, [2]point{chain[i-1].point, chain[i].point})
		}
	}
	for row := 0; float64(row)*pitch < h; row++ {
		y := (float64(row) + .5) * pitch
		var close []int
		for i, o := range f.orbs {
			if math.Abs(y-o.y) <= o.r {
				close = append(close, i)
			}
		}
		if len(close)+len(links) == 0 {
			continue
		}
		for col := 0; float64(col)*pitch < w; col++ {
			p := point{(float64(col) + .5) * pitch, y}
			c := cell{point: p, on: -1}
			for _, i := range close {
				if l := math.Hypot(p.x-f.orbs[i].x, p.y-f.orbs[i].y); l < f.orbs[i].r {
					c.on, c.far = i, l
				}
			}
			if c.on < 0 && !slices.ContainsFunc(links, func(l [2]point) bool { return segment(p, l[0], l[1]) < pitch*.6 }) {
				continue
			}
			c.gate = gate(col, row)
			if c.on < 0 {
				// 隔行的门槛高一半，线就断成虚的：不管落在哪一行，都照密的那行画
				c.gate = gate(col, row&^1)
			}
			f.cells = append(f.cells, c)
		}
	}
}

// square 填一个对齐到实际像素的小方块，动着的点也是利落的
func square(p *ui.Painter, x, y, size float64, c s.Color) {
	k := float64(p.Scale())
	snap := func(v float64) float32 { return float32(math.Round(v*k) / k) }
	if d := snap(size); d > 0 {
		p.Fill(ui.Rect{X: snap(x), Y: snap(y), W: d, H: d}, c, 0)
	}
}

func (f *field) paint(p *ui.Painter, r ui.Rect) {
	if f.cells == nil || f.w != float64(r.W) || f.h != float64(r.H) {
		f.raster(float64(r.W), float64(r.H))
	}
	dark := p.Theme().Dark
	for _, c := range f.cells {
		x, y, dense, half, ink, tight := c.x, c.y, lineDense, dot/2, dotHalo, 0.0
		if c.on >= 0 {
			o, b := f.orbs[c.on], f.bodies[c.on]
			q := point{x - o.x, y - o.y}
			tight = b.s
			if o.lit(q) {
				dense = o.shade(q, f.light, dark)
				// 月亮整个用淡的那种点
				if ink = dotCore; o.current {
					ink = accent
				} else if o.id == moonID {
					ink = dotHalo
				}
			} else {
				dense = darkSide * o.density
			}
			half *= clamp01(1 - (c.far-o.r*(1-tight))/pitch)
			x, y = x+b.x, y+b.y
		}
		if dense*(1+pack*tight) < c.gate {
			continue
		}
		square(p, float64(r.X)+x-pitch/2+dot/2-half, float64(r.Y)+y-pitch/2+dot/2-half, half*2, ink)
	}
}

const moonID = "moon"
