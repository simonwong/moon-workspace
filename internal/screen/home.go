package screen

import (
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"moon-workspace/internal/domain"
	"moon-workspace/internal/session"
)

// 句子里最多写这么长，全文停在上面看，或者点进去
const (
	longTask    = 40
	longProject = 16
	longWhy     = 60
)

// bit 是一句话里的一小段：几个字，或者一个图标。
type bit struct {
	text string
	kind domain.Kind
	look s.Attr
	tip  string
	// name 是读屏念的，text 里夹了符号时才写
	name string
	do   func()
}

var (
	thingLook = s.Of(
		s.TextColor(fgPrimary), s.MarginX(1.5), s.DottedUnderline(true), s.DecorationThickness(2), s.DecorationColor(s.LightDark(s.Hex("#67697299"), s.Hex("#94969f99"))),
		s.Hover(s.DottedUnderline(false), s.Underline(true)),
	)
	frontLook = s.Of(thingLook, s.FontWeight(600), s.DecorationThickness(2), s.DecorationColor(accent))
	openWords = regexp.MustCompile(`^(先|今天|继续)`)
	hasEnd    = regexp.MustCompile(`[。！？!?…]$`)
	tail      = regexp.MustCompile(`[。！!；;，,\s]+$`)
)

// talker 把今天的安排说成几句话。一句话里同一个项目只提一次名字。
type talker struct {
	v    *view
	day  domain.Day
	told map[string]bool
	size float32
}

func (t *talker) thing(task *domain.Task) []bit {
	v, wb, now := t.v, t.v.s.Bench.Get(), t.v.s.Now.Get()
	today := domain.ToDay(now)
	front := len(t.day.First) > 0 && t.day.First[0].ID == task.ID
	var from *domain.Project
	if task.ProjectID != "" && !t.told[task.ProjectID] {
		if from = wb.Projects.Get(task.ProjectID); from != nil {
			t.told[from.ID] = true
		}
	}
	say := tail.ReplaceAllString(task.Say, "")
	short := domain.Clip(say, longTask)
	var tips []string
	if short != say {
		tips = append(tips, say)
	}
	day := ""
	if !front {
		var more []string
		for _, x := range []string{wb.TipOf(task, today), domain.Deadline(task, now)} {
			if x != "" {
				more = append(more, x)
			}
		}
		if len(more) > 0 {
			tips = append(tips, strings.Join(more, "。"))
		}
		// 第一件的日子写在它后面那句里；今天到期的，话里已经说了今天得做
		if task.When != nil && domain.DaysBetween(today, task.When.To) == 1 {
			day = domain.Deadline(task, now)
		}
	}
	open := func() { v.s.Open(session.Task, task.ID) }
	var out []bit
	if from != nil {
		out = append(out, bit{kind: from.Kind, tip: domain.Kinds[from.Kind], do: open})
	}
	look := s.Of(thingLook, s.UnderlineOffset(t.size*.34))
	if front {
		look = s.Of(frontLook, s.UnderlineOffset(t.size*.34))
	}
	out = append(out, bit{text: short, look: look, tip: strings.Join(tips, "\n"), do: open})
	small := s.Of(s.UnderlineOffset(t.size*.23), s.FontSize(t.size*.68), faint, s.MarginLeft(8), s.MarginRight(2))
	if from != nil {
		out = append(out, bit{text: whole(domain.Clip(from.Name, longProject)), name: from.Name, look: s.Of(thingLook, small), tip: from.Name, do: func() { v.s.Open(session.Project, from.ID) }})
	}
	if day != "" {
		out = append(out, bit{text: day, look: small})
	}
	return out
}

func words(text string) bit { return bit{text: text} }

// whole 让一个短名字不从中间折行：字和字之间放一个不占地方、也不许换行的符号。长的照常折。
func whole(name string) string {
	if utf8.RuneCountInString(name) > 8 {
		return name
	}
	return strings.Join(strings.Split(name, ""), "\u2060")
}

func (t *talker) list(all []*domain.Task, first, join, end string) []bit {
	out := []bit{words(first)}
	for i, x := range all {
		if i > 0 {
			out = append(out, words(join))
		}
		out = append(out, t.thing(x)...)
	}
	return append(out, words(end))
}

// speech 是首页要说的几句：先说的，和放不下时从后往前收起的。
type speech struct {
	// lead 在按钮前面，rest 在后面
	lead, rest [][]bit
	note       string
}

func (v *view) speech(d domain.Day, then, spare int) speech {
	t := &talker{v: v, day: d, told: map[string]bool{}, size: v.say()}
	var out speech
	// 忙不忙由月亮说；一件要做的都没有，才用得着说一句
	if d.Mood == 0 {
		out.lead = append(out.lead, []bit{words(d.Line)})
	}
	if q := d.Ask; q != nil {
		p := []bit{words("先定一件事：")}
		if q.Project != nil {
			p = append(p, bit{kind: q.Project.Kind, tip: domain.Kinds[q.Project.Kind]})
		}
		out.lead = append(out.lead, append(p, bit{text: domain.Clip(q.Ask.Say, longWhy), look: s.Of(frontLook, s.UnderlineOffset(t.size*.34)), tip: q.Ask.Say, do: func() { v.goLine(q) }}))
		out.note = q.Ask.Note
	}
	if len(d.First) > 0 {
		head := d.First[0]
		start := "建议先"
		if openWords.MatchString(head.Say) {
			start = "建议"
		}
		p := append([]bit{words(start)}, t.thing(head)...)
		end := ""
		if d.Why != "" {
			end = "，" + domain.Clip(d.Why, longWhy)
		}
		if !hasEnd.MatchString(d.Why) {
			end += "。"
		}
		p = append(p, words(end))
		if len(d.First) > 1 {
			with := "可以一起做。"
			if d.Forced {
				with = "今天也得做。"
			}
			p = append(p, t.list(d.First[1:], "", "、", with)...)
		}
		out.lead = append(out.lead, p)
	}
	if then > 0 {
		out.rest = append(out.rest, t.list(d.Then[:then], "做完再接着", "、", "。"))
	}
	if spare > 0 {
		join := "，或者"
		if len(d.Spare) > 2 {
			join = "、"
		}
		out.rest = append(out.rest, t.list(d.Spare[:spare], "有时间还可以", join, "。"))
	}
	return out
}

func (v *view) goLine(l *domain.Line) {
	if l.Project != nil {
		v.s.Open(session.Project, l.Project.ID)
	} else {
		v.s.Open(session.Task, l.ID)
	}
}

func (v *view) sayStyle() s.Attr {
	return s.Of(muted, s.FontSize(v.say()), s.FixedLineHeight(v.line()), s.Pretty(true))
}

// sentence 画一句话。
func (v *view) sentence(all []bit) ui.Element {
	size := ui.Untrack(v.say)
	return ui.RichText(func() {
		for _, b := range all {
			if b.kind != "" {
				el := kindMark(b.kind, size*1.4).Style(s.MarginLeft(size*.3), s.MarginRight(size*.1), s.BaselineShift(-size*.08))
				if b.do != nil {
					el.OnClick(b.do).TabStop(false)
				}
				continue
			}
			t := ui.Text(b.text)
			if b.name != "" {
				t.Label(b.name)
			}
			if b.look != (s.Attr{}) {
				t.Style(b.look)
			}
			if b.do != nil {
				t.OnClick(b.do)
			}
			if b.tip != "" && b.tip != strings.ReplaceAll(b.text, "\u2060", "") {
				t.Tooltip(b.tip)
			}
		}
	})
}

// tall 是一句话排出来多高。
func (v *view) tall(all []bit, width float32) float32 {
	size := v.say()
	var spans []ui.Span
	for _, b := range all {
		if b.kind != "" {
			spans = append(spans, ui.Span{Text: "\uFFFC", ObjectWidth: size * 1.8, ObjectHeight: size * 1.08, ObjectDescent: size * .32})
		} else {
			spans = append(spans, ui.Span{Text: b.text, Style: b.look})
		}
	}
	return v.c.ShapeRichText(spans, v.sayStyle(), width).Height
}

// fit 说一屏放得下多少：then、spare 各说几件，格子放几个。
type fit struct{ then, spare, cells, cols int }

func (v *view) homeLines() (note, cell int) {
	switch h := v.h(); {
	case h <= 600:
		return 2, 2
	case h <= 760:
		return 3, 2
	}
	return 4, 3
}

func (v *view) cols() int {
	switch w := v.w() - v.side(); {
	case w <= 640:
		return 1
	case w <= 960:
		return 2
	}
	return 3
}

func (v *view) planGap() float32 { return 24 + clamp(v.h()-680, 0, 160)*.25 }

// answersTall 是一排回答折成几行、多高。
func (v *view) answersTall(all []domain.Answer, say bool, width float32) float32 {
	var wide []float32
	quiet := true
	text := func(t string) float32 {
		return min(width, float32(math.Ceil(float64(v.c.ShapeText(t, s.Of(s.FontSize(textMD), s.FontWeight(500)), 0).Width)))+24)
	}
	for _, a := range all {
		quiet = quiet && a.Quiet
		wide = append(wide, text(a.Label))
	}
	if say && quiet {
		wide = append([]float32{text("说下一步")}, wide...)
	}
	if len(wide) == 0 {
		return 0
	}
	x, rows := float32(0), 1
	for _, w := range wide {
		if x > 0 && x+8+w > width {
			rows++
			x = 0
		}
		if x > 0 {
			x += 8
		}
		x += w
	}
	return 16 + float32(rows)*control + float32(rows-1)*8
}

func (v *view) cellTall(l *domain.Line, width float32) float32 {
	_, most := v.homeLines()
	h := float32(20 + 4)
	h += v.c.ShapeText(l.Ask.Say, s.Of(big, s.FontWeight(500), s.LineHeight(1.5), s.MaxLines(most)), width).Height
	if l.Ask.Note != "" {
		h += 4 + v.c.ShapeText(l.Ask.Note, s.Of(s.FontSize(textMD), s.LineHeight(1.6), s.MaxLines(most)), width).Height
	}
	return h + v.answersTall(l.Ask.Answers, true, width)
}

// fits 量一屏放得下多少。放不下、或者会被小猫盖住的格整行收起来；连一格都放不下，就从最后说的那件收起，
// 要你定的更要紧。收起来的都在全部任务里。
func (v *view) fits(d domain.Day) fit {
	f := fit{len(d.Then), len(d.Spare), len(d.Asks), v.cols()}
	// 窗口本来不会这么矮，是字放大了：一屏放不下，就让它滚
	if v.h() < 480 {
		return f
	}
	room := v.w() * .875
	width := min(800, room)
	low := v.h() - 24 + 1
	col := (room - float32(f.cols-1)*32) / float32(f.cols)
	bottom := func() float32 {
		sp := v.speech(d, f.then, f.spare)
		h := v.top() + v.c.ShapeText(v.greeting(), v.sayStyle(), width-v.moon()-40).Height
		for i, p := range slices.Concat(sp.lead, sp.rest) {
			gap := v.say() * .65
			if i == 0 {
				gap = v.say()
			}
			h += gap + v.tall(p, width)
		}
		note, _ := v.homeLines()
		if d.Ask != nil {
			if sp.note != "" {
				h += 12 + v.c.ShapeText(sp.note, s.Of(big, s.MaxLines(note)), width).Height
			}
			h += v.answersTall(d.Ask.Ask.Answers, true, width)
		}
		return h
	}
	count := func(top float32) int {
		y := top + v.planGap()
		for i := 0; i < len(d.Asks); i += f.cols {
			row := d.Asks[i:min(i+f.cols, len(d.Asks))]
			tall := float32(0)
			for j, l := range row {
				h := v.cellTall(l, col)
				tall = max(tall, h)
				// 首页不滚动，被小猫盖住就再也看不到
				right := v.w()*.0625 + float32(j)*(col+32) + col
				if y+h > low || right > v.w()-chatEdge-catWide && y+h > v.h()-chatEdge-catTall {
					return i
				}
			}
			y += tall + 40
		}
		return len(d.Asks)
	}
	for {
		b := bottom()
		n := count(b)
		if f.then+f.spare == 0 || b <= low && (len(d.Asks) == 0 || n > 0) {
			f.cells = n
			return f
		}
		if f.spare > 0 {
			f.spare--
		} else {
			f.then--
		}
	}
}

func (v *view) greeting() string {
	return greet(domain.Greet(v.s.Now.Get()), v.s.Name())
}

func greet(hi, name string) string {
	if name != "" {
		return hi + "，" + name + "。"
	}
	return hi + "。"
}

// home 是首页：正好一屏，从不滚动。窗口矮就收紧，再放不下的整行收起来。
func (v *view) home(today *ui.Memo[domain.Day]) {
	fitted := ui.NewMemo(func() fit { return v.fits(today.Get()) })
	tall := func() bool { return v.h() >= 480 }
	pad := func() float32 {
		if tall() {
			return 24
		}
		return 104
	}
	v.scene(func() {
		ui.Column().Style(s.MaxWidth(800), s.Align(s.Stretch)).Children(func() {
			ui.RichText(func() {
				ui.Text(func() string {
					if hi := domain.Greet(v.s.Now.Get()); v.s.Name() == "" {
						return hi
					} else {
						return hi + "，"
					}
				})
				ui.Text(v.s.Name).Style(s.TextColor(fgPrimary), s.FontWeight(600))
				ui.Text("。")
			}).Role(ui.RoleHeading).Style(s.Dynamic(v.sayStyle), s.MarginRight(func() float32 { return v.moon() + 40 }))
			type said struct {
				day         domain.Day
				then, spare int
				size        float32
			}
			now := ui.NewMemoFunc(func() said { f := fitted.Get(); return said{today.Get(), f.then, f.spare, v.say()} }, same)
			var was domain.Day
			ui.Dynamic(func() {
				t := now.Get()
				// 说的事变了才淡入。拖窗口只是重排，每拖一步都淡一次，整段话就一直在闪
				enter := s.Attr{}
				if !same(t.day, was) {
					was, enter = t.day, rise()
				}
				ui.Column().Style(s.Align(s.Stretch), enter).Children(func() { v.words(t.day, t.then, t.spare) })
			})
		})
		asks := ui.NewMemoFunc(func() []*domain.Line { return today.Get().Asks[:min(fitted.Get().cells, len(today.Get().Asks))] }, same)
		ui.Show(func() bool { return len(asks.Get()) > 0 }, func() {
			ui.Box().Style(s.Columns(func() s.TrackList { return s.Repeat(v.cols(), s.Fr(1)) }), s.GapX(32), s.GapY(40), s.MarginTop(v.planGap), s.Align(s.Start)).Children(func() {
				ui.For(asks, func(l *domain.Line) string { return l.ID }, v.askCell)
			})
		})
	}).Style(s.PaddingBottom(pad), s.Dynamic(func() s.Attr {
		if tall() {
			return s.Of(s.Height(v.h()), s.Overflow(s.Clip))
		}
		return s.Attr{}
	}))
}

func (v *view) words(d domain.Day, then, spare int) {
	sp := ui.Untrack(func() speech { return v.speech(d, then, spare) })
	size := ui.Untrack(v.say)
	n := 0
	say := func(all [][]bit) {
		for _, p := range all {
			gap := size * .65
			// 这一句碰不到月亮
			if n == 0 {
				gap = size
			}
			n++
			v.sentence(p).Style(s.Dynamic(v.sayStyle), s.MarginTop(gap))
		}
	}
	say(sp.lead)
	if d.Ask != nil {
		id := ""
		if d.Ask.Project != nil {
			id = d.Ask.Project.ID
		}
		if sp.note != "" {
			ui.Text(sp.note).Style(big, muted, s.MarginTop(12), s.MaxLines(func() int { n, _ := v.homeLines(); return n })).TooltipTruncated()
		}
		answerRow(func() {
			v.answers(d.Ask.Ask.Answers, answerLook{primary: true, digits: true, tight: true, say: func() { v.s.Speak(id) }})
		})
	}
	say(sp.rest)
	if d.Ask == nil && len(d.First) == 0 && len(d.Asks) == 0 {
		answerRow(func() {
			do := func() { v.s.Speak("") }
			v.digit(1, "", v.button(primary, "说一件", do), do)
		})
	}
}

// askCell 是另外要你定的一件。
func (v *view) askCell(l *domain.Line) {
	lines := func() int { _, n := v.homeLines(); return n }
	ui.Column().Style(s.MinWidth(0), s.Align(s.Start), rise()).Children(func() {
		v.source(l)
		v.link(func() { v.goLine(l) }, func() {
			ui.Text(l.Ask.Say).Role(ui.RoleHeading).Style(big, s.FontWeight(500), s.LineHeight(1.5), s.MaxLines(lines), s.MinWidth(0)).TooltipTruncated()
		}).Style(s.MaxWidth(s.Percent(100)))
		if l.Ask.Note != "" {
			ui.Text(l.Ask.Note).Style(muted, s.LineHeight(1.6), s.MarginTop(4), s.MaxLines(lines)).TooltipTruncated()
		}
		id := ""
		if l.Project != nil {
			id = l.Project.ID
		}
		answerRow(func() {
			v.answers(l.Ask.Answers, answerLook{tight: true, say: func() { v.s.Speak(id) }})
		}).Style(s.Width(s.Fill))
	})
}

// source 说这件事来自哪个项目。
func (v *view) source(l *domain.Line) {
	ui.Row().Style(s.Height(20), s.Align(s.Center), s.Gap(8), s.MarginBottom(4), s.MaxWidth(s.Percent(100)), muted).Children(func() {
		p := l.Project
		if p == nil {
			ui.Text("独立任务")
			return
		}
		kindMark(p.Kind, 20)
		v.link(func() { v.s.Open(session.Project, p.ID) }, func() { ui.Text(p.Name).Style(s.SingleLine(true), s.MinWidth(0)).TooltipTruncated() })
		more := func(t string) { ui.Text("·  " + t).Style(s.Shrink(0)) }
		if l.Task != nil && l.Task.State == domain.Proposed {
			more("提议")
		}
		if l.Others > 0 {
			more("另有 " + itoa(l.Others) + " 件进行中")
		}
	})
}
