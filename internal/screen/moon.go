package screen

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"moon-workspace/internal/domain"
	"moon-workspace/internal/session"
)

// 月亮亮几成：没事是新月，越忙越圆
var phases = []float64{0, .22, .5, .78, 1}

const (
	// moonSmall 是停进顶栏以后多大
	moonSmall = 32
	moonPad   = 8
	// moonNear 是停下以后，正中离窗口右边多远：搜索和番茄钟那两格的左边
	moonNear = 20 + 36 + 8 + pomoLeft + 16
)

// moonLight 是右上角的月亮：圆缺说今天忙不忙，点一下在首页和全部任务之间来回，两边都在原地。
// 浮在页面上，往下滚时跟着页名往上走，停进顶栏，不挡下面的字。
func (v *view) moonLight(today *ui.Memo[domain.Day]) {
	page := func() session.Page { return v.s.Route().Page }
	// 这页没有给它留地方，就停在顶栏里
	docked := func() bool { p := page(); return p == session.Project || p == session.Task }
	top := func() float32 { return v.top() + v.line()/2 - v.moon()/2 - moonPad }
	far := func() float32 { return top() + v.moon()/2 + moonPad - BarTall/2 }
	type spot struct {
		page session.Page
		p    float32
	}
	at := ui.NewAnimated(0, timing(riseFor, 0))
	first := true
	ui.Watch(func() spot {
		if docked() {
			return spot{page(), 1}
		}
		return spot{page(), clamp(v.scrolled()/far(), 0, 1)}
	}, func(to, was spot) {
		// 换到的那页它在别处，就走过去；滚的时候一步不差地跟着
		if first || to.page == was.page || v.instant() {
			at.Jump(to.p)
		} else {
			at.Set(to.p)
		}
		first = false
	})
	to := func() string {
		if page() == session.Home {
			return "全部任务"
		}
		return "回首页"
	}
	ui.Box().Style(
		s.Position(s.Absolute), s.Top(top), s.Right(func() float32 { return v.w()*.0625 - moonPad }),
		s.X(func() float32 { return (v.w()*.0625 + v.moon()/2 - moonNear) * at.Get() }),
		s.Y(func() float32 { return -far() * at.Get() }),
		s.Scale(func() float32 { return 1 - (1-moonSmall/(v.moon()+2*moonPad))*at.Get() }),
		// 搜索展开时占了它停的地方
		s.When(v.s.Seeking.Get, s.Opacity(0)), ui.Animate(&ui.Transition{Opacity: true, Animation: timing(fadeFor, 0)}),
	).IgnoreInput(v.s.Seeking.Get).Children(func() {
		// 平时只是一枚月亮，指着、键盘走到时才看得出是按钮
		inner := ui.ButtonBase()
		inner.Label(func() string { return to() + "。" + today.Get().Line }).
			Tooltip(func() string { return to() + "\n" + today.Get().Line }).
			TooltipPlacement(ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 6}).
			OnClick(v.s.Flip).
			Style(s.Size(func() float32 { return v.moon() + 2*moonPad }), s.Radius(radiusFull), pressable, s.Pressed(s.Scale(.96)),
				s.Hover(s.Background(bgRaised), s.Shadow(rim, shine, lift)), s.FocusVisible(s.Background(bgRaised), s.Shadow(rim, shine, lift))).
			Children(func() {
				f := v.dots(inner, func() []orb {
					mid := float64(v.moon())/2 + moonPad
					// 半径取整格，最外一圈才是平的一段，不是一个尖
					r := math.Round(float64(v.moon())/2/pitch) * pitch
					return []orb{{id: moonID, point: point{mid, mid}, r: r, density: 1, phase: phases[today.Get().Mood]}}
				})
				f.small = func() float64 { return float64(at.Peek()) }
				ui.Watch(at.Get, func(_, _ float32) { f.el.Repaint() })
			})
	})
}
