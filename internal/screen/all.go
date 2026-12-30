package screen

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"moon-workspace/internal/domain"
	"moon-workspace/internal/session"
)

// tile 是全部项目里的一格。
type tile struct {
	id, name, state, now string
	kind                 domain.Kind
	priority, first      domain.Priority
}

func (v *view) tiles(all []*domain.Project) []tile {
	wb, now := v.s.Bench.Get(), v.s.Now.Get()
	var out []tile
	for _, p := range all {
		c := tile{id: p.ID, name: p.Name, kind: p.Kind, priority: p.Priority}
		active := wb.ActivityOf(p)
		if l := wb.LineOf(p, now); l != nil && l.Ask != nil {
			active, c.now = domain.Deciding, l.Ask.Say
		}
		underway := wb.Underway(p.ID, domain.ToDay(now))
		if len(underway) > 0 {
			c.now, c.first = underway[0].Say, underway[0].Priority
		}
		state := []string{domain.StateOf(p.Kind, p.State).Name}
		if active != domain.Doing && !(active == domain.Awaiting && p.State == domain.Care) {
			state = append(state, domain.Activities[active])
		}
		if len(underway) > 1 {
			state = append(state, itoa(len(underway))+" 件进行中")
		}
		c.state = strings.Join(state, " · ")
		out = append(out, c)
	}
	return out
}

func (v *view) all() {
	type page struct {
		groups []domain.ProjectGroup
		paused []*domain.Project
	}
	now := ui.NewMemoFunc(func() page {
		g, p := v.s.Bench.Get().AllOf(v.s.Space())
		return page{g, p}
	}, same)
	areas := func() []string {
		var out []string
		for _, g := range now.Get().groups {
			out = append(out, g.ID)
		}
		return out
	}
	group := func(id string) domain.ProjectGroup {
		for _, g := range now.Get().groups {
			if g.ID == id {
				return g
			}
		}
		return domain.ProjectGroup{}
	}
	inside := func(id string) []*domain.Project { return group(id).Projects }
	v.scene(func() {
		v.pageHead("全部项目", v.create)
		ui.Column().Style(s.Gap(40), s.Align(s.Stretch)).Children(func() {
			ui.For(areas, func(id string) string { return id }, func(id string) {
				ui.Row().Style(s.Align(s.Start)).Children(func() {
					v.areaHead(id, func() string { return group(id).Name })
					ui.Column().Style(fill, s.Align(s.Stretch)).Children(func() {
						ui.Show(func() bool { return len(inside(id)) > 0 }, func() {
							ui.Box().Style(s.Columns(s.RepeatAutoFill(s.Fr(1).Min(200))), s.Gap(24)).Children(func() {
								ui.For(func() []tile { return v.tiles(inside(id)) }, func(c tile) string { return c.id }, v.tile)
							})
						}, func() { ui.Text("还没有项目").Style(faint, s.FixedLineHeight(control)) })
					})
				}).Group()
			})
			ui.Show(func() bool { return len(now.Get().paused) > 0 }, func() {
				ui.Row().Style(s.Align(s.Start)).Children(func() {
					ui.Text("已暂停").Role(ui.RoleHeading).Style(s.Width(144), s.Shrink(0), muted, big, s.FontWeight(600), s.FixedLineHeight(control))
					ui.Row().Style(fill, s.Wrap(true), s.GapX(24), big, s.FixedLineHeight(control)).Children(func() {
						ui.For(func() []*domain.Project { return now.Get().paused }, func(p *domain.Project) string { return p.ID }, func(p *domain.Project) {
							v.link(func() { v.s.Open(session.Project, p.ID) }, func() { ui.Text(p.Name) }).Style(s.MarginX(-8))
						})
					})
				})
			})
		})
	})
}

// areaHead 是领域的名字。领域很少改，指到时才出现那个按钮。
func (v *view) areaHead(id string, name func() string) {
	renaming, open := ui.NewSignal(false), ui.NewSignal(false)
	ui.Row().Style(s.Width(144), s.Shrink(0), s.Gap(4), s.MinHeight(control), s.PaddingRight(8)).Children(func() {
		var more ui.Element
		ui.Show(renaming.Get, func() {
			v.rename(ui.Untrack(name), "领域名称", 12, func(t string) { v.s.Run(domain.Op{Do: "rename-area", ID: id, Name: t}) }, func(keys bool) {
				renaming.Set(false)
				if keys {
					more.Focus(quietly)
				}
			}).Style(fill, big, s.FontWeight(600))
		}, func() {
			ui.Text(name).Role(ui.RoleHeading).Style(s.MinWidth(0), big, s.FontWeight(600), s.LineHeight(1.3), s.PaddingY(4))
		})
		if id == "" {
			return
		}
		v.menu(func(m *ui.MenuParts) {
			more = v.moreButton(m, func() string { return name() + "的更多操作" }, open).Style(
				s.Opacity(0), s.GroupHover(s.Opacity(1)), s.GroupFocusWithin(s.Opacity(1)), s.When(open.Get, s.Opacity(1)),
			)
		}, open, menuLook{}, func() []choice {
			return []choice{
				{label: "改名", icon: icPencil, do: func() { renaming.Set(true) }},
				{label: "解散领域", icon: icTakeOut, do: func() { v.s.Run(domain.Op{Do: "drop-area", ID: id}) }},
			}
		})
	})
}

// moreButton 是三个点，点开还有别的能做。
func (v *view) moreButton(m *ui.MenuParts, label func() string, open *ui.Signal[bool]) ui.Element {
	return m.Trigger.Label(label).Tooltip(label).Style(iconStyle, s.When(open.Get, s.Background(bgHover), s.TextColor(fgPrimary))).Children(func() { pic(icMore, 16) })
}

func (v *view) tile(c tile) {
	// 字多字少都从顶上排起，一排才齐
	ui.ButtonBase().OnClick(func() { v.s.Open(session.Project, c.id) }).Style(
		s.Direction(s.Vertical), s.Align(s.Start), s.Justify(s.Start), s.Padding(12), s.Margin(-12), s.Radius(radiusCard), s.MinWidth(0),
		s.Hover(s.Background(bgHover)), s.Pressed(s.Background(bgSelected)), pressable,
	).Children(func() {
		// 名字和左边的领域在一条线上，下面几行跟名字对齐
		ui.Row().Style(s.Align(s.Start), s.Gap(8), s.MaxWidth(s.Percent(100))).Children(func() {
			ui.Row().Style(s.Size(16), s.Height(control), s.Shrink(0), s.Align(s.Center), muted).Tooltip(domain.Kinds[c.kind]).AccessHidden(true).Children(func() { pic(kindMarks[c.kind], 16) })
			ui.Column().Style(s.MinWidth(0), s.Align(s.Start)).Children(func() {
				v.saidWith(c.name, c.priority).Style(big, s.FontWeight(600), s.LineHeight(1.3), s.PaddingY(4))
				ui.Text(c.state).Style(muted, s.FontSize(textSM))
				if c.now != "" {
					v.saidWith(c.now, c.first).Style(s.MarginTop(4))
				}
			})
		})
	})
}

// saidWith 是一句话，后面跟着优先级的柱子。
func (v *view) saidWith(text string, p domain.Priority) ui.Element {
	return ui.RichText(func() {
		ui.Text(text)
		if p != "" {
			level(p).Style(s.MarginLeft(8), s.Height(14), s.BaselineShift(-3.5))
		}
	}).Style(s.MinWidth(0), s.MaxWidth(s.Percent(100)))
}

// create：建项目和建领域是两件事，各有各的按钮和表单。类型是项目才有的。
func (v *view) create() {
	v.makers([]maker{{"新建项目", v.newProject}, {"新建领域", func(close func()) {
		v.newForm("领域", 12, close, nil, func(name string) string {
			return v.s.Run(domain.Op{Do: "area", SpaceID: v.s.Space().ID, Name: name})
		})
	}}})
}

// maker 是页名右边的一个新建按钮，点了换成 form 画的表单。
type maker struct {
	name string
	form func(close func())
}

func (v *view) makers(all []maker) {
	making := ui.NewSignal("")
	last := ""
	ui.Row().Style(
		// 表单比页名那行高，往两边各让一半，页名才和别的页在同一条线上
		s.Gap(8), s.MinHeight(controlXL), s.MarginY(func() float32 { return (v.line() - controlXL) / 2 }), s.Justify(s.End),
		// 表单和页名同一行；真的放不下了才换行
		s.When(func() bool { return making.Get() != "" }, s.Grow(1), s.Basis(0)), s.MinWidth(func() float32 {
			if making.Get() == "" {
				return 0
			}
			return min(460, v.room()-v.moon()-40)
		}),
	).Children(func() {
		ui.DynamicOn(making.Get, func(what string) {
			close := func() { last = what; making.Set("") }
			for _, m := range all {
				if m.name == what {
					m.form(close)
					return
				}
			}
			for _, m := range all {
				el := v.withIcon(secondary, icPlus, 16, m.name, func() { making.Set(m.name) })
				// 表单收起后，焦点回到打开它的按钮
				if last == m.name {
					el.AutoFocus(quietly)
				}
			}
		})
	})
}

func (v *view) newProject(close func()) {
	kind, area := ui.NewSignal(domain.App), ui.NewSignal("")
	v.newForm("项目", 24, close, func() {
		pick(v, selectLook{label: "类型", named: true}, kinds, kind.Get, kind.Set).Style(s.Shrink(0))
		if len(ui.Untrack(v.areas)) > 1 {
			pick(v, selectLook{label: "领域", named: true}, v.areas, area.Get, area.Set)
		}
	}, func(name string) string {
		return v.s.Run(domain.Op{Do: "project", SpaceID: v.s.Space().ID, Name: name, Kind: kind.Peek(), AreaID: area.Peek()})
	})
}

func kinds() []option[domain.Kind] {
	var out []option[domain.Kind]
	for _, k := range domain.KindList {
		out = append(out, option[domain.Kind]{value: k, name: domain.Kinds[k]})
	}
	return out
}

// areas 是能放进哪个领域，第一个是不放。
func (v *view) areas() []option[string] {
	out := []option[string]{{value: "", name: "无"}}
	for _, a := range v.s.Bench.Get().AreasOf(v.s.Space().ID) {
		out = append(out, option[string]{value: a.ID, name: a.Name})
	}
	return out
}

func (v *view) newForm(what string, limit int, close, more func(), make func(string) string) {
	name := ui.NewSignal("")
	ready := func() bool { return domain.Trim(name.Get()) != "" }
	do := func() {
		// 没建成（比如重名），写的留着改
		if t := domain.Trim(name.Peek()); t != "" && make(t) == "" {
			close()
		}
	}
	v.form("新建"+what, close, func() {
		v.formInput(name, what+"名称", what+"名称", limit, do, close).AutoFocus(quietly)
		if more != nil {
			more()
		}
		v.button(ghost, "取消", close)
		v.button(primary, "新建", do).Disabled(func() bool { return !ready() })
	}).Style(s.Width(720), s.MaxWidth(s.Percent(100)))
}
