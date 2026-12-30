package screen

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type tone int

const (
	secondary tone = iota
	primary
	ghost
)

var (
	buttonBase = s.Of(
		s.Shrink(0), s.MinHeight(control), s.PaddingX(12), s.Gap(4), s.Radius(radiusControl),
		s.FontSize(textMD), s.LineHeight(1.4), s.FontWeight(500), s.NoWrap(true), pressable, sink,
		s.Disabled(s.Background(bgSelected), s.TextColor(fgTertiary), s.Shadow(s.BoxShadow{})),
	)
	buttonTones = map[tone]s.Attr{
		secondary: s.Of(s.Background(bgRaised), s.Shadow(outline(lineStrong), lift), s.Hover(s.Background(s.LightDark(s.Hex("#f6f6f6"), s.Hex("#2c2e32"))))),
		primary:   s.Of(s.Background(accentSolid), s.TextColor(onAccent), s.Hover(s.Background(s.LightDark(s.Hex("#4660f0"), s.Hex("#5670fd"))))),
		ghost:     s.Of(muted, s.Hover(s.Background(bgHover), s.TextColor(fgPrimary))),
	}
)

// button 是写着字的按钮。
func (v *view) button(t tone, label string, do func()) ui.Element {
	return v.buttonOf(t, do, func() { ui.Text(label) })
}

func (v *view) buttonOf(t tone, do func(), inside func()) ui.Element {
	return ui.ButtonBase().Style(buttonBase, buttonTones[t]).OnClick(do).Children(inside)
}

// withIcon 前面有图标的，左边少空一点，看着才居中。
func (v *view) withIcon(t tone, svg *ui.SVG, size float32, label string, do func()) ui.Element {
	return v.buttonOf(t, do, func() { pic(svg, size); ui.Text(label) }).Style(s.PaddingLeft(8))
}

// digit 让一个按钮可以用数字键点，只在没在打字、对话收着的时候算。
func (v *view) digit(n int, tip string, b ui.Element, do func()) {
	if tip != "" {
		tip += "，"
	}
	b.Tooltip(fmt.Sprintf("%s按 %d", tip, n))
	v.hot(fmt.Sprint(n), do)
}

// hot 登记这一页里的一个键。这一块没了就自己注销。
func (v *view) hot(key string, do func()) {
	mine := &do
	v.keys[key] = mine
	ui.OnCleanup(func() {
		if v.keys[key] == mine {
			delete(v.keys, key)
		}
	})
}

var iconStyle = s.Of(s.Size(control), s.Shrink(0), s.Radius(radiusControl), muted, pressable, sink, s.Hover(s.Background(bgHover), s.TextColor(fgPrimary)), s.Disabled(s.TextColor(fgTertiary)))

// iconButton 只有一个图标，名字停在上面看。
func (v *view) iconButton(label string, svg *ui.SVG, do func()) ui.Element {
	return ui.ButtonBase().Label(label).Tooltip(label).OnClick(do).Style(iconStyle).Children(func() { pic(svg, 16) })
}

// choice 是菜单里的一行。
type choice struct {
	label string
	icon  *ui.SVG
	// digit 是菜单开着时，按这个数字等于选它
	digit    int
	numbered bool
	risk     bool
	// one 是几选一；on 是现在选的是不是它
	one, on bool
	do      func()
}

// menuLook 说菜单往哪长、多宽。
type menuLook struct {
	up, end bool
	// fit 是宽度随内容
	fit bool
}

const (
	menuRow = 32
	// menuMost 是菜单最多多高
	menuMost = 320
)

// menuCorner 是菜单挨着按钮的那个角，从那里长出来。想开的那边放不下、另一边更宽敞，就会翻过去。
func (v *view) menuCorner(trigger ui.Element, look menuLook, tall float32) s.Attr {
	b := trigger.Bounds()
	below, above := ui.Untrack(v.h)-b.Y-b.H-12, b.Y-12
	up := look.up
	if up && tall > above && below > above || !up && tall > below && above > below {
		up = !up
	}
	x, y := float32(0), float32(0)
	if look.end {
		x = 1
	}
	if up {
		y = 1
	}
	return s.Origin(x, y)
}

// menu 给一个按钮加上菜单。items 每次打开时现算。
func (v *view) menu(trigger func(m *ui.MenuParts), open *ui.Signal[bool], look menuLook, items func() []choice) {
	m := ui.MenuBase(open)
	trigger(m)
	place := ui.Placement{Align: s.Start, Offset: 4, EdgeMargin: 8}
	// 从按钮那边来：往下开的从上面 4px 落下来，往上开的反过来。放不下翻了面，Flip 会把它反过来
	from := float32(-4)
	if look.end {
		place.Align = s.End
	}
	if look.up {
		place.Side, from = ui.SideTop, 4
	}
	m.Popup(func(panel ui.Element) {
		all := items()
		corner := v.menuCorner(m.Trigger, look, min(menuMost, float32(len(all)*menuRow+8)))
		panel.Style(
			s.Padding(4), s.Radius(radiusCanvas), s.MaxHeight(menuMost), s.Overflow(s.Scroll), s.Shadow(rim, shine, lift, float), corner,
			s.Enter(s.Opacity(0), s.Scale(.96), s.Y(from)), s.Exit(s.Opacity(0), s.Scale(.98)),
			ui.Animate(&ui.Transition{Opacity: true, Pose: true, Animation: timing(riseFor, 0), ExitDuration: leaveFor, Flip: true}),
		).Material(frost{})
		if look.fit {
			panel.Style(s.MinWidth(144), s.MaxWidth(320))
		} else {
			panel.Style(s.Width(192))
		}
		panel.OnKey(func(k ui.KeyEvent) bool {
			for _, it := range all {
				if k.Mods == 0 && it.numbered && k.Key == digitKey(it.digit) {
					m.Close()
					it.do()
					return true
				}
			}
			return false
		})
		for _, it := range all {
			row := m.Item()
			if it.one {
				row.Role(ui.RoleMenuItemRadio).Checked(it.on)
			}
			row.Label(it.label).OnClick(it.do).Style(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Height(menuRow), s.Shrink(0), s.PaddingX(8), s.Gap(8), s.Radius(radiusControl),
				s.FontWeight(500), s.Focused(s.Background(bgHover)), s.Pressed(s.Background(bgSelected)), s.When(it.risk, s.TextColor(risk)),
			).Children(func() {
				dim := s.When(!it.risk, muted)
				if it.icon != nil {
					pic(it.icon, 16).Style(dim)
				}
				ui.Text(it.label).Style(fill, s.SingleLine(true), s.When(look.fit, s.Basis(s.Auto))).TooltipTruncated()
				if it.on {
					pic(icCheck, 16).Style(muted)
				}
				if it.numbered {
					ui.Text(fmt.Sprint(it.digit)).Style(s.Width(16), s.TextAlign(s.End), faint, s.FontSize(textSM), nums)
				}
			})
		}
	}, place)
}

func digitKey(n int) ui.Key { return ui.Key0 + ui.Key(n) }

// option 是几选一里的一项。
type option[T comparable] struct {
	value T
	name  string
	icon  *ui.SVG
}

type selectLook struct {
	label string
	// named：旁边没有别的字说明它是什么时，把 label 也写出来
	named bool
	// shown：按钮上写别的，不写选中那项的名字。返回空的就照常写
	shown func() string
	// chip 是并排的几个资料，没有箭头，指着时才有底；roomy 是和正文一样大的字
	chip, roomy bool
	up          bool
	// empty 是还没选时写什么
	empty string
	// first 是各行从几开始编号，开着时按数字直接选。nil 是不编
	first func() int
	// hot：不在打字时，按哪个字母打开它
	hot string
	end bool
}

// pick 是几选一，选项多或不常改时用；两三个常用的用 segmented。
func pick[T comparable](v *view, o selectLook, items func() []option[T], value func() T, do func(T)) ui.Element {
	open := ui.NewSignal(false)
	now := ui.NewMemo(func() option[T] {
		for _, it := range items() {
			if it.value == value() {
				return it
			}
		}
		return option[T]{name: o.empty}
	})
	name := func() string {
		if o.shown != nil {
			if t := o.shown(); t != "" {
				return t
			}
		}
		return now.Get().name
	}
	if o.hot != "" {
		v.hot(o.hot, func() { open.Set(true) })
	}
	var el ui.Element
	v.menu(func(m *ui.MenuParts) {
		el = m.Trigger.Label(func() string { return o.label + "：" + now.Get().name }).Style(
			s.Height(control), s.Padding(0, 4, 0, 8), s.Gap(4), s.Radius(radiusControl), s.FontWeight(500), s.MinWidth(0), pressable, sink,
			s.Hover(s.Background(bgHover)), s.When(open.Get, s.Background(bgHover)),
		).Children(func() {
			if o.named {
				ui.Text(o.label).Style(muted, s.FontWeight(400), s.Shrink(0))
			}
			ui.Dynamic(func() {
				if it := now.Get(); it.icon != nil {
					pic(it.icon, 16).Style(s.When(!o.chip && !o.roomy, faint))
				}
			})
			ui.Text(name).Style(s.SingleLine(true), s.MinWidth(0), s.Shrink(1))
			if !o.chip {
				pic(icUpDown, 14).Style(faint)
			}
		})
		if o.chip || o.roomy {
			el.Style(s.Gap(8))
		}
		if o.chip {
			// 还没定的淡一点
			el.Style(s.PaddingX(8), s.MaxWidth(s.Percent(100)), s.When(func() bool { return o.shown != nil && o.shown() != "" }, faint, s.FontWeight(400)))
		}
		if o.roomy {
			// 比一行字高，上下左右都让回去：图形和下面几行的字左边对齐，中线和标签对齐
			el.Style(big, s.Margin(-2, 0, -2, -8))
		}
		if o.hot != "" {
			el.Tooltip("按 " + strings.ToUpper(o.hot))
		} else {
			el.TooltipTruncated()
		}
	}, open, menuLook{up: o.up, end: o.end, fit: true}, func() []choice {
		var out []choice
		cur := now.Peek()
		for i, it := range ui.Untrack(items) {
			c := choice{label: it.name, icon: it.icon, one: true, on: cur.name == it.name && cur.value == it.value, do: func() {
				if it.value != cur.value || cur.name != it.name {
					do(it.value)
				}
			}}
			if o.first != nil {
				c.numbered, c.digit = true, ui.Untrack(o.first)+i
			}
			out = append(out, c)
		}
		return out
	})
	return el
}

// part 是分段切换里的一段。busy 是那边正忙着，名字右上角有个点。
type part struct {
	id, name string
	busy     bool
}

const (
	// 最快时拉长多少。拉长多少就薄多少，看着像同一团东西
	stretch = .16
	fast    = 400.0
	// 哪边还有没露出来的，哪边就淡出这么宽
	edge = 28.0
)

// segmented 是几选一，立即生效。选中的底块带着弹性滑过去；字重不变，切换时两边不会被挤动。
// most 是最多多宽，nil 不限。
func (v *view) segmented(label string, items func() []part, value func() string, do func(string), most func() float32) ui.Element {
	return v.segments(4, label, items, value, do, most)
}

// slim 是写在页面里的切换，高 32，比顶栏的矮一档。
func (v *view) slim(label string, items func() []part, value func() string, do func(string), most func() float32) ui.Element {
	return v.segments(2, label, items, value, do, most).Style(s.Background(bgTrack))
}

// segments 里 pad 是底块四边留多少。
func (v *view) segments(pad float32, label string, items func() []part, value func() string, do func(string), most func() float32) ui.Element {
	type slot struct{ x, w float32 }
	all := ui.NewMemoFunc(items, slices.Equal[[]part])
	slots := ui.NewMemoFunc(func() map[string]slot {
		out, x := map[string]slot{}, pad
		for _, it := range all.Get() {
			w := float32(math.Ceil(float64(v.c.ShapeText(it.name, s.Of(s.FontSize(textMD), s.FontWeight(500)), 0).Width))) + 32
			out[it.id] = slot{x, w}
			x += w + 2
		}
		return out
	}, maps.Equal[map[string]slot, map[string]slot])
	whole := func() float32 {
		w := 2*pad - 2
		for _, p := range slots.Get() {
			w += p.w + 2
		}
		return w
	}
	width := func() float32 {
		if most == nil {
			return whole()
		}
		return min(whole(), most())
	}
	on := ui.NewMemo(func() slot { return slots.Get()[value()] })

	// 底块自己带着速度走
	type thumb struct{ x, vx, w, vw float64 }
	at := ui.NewSignal(thumb{})
	loop := ui.OnFrame(func(f ui.Frame) bool {
		t, to := at.Peek(), on.Peek()
		dt := frameTime(f)
		spring(&t.x, &t.vx, float64(to.x), 190, 24, dt)
		spring(&t.w, &t.vw, float64(to.w), 190, 24, dt)
		busy := math.Abs(float64(to.x)-t.x)+math.Abs(float64(to.w)-t.w) > .1 || math.Abs(t.vx)+math.Abs(t.vw) > 4
		if !busy {
			t = thumb{x: float64(to.x), w: float64(to.w)}
		}
		at.Set(t)
		return busy
	})
	scroll := ui.NewScrollState()
	placed := false
	ui.Watch(on.Get, func(to, _ slot) {
		// 第一次出现时直接就位，之后才滑
		if !placed || v.instant() || v.still() {
			loop.Stop()
			at.Set(thumb{x: float64(to.x), w: float64(to.w)})
		} else {
			loop.Start()
		}
		placed = true
	})
	// 放不下时，选中的那个要看得到
	ui.Watch(func() [3]float32 { o := on.Get(); return [3]float32{o.x, o.w, whole() - width()} }, func(o, _ [3]float32) {
		if o[2] <= 0 {
			return
		}
		room := ui.Untrack(width)
		x := ui.Untrack(scroll.X)
		if left := o[0] - edge; x > left {
			x = max(0, left)
		} else if right := o[0] + o[1] + edge - room; x < right {
			x = min(right, o[2])
		}
		scroll.ScrollTo(x, 0)
	})
	speed := func() float32 { return float32(1 + min(math.Abs(at.Get().vx)/fast, 1)*stretch) }

	return ui.Row().Role(ui.RoleGroup).Label(label).Style(s.Width(width), s.Height(control+2*pad), s.Shrink(0), s.Radius(radiusFull), s.Overflow(s.Clip), s.FontSize(textMD), s.LineHeight(1.4)).Children(func() {
		body := ui.ScrollView().Scrollbars(false).TrackScroll(scroll).Style(s.Direction(s.Horizontal), s.Height(s.Fill), fill)
		ui.Effect(func() {
			left, right := scroll.X() > 1, scroll.X()+width() < whole()-1
			if !left && !right {
				body.Mask()
				return
			}
			black, w := s.RGB(0, 0, 0), width()
			stops := []ui.GradientStop{{Color: black, At: 0}, {Color: black, At: 1}}
			if left {
				stops = append([]ui.GradientStop{{Color: s.Transparent, At: 0}, {Color: black, At: edge / w}}, stops[1:]...)
			}
			if right {
				stops = append(stops[:len(stops)-1], ui.GradientStop{Color: black, At: 1 - edge/w}, ui.GradientStop{Color: s.Transparent, At: 1})
			}
			body.Mask(ui.Mask{Image: ui.LinearGradient{Angle: 90, Stops: stops}})
		})
		body.Children(func() {
			ui.Row().Style(s.Width(whole), s.Height(s.Fill), s.Shrink(0), s.Padding(pad), s.Gap(2)).Children(func() {
				ui.Box().AccessHidden(true).PassThrough(true).Style(
					s.Position(s.Absolute), s.Top(pad), s.Left(0), s.Height(control), s.Radius(radiusFull), s.Background(bgActive), s.Shadow(lift),
					s.Width(func() float32 { return float32(at.Get().w) }), s.X(func() float32 { return float32(at.Get().x) }),
					s.ScaleX(speed), s.ScaleY(func() float32 { return 1 / speed() }),
				)
				ui.For(all, func(it part) string { return it.id }, func(it part) {
					here := func() bool { return value() == it.id }
					ui.ButtonBase().AccessSelected(here).OnClick(func() { do(it.id) }).FocusRingOffset(-2).Style(
						s.Width(func() float32 { return slots.Get()[it.id].w }), s.Height(control), s.Shrink(0), s.Radius(radiusFull), s.FontWeight(500), s.NoWrap(true),
						muted, s.Hover(s.TextColor(fgPrimary)), s.When(here, s.TextColor(fgPrimary)), pressable, sink,
					).Children(func() {
						ui.Text(it.name)
						if it.busy {
							v.think(ui.Box().Tooltip("正在忙").Style(s.Position(s.Absolute), s.Top(7), s.Right(7)), 0)
						}
					})
				})
			})
		})
	})
}

// think 让一个小点一明一暗，说明正忙着。三个点一起时各晚一点。
func (v *view) think(el ui.Element, late time.Duration) ui.Element {
	const lap = 1200 * time.Millisecond
	start := v.c.Now()
	return el.Style(s.Size(4)).Draw(func(p *ui.Painter, r ui.Rect) {
		show := 1.0
		if !p.ReduceMotion() {
			t := math.Mod(float64(p.Now().Sub(start)-late)/float64(lap)+1, 1)
			show = .25 + .75*math.Pow(math.Sin(math.Pi*t), 2)
			// 明暗变得慢，一秒 30 次看着就连贯，省电
			p.AnimationFrameRate(30)
		}
		p.Fill(r, dotCore.Alpha(float32(show)), r.W/2)
	})
}

// capsule 是顶栏里浮着的玻璃胶囊
func capsule() ui.Element {
	return ui.Row().Style(s.Padding(4), s.Radius(radiusFull), s.Shadow(rim, shine, lift), s.Shrink(0)).Material(frost{})
}
