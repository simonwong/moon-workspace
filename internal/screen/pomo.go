package screen

import (
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"moon-workspace/internal/pomo"
)

// pomoLeft 是番茄钟那格左边的东西再让开多少：一格连同空隙
const pomoLeft = controlLG + 8

var (
	// seaInk、moonInk 是那枚小窗里的水和月亮：和背景同一种颜色，图标小，要深一点才看得出
	seaInk  = s.LightDark(s.Hex("#8fc6dd"), s.Hex("#3f7f98"))
	moonInk = s.LightDark(s.Hex("#ecd792"), s.Hex("#c4b588"))
)

// pomoButton 是顶栏里的番茄钟，搜索的左边：一扇小圆窗，水涨到几成就是走了几成。点一下打开面板，再点一下收起。
func (v *view) pomoButton() {
	p, open := v.s.Pomo(), v.pomoOpen
	capsule().Style(
		s.Position(s.Absolute), s.Right(20+pomoLeft), s.Top((BarTall-control-8)/2),
		s.When(v.s.Seeking.Get, s.Opacity(0)), ui.Animate(&ui.Transition{Opacity: true, Animation: timing(fadeFor, 0)}),
	).IgnoreInput(v.s.Seeking.Get).Children(func() {
		b := ui.ButtonBase().Label(func() string { return "番茄钟，" + v.pomoSay() }).Tooltip(func() string {
			if open.Get() {
				return ""
			}
			return v.pomoSay()
		}).OnClick(func() { open.Set(!open.Peek()) }).
			Style(iconStyle, s.Radius(radiusFull), s.When(open.Get, s.Background(bgHover))).Children(func() { v.porthole() })
		v.pomoPop(b, open)
		ui.Watch(p.Called.Get, func(n, was int) {
			if n > was {
				open.Set(true)
			}
		})
	})
}

// pomoSay 是指着小圆窗时写什么。剩余时间只在这里看得到，平时不写在画面上。
func (v *view) pomoSay() string {
	p := v.s.Pomo()
	left := "还剩 " + strconv.Itoa(p.Left.Get()) + " 分钟"
	switch p.Run.Get().State {
	case pomo.Focus:
		return left
	case pomo.Held:
		return "停着，" + left
	case pomo.Rang:
		return "到点了"
	case pomo.Rest:
		return "歇着，" + left
	}
	return "专注 25 分钟"
}

func (v *view) breakLabel() string { return "歇 " + strconv.Itoa(v.s.Pomo().Break()) + " 分钟" }

// porthole 画那扇小圆窗。没开始时底下一条浪；专注时水慢慢涨；到点和休息时是一枚小月亮，两个小坑。
func (v *view) porthole() {
	p := v.s.Pomo()
	el := ui.Box().Style(s.Size(16)).AccessHidden(true).Draw(func(pt *ui.Painter, r ui.Rect) {
		run := p.Run.Peek()
		disc := ui.Rect{X: r.X + 1, Y: r.Y + 1, W: 14, H: 14}
		switch run.State {
		case pomo.Focus:
			// 一分钟涨一次就看得出，图标上不晃
			pt.RepaintAfter(pomo.Look)
			tall := float32(1 + 13*run.Part(pt.Now()))
			pt.Clip(disc, 7, func() { pt.Fill(ui.Rect{X: disc.X, Y: disc.Y + 14 - tall, W: 14, H: tall}, seaInk, 0) })
		case pomo.Held:
			// 水停在那里，中间两道竖线
			tall := float32(1 + 13*run.Part(pt.Now()))
			pt.Clip(disc, 7, func() { pt.Fill(ui.Rect{X: disc.X, Y: disc.Y + 14 - tall, W: 14, H: tall}, seaInk, 0) })
			for _, at := range []float32{5.5, 9} {
				pt.Fill(ui.Rect{X: r.X + at, Y: r.Y + 5, W: 1.5, H: 6}, fgPrimary, .75)
			}
		case pomo.Rang, pomo.Rest:
			pt.Fill(disc, moonInk, 7)
			for _, q := range [][3]float32{{8.5, 4, 3.5}, {4.5, 8, 2.5}} {
				pt.Fill(ui.Rect{X: r.X + q[0], Y: r.Y + q[1], W: q[2], H: q[2]}, moonWarm['o'], q[2]/2)
			}
		default:
			pt.StrokePolyline([][2]float32{{r.X + 4, r.Y + 9.4}, {r.X + 5.7, r.Y + 8.2}, {r.X + 8, r.Y + 9.4}, {r.X + 10.3, r.Y + 10.6}, {r.X + 12, r.Y + 9.4}}, 1.4, fgSecondary)
		}
		pt.Border(disc, fgSecondary, 1.5, 7)
	})
	ui.Watch(p.Run.Get, func(_, _ pomo.Running) { el.Repaint() })
}

// pomoAsks 是番茄钟要不要在小猫旁边说一句：到点了，或者歇好了。
func (v *view) pomoAsks() pomo.State {
	p := v.s.Pomo()
	switch {
	case v.pomoOpen.Get():
		// 面板开着，那里已经问了
		return pomo.Idle
	case p.Run.Get().State == pomo.Rang:
		return pomo.Rang
	case p.Rested.Get():
		return pomo.Rest
	}
	return pomo.Idle
}

// pomoNotice 是到点以后问的那句，和别的提示一个样子。到点的一直留着等人答，歇好了的说完自己收。
func (v *view) pomoNotice(at pomo.State) {
	p := v.s.Pomo()
	say := "到点了，多了一枚小月亮"
	if at == pomo.Rest {
		say = "歇好了"
	}
	ui.Row().Role(ui.RoleStatus).Style(pill, muted).Children(func() {
		ui.Text(say).Style(s.Shrink(1), s.MinWidth(0), s.MarginRight(4))
		look := s.Of(s.TextColor(fgPrimary), s.Radius(control/2))
		var first ui.Element
		if at == pomo.Rang {
			first = v.button(ghost, ui.Untrack(v.breakLabel), p.Rest).Style(look)
			v.button(ghost, "不歇了", p.Stop).Style(look)
		} else {
			first = v.button(ghost, "再来一个", v.s.StartPomo).Style(look)
			wait := v.c.After(stayRefused, func() { p.Rested.Set(false) })
			ui.OnCleanup(wait)
		}
		// 点了通知过来的，焦点就在第一个按钮上
		ui.Watch(p.Asked.Get, func(n, _ int) {
			if n > v.asked {
				v.asked = n
				first.Focus(ui.FocusOptions{PreventScroll: true})
			}
		})
	})
	v.c.Announce(say)
}
