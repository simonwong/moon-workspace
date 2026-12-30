package screen

import (
	"math"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"moon-workspace/internal/pomo"
	"moon-workspace/internal/session"
)

// 番茄钟的背景。专注时海从窗口底下慢慢灌满，水位就是走了几成；到点退潮，升起一枚小月亮，留在背景里。
// 全用 2 一格的小方块画，和小月亮、小猫一样细。只有水面在晃，水里的花纹不动，水漫到哪里就露到哪里。月亮放在固定的地方，铺在字后面，加新的旧的不动。
//
// 深浅是试出来的：衬在最淡的那种字底下还有 4.5:1，再深一档就不够了，见 TestSeaRead。

const (
	// moonBox 是一枚小月亮连同周围空一点有多大
	moonBox = 48.0
	// settleS、drainS 是到点退潮连着月亮升起来、中途停下退掉各要多久，秒
	settleS, drainS = float64(2.5), float64(1.6)
)

var (
	seaDeep = s.LightDark(s.Hex("#e6f4fc"), s.Hex("#152228"))
	seaLine = s.LightDark(s.Hex("#d1eefc"), s.Hex("#132b35"))
	// 小月亮，几种深浅都挨得很近，和面板里的 moonWarm 一家。深色下不能亮，字要读得清；暗下来的黄是褐色，像块饼干，所以换成银蓝的月光。
	// 是不是月亮全看小坑和背光的边：深色下压暗，浅色下黄一点，都已经到字能读的头了
	moonPale = s.LightDark(s.Hex("#f6ebcb"), s.Hex("#222a32"))
	moonGlow = s.LightDark(s.Hex("#f8efd3"), s.Hex("#232a33"))
	moonDusk = s.LightDark(s.Hex("#fae9ba"), s.Hex("#1d242b"))
	moonPit  = s.LightDark(s.Hex("#fbe9b3"), s.Hex("#171d23"))
)

// moonSeats 是一枚一枚坐哪：把各种内容、四种窗口、三个页面画了一遍，挑常空着、又离已有的最远的地方。
// 加新的只是往后多取一个，前面的不动。
var moonSeats = [][2]float64{
	{0.259, 0.066}, {0.000, 1.000}, {0.711, 0.747}, {0.793, 0.000}, {0.378, 1.000}, {0.994, 0.572}, {0.000, 0.435}, {0.461, 0.445},
	{0.537, 0.007}, {0.000, 0.000}, {0.911, 0.871}, {0.713, 0.365}, {0.214, 0.622}, {0.586, 0.994}, {0.949, 0.253}, {0.752, 0.991},
	{0.465, 0.741}, {0.000, 0.744}, {0.157, 0.934}, {0.836, 0.565}, {0.623, 0.566}, {0.418, 0.069}, {0.675, 0.062}, {0.296, 0.812},
	{0.578, 0.383}, {0.586, 0.747}, {1.000, 0.756}, {0.293, 0.377}, {0.133, 0.000}, {0.370, 0.629}, {1.000, 0.000}, {0.925, 0.445},
}

// seaLeft 是从哪里开始放：侧边栏是实的，会盖住后面，所以一直从它右边算起，首页也一样，换页时才不挪。
func seaLeft(w float64) float64 {
	switch {
	case w <= 640:
		return 60
	case w <= 980:
		return 160
	}
	return 248
}

// moonSpots 是头 n 枚小月亮的左上角。
func moonSpots(w, h float64, n int) []point {
	out := make([]point, min(n, len(moonSeats)))
	for i := range out {
		q := moonSeats[i]
		out[i] = point{mix(seaLeft(w)+12, w-moonBox-20, q[0]), mix(BarTall+8, h-moonBox-14, q[1])}
	}
	return out
}

// tide 是海这一刻的样子。
type tide struct {
	// level 是水位，0 到 1；t 是水波走到第几秒；rise 是新月亮升了几成
	level, t, rise float64
	// next 是过多久再画，0 是不用再画
	next time.Duration
	w, h float64
}

// top 是 x 处的水面有多高
func (d tide) top(x float64) float64 {
	return mix(d.h+12, BarTall+6, d.level) + 5*math.Sin(x/118+d.t*.10) + 3*math.Sin(x/47-d.t*.13) + 1.5*math.Sin(x/23+d.t*.19)
}

// edge 把水面从 from 到 to 分成一段一段平的，两像素一列，高低是整像素。
func (d tide) edge(from, to float64, each func(x, w, y float64)) {
	x, at := from, math.Inf(1)
	for q := from; q < to; q += finePitch {
		// 细浪一起一伏差三像素，有的地方平一点
		c := q + finePitch/2
		y := d.top(c) + 1.5*math.Sin(c/4+d.t*.21)*(.65+.35*math.Sin(c/83-d.t*.07))
		y = math.Round(y)
		if y != at && q > from {
			each(x, q-x, at)
			x = q
		}
		at = y
	}
	each(x, to-x, at)
}

type sea struct {
	v *view
	// el 是水，moonsEl 是小月亮：水一秒画一次，月亮不动就不用跟着画
	el, moonsEl ui.Element
	// runs 是这一次的水面，留着地方给下一次用；marks 是水里的花纹，照 marked 排的
	runs   [][3]float64
	marks  []ui.Rect
	marked markKey
	moons  []pomo.Done
	// hidden 是窗口现在看不见：不排下一次，露出来再画
	hidden func() bool
}

// sea 铺在所有东西后面。
func (v *view) seaBack() {
	hidden := ui.Current().WindowHidden()
	b := &sea{v: v, hidden: hidden.Peek}
	v.sea = b
	layer := func(paint func(*ui.Painter, ui.Rect)) ui.Element {
		return ui.Box().Style(s.Position(s.Absolute), s.Insets(0)).PassThrough(true).AccessHidden(true).Draw(paint)
	}
	b.el, b.moonsEl = layer(b.paint), layer(b.paintMoons)
	type state struct {
		run   pomo.Running
		moons int
		space string
		away  bool
	}
	ui.Watch(func() state {
		all := v.s.Moons()
		b.moons = all
		return state{v.s.Pomo().Run.Get(), len(all), v.s.Space().ID, hidden.Get()}
	}, func(_, _ state) { b.repaint() })
}

func (b *sea) repaint() {
	b.el.Repaint()
	b.moonsEl.Repaint()
	if b.v.catBack != (ui.Element{}) {
		b.v.catBack.Repaint()
	}
}

// at 是这一刻的海，连同窗口多大
func (b *sea) at(p *ui.Painter) tide {
	clock, size := b.v.s.Pomo(), ui.Untrack(b.v.size.Get)
	d := tideAt(p.Now(), clock.Run.Peek(), clock.Last(), p.ReduceMotion())
	d.w, d.h = float64(size.Width), float64(size.Height)
	if b.hidden() {
		d.next = 0
	}
	return d
}

// tideAt 只看时间：窗口收着时不用画，回来就是当时的样子。
func tideAt(now time.Time, run pomo.Running, last session.Turn, still bool) tide {
	d := tide{rise: 1}
	if run.State == pomo.Held {
		// 停着：水停在那一刻，一动不动，也不用再画
		d.level = run.Part(now)
		if !still {
			d.t = run.Gone(now).Seconds()
		}
		return d
	}
	if run.State == pomo.Focus {
		gone := now.Sub(run.Began)
		d.level, d.t, d.next = run.Part(now), gone.Seconds(), time.Second
		if still {
			// 不要连续的动，一分钟换一张静止的
			d.level, d.t, d.next = run.Part(run.Began.Add(gone.Truncate(time.Minute))), 0, time.Minute-gone%time.Minute
		}
		return d
	}
	gone, long := now.Sub(last.At).Seconds(), drainS
	if last.Rose != "" {
		long = settleS
	}
	if still || last.At.IsZero() || gone < 0 || gone >= long {
		return d
	}
	k := gone / long
	d.t, d.next = now.Sub(last.Was.Began).Seconds(), 33*time.Millisecond
	if last.Rose == "" {
		d.level = last.Level * (1 - smooth(0, 1, k))
	} else {
		d.level, d.rise = last.Level*(1-smooth(0, .75, k)), smooth(.1, 1, k)
	}
	return d
}

func (b *sea) paint(p *ui.Painter, _ ui.Rect) {
	d := b.at(p)
	if d.next > 0 {
		p.RepaintAfter(d.next)
	}
	if d.level > 0 {
		b.water(p, d)
	}
}

// rising 是最新那枚正在升起来
func (b *sea) rising(d tide) bool {
	n := min(len(b.moons), len(moonSeats))
	return n > 0 && d.rise < 1 && b.moons[n-1].ID == b.v.s.Pomo().Last().Rose
}

func (b *sea) paintMoons(p *ui.Painter, _ ui.Rect) {
	d := b.at(p)
	moons := moonSpots(d.w, d.h, len(b.moons))
	if b.rising(d) {
		if d.next > 0 {
			p.RepaintAfter(d.next)
		}
		n := len(moons)
		moons[n-1].y = mix(d.h+10, moons[n-1].y, d.rise)
	}
	for _, q := range moons {
		paintMoon(p, q.x+moonBox/2, q.y+moonBox/2, smallMoon, moonFaint)
	}
}

// markKey 说花纹是给多大的窗口、几枚小月亮排的
type markKey struct {
	w, h  float64
	moons int
}

// ripples 是水里的花纹。一直在那里，水漫到哪里就露到哪里；窗口和小月亮没变就不用重排。
func (b *sea) ripples(k markKey) []ui.Rect {
	if b.marked == k {
		return b.marks
	}
	b.marked, b.marks = k, nil
	moons := moonSpots(k.w, k.h, k.moons)
	put := func(x, y, w float64) {
		b.marks = append(b.marks, ui.Rect{X: float32(x), Y: float32(y), W: float32(w), H: fineDot})
	}
	free := func(x, y, w float64) bool {
		return !slices.ContainsFunc(moons, func(q point) bool { return math.Hypot(x+w/2-q.x-moonBox/2, y-q.y-moonBox/2) < (moonBox+w)/2+6 })
	}
	// 一个两个三个连着的小弧，七格宽、两格高，散得很开：再密，列表页的字后面就热闹了
	const c, wide, tall = finePitch, 64.0, 22.0
	for row := 0.0; row*tall < k.h; row++ {
		for col := -1.0; col*wide < k.w; col++ {
			n := 1 + math.Floor(hash(col, row, 6)*3)
			x := math.Floor((col+math.Mod(row, 2)/2+hash(col, row, 7)*.4)*wide/c) * c
			y := row*tall + math.Floor(hash(col, row, 8)*4)*c
			if hash(col, row, 5) > .38 || !free(x, y, n*7*c) {
				continue
			}
			for ; n > 0; n-- {
				put(x, y, c)
				put(x+c, y+c, 5*c)
				x += 7 * c
			}
			put(x, y, c)
		}
	}
	return b.marks
}

// fish 是朝右游的小鱼，一行一段一段的：从第几格起、连着几格。朝左的反过来
var fish = [][][2]float64{
	{{0, 2}, {5, 3}},
	{{1, 2}, {4, 5}},
	{{2, 8}},
	{{1, 2}, {4, 5}},
	{{0, 2}, {5, 3}},
}

// 小鱼多长多高
const fishLong, fishTall = 10 * finePitch, 5 * finePitch

// water 画水：先铺水，再画水面一道细线，然后是疏疏的花纹和几条小鱼，都只比水深一点点。
func (b *sea) water(p *ui.Painter, d tide) {
	fill := func(x, y, w, h float64, c s.Color) {
		p.Fill(ui.Rect{X: float32(x), Y: float32(y), W: float32(w), H: float32(h)}, c, 0)
	}
	b.runs = b.runs[:0]
	low := 0.0
	d.edge(0, d.w, func(x, w, y float64) {
		b.runs = append(b.runs, [3]float64{x, w, y})
		low = max(low, y)
	})
	fill(0, low, d.w, max(0, d.h-low), seaDeep)
	for _, r := range b.runs {
		fill(r[0], r[2], r[1], low-r[2], seaDeep)
		fill(r[0], r[2], r[1], finePitch, seaLine)
	}
	n := len(b.moons)
	if b.rising(d) {
		n--
	}
	for _, m := range b.ripples(markKey{d.w, d.h, n}) {
		if float64(m.Y) > d.top(float64(m.X+m.W/2))+14 {
			p.Fill(m, seaLine, 0)
		}
	}
	// 几条小鱼慢慢游
	left, moons := seaLeft(d.w), moonSpots(d.w, d.h, n)
	for i, f := range [][2]float64{{.30, .90}, {.62, .72}, {.45, .50}, {.80, .36}} {
		way := 1 - 2*float64(i%2)
		x := math.Mod(math.Mod(left+(d.w-left)*f[0]+way*(d.t*.8-300), d.w)+d.w, d.w)
		x, y := math.Floor(x/finePitch)*finePitch, math.Floor(mix(BarTall, d.h, f[1])/finePitch)*finePitch
		if y < d.top(x)+20 || slices.ContainsFunc(moons, func(q point) bool {
			return math.Hypot(x+fishLong/2-q.x-moonBox/2, y+fishTall/2-q.y-moonBox/2) < moonBox/2+16
		}) {
			continue
		}
		fill(x-6, y-6, fishLong+12, fishTall+12, seaDeep)
		for row, line := range fish {
			for _, q := range line {
				at := q[0]
				if way < 0 {
					at = 10 - q[0] - q[1]
				}
				fill(x+at*finePitch, y+float64(row)*finePitch, q[1]*finePitch, finePitch, seaLine)
			}
		}
	}
}

// catPad 是小猫背后淡淡垫的一层：字滚到这里就让开。水漫上来时，水面以下跟着水的颜色，不然露出一团白。
func (v *view) catPad(p *ui.Painter, r ui.Rect) {
	pad := func(c s.Color) {
		p.Transform(ui.Scaling(1, r.H/r.W).Around(r.X+r.W/2, r.Y+r.H/2), func() {
			q := ui.Rect{X: r.X, Y: r.Y + (r.H-r.W)/2, W: r.W, H: r.W}
			p.FillRadialGradient(q, ui.RadialGradient{Radius: r.W / 2, Stops: []ui.GradientStop{{Color: c, At: 0}, {Color: c, At: .56}, {Color: c.Alpha(0), At: 1}}}, 0)
		})
	}
	d := v.sea.at(p)
	if d.next > 0 {
		p.RepaintAfter(d.next)
	}
	low, high := math.Inf(1), math.Inf(-1)
	from, to := math.Floor(float64(r.X)/finePitch)*finePitch, float64(r.X+r.W)
	d.edge(from, to, func(_, _, y float64) { low, high = min(low, y), max(high, y) })
	switch {
	case d.level == 0 || low >= float64(r.Y+r.H):
		pad(bgCanvas)
	case high <= float64(r.Y):
		pad(seaDeep)
	default:
		// 水面正好从这里过，一条一条地分开
		d.edge(from, to, func(x, w, y float64) {
			top := clamp(float32(y), r.Y, r.Y+r.H)
			p.Clip(ui.Rect{X: float32(x), Y: r.Y, W: float32(w), H: top - r.Y}, 0, func() { pad(bgCanvas) })
			p.Clip(ui.Rect{X: float32(x), Y: top, W: float32(w), H: r.Y + r.H - top}, 0, func() { pad(seaDeep) })
		})
	}
}
