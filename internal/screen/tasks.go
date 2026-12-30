package screen

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"moon-workspace/internal/domain"
	"moon-workspace/internal/session"
)

var groupMarks = map[string]*ui.SVG{
	"open": openMark, "proposed": dashedMark, "waiting": waitMark, "candidate": dashedMark,
	"folded": thin("circle-minus", 1.75), "paused": thin("circle-pause", 1.75),
}

// shut 是折起来的组，来回切还记得，退出应用就不留了
var shut = map[string]bool{}

// job 是一行任务要写的全部。样样都一样，那行就不用重画。
type job struct {
	id, say, facts, project string
	kind                    domain.Kind
	priority                domain.Priority
	front                   bool
}

// wide 是内容那一块有多宽，排法跟着它换。
func (v *view) wide() float32 { return v.w() - v.side() }

// tasks 是没结束的任务，一件一行，按走到哪一步分组。不是待办清单：没有勾选框，做完要点进去。
func (v *view) tasks() {
	groups := ui.NewMemoFunc(func() []domain.TaskGroup { return v.s.Bench.Get().TaskGroups(v.s.Space(), v.s.Now.Get()) }, same)
	group := func(id string) domain.TaskGroup {
		for _, g := range groups.Get() {
			if g.ID == id {
				return g
			}
		}
		return domain.TaskGroup{}
	}
	ids := func() []string {
		var out []string
		for _, g := range groups.Get() {
			out = append(out, g.ID)
		}
		return out
	}
	narrow := func() bool { return v.wide() <= 760 }
	// 平时几组换了位置就滑过去。正折着、展开着的那一会儿不滑，不然每一帧都重新追，后面几组会慢半拍
	folding, stop := ui.NewSignal(false), func() {}
	ui.OnCleanup(func() { stop() })
	v.scene(func() {
		v.pageHead("全部任务", nil)
		ui.Show(func() bool { return len(groups.Get()) == 0 }, func() {
			ui.Text("没有要做的，也没有在等的。想到什么就跟右下角说。").Style(faint)
		})
		// 一组一段，靠空隙分开，任务一行一件。图标、组名、任务各对着一条线，指着时的底色比字宽出一圈
		ui.Column().Style(s.Gap(24), s.MaxWidth(880+24), s.MarginX(-12), s.Align(s.Stretch)).Children(func() {
			ui.For(ids, func(id string) string { return id }, func(id string) {
				key := ui.Untrack(v.s.Space).ID + " " + id
				on := ui.NewSignal(!shut[key])
				flip := func() {
					shut[key] = on.Peek()
					on.Set(!on.Peek())
					stop()
					folding.Set(true)
					stop = v.c.After(riseFor, func() { folding.Set(false) })
				}
				ui.Column().Role(ui.RoleGroup).Label(ui.Untrack(func() string { return group(id).Name })).Style(s.Align(s.Stretch), s.When(func() bool { return !folding.Get() }, glide)).Children(func() {
					ui.ButtonBase().Expanded(on.Get).OnClick(flip).FocusRingOffset(-2).Style(
						s.Height(controlLG), s.PaddingX(12), s.Gap(8), s.Radius(radiusControl), s.Justify(s.Start), big, s.FontWeight(600), rowTint,
					).Children(func() {
						ui.Row().Style(s.Width(16), s.Shrink(0), s.Justify(s.Center), faint, s.Rotate(func() float32 {
							if on.Get() {
								return 0
							}
							return -90
						}), ui.Animate(&ui.Transition{Pose: true, Animation: timing(pressFor, 0)})).Children(func() { pic(icDown, 14) })
						pic(groupMarks[id], 16).Style(muted)
						ui.Text(func() string { return group(id).Name })
						ui.Text(func() string { return itoa(len(group(id).Tasks)) }).Style(muted, s.FontSize(textMD), s.FontWeight(400), nums)
					})
					ui.Show(on.Get, func() {
						ui.Column().Style(s.Align(s.Stretch), fold).Children(func() {
							ui.For(func() []job { return v.jobs(group(id).Tasks) }, func(j job) string { return j.id }, func(j job) { v.job(j, narrow) })
						})
					})
				})
			})
		})
	})
}

func (v *view) jobs(all []*domain.Task) []job {
	wb, now := v.s.Bench.Get(), v.s.Now.Get()
	if len(all) == 0 {
		return nil
	}
	// 要把整个空间排一遍，一组只排一次
	front := wb.Front(all[0].SpaceID, now)
	var out []job
	for _, t := range all {
		j := job{id: t.ID, say: t.Say, priority: t.Priority, front: t == front}
		var facts []string
		if t.State == domain.Waiting && t.Wait != nil {
			facts = append(facts, "等"+t.Wait.On+"，"+domain.DayText(t.Wait.Until, now)+"回访")
		}
		if due := domain.Deadline(t, now); due != "" {
			facts = append(facts, due)
		}
		j.facts = strings.Join(facts, " · ")
		if p := wb.Projects.Get(t.ProjectID); p != nil {
			j.project, j.kind = p.Name, p.Kind
		}
		out = append(out, j)
	}
	return out
}

func (v *view) job(j job, narrow func() bool) {
	// 前面空出箭头那一格；优先级对着组的图标，任务对着组名
	ui.ButtonBase().OnClick(func() { v.s.Open(session.Task, j.id) }).FocusRingOffset(-2).Style(
		s.Align(s.Start), s.Justify(s.Start), s.Gap(8), s.Padding(7, 12, 7, 36), s.Radius(radiusControl), big, s.FixedLineHeight(22), rowTint, glide,
	).Children(func() {
		ui.Row().Style(s.Width(16), s.Height(22), s.Shrink(0), s.Align(s.Center), s.Justify(s.Center)).Children(func() { level(j.priority) })
		facts := func() ui.Element {
			return ui.Text(j.facts).Style(muted, s.FontSize(textSM), s.SingleLine(true), s.MinWidth(0)).TooltipTruncated()
		}
		ui.Column().Style(fill, s.Align(s.Start)).Children(func() {
			ui.Text(j.say).Style(s.MaxLines(2), s.MinWidth(0), s.MaxWidth(s.Percent(100)), s.When(j.front, s.TextColor(accent), s.FontWeight(600))).TooltipTruncated()
			// 窄了，等谁、哪天到期放到任务下面
			if j.facts != "" {
				ui.Show(narrow, func() { facts().Style(s.FixedLineHeight(18), s.MaxWidth(s.Percent(100))) })
			}
		})
		if j.facts != "" {
			ui.Show(func() bool { return !narrow() }, func() { facts().Style(s.MaxWidth(280), s.Shrink(0), s.MarginLeft(16)) })
		}
		// 项目自成一列，宽度固定，没有项目也空着，前面的日子才对得齐
		ui.Row().Style(
			s.Align(s.Center), s.Gap(4), s.Shrink(0), s.Height(22), s.MarginLeft(16), muted, s.FontSize(textSM),
			s.Width(func() float32 {
				if narrow() {
					return 104
				}
				return 128
			}),
		).Children(func() {
			if j.project != "" {
				ui.Row().Style(s.Size(16), s.Shrink(0), s.Align(s.Center), s.Justify(s.Center)).Tooltip(domain.Kinds[j.kind]).Children(func() { pic(kindMarks[j.kind], 13) })
				ui.Text(j.project).Style(s.SingleLine(true), s.MinWidth(0)).TooltipTruncated()
			}
		})
	})
}
