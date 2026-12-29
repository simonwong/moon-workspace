package screen

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"moon-workspace/internal/domain"
)

func (v *view) spaces() {
	ids := func() []string {
		var out []string
		for _, sp := range v.s.Bench.Get().SpaceList() {
			out = append(out, sp.ID)
		}
		return out
	}
	v.scene(func() {
		v.pageHead("管理空间", nil)
		ui.Box().Style(s.Columns(v.cardCols), s.GapY(56), s.GapX(func() float32 { return v.room() * .08 }), s.Align(s.Start)).Children(func() {
			ui.For(ids, func(id string) string { return id }, v.space)
			v.newSpace()
		})
	})
}

func (v *view) space(id string) {
	mine := lastOf(func() *domain.Space { return v.s.Bench.Get().Spaces.Get(id) })
	name := func() string { return mine.Get().Name }
	renaming, open := ui.NewSignal(false), ui.NewSignal(false)
	ui.Column().Style(s.MinWidth(0), s.Align(s.Stretch)).Children(func() {
		ui.Row().Style(s.Justify(s.SpaceBetween), s.MarginBottom(16)).Children(func() {
			var more ui.Element
			ui.Column().Style(fill, s.Align(s.Stretch)).Children(func() {
				ui.Show(renaming.Get, func() {
					v.rename(ui.Untrack(name), "空间名称", 12, func(t string) { v.s.Run(domain.Op{Do: "rename-space", ID: id, Name: t}) }, func(keys bool) {
						renaming.Set(false)
						if keys {
							more.Focus(quietly)
						}
					}).Style(s.FontSize(textTitle), s.FontWeight(600), s.Height(36))
				}, func() {
					ui.Text(name).Role(ui.RoleHeading).Style(s.FontSize(textTitle), s.FontWeight(600), s.FixedLineHeight(36))
				})
				ui.Text(func() string {
					projects, loose := 0, 0
					wb := v.s.Bench.Get()
					for _, p := range wb.Projects.All() {
						if p.SpaceID == id && !domain.IsEnded(p) {
							projects++
						}
					}
					for _, t := range wb.Tasks.All() {
						if t.SpaceID == id && t.ProjectID == "" && domain.IsLive(t) {
							loose++
						}
					}
					return itoa(projects) + " 个项目，" + itoa(loose) + " 个独立任务"
				}).Style(muted)
			})
			v.menu(func(m *ui.MenuParts) {
				more = v.moreButton(m, func() string { return name() + "的更多操作" }, open)
			}, open, menuLook{end: true}, func() []choice {
				do := func(op domain.Op) func() { return func() { v.s.Run(op) } }
				out := []choice{{label: "改名", icon: icPencil, do: func() { renaming.Set(true) }}}
				all := v.s.Bench.Peek().SpaceList()
				if all[0].ID != id {
					out = append(out, choice{label: "往前移", icon: icReturn, do: do(domain.Op{Do: "space-up", ID: id})})
				}
				for _, o := range all {
					if o.ID != id {
						out = append(out, choice{label: "合并到" + o.Name, icon: icMerge, do: do(domain.Op{Do: "merge-space", ID: id, Into: o.ID})})
					}
				}
				if len(all) > 1 {
					out = append(out, choice{label: "删除", icon: icTrash, risk: true, do: do(domain.Op{Do: "remove-space", ID: id})})
				}
				return out
			})
		})
		v.memo(func() string { return name() + "的背景" }, "写几句背景：现在是什么情况，什么最要紧，哪些可以放一放。AI 做决定前都会先看", domain.MaxBackground, func() string { return mine.Get().Background }, func(t string) string { return v.s.Run(domain.Op{Do: "set-background", ID: id, Background: t}) })
	})
}

func (v *view) newSpace() {
	name := ui.NewSignal("")
	taken := func() bool {
		for _, sp := range v.s.Bench.Get().SpaceList() {
			if sp.Name == domain.Trim(name.Get()) {
				return true
			}
		}
		return false
	}
	do := func() {
		t := domain.Trim(name.Peek())
		if t != "" && !ui.Untrack(taken) && v.s.Run(domain.Op{Do: "space", Name: t}) == "" {
			name.Set("")
		}
	}
	ui.Column().Style(s.MinWidth(0), s.Align(s.Stretch)).Children(func() {
		v.form("新空间", nil, func() {
			v.formInput(name, "新空间的名字", "新空间的名字", 12, do, nil).Style(s.MinWidth(0))
			v.button(primary, "新建", do).Disabled(func() bool { return taken() || domain.Trim(name.Get()) == "" })
		})
		ui.Text(func() string {
			if taken() {
				return "已经有这个空间了。"
			}
			return "各空间的先后互不影响。"
		}).Style(faint, s.FontSize(textSM), s.MarginTop(16))
	})
}
