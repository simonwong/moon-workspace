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

type point struct{ x, y float64 }

// orb 是一个圆。density 是点亮多少格，没点亮的留淡淡一小点；phase 是像月亮那样亮了几成，1 是全亮；current 是最前面那件；linked 的连成一串。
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
	// lineDense 是连线有多密
	lineDense = .8
	// hint 是没点亮的格子里留的那一点，小小的，看得出是个整圆
	hint = 1.0
	// earthshine 是月亮停进顶栏以后，没亮的那面有多淡
	earthshine = .2
	// thinner 是光转过去时，月亮要疏的地方点小几成
	thinner = .3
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

// thin 是圆面上一点要疏几成。
// 浅色下点比底暗，受光的地方疏；深色下点比底亮，反过来，背光的地方疏。
func (o orb) thin(q, light point, dark bool) float64 {
	nx, ny := q.x/o.r, q.y/o.r
	nz := math.Sqrt(max(0, 1-nx*nx-ny*ny))
	lz := math.Sqrt(max(0, 1-light.x*light.x-light.y*light.y))
	lit := nx*light.x + ny*light.y + nz*lz
	if dark {
		return smooth(-.8, .15, -lit)
	}
	return smooth(.35, 1, lit)
}

// 月亮斜着缺，像傍晚天上那样
var tilt = point{math.Cos(.35), math.Sin(.35)}

// lit 是一格亮了几成：明暗的界线正好从这格过，就只亮一部分
func (o orb) lit(q point) float64 {
	if o.phase >= 1 || o.phase <= 0 {
		return math.Round(o.phase)
	}
	across, along := (q.x*tilt.x+q.y*tilt.y)/o.r, (q.y*tilt.x-q.x*tilt.y)/o.r
	return clamp01((across-(1-2*o.phase)*math.Sqrt(max(0, 1-along*along)))*o.r/pitch + .5)
}

// bright 是亮的那面的轮廓，圆心在 x、y
func (o orb) bright(x, y float64) *ui.Path {
	const n = 32
	path := new(ui.Path)
	at := func(across, along float64) (float32, float32) {
		return float32(x + (across*tilt.x-along*tilt.y)*o.r), float32(y + (across*tilt.y+along*tilt.x)*o.r)
	}
	// 从尖上沿着外圈走到另一头，再沿着明暗的界线走回来
	path.MoveTo(at(0, -1))
	for i := 1; i < 2*n; i++ {
		sin, cos := math.Sincos(math.Pi * (float64(i)/n - .5))
		if i > n {
			cos *= 2*o.phase - 1
		}
		path.LineTo(at(cos, sin))
	}
	return path.Close()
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
	v    *view
	el   ui.Element
	w, h float64
	// base 是格子对着哪一点排：第一个圆的圆心。圆心在格子的角上，圆才四面一样
	base  point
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
	// small 是整个缩小到几成了，1 是停在顶栏里，没有就是不缩
	small func() float64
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
	if len(to) > 0 {
		f.base = to[0].point
	}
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
		e := float64(easeOut(float32(t)))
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
	// 从左上角外面开始数，免得漏掉半格
	left, top := math.Mod(f.base.x, pitch)-pitch, math.Mod(f.base.y, pitch)-pitch
	for row := 0; top+float64(row)*pitch < h; row++ {
		y := top + (float64(row)+.5)*pitch
		var close []int
		for i, o := range f.orbs {
			if math.Abs(y-o.y) <= o.r+pitch/2 {
				close = append(close, i)
			}
		}
		if len(close)+len(links) == 0 {
			continue
		}
		for col := 0; left+float64(col)*pitch < w; col++ {
			p := point{left + (float64(col)+.5)*pitch, y}
			c := cell{point: p, on: -1}
			for _, i := range close {
				if l := math.Hypot(p.x-f.orbs[i].x, p.y-f.orbs[i].y); l < f.orbs[i].r+pitch/2 {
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

func (f *field) paint(p *ui.Painter, r ui.Rect) {
	if f.cells == nil || f.w != float64(r.W) || f.h != float64(r.H) {
		f.raster(float64(r.W), float64(r.H))
	}
	dark, small := p.Theme().Dark, 0.0
	if f.small != nil {
		small = f.small()
	}
	// 平时亮的那面是平的，明暗的界线只有圆缺那一条；光朝指针转过去，才看得出哪边受光
	turned := thinner * smooth(.1, .6, math.Hypot(f.light.x-sunlight.x, f.light.y-sunlight.y))
	// put 在左上角是 at 的一格里画一点，full 是整点多大，part 是只画几成。不满的靠着圆心那边放，圆边才连得上
	put := func(at, out point, full, part float64, ink s.Color) {
		full = snap(p, full)
		size := full * part
		if size < 1 {
			return
		}
		x := float64(r.X) + at.x + (dot-full)/2 + (full-size)*inward(out.x)
		y := float64(r.Y) + at.y + (dot-full)/2 + (full-size)*inward(out.y)
		square(p, x, y, size, ink.Alpha(1-float32(small)))
	}
	if i := f.sun(f.orbs); small > 0 && i >= 0 {
		// 缩小以后一点还不到一像素，会糊成条纹：点慢慢化掉，换成平的一枚
		o, ink := f.orbs[i], dotHalo.Alpha(float32(small))
		p.Fill(ui.Rect{X: r.X + float32(o.x-o.r), Y: r.Y + float32(o.y-o.r), W: float32(2 * o.r), H: float32(2 * o.r)}, dotHalo.Alpha(earthshine*float32(small)), float32(o.r))
		if o.phase > 0 {
			p.FillPath(o.bright(float64(r.X)+o.x, float64(r.Y)+o.y), ink)
		}
	}
	if small >= 1 {
		return
	}
	for _, c := range f.cells {
		at := point{c.x - pitch/2, c.y - pitch/2}
		if c.on < 0 {
			if lineDense >= c.gate {
				put(at, point{}, dot, 1, dotHalo)
			}
			continue
		}
		o, b := f.orbs[c.on], f.bodies[c.on]
		q := point{c.x - o.x, c.y - o.y}
		out := point{q.x / o.r, q.y / o.r}
		at.x, at.y = at.x+b.x, at.y+b.y
		// 圆边正好从这格过，就只画盖住的那一部分
		cover := clamp01((o.r*(1-b.s)-c.far)/pitch + .5)
		rest := cover > .4
		if o.id == moonID {
			// 月亮整个用淡的那种点
			if l := o.lit(q); l >= .4 {
				full := dot
				if turned > 0 {
					full *= 1 - turned*o.thin(q, f.light, dark)
				}
				put(at, out, full, cover*l, dotHalo)
				continue
			}
			// 没亮的那面隔一格留一点
			rest = rest && c.gate < .5
		} else if o.density*(1+pack*b.s) >= c.gate && (o.density >= 1 || cover > .75) {
			ink := dotCore
			if o.current {
				ink = accent
			}
			put(at, out, dot, cover, ink)
			continue
		}
		if rest {
			put(at, point{}, hint, 1, dotHalo)
		}
	}
}

// inward 是不满的一点往哪边靠，0 是左上，1 是右下，.5 居中。v 是离圆心几个半径
func inward(v float64) float64 {
	switch {
	case v < -.38:
		return 1
	case v > .38:
		return 0
	}
	return .5
}

const moonID = "moon"
