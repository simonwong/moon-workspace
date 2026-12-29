package screen

import (
	"regexp"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"moon-workspace/internal/domain"
)

// mindset 是每种类型的项目，各状态是什么样子。说明可以改写，AI 看的也是这一份。
func (v *view) mindset(first domain.Kind) {
	mine := func() []*domain.Project {
		var out []*domain.Project
		for _, p := range v.s.Bench.Get().Projects.All() {
			if p.SpaceID == v.s.Space().ID && !domain.IsEnded(p) {
				out = append(out, p)
			}
		}
		return out
	}
	if first == "" {
		first = domain.App
		if all := ui.Untrack(mine); len(all) > 0 {
			first = all[0].Kind
		}
	}
	kind := ui.NewSignal(first)
	tabs := func() []part {
		var out []part
		for _, k := range domain.KindList {
			out = append(out, part{id: string(k), name: domain.Kinds[k]})
		}
		return out
	}
	v.scene(func() {
		v.pageHead("Mindset", nil)
		ui.Text("项目现在是什么样子，工作台会怎么帮。你改写的说明，AI 也照着理解。").Style(muted, big, s.MarginBottom(16))
		v.segmented("类型", tabs, func() string { return string(kind.Get()) }, func(id string) { kind.Set(domain.Kind(id)) }, v.room).Style(s.AlignSelf(s.Start), s.Background(bgSelected))
		ui.DynamicOn(kind.Get, func(k domain.Kind) {
			ui.Column().Role(ui.RoleList).Style(s.Gap(32), s.MarginTop(40), s.Align(s.Stretch)).Children(func() {
				for _, st := range domain.States[k] {
					v.node(k, st, mine)
				}
			})
		})
	})
}

func (v *view) node(k domain.Kind, st domain.StateInfo, mine func() []*domain.Project) {
	narrow := func() bool { return v.wide() <= 960 }
	ui.Row().Role(ui.RoleListItem).Style(s.Align(s.Start), s.Gap(12)).Children(func() {
		ui.Row().Style(s.Size(20), s.Height(30), s.Shrink(0), s.Align(s.Center), muted).Children(func() { pic(projectMarks[st.ID], 20) })
		ui.Row().Style(fill, s.Align(s.Start), s.Gap(12), s.When(narrow, s.Direction(s.Vertical), s.Align(s.Stretch))).Children(func() {
			half := s.Of(fill, s.When(narrow, s.Grow(0), s.Basis(s.Auto)))
			ui.Column().Style(half, s.Align(s.Stretch)).Children(func() {
				ui.RichText(func() {
					ui.Text(st.Name).Style(s.FontSize(textTitle), s.FontWeight(600))
					// 手上哪些项目是这个状态
					ui.Text(func() string {
						var names []string
						for _, p := range mine() {
							if p.Kind == k && p.State == st.ID {
								names = append(names, p.Name)
							}
						}
						n := len(names)
						text := strings.Join(names[:min(n, 3)], "、")
						if n > 3 {
							text += " 等 " + itoa(n) + " 个"
						}
						return text
					}).Style(s.MarginLeft(12), muted, s.FontSize(textXS))
				}).Role(ui.RoleHeading).Style(s.FixedLineHeight(30))
				write := func(t string) {
					v.s.Run(domain.Op{Do: "note-state", Kind: k, State: st.ID, Text: t})
				}
				v.editable(blank{
					label: st.Name + "的说明", hint: st.Means, max: domain.MaxNote, save: write,
					value: func() string { return v.s.Bench.Get().MeansOf(k, st) },
				}).Style(s.MarginTop(4), big, s.FixedLineHeight(24))
				ui.Show(func() bool { return v.s.Bench.Get().Notes[string(k)+"."+string(st.ID)] != "" }, func() {
					v.button(ghost, "换回原来的", func() { write("") }).Style(s.AlignSelf(s.Start), s.Margin(4, 0, 0, -12))
				})
			})
			ui.Column().Style(half, s.Gap(4), s.PaddingTop(4), s.FixedLineHeight(24), s.Align(s.Stretch)).Children(func() {
				line := func(name string, all ...string) {
					ui.Row().Style(s.Align(s.Start), s.Gap(12)).Children(func() {
						ui.Text(name).Style(s.Width(64), s.Shrink(0), muted)
						ui.Column().Style(fill).Children(func() {
							for _, t := range all {
								ui.Text(t)
							}
						})
					})
				}
				if st.ID == domain.Care {
					line("来问你", "每 "+itoa(domain.CareDays)+" 天：需要再迭代一轮吗？")
				}
				if st.ID == domain.Build {
					line("来问你", itoa(domain.QuietDays)+" 天没有进展：还继续吗？")
				}
				if len(st.Propose) > 0 {
					var all []string
					for _, d := range st.Propose {
						all = append(all, plain(d))
					}
					line("会提议", all...)
				}
			})
		})
	})
}

var named = regexp.MustCompile(` ?\{name\} ?`)

// plain 说会提议什么。做完还要等结果的，说清几天后来问
func plain(d domain.Draft) string {
	t := named.ReplaceAllString(d.Say, "项目")
	if w, ok := domain.Awaits[d.Awaits]; ok {
		t += "，" + itoa(w.Days) + " 天后问" + w.On
	}
	return t
}
