package screen

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"moon-workspace/internal/pomo"
	"moon-workspace/internal/session"
)

// 停多久。没做成的要看清原因，长一点；收回以后 ⌘Z 照样能撤销。到点时指着它、或者焦点在里面，就再等等
const (
	stay        = 6 * time.Second
	stayRefused = 10 * time.Second
	linger      = 2 * time.Second
)

// noticeActions 是一句提示后面能做的事。after 是点完做什么，可以是 nil。
func (v *view) noticeActions(n *session.Notice, look s.Attr, after func()) {
	add := func(label string, do func()) {
		v.button(ghost, label, func() {
			if do(); after != nil {
				after()
			}
		}).Style(look)
	}
	if n.Undo {
		add("撤销", v.s.Undo)
	}
	if n.AsTask != nil {
		add("改为任务", func() { v.s.AsTask(*n.AsTask) })
	}
	if n.Lead != "" {
		add("先做这件", func() { v.s.LeadWith(n.Lead) })
	}
}

// notices 是工作台在页面上说的话：小猫旁边，每页同一个位置，往左往上长。
// 刚做的事，说完自己收回小猫那里；要人处理的一直留着，两样都有就叠起来。
func (v *view) notices() {
	// 这一块大小不跟着里面变，多一枚少一枚时，没动的那枚才真的不动；空着的地方点得到底下
	ui.Column().PassThrough(true).Style(
		s.Position(s.Absolute), s.Right(chatEdge+catWide+12), s.Bottom(chatEdge+(catTall-controlLG)/2), s.Top(BarTall),
		s.Width(func() float32 { return min(480, v.w()-2*chatEdge-catWide-12) }), s.Align(s.End), s.Justify(s.End), s.Gap(8),
	).Children(func() {
		ui.DynamicOn(func() *session.Notice {
			if n := v.s.Last.Get(); n != nil && !n.Spoken {
				return n
			}
			return nil
		}, func(n *session.Notice) {
			if n != nil {
				v.notice(n)
			}
		})
		ui.DynamicOn(v.pomoAsks, func(at pomo.State) {
			if at != pomo.Idle {
				v.pomoNotice(at)
			}
		})
		ui.DynamicOn(func() string {
			t, at := v.s.Trouble.Get(), v.s.Sync.Get()
			switch {
			case t != nil && t.Stale:
				return "stale"
			case t != nil && v.s.Leaving.Get():
				return "leaving"
			case t != nil:
				return "trouble"
			case session.IsStuck(at, v.s.Now.Get()) && v.s.Route().Page != session.Settings:
				return at.State
			}
			return ""
		}, func(at string) {
			why := func() string {
				if t := v.s.Trouble.Get(); t != nil {
					return t.Why
				}
				return ""
			}
			switch at {
			case "stale":
				v.trouble(func() string { return "数据在别处改过，刚才的改动没有保存" }, "重新载入", v.s.Reload)
			case "leaving":
				v.trouble(func() string { return "退出会丢掉刚才的改动：" + why() }, "重试", v.s.Retry, "仍要退出")
			case "trouble":
				v.trouble(func() string { return "没有保存：" + why() }, "重试", v.s.Retry)
			case "split":
				v.trouble(func() string { return "同步停了：这台和 " + v.syncFrom() + " 都改过" }, "选一份", func() { v.s.Command("settings") })
			case "failed":
				v.trouble(func() string { return "一直没同步成：" + v.syncWhy() }, "去看看", func() { v.s.Command("settings") })
			}
		})
	})
}

func (v *view) syncFrom() string {
	if at := v.s.Sync.Get(); at != nil {
		return at.From
	}
	return ""
}

func (v *view) syncWhy() string {
	if at := v.s.Sync.Get(); at != nil {
		return at.Why
	}
	return ""
}

// pill 是和顶栏一样的胶囊，不过是实底：底下是正文，要看得清。圆角写死成一行高的一半，两行时才不会变成椭圆。
var pill = s.Of(
	s.Align(s.Center), s.Gap(4), s.MinHeight(controlLG), s.MaxWidth(s.Percent(100)), s.MinWidth(0), s.Padding(4, 4, 4, 16), s.Radius(controlLG/2), s.Background(bgRaised),
	s.Shadow(rim, shine, lift, s.BoxShadow{Y: 4, Blur: 12, Color: shadowSoft}), flow, s.Origin(1.1, .5),
	s.Enter(s.Opacity(0), s.Scale(.96)), s.Exit(s.Opacity(0), s.Scale(.96)),
	ui.Animate(&ui.Transition{Opacity: true, Pose: true, Position: true, Animation: timing(riseFor, 0), ExitDuration: leaveFor}),
)

func (v *view) notice(n *session.Notice) {
	acts := n.Undo || n.AsTask != nil || n.Lead != ""
	hovered := false
	el := ui.Row().Role(ui.RoleStatus).Style(pill, muted).Selectable().OnHover(func(in bool) { hovered = in }).Children(func() {
		if n.Refused {
			pic(icInfo, 16).Style(s.MarginRight(4), s.MarginLeft(-4))
		}
		// 和首页一样：说话的字用次要色，说的那件用主色
		ui.RichText(func() {
			for _, part := range strings.SplitAfter(strings.ReplaceAll(n.Tell, "「", "\x00「"), "」") {
				before, thing, ok := strings.Cut(part, "\x00")
				if before != "" {
					ui.Text(before)
				}
				if ok {
					ui.Text(thing).Style(s.TextColor(fgPrimary))
				}
			}
		}).Style(s.Shrink(1), s.MinWidth(0), s.MaxLines(2), s.When(!acts, s.MarginRight(12)))
		if acts {
			ui.Row().Style(s.Shrink(0)).Children(func() {
				// 贴着胶囊的边，圆角跟着它走：18 − 4 = 14
				v.noticeActions(n, s.Of(s.TextColor(fgPrimary), s.Radius(control/2)), nil)
			})
		}
	})
	v.c.Announce(n.Tell)
	wait := stay
	if n.Refused {
		wait = stayRefused
	}
	var stop func()
	var leave func()
	leave = func() {
		if hovered || ui.Untrack(el.FocusWithin) {
			stop = v.c.After(linger, leave)
			return
		}
		v.s.Done(n)
	}
	stop = v.c.After(wait, leave)
	ui.OnCleanup(func() { stop() })
}

// trouble 是没存上、同步停了。一直留着，直到处理好。
func (v *view) trouble(say func() string, label string, do func(), leave ...string) {
	ui.Row().Role(ui.RoleAlert).Style(pill, s.TextColor(fgPrimary)).Selectable().Children(func() {
		pic(icWarn, 16).Style(s.TextColor(risk), s.MarginRight(4), s.MarginLeft(-4))
		ui.Text(say).Style(s.Shrink(1), s.MinWidth(0), s.MarginRight(4))
		round := s.Radius(control / 2)
		v.button(secondary, label, do).Style(round)
		for _, l := range leave {
			v.button(ghost, l, v.s.Quit).Style(round, s.TextColor(fgPrimary))
		}
	})
	v.c.Announce(ui.Untrack(say))
}
