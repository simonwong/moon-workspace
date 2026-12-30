package screen

import (
	"fmt"
	"maps"
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"moon-workspace/internal/domain"
	"moon-workspace/internal/pomo"
)

// 番茄钟的面板：顶栏那扇小圆窗点开，就是同一扇窗放大了看，看的是一次月出。
// 上面是窗：专注时潮水涨，月亮从水平线下慢慢升起来，天从白天到傍晚、入夜；到点正好是满月挂在夜空，水上一道月光。
// 去歇着，月亮又慢慢落下去，天亮回来，一条小鱼从左游到右。
// 下面是两排八个位子，还没亮的只有一点影子；正在攒的那枚是同一颗月亮泡在水里，水和小圆窗里的一样高。
// 到点时一点光从月亮上落下来，把它点亮成一枚月亮。
// 停着时风停水平，月亮停在原处，颜色淡一档。
//
// 窗里全是像素画，格子和月亮一样细：水面一格一格地起伏，一秒动几下就够，不用一直画。

const (
	poolWide, poolTall = 264.0, 124.0
	pomoPad            = 8.0
	pomoWide           = poolWide + 2*pomoPad
	// 位子四个一排，seatTop 是第一排从面板顶上多远开始
	seatWide, seatTall = 60.0, 48.0
	seatGap            = 12.0
	seatTop            = pomoPad + poolTall + seatGap
	seatLeft           = pomoPad + (poolWide-seatWide*rowOf)/2
	rowOf              = pomo.Every
	seatsShown         = 2 * rowOf
	// clockSize 和首页的主句一样大：它是这个面板的主角
	clockSize = 40
	// faceEnds 是窗里的字写到多低，水再涨也不碰到它
	faceEnds = 74.0
	// 窗里的水最低、最高到几成
	poolLow, poolHigh = .15, .35
	// 月亮的中心：横在哪一列，从多低升到多高
	moonCol          = 107
	moonLow, moonTop = 124.0, 42.0
	// swayFor 是窗里多久动一下，twinkle 是到点以后星星和月光多久变一下
	swayFor, twinkle = 200 * time.Millisecond, 900 * time.Millisecond
	// 到点以后：一点光从月亮上落下来，碰到位子，位子亮起来。都是 settleS 的几成
	dropFrom, dropTo, litBy = .1, .42, .7
	// bigStars 是前几颗画大一点
	bigStars = 4
)

// poolLook 是一个时候的天和水：天顶、天边、远处的水、近处的水、水面的亮边。
type poolLook struct{ high, low, far, near, line s.Color }

var (
	// 白天、傍晚、夜里，中间慢慢过去。字只衬在天上，走到哪一刻都有 4.5:1，见 TestPomoPanelInks
	poolLooks = map[bool][3]poolLook{
		false: {
			{s.Hex("#e6f3fb"), s.Hex("#f6fafc"), s.Hex("#def0f9"), s.Hex("#cde8f5"), s.Hex("#a3d3e8")},
			{s.Hex("#ebe8f6"), s.Hex("#ffe3d0"), s.Hex("#ecdfe8"), s.Hex("#cfdcf0"), s.Hex("#abc4e2")},
			{s.Hex("#dddcf3"), s.Hex("#e6e4f6"), s.Hex("#ccd3ee"), s.Hex("#b9c6e8"), s.Hex("#98add9")},
		},
		true: {
			{s.Hex("#1b242d"), s.Hex("#212d36"), s.Hex("#1b343f"), s.Hex("#1f404d"), s.Hex("#386f83")},
			{s.Hex("#221f35"), s.Hex("#4a3038"), s.Hex("#2f3048"), s.Hex("#263a54"), s.Hex("#4a6685")},
			{s.Hex("#141428"), s.Hex("#1f1f3c"), s.Hex("#1c2646"), s.Hex("#1c2d4b"), s.Hex("#38557f")},
		},
	}
	starInk = s.LightDark(s.Hex("#c9a445"), s.Hex("#d8c993"))
	// glowInk 是水上的月光，sparkInk 是到点落下来的那点光
	glowInk  = s.LightDark(s.Hex("#f8e29a"), s.Hex("#d9ca98"))
	sparkInk = s.LightDark(s.Hex("#f0bf45"), s.Hex("#f4e4b0"))

	// ballInks 是泡在水里的月亮，大写的和 moonArt 里小写的一一对应，= 是半格；s 是水面
	ballInks = moonInks{
		'A': s.LightDark(s.Hex("#cdeaf7"), s.Hex("#2b6275")), 'B': s.LightDark(s.Hex("#bfe2f2"), s.Hex("#265869")),
		'M': s.LightDark(s.Hex("#acd6ea"), s.Hex("#214c5c")), 'C': s.LightDark(s.Hex("#a6d1e6"), s.Hex("#1f4857")),
		'O': s.LightDark(s.Hex("#93c4dc"), s.Hex("#1a3d4a")), '=': s.LightDark(s.Hex("#bfe2f2"), s.Hex("#265869")).Alpha(.45),
		's': seaInk,
	}
	fishInks = moonInks{
		'f': seaInk,
		'd': s.LightDark(s.Hex("#6fb0cc"), s.Hex("#346c83")),
		'w': s.LightDark(s.Hex("#eaf6fc"), s.Hex("#8fbccb")),
		'e': s.LightDark(s.Hex("#2f4a57"), s.Hex("#14232a")), 'l': s.Hex("#ffffff"),
	}
)

var (
	// 两下一换，尾巴就摆起来
	fishArt = [2][]string{{
		"......dfff....",
		"....ffffffff..",
		"f..ffffffffff.",
		"ff.fffffffleff",
		"ffffffddffeeff",
		".ffffddfffeeff",
		"ff.wffffffffff",
		"f..wwwwwfffff.",
		"....wwwwwwww..",
		"......wwww....",
	}, {
		"......dfff....",
		"....ffffffff..",
		"...ffffffffff.",
		".f.fffffffleff",
		".fffffddffeeff",
		".ffffddfffeeff",
		".f.wffffffffff",
		"...wwwwwfffff.",
		"....wwwwwwww..",
		"......wwww....",
	}}
	// stars 是夜里的天，从亮起来的先后排，横竖第几格。前面几颗大，后面是小点。月亮升到的地方空着
	stars = [][2]int{{84, 11}, {125, 27}, {71, 17}, {90, 32}, {127, 10}, {78, 24}, {95, 4}, {121, 36}, {68, 6}, {89, 20}, {112, 3}}
	// ripples 是水里的几道纹：从哪一格起，离水面几格，多长
	ripples = [][3]int{{10, 7, 7}, {35, 13, 5}, {58, 6, 4}, {74, 16, 8}, {122, 9, 5}, {18, 19, 6}}
)

// side 是这种外观下的那一色。混出来的颜色都从它混：成对的颜色数目有限，不能一边画一边造。
func side(c s.Color, dark bool) s.Color {
	if l, d, ok := c.Pair(); ok {
		if dark {
			return d
		}
		return l
	}
	return c
}

// lookAt 是月亮升到几成时的天和水。
func lookAt(up float64, dark bool) poolLook {
	from, to, k := 0, 1, smooth(.12, .5, up)
	if up > .5 {
		from, to, k = 1, 2, smooth(.55, .95, up)
	}
	a, b, t := poolLooks[dark][from], poolLooks[dark][to], float32(k)
	return poolLook{a.high.Mix(b.high, t), a.low.Mix(b.low, t), a.far.Mix(b.far, t), a.near.Mix(b.near, t), a.line.Mix(b.line, t)}
}

// skyAt 是离窗顶 y 那么远的天：越靠近水平线越像天边，一条一条地变。
func (l poolLook) skyAt(y float64) s.Color {
	return l.high.Mix(l.low, float32(smooth(0, poolTall*(1-poolLow), y)))
}

// paintBall 是正在攒的那枚：还没亮的月亮，水从底下漫上来，和小圆窗一样，水有多高就是走了几成。
// lit 是有多少已经亮成月亮，从顶上那一点往下漫，最前面一道最亮；漫过的先亮着，之后再一起暗回平常的样子。
func paintBall(p *ui.Painter, x, y, part, lit float64) {
	n := len(smallMoon)
	rows := make([]string, n)
	top := n - max(1, int(math.Round(float64(n)*part)))
	ink := maps.Clone(ballInks)
	ink['!'] = moonLit['a']
	if lit > 0 {
		maps.Copy(ink, moonLit)
	} else {
		maps.Copy(ink, moonDim)
	}
	for j := range n {
		row := make([]byte, n)
		for i := range n {
			far := math.Hypot(float64(i-n/2), float64(j)) - lit*float64(n+3)
			c := smallMoon.at(i, j)
			switch {
			case c == '.', lit > 0 && far < -1.5:
			case lit > 0 && far < 0:
				c = '!'
			case c == '-' && j >= top:
				c = '='
			case j == top:
				c = 's'
			case j > top:
				c -= 'a' - 'A'
			}
			row[i] = c
		}
		rows[j] = string(row)
	}
	paintArt(p, x-smallMoon.size()/2, y-smallMoon.size()/2, rows, ink)
}

// seatsFrom 是眼前两排从第几枚开始：满了两排再来，最早的一排收上去，底下腾出一排空的。
func seatsFrom(done int, going bool) int {
	if going {
		done++
	}
	return max(0, (done-seatsShown+rowOf-1)/rowOf*rowOf)
}

type pomoPanel struct {
	v  *view
	el ui.Element
	// now 每秒走一下，moons 是今天全部的小月亮，at 是指着第几个位子
	now   *ui.Signal[time.Time]
	moons *ui.Memo[[]pomo.Done]
	at    *ui.Signal[int]
	// quit 是正指着、或者键盘走到了“停下”
	quit *ui.Signal[bool]

	// up 是画面上月亮升到几成，慢慢追着该有的走；seen 是上次画是什么时候，moving 是那时还在追
	up     float64
	seen   time.Time
	moving bool
	// wind 是浪有多大，停着时风停了，水面平下来；sway 是浪走到第几秒，只在有风时走
	wind, sway float64
	// shine 是每个位子指着时亮了几成
	shine [seatsShown]float64
}

func (b *pomoPanel) run() pomo.Running { return b.v.s.Pomo().Run.Get() }

// from 是眼前第一个位子放的是第几枚
func (b *pomoPanel) from() int {
	run := b.run()
	return seatsFrom(len(b.moons.Get()), run.State == pomo.Focus || run.State == pomo.Held)
}

// pomoPop 把面板挂在小圆窗上。
func (v *view) pomoPop(anchor ui.Element, open *ui.Signal[bool]) {
	ui.PopoverBase(anchor, open, func(panel ui.Element) {
		b := &pomoPanel{v: v, now: ui.NewSignal(v.c.Now()), at: ui.NewSignal(-1), quit: ui.NewSignal(false), up: -1}
		b.moons = ui.NewMemoFunc(func() []pomo.Done { return pomo.Today(v.s.Pomo().Moons.Get(), v.s.Now.Get()) }, same)
		b.tick()
		panel.Role(ui.RoleDialog).Label("番茄钟").Style(
			s.Width(pomoWide), s.Padding(pomoPad), s.Align(s.Stretch), s.Radius(radiusPanel), s.Background(bgRaised), s.Shadow(rim, shine, lift, float),
			// 从小圆窗里长出来
			s.Origin(.93, -.02), s.Enter(s.Opacity(0), s.Scale(.9)), s.Exit(s.Opacity(0), s.Scale(.96)),
			ui.Animate(&ui.Transition{Opacity: true, Pose: true, Animation: timing(riseFor, 0), ExitDuration: fadeFor}),
		)
		panel.Children(func() {
			b.el = ui.Box().Style(s.Position(s.Absolute), s.Insets(0)).PassThrough(true).AccessHidden(true).Draw(b.paint)
			ui.Watch(func() [2]any { return [2]any{b.run(), b.at.Get()} }, func(_, _ [2]any) { b.el.Repaint() })
			hidden := ui.Current().WindowHidden()
			ui.Watch(func() [2]any { return [2]any{len(b.moons.Get()), hidden.Get()} }, func(_, _ [2]any) { b.el.Repaint() })
			b.face()
			b.seats()
			ui.Text(b.say).Style(s.Height(20), flow, faint, s.FontSize(textSM), s.TextAlign(s.Center), s.SingleLine(true), s.PaddingX(8), s.Shrink(0))
			b.buttons()
		})
		// 在面板里看见过“歇好了”，关上就不再说
		ui.OnCleanup(func() { v.s.Pomo().Rested.Set(false) })
	}, ui.Placement{Align: s.End, Offset: 10, EdgeMargin: 12})
}

// tick 让钟一秒走一下，对着结束的时刻。
func (b *pomoPanel) tick() {
	stop := func() {}
	var next func()
	next = func() {
		b.now.Set(b.v.c.Now())
		run := b.v.s.Pomo().Run.Peek()
		if run.State != pomo.Focus && run.State != pomo.Rest {
			return
		}
		wait := run.Ends.Sub(b.now.Peek()) % time.Second
		if wait <= 0 {
			wait = time.Second
		}
		stop = b.v.c.After(wait+time.Millisecond, next)
	}
	ui.Watch(b.run, func(_, _ pomo.Running) { stop(); next() })
	ui.OnCleanup(func() { stop() })
}

// clock 是窗里写的钟
func (b *pomoPanel) clock() string {
	run, left := b.run(), pomo.FocusFor
	switch run.State {
	case pomo.Rang:
		return "到点了"
	case pomo.Focus, pomo.Held, pomo.Rest:
		left = run.Left(b.now.Get())
	}
	n := int((left + time.Second - 1) / time.Second)
	return fmt.Sprintf("%02d:%02d", n/60, n%60)
}

// under 是钟下面那句：给哪件事，或者现在怎么了
func (b *pomoPanel) under() string {
	run := b.run()
	task := func(t *domain.Task) string {
		if t == nil {
			return "专注一会儿"
		}
		return t.Say
	}
	switch run.State {
	case pomo.Focus:
		return task(b.v.s.Bench.Get().Tasks.Get(run.Task))
	case pomo.Held:
		return "暂停中"
	case pomo.Rang:
		if n := len(b.moons.Get()); n > 0 && n%rowOf == 0 {
			return "满一排了，多歇一会儿"
		}
		return "多了一枚月亮"
	case pomo.Rest:
		return "歇一会儿"
	}
	if b.v.s.Pomo().Rested.Get() {
		return "歇好了"
	}
	return task(b.v.s.PomoTask())
}

func (b *pomoPanel) face() {
	ui.Column().Style(s.Height(poolTall), s.Shrink(0), s.Padding(12, 16), s.Align(s.Start)).Children(func() {
		rang := func() bool { return b.run().State == pomo.Rang }
		held := func() bool { return b.run().State == pomo.Held }
		ui.Text(b.clock).Role(ui.RoleTimer).Style(s.FontSize(clockSize), s.FixedLineHeight(44), s.FontWeight(600), s.LetterSpacing(-.8), nums, s.NoWrap(true),
			s.When(rang, s.FontSize(textHead)), s.When(held, muted))
		ui.Text(b.under).Style(muted, s.FontSize(textSM), s.FixedLineHeight(18), s.SingleLine(true), s.MaxWidth(150)).TooltipTruncated()
	})
}

// seats 是八个位子。画在底下那一层，这里只管指着谁、读屏念什么。
func (b *pomoPanel) seats() {
	ui.Column().Role(ui.RoleGroup).Label(func() string { return fmt.Sprintf("今天的小月亮，%d 枚", len(b.moons.Get())) }).
		Style(s.MarginTop(seatGap), s.PaddingX(seatLeft-pomoPad), s.Shrink(0)).Children(func() {
		for r := range seatsShown / rowOf {
			ui.Row().Children(func() {
				for c := range rowOf {
					i := r*rowOf + c
					ui.Box().Role(ui.RoleImage).Label(func() string { return b.name(i) }).Style(s.Size(seatWide, seatTall)).OnHover(func(in bool) {
						if in {
							b.at.Set(i)
						} else if b.at.Peek() == i {
							b.at.Set(-1)
						}
					})
				}
			})
		}
	})
}

// name 是第 i 个位子里是什么
func (b *pomoPanel) name(i int) string {
	n, all := b.from()+i, b.moons.Get()
	if n < len(all) {
		d := all[n]
		say := d.At.Local().Format("15:04")
		wb := b.v.s.Bench.Get()
		if t := wb.Tasks.Get(d.Task); t != nil {
			say += "，" + t.Say
		}
		if d.Space != b.v.s.Space().ID {
			for _, sp := range wb.SpaceList() {
				if sp.ID == d.Space {
					say += "（" + sp.Name + "）"
				}
			}
		}
		return say
	}
	if run := b.run(); n == len(all) && (run.State == pomo.Focus || run.State == pomo.Held) {
		return "正在攒的这一枚"
	}
	return "空位"
}

// say 是位子下面那一行。平时空着，画面已经说清楚了；指着哪枚就写那枚，走着一排最后一个、满了两排才说一句。
func (b *pomoPanel) say() string {
	run, n := b.run(), len(b.moons.Get())
	if b.quit.Get() {
		return "停下的话，这个不算"
	}
	if i := b.at.Get(); i >= 0 {
		if t := b.name(i); t != "空位" {
			return t
		}
	}
	switch {
	case (run.State == pomo.Focus || run.State == pomo.Held) && (n+1)%rowOf == 0:
		return fmt.Sprintf("走完这个就满一排，能歇 %d 分钟", pomo.LongFor/time.Minute)
	case run.State == pomo.Idle && n > 0 && n%seatsShown == 0:
		return "今天满两排了"
	}
	return ""
}

// buttons 是这时能做的。换了一组，焦点还在第一个上，一直按空格就能走完一轮。
func (b *pomoPanel) buttons() {
	v, p := b.v, b.v.s.Pomo()
	first := true
	ui.Row().Style(s.Gap(8), s.PaddingTop(8), s.Shrink(0)).Children(func() {
		ui.DynamicOn(func() pomo.State { return b.run().State }, func(at pomo.State) {
			tall := s.Of(s.MinHeight(controlLG), s.Radius(radiusCard))
			add := func(t tone, label string, do func()) ui.Element {
				return v.button(t, label, func() { b.quit.Set(false); do() }).Style(tall)
			}
			stop := func() {
				el := add(ghost, "停下", p.Stop).Label("停下，这个不算").OnHover(b.quit.Set)
				ui.Watch(el.FocusVisible, func(on, _ bool) { b.quit.Set(on) })
			}
			var main ui.Element
			switch at {
			case pomo.Focus:
				main = add(secondary, "暂停", p.Hold)
				stop()
			case pomo.Held:
				main = add(primary, "继续", p.Go)
				stop()
			case pomo.Rang:
				main = add(primary, ui.Untrack(v.breakLabel), p.Rest)
				add(secondary, "再来一个", v.s.StartPomo)
				add(ghost, "不歇了", p.Stop)
			case pomo.Rest:
				main = add(secondary, "再来一个", v.s.StartPomo)
				add(ghost, "不歇了", p.Stop)
			default:
				main = add(primary, "开始", v.s.StartPomo)
			}
			main.Style(s.Grow(1))
			if first {
				main.AutoFocus(quietly)
			} else if !v.c.FocusTakesText() {
				// 等这一组换完再给，不然焦点会留在原来那个的位置上；正在别处打字就不抢
				v.c.Post(func() { main.Focus(ui.FocusOptions{PreventScroll: true}) })
			}
			first = false
		})
	})
}

// ———— 画 ————

// seatAt 是第 i 个位子的中心，从面板左上角算
func seatAt(i int) (x, y float64) {
	return seatLeft + (float64(i%rowOf)+.5)*seatWide, seatTop + (float64(i/rowOf)+.5)*seatTall
}

// moonUp 是月亮该升到几成。天、水、星星、月光都跟着它走：专注时升上来，到点在最高处，歇着时落回去。
func moonUp(run pomo.Running, now time.Time) float64 {
	switch run.State {
	case pomo.Focus, pomo.Held:
		return run.Part(now)
	case pomo.Rang:
		return 1
	case pomo.Rest:
		return 1 - smooth(0, 1, run.Part(now))
	}
	return 0
}

// chase 让 at 往 to 追一步，差得很少就直接到。还没到就是真。
func chase(at *float64, to, speed, dt float64) bool {
	*at = mix(*at, to, 1-math.Exp(-speed*dt))
	if math.Abs(to-*at) < .004 {
		*at = to
	}
	return *at != to
}

func (b *pomoPanel) paint(p *ui.Painter, r ui.Rect) {
	clock, now := b.v.s.Pomo(), p.Now()
	run, last := clock.Run.Peek(), clock.Last()
	still := p.ReduceMotion()
	moons := b.moons.Peek()
	going := run.State == pomo.Focus || run.State == pomo.Held
	from := seatsFrom(len(moons), going)

	// 状态一换不跳，都慢慢追过去。隔了很久才画的第一下只走一小步
	gone := now.Sub(b.seen).Seconds()
	dt := min(gone, .25)
	if !b.moving {
		dt = min(gone, .016)
	}
	up, wind := moonUp(run, now), 1.0
	if run.State == pomo.Held {
		wind = 0
	}
	busy := false
	if b.up < 0 || still {
		b.up, b.wind = up, wind
	} else if math.Abs(up-b.up) < .004 {
		b.up = up
	} else {
		busy = chase(&b.up, up, 3.2, dt)
	}
	if chase(&b.wind, wind, 3.2, dt) {
		busy = true
	}
	for i := range b.shine {
		to := 0.0
		if n := from + i; b.at.Peek() == i && n < len(moons) {
			to = 1
		}
		if still {
			b.shine[i] = to
		} else if b.shine[i] != to && chase(&b.shine[i], to, 14, dt) {
			busy = true
		}
	}
	if !still && run.State != pomo.Idle {
		b.sway += min(gone, 1) * b.wind
	}
	b.seen = now

	// fall 是到点以后那一下走了几成
	fall := 1.0
	if past := now.Sub(last.At).Seconds(); !still && last.Rose != "" && past >= 0 && past < settleS {
		fall, busy = past/settleS, true
	}
	b.moving = busy
	switch {
	case b.v.sea.hidden():
		// 窗口看不见就不画，露出来再画
	case busy:
		p.RepaintAfter(16 * time.Millisecond)
	case run.State == pomo.Held, run.State == pomo.Idle, still && run.State == pomo.Rang:
	case still:
		p.RepaintAfter(time.Minute)
	case run.State == pomo.Rang:
		p.RepaintAfter(twinkle)
	default:
		p.RepaintAfter(swayFor)
	}

	x0, y0 := snap(p, float64(r.X)+pomoPad), snap(p, float64(r.Y)+pomoPad)
	b.window(p, x0, y0, run, now, fall)

	dark := p.Theme().Dark
	for i := range seatsShown {
		n := from + i
		x, y := seatAt(i)
		x, y = float64(r.X)+x, float64(r.Y)+y
		switch {
		case n == len(moons)-1 && fall < litBy:
			paintBall(p, x, y, 1, smooth(dropTo, litBy, fall))
		case n < len(moons):
			k := b.shine[i]
			if n == len(moons)-1 {
				// 刚亮起来的，慢慢暗回平常的样子
				k = max(k, 1-smooth(litBy, 1, fall))
			}
			paintMoon(p, x, y, smallMoon, shining(k, dark))
		case n == len(moons) && going:
			paintBall(p, x, y, run.Part(now), 0)
		default:
			paintMoon(p, x, y, smallMoon, moonDim)
		}
	}
	// 收上去的几排，一枚剩一小粒，四粒一组
	if rows := min(from/rowOf, 5); rows > 0 {
		const one, gap = 5 * finePitch, 3 * finePitch
		x := float64(r.X) + pomoWide/2 - (float64(rows*rowOf)*one+float64(rows-1)*gap-finePitch)/2
		for i := range rows * rowOf {
			paintArt(p, x+float64(i)*one+float64(i/rowOf)*gap, y0+poolTall+5, []string{"-bb-", "bbbb", "bbbc", "-cc-"}, moonWarm)
		}
	}
	if fall > dropFrom && fall < dropTo+.04 {
		// 一点光从月亮上落下来，和窗里的大星星一个样子，后面拖着几粒
		x, y := seatAt(len(moons) - 1 - from)
		x, y = float64(r.X)+x, float64(r.Y)+y-smallMoon.size()/2
		mx, my := x0+moonCol*finePitch, y0+moonTop+bigMoon.size()/2
		for i := range 6 {
			k := (fall - float64(i)*.018 - dropFrom) / (dropTo - dropFrom)
			if k < 0 || k > 1 {
				continue
			}
			// 一格一格地走，和别的像素对齐
			cx, cy := x0+math.Round((mix(mx, x, k)-x0)/finePitch)*finePitch, y0+math.Round((mix(my, y, k*k)-y0)/finePitch)*finePitch
			square(p, cx, cy, fineDot, sparkInk.Alpha(float32(1-float64(i)*.14)))
			if i == 0 {
				for _, d := range [][2]float64{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
					square(p, cx+d[0]*finePitch, cy+d[1]*finePitch, fineDot, sparkInk.Alpha(.7))
				}
			}
		}
	}
}

// shining 是指着时的颜色，k 是亮了几成
func shining(k float64, dark bool) moonInks {
	if k <= 0 {
		return moonWarm
	}
	out := moonInks{}
	for c, ink := range moonWarm {
		if c != '-' {
			out[c] = side(ink, dark).Mix(side(moonLit[c], dark), float32(k))
		}
	}
	out['-'] = out['b'].Alpha(.45)
	return out
}

// window 画上面那扇窗。
func (b *pomoPanel) window(p *ui.Painter, x0, y0 float64, run pomo.Running, now time.Time, fall float64) {
	const cols = int(poolWide / finePitch)
	look := lookAt(b.up, p.Theme().Dark)
	pool := ui.Rect{X: float32(x0), Y: float32(y0), W: poolWide, H: poolTall}
	level := mix(poolLow, poolHigh, b.up)
	// top 是第 i 列的水面在第几格，late 错开前后两层
	top := func(i int, late float64) int {
		x := float64(i) * finePitch
		y := poolTall*(1-level) + b.wind*(2*math.Sin(x/29+b.sway*.5+late)+1.6*math.Sin(x/9-b.sway*.8+late*2))
		return int(math.Round(y / finePitch))
	}
	dot := func(i, j int, c s.Color) {
		square(p, x0+float64(i)*finePitch, y0+float64(j)*finePitch, fineDot, c)
	}
	water := func(late float64, up int, c s.Color) {
		for i := 0; i < cols; {
			y, n := top(i, late), i+1
			for n < cols && top(n, late) == y {
				n++
			}
			at := y0 + float64(y-up)*finePitch
			p.Fill(ui.Rect{X: float32(x0 + float64(i)*finePitch), Y: float32(at), W: float32(float64(n-i) * finePitch), H: float32(y0 + poolTall - at)}, c, 0)
			i = n
		}
	}
	// beat 是星星和月光变到第几下
	beat := int(b.sway / twinkle.Seconds())
	p.Clip(pool, radiusCard, func() {
		const band = 4 * finePitch
		for y := 0.0; y < poolTall; y += band {
			p.Fill(ui.Rect{X: pool.X, Y: float32(y0 + y), W: poolWide, H: band}, look.skyAt(y+band/2), 0)
		}
		// 快到点时先出来几颗星，到点一颗颗都亮起来
		lit := .4 * smooth(.8, 1, b.up)
		if run.State == pomo.Rang || run.State == pomo.Rest {
			lit = mix(.4, 1, smooth(0, .8, fall)) * smooth(.45, 1, b.up)
		}
		b.sky(dot, lit, beat)
		water(1.7, 2, look.far)
		// 天越黑月亮越亮。到点那一下最亮，光落下去以后暗回来
		glow := .4 * smooth(.6, 1, b.up)
		if run.State == pomo.Rang {
			glow = max(glow, smooth(0, dropFrom, fall)*(1-smooth(dropFrom, litBy, fall)))
		}
		paintMoon(p, x0+moonCol*finePitch, y0+mix(moonLow, moonTop, b.up), bigMoon, shining(glow, p.Theme().Dark))
		water(0, 0, look.near.Alpha(.86))
		for i := range cols {
			// 水面上一道亮边
			dot(i, top(i, 0), look.line)
		}
		flat := int(math.Round(poolTall * (1 - level) / finePitch))
		for n, q := range ripples {
			slip := int(math.Round(1.4 * math.Sin(b.sway*.35+float64(n)*2)))
			for i := range q[2] {
				dot(q[0]+slip+i, flat+q[1], look.line.Alpha(.75))
			}
		}
		glitter(dot, flat+1, int(poolTall/finePitch), smooth(.5, 1, b.up), beat)
		if run.State == pomo.Rest {
			b.fish(p, x0, y0+poolTall*(1-level), poolTall*level, run.Part(now))
		}
		if b.wind < 1 {
			// 停着，整个淡一档
			p.Fill(pool, bgRaised.Alpha(float32(pausedFade*(1-b.wind))), 0)
		}
	})
	p.Border(pool, lineSubtle, 1, radiusCard)
}

// pausedFade 是停着时窗里淡多少
const pausedFade = .45

// glitter 是水上的月光：月亮正下面一截一截的碎光，越近越宽越淡。k 是有多亮。
func glitter(dot func(i, j int, c s.Color), from, to int, k float64, beat int) {
	if k <= 0 {
		return
	}
	for j := from; j < to; j++ {
		deep := j - from
		wide := 1 + deep/3
		// 隔一行密一行疏
		if deep%2 == 1 {
			wide = 1 + deep/4
		}
		slip := int(math.Round(3*hash(float64(j), float64(beat), 7) - 1.5))
		for i := -wide; i <= wide; i++ {
			if hash(float64(i+99), float64(j), float64(beat%5)+3) < .3+.3*math.Abs(float64(i))/float64(wide+1) {
				continue
			}
			dot(moonCol+i+slip, j, glowInk.Alpha(float32(k*(1-.55*float64(deep)/float64(to-from+1)))))
		}
	}
}

// sky 是夜里的星星：一颗一颗亮起来，偶尔有一颗暗一下。k 是亮了几成。
func (b *pomoPanel) sky(dot func(i, j int, c s.Color), k float64, beat int) {
	for i, q := range stars {
		lit := smooth(float64(i)/float64(len(stars)+3), float64(i+3)/float64(len(stars)+3), k)
		if lit <= 0 {
			continue
		}
		if beat > 0 && (beat+i*4)%len(stars) == 0 {
			lit *= .45
		}
		ink := starInk.Alpha(float32(lit))
		dot(q[0], q[1], ink)
		if i < bigStars {
			for _, d := range [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
				dot(q[0]+d[0], q[1]+d[1], ink.Alpha(.6))
			}
		}
	}
}

// fish 歇着时一条小鱼从左游到右，到了那头就歇好了。top 是水面在哪，deep 是水有多深。
func (b *pomoPanel) fish(p *ui.Painter, x0, top, deep, part float64) {
	wide := float64(len(fishArt[0][0])) * finePitch
	x := mix(14, poolWide-wide-6, part)
	// 水浅了就贴着底游，背露出来一点
	y := min(12, deep-22) + 2*math.Round(math.Sin(b.sway*.9))
	paintArt(p, x0+x, top+y, fishArt[int(b.sway/.6)%2], fishInks)
}
