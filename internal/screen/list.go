package screen

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"moon-workspace/internal/domain"
	"moon-workspace/internal/session"
)

// look 打开列表里的一行，是项目还是任务看编号。
func (v *view) look(id string) {
	if v.s.Bench.Peek().Projects.Get(id) != nil {
		v.s.Open(session.Project, id)
	} else {
		v.s.Open(session.Task, id)
	}
}

// found 是搜索结果，盖在原来那页上面。
func (v *view) found() {
	rows := ui.NewMemoFunc(func() []domain.Row { return v.s.Bench.Get().FindText(v.s.Query.Get()) }, same)
	ui.Watch(func() string {
		if n := len(rows.Get()); n > 0 {
			return fmt.Sprintf("找到 %d 个", n)
		}
		return "没有找到"
	}, func(now, _ string) { v.c.Announce(now) })
	v.scene(func() {
		ui.Column().Role(ui.RoleList).Label("搜索结果").Style(s.MaxWidth(880), s.Align(s.Stretch)).Children(func() {
			ui.For(rows, func(r domain.Row) string { return r.ID }, func(r domain.Row) { v.row(r, "") })
		})
		ui.Show(func() bool { return len(rows.Get()) == 0 }, func() { ui.Text("没有找到。").Style(faint) })
	})
}

// month 是同一个月里结束的，已经从新到旧排好。
type month struct {
	name string
	rows []domain.Row
}

func (v *view) months() []month {
	var out []month
	year := itoa(v.s.Now.Get().Year())
	for _, r := range v.s.Bench.Get().EndedIn(v.s.Space().ID) {
		day := domain.DayOf(r.At)
		name := strings.TrimPrefix(day[5:7], "0") + " 月"
		if day[:4] != year {
			name = day[:4] + " 年 " + name
		}
		if n := len(out); n == 0 || out[n-1].name != name {
			out = append(out, month{name: name})
		}
		last := &out[len(out)-1]
		last.rows = append(last.rows, r)
	}
	return out
}

func (v *view) ended() {
	months := ui.NewMemoFunc(v.months, same)
	v.scene(func() {
		v.pageHead("已结束", nil)
		ui.Column().Style(s.Gap(24), s.MaxWidth(880), s.Align(s.Stretch)).Children(func() {
			ui.For(months, func(m month) string { return m.name }, func(m month) {
				ui.Row().Style(s.Align(s.Start)).Children(func() {
					ui.Text(m.name).Role(ui.RoleHeading).Style(s.Width(96), s.Shrink(0), muted, s.FixedLineHeight(controlLG))
					ui.Column().Role(ui.RoleList).Style(fill, s.Align(s.Stretch)).Children(func() {
						for _, r := range m.rows {
							v.row(r, strings.TrimPrefix(domain.DayOf(r.At)[8:], "0")+" 日")
						}
					})
				})
			})
		})
		ui.Show(func() bool { return len(months.Get()) == 0 }, func() { ui.Text("还没有结束的项目或任务。").Style(faint) })
	})
}

// row 是一行：哪天，名字，出处。名字再长，也给后面的出处留一截。搜索结果没有哪天。
func (v *view) row(r domain.Row, day string) {
	ui.ButtonBase().OnClick(func() { v.look(r.ID) }).FocusRingOffset(-2).Style(
		s.Justify(s.Start), s.Gap(16), s.Height(controlLG), s.PaddingX(12), s.MarginX(-12), s.Radius(radiusControl),
		s.Hover(s.Background(bgHover)), s.Pressed(s.Background(bgSelected)), pressable,
	).Children(func() {
		small := s.Of(faint, s.FontSize(textSM))
		if day != "" {
			ui.Text(day).Style(small, nums, s.TextAlign(s.End), s.Width(32), s.Shrink(0))
		}
		ui.Text(r.Name).Style(s.SingleLine(true), s.MaxWidth(s.Percent(60)), s.Shrink(0)).TooltipTruncated()
		ui.Text(r.Note).Style(s.SingleLine(true), fill, small).TooltipTruncated()
	})
}
