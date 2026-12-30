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
		v.pageHead("管理空间", func() {
			v.makers([]maker{{"新建空间", func(close func()) {
				v.newForm("空间", 12, close, nil, func(name string) string { return v.s.Run(domain.Op{Do: "space", Name: name}) })
			}}})
		})
		ui.Box().Style(s.Columns(v.cardCols), s.GapY(56), s.GapX(func() float32 { return v.room() * .08 }), s.Align(s.Start)).Children(func() {
			ui.For(ids, func(id string) string { return id }, v.space)
		})
	})
}

func (v *view) space(id string) {
	mine := lastOf(func() *domain.Space { return v.s.Bench.Get().Spaces.Get(id) })
	name := func() string { return mine.Get().Name }
	renaming, open := ui.NewSignal(false), ui.NewSignal(false)
	ui.Column().Style(s.MinWidth(0), s.Align(s.Stretch)).Children(func() {
		ui.Row().Style(s.Align(s.Start), s.Justify(s.SpaceBetween), s.MarginBottom(12)).Children(func() {
			var more ui.Element
			ui.Column().Style(fill, s.Align(s.Stretch)).Children(func() {
				ui.Show(renaming.Get, func() {
					v.rename(ui.Untrack(name), "空间名称", 12, func(t string) { v.s.Run(domain.Op{Do: "rename-space", ID: id, Name: t}) }, func(keys bool) {
						renaming.Set(false)
						if keys {
							more.Focus(quietly)
						}
					}).Style(big, s.FontWeight(600), s.Height(control))
				}, func() {
					ui.Text(name).Role(ui.RoleHeading).Style(big, s.FontWeight(600), s.FixedLineHeight(control))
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
				}).Style(muted, s.FontSize(textSM))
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
		v.memo(func() string { return name() + "的背景" }, "写几句背景，AI 做决定前会先看", domain.MaxBackground, func() string { return mine.Get().Background }, func(t string) string { return v.s.Run(domain.Op{Do: "set-background", ID: id, Background: t}) })
	})
}

func (v *view) cardCols() s.TrackList {
	switch w := v.wide(); {
	case w <= 640:
		return s.Repeat(1, s.Fr(1))
	case w <= 960:
		return s.Repeat(2, s.Fr(1))
	}
	return s.Repeat(3, s.Fr(1))
}
