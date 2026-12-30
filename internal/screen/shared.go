package screen

import (
	"fmt"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"moon-workspace/internal/domain"
)

// levels 是优先级的几档，没定的也算一档
var levels = func() []option[domain.Priority] {
	out := []option[domain.Priority]{{"", "没定", levelMarks[""]}}
	for _, p := range domain.PriorityList {
		out = append(out, option[domain.Priority]{p, domain.Priorities[p], levelMarks[p]})
	}
	return out
}()

// level 是优先级的柱子，没定的不画。紧急和高深一点；蓝色留给最优先的那一件。
func level(p domain.Priority) ui.Element {
	if p == "" {
		return ui.Element{}
	}
	return ui.Row().Style(s.Height(20), s.Shrink(0), s.Align(s.Center), muted, s.When(p == domain.Urgent || p == domain.High, s.TextColor(fgPrimary))).
		Tooltip("优先级" + domain.Priorities[p]).Label("优先级" + domain.Priorities[p]).
		Children(func() { pic(levelMarks[p], 14) })
}

type answerLook struct {
	// primary：第一个是倾向的
	primary bool
	digits  bool
	// say 是没有能选的，就让你说
	say func()
	// tight 是只占一行，放不下就省略
	tight bool
}

// answers 是可以直接点的回答，按数字也行。
func (v *view) answers(all []domain.Answer, o answerLook) {
	quiet := true
	for _, a := range all {
		quiet = quiet && a.Quiet
	}
	first := secondary
	if o.primary {
		first = primary
	}
	if o.say != nil && quiet {
		b := v.button(first, "说下一步", o.say)
		if o.digits {
			v.digit(1, "", b, o.say)
		}
	}
	for i, a := range all {
		t := secondary
		if a.Quiet {
			t = ghost
		} else if i == 0 {
			t = first
		}
		look := func(b ui.Element, do func()) {
			tip := ""
			if utf8.RuneCountInString(a.Label) > 12 {
				tip = a.Label
			}
			if o.digits && !a.Quiet {
				v.digit(i+1, tip, b, do)
			} else if tip != "" {
				b.Tooltip(tip)
			}
			b.Style(s.MaxWidth(s.Percent(100)), s.PaddingY(4), s.NoWrap(false))
		}
		words := func() { ui.Text(a.Label).Style(s.MinWidth(0), s.When(o.tight, s.SingleLine(true))) }
		if a.Op != nil {
			do := func() { v.s.Run(*a.Op) }
			look(v.buttonOf(t, do, words), do)
			continue
		}
		open := ui.NewSignal(false)
		v.menu(func(m *ui.MenuParts) {
			look(m.Trigger.Style(buttonBase, buttonTones[t]).Children(words), func() { open.Set(true) })
		}, open, menuLook{}, func() []choice {
			var out []choice
			for _, c := range a.Choices {
				out = append(out, choice{label: c.Label, do: func() { v.s.Run(*c.Op) }})
			}
			return out
		})
	}
}

// answerRow 是一排回答
func answerRow(inside func()) ui.Element {
	return ui.Row().Style(s.Wrap(true), s.Align(s.Center), s.Gap(8), s.MarginTop(16)).Children(inside)
}

// entries 是原话，从旧到新排着，跨了年才写一次年份。
func (v *view) entries(all []*domain.Entry) ui.Element {
	return ui.Column().Selectable().Role(ui.RoleList).Label("原话").Style(s.Gap(8), s.MaxWidth(720), s.MarginTop(16), rise()).Children(func() {
		last, now := "", domain.ToDay(v.c.Now())
		for _, e := range all {
			day := domain.DayOf(e.At)
			year := day[:4]
			turned := year != last
			last = year
			ui.Row().Role(ui.RoleListItem).Style(s.Align(s.Start)).Children(func() {
				ui.Column().Style(s.Width(88), s.Shrink(0)).Children(func() {
					if turned && year != now[:4] {
						ui.Text(year+" 年").Style(muted, s.FontWeight(500))
					}
					ui.Text(monthDay(day)).Style(faint, nums)
				})
				text := e.Text
				if e.By != "" {
					text = e.By + " 记的：" + text
				}
				ui.Text(text).Style(fill)
			})
		}
	})
}

// monthDay 是“12 月 29 日”
func monthDay(day string) string {
	var y, m, d int
	fmt.Sscanf(day, "%d-%d-%d", &y, &m, &d)
	return fmt.Sprintf("%d 月 %d 日", m, d)
}

// link 是能点的一行字，指着时底下淡淡一块。
func (v *view) link(do func(), inside func()) ui.Element {
	return ui.ButtonBase().OnClick(do).Style(s.PaddingX(8), s.MarginX(-8), s.Radius(radiusControl), s.MinWidth(0), s.Justify(s.Start), pressable, sink, s.Hover(s.Background(bgHover))).Children(inside)
}

func itoa(n int) string { return fmt.Sprint(n) }
