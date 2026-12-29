package screen

import (
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"moon-workspace/internal/domain"
	"moon-workspace/internal/session"
)

// arranged 是安排里的一件：第几件、哪件、为什么。
type arranged struct {
	id, say, why string
	n            int
	state        domain.TaskState
}

// background 是没人问的时候 AI 自己做了什么。主要是今天的先后；收起的旧任务另列。整理对话那句有事才说。
func (v *view) background() {
	planner := func() session.Planner { return v.s.Planner() }
	find := func(id, born string) *domain.Task {
		if t := v.s.Bench.Get().Tasks.Get(id); t != nil && t.At == born {
			return t
		}
		return nil
	}
	picks := func() []arranged {
		var out []arranged
		if p := planner().Plan; p != nil {
			for _, x := range p.Picks {
				if t := find(x.ID, x.Born); t != nil {
					out = append(out, arranged{t.ID, t.Say, x.Why, len(out) + 1, t.State})
				}
			}
		}
		return out
	}
	// 还收着的，再提到就不算了
	tucked := func() []arranged {
		var out []arranged
		if p := planner().Plan; p != nil && p.Folded != nil {
			for _, x := range *p.Folded {
				if t := find(x.ID, x.Born); t != nil && v.s.Bench.Get().IsFolded(t, v.s.Now.Get()) {
					out = append(out, arranged{id: t.ID, say: t.Say})
				}
			}
		}
		return out
	}
	busy := func() bool { return planner().Busy }
	// 正在重新排，这份快要换掉了
	old := s.Of(s.When(busy, s.Opacity(.5)), ui.Animate(&ui.Transition{Opacity: true, Animation: timing(fadeFor, 0)}))
	key := func(a arranged) string { return a.id }

	ui.ScrollView().Scrollbars(false).Role(ui.RoleGroup).Label("今天的安排").Style(grow, s.Gap(8), s.PaddingX(4), s.PaddingBottom(4), s.Align(s.Stretch)).Children(func() {
		v.status(func() (string, bool, bool) {
			p := planner()
			switch {
			case p.Busy:
				return "正在排今天的先后，排好自己换上", true, false
			case p.Failed != "":
				return "没排成：" + p.Failed, false, true
			case p.Plan != nil:
				return domain.Clock(p.Plan.At, v.s.Now.Get()), false, false
			case p.Can:
				return "今天还没排，先照优先级和日期来", false, false
			}
			return "能做的不到两件，不用排", false, false
		}, func() {
			ui.Show(func() bool { p := planner(); return p.Can && (p.Plan != nil || !p.Busy) }, func() {
				v.buttonOf(ghost, v.s.Arrange, func() {
					ui.Text(func() string {
						if p := planner(); p.Plan != nil || p.Failed != "" {
							return "重新排"
						}
						return "现在排"
					})
				}).Disabled(busy)
			})
		})
		ui.Show(func() bool { return len(picks()) > 0 }, func() {
			ui.Column().Role(ui.RoleList).Style(old, s.Shrink(0)).Children(func() { ui.For(picks, key, v.arranged) })
		})
		ui.Show(func() bool { return len(tucked()) > 0 }, func() {
			ui.Column().Style(old, s.Shrink(0)).Children(func() {
				ui.Text("很久没动静，先收起了").Role(ui.RoleHeading).Style(s.Padding(4, 8), muted, s.FontSize(textSM))
				ui.For(tucked, key, v.arranged)
			})
		})
		tidy := func() (string, bool, bool) {
			ai, id := v.s.AI(), v.s.Space().ID
			if ai.Squeezing == id {
				return "正在把更早的对话压成摘要", true, false
			}
			if why := ai.Stuck[id]; why != "" {
				return "对话没整理成：" + why, false, true
			}
			if d := v.s.Bench.Get().Digests[id]; d.Count > 0 {
				return "更早的 " + strconv.Itoa(d.Count) + " 句对话已压成摘要", false, false
			}
			return "", false, false
		}
		ui.Show(func() bool { t, _, _ := tidy(); return t != "" }, func() {
			ui.Column().Style(s.Shrink(0), s.PaddingTop(8), s.BorderWidth(1, 0, 0, 0), s.BorderColor(lineSubtle)).Children(func() {
				v.status(tidy, func() { v.button(ghost, "看上下文", v.s.ShowSheet) })
			})
		})
	})
}

// status 是一行说明，右边能做点什么。say 还说正忙着没有、是不是出了错。
func (v *view) status(say func() (text string, busy, wrong bool), more func()) {
	ui.Row().Style(s.Shrink(0), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8), s.MinHeight(control), s.PaddingLeft(8)).Children(func() {
		ui.Row().Role(ui.RoleStatus).Style(fill, s.Align(s.Center), s.Gap(8), muted, flow).Children(func() {
			ui.Show(func() bool { _, b, _ := say(); return b }, func() { v.thinking() })
			ui.Show(func() bool { _, _, w := say(); return w }, func() { pic(icInfo, 16).Style(s.AlignSelf(s.Start), s.MarginTop(2)) })
			ui.Text(func() string { t, _, _ := say(); return t }).Style(fill)
		})
		more()
	})
}

func (v *view) arranged(a arranged) {
	over := a.state == domain.Done || a.state == domain.GivenUp
	ui.ButtonBase().Role(ui.RoleListItem).OnClick(func() { v.s.OpenChat(false); v.s.Open(session.Task, a.id) }).Style(
		s.Justify(s.Start), s.Align(s.Start), s.Padding(8, 32, 8, 8), s.Radius(radiusControl), flow, s.Shrink(0), s.Hover(s.Background(bgHover)),
	).Children(func() {
		// 第几件写在左边
		if a.n > 0 {
			ui.Text(strconv.Itoa(a.n)).Style(s.Width(24), s.Shrink(0), faint, nums)
		}
		ui.Column().Style(fill, s.Gap(2), s.Align(s.Stretch)).Children(func() {
			ui.Text(a.say).Style(s.FontWeight(500), s.MaxLines(2), s.When(over, faint)).TooltipTruncated()
			small := s.Of(muted, s.FontSize(textSM), flow)
			switch {
			case over:
				ui.Row().Style(small, s.Align(s.Center), s.Gap(4)).Children(func() {
					pic(icCheck, 14)
					if a.state == domain.Done {
						ui.Text("做完了")
					} else {
						ui.Text("不做了")
					}
				})
			case a.why != "":
				ui.Text(a.why).Style(small)
			}
		})
		// 点了会打开那件，指着时才露出来
		ui.Column().PassThrough(true).Style(s.Position(s.Absolute), s.Right(8), s.Top(0), s.Bottom(0), s.Justify(s.Center), faint, s.Opacity(0), s.GroupHover(s.Opacity(1)), s.GroupFocusWithin(s.Opacity(1)), pressable).Children(func() { pic(icRight, 16) })
	}).Group()
}
