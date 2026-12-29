package domain

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Home 是首页上的几格。
type Home struct {
	Hero *Line
	// Why 是最前面那件凭什么在前
	Why  string
	Rest []*Line
	// Out 是首页放不下的那几格
	Out []*Line
}

// home 是正在排的首页
type home struct {
	*Bench
	space *Space
	now   time.Time
	today string
	turns *Order
	// over 是过了日子、先问的那件，没有就是 nil；ask 是怎么问它
	over *Task
	ask  *Question
}

// cover 是一个项目有事要问，把手上那件盖住了
type cover struct{ line, ask *Line }

// HomeOf 算首页上的几格。most 是最前面那件之外再放几格。
func (wb *Bench) HomeOf(space *Space, now time.Time, most int) Home {
	today := ToDay(now)
	h := home{Bench: wb, space: space, now: now, today: today, turns: wb.InTurn(space.ID, today)}
	h.askOne()
	all := h.lines()
	hero := h.hero(all)
	rest, out := h.split(filter(all, func(l *Line) bool { return l != hero }), most)
	shown := rest
	if hero != nil {
		shown = append([]*Line{hero}, rest...)
	}
	h.count(shown)
	why := ""
	if hero != nil && hero.Task != nil && hero.Ask == nil {
		why = wb.ReasonOf(hero.Task, filter(wb.Turn(space.ID, today), func(t *Task) bool { return t != h.over && !wb.IsFolded(t, now) }), today)
	}
	return Home{Hero: hero, Why: why, Rest: rest, Out: out}
}

// askOne 挑出过了日子、先问的那件。一次只问一件，不让首页变成一排问题
func (h *home) askOne() {
	all := h.overdueIn(filter(h.Tasks.All(), func(t *Task) bool {
		if t.SpaceID != h.space.ID || h.IsFolded(t, h.now) {
			return false
		}
		p := h.projectOf(t)
		if p == nil {
			return true
		}
		if IsPaused(p) {
			return false
		}
		_, q := h.arrivedOf(p, h.now)
		return q == nil
	}), h.today)
	if h.over = first(all); h.over != nil {
		h.ask = overdueAsk(h.over, h.now, len(all)-1)
	}
}

// lines 是每个项目、每件独立任务各自该露出来的，排好先后
func (h *home) lines() []*Line {
	var lines []*Line
	var covered []cover
	for _, id := range h.Ordered(h.space.ID) {
		if p := h.Projects.Get(id); p != nil {
			mine, c := h.project(p)
			lines = append(lines, mine...)
			if c != nil {
				covered = append(covered, *c)
			}
		} else if l := h.loose(h.Tasks.Get(id)); l != nil {
			lines = append(lines, l)
		}
	}
	return sorted(h.uncover(lines, covered), h.compare)
}

// project 是一个项目的一格或两格。有事要问你，也不能盖住要紧的那件：优先级高的、今天到期的，两样都露出来。
// 平常的先记着，由 uncover 决定，不然最前面会变成一件“低”的
func (h *home) project(p *Project) ([]*Line, *cover) {
	var over *Task
	if h.over != nil && h.over.ProjectID == p.ID {
		over = h.over
	}
	l := h.lineOf(p, h.now, over)
	if l == nil {
		return nil, nil
	}
	asking := h.over != nil && l.Ask != nil && l.Task == h.over
	top := find(h.Underway(p.ID, h.today), func(t *Task) bool { return !asking || t != h.over })
	if asking {
		l.Ask = h.ask
	}
	if top == nil || l.Ask == nil || l.Task == top {
		return []*Line{l}, nil
	}
	line := &Line{ID: top.ID, Project: p, Task: top}
	// 在问那件做完没有，不耽误接着做下一件
	if weight := h.Heft(top); asking || weight > 0 || h.TipOf(top, h.today) != "" || (weight == 0 && soonOf(top, h.today) > 1) {
		return []*Line{line, l}, nil
	}
	return []*Line{l}, &cover{line, l}
}

// loose 是一件独立任务的那格，此刻不用看的是 nil
func (h *home) loose(t *Task) *Line {
	switch {
	case t == h.over:
		return &Line{ID: t.ID, Task: t, Ask: h.ask, Urgent: true}
	case dueSoon(t, h.now):
		return &Line{ID: t.ID, Task: t, Ask: dueAsk(t, h.now), Urgent: true}
	case t.State == Waiting && t.Wait.Until <= h.today:
		return &Line{ID: t.ID, Task: t, Ask: WaitAsk(t), Urgent: true}
	case t.State == Open && !h.IsFolded(t, h.now):
		return &Line{ID: t.ID, Task: t}
	}
	return nil
}

// uncover 露出被盖住的一件：只有它比别处能动手的都要紧时才露
func (h *home) uncover(lines []*Line, covered []cover) []*Line {
	ready := -2
	for _, l := range filter(lines, plain) {
		ready = max(ready, h.Heft(l.Task))
	}
	best := sorted(filter(covered, func(c cover) bool { return h.Heft(c.line.Task) > ready }), func(a, b cover) int { return h.compare(a.line, b.line) })
	if len(best) == 0 || !slices.ContainsFunc(lines, plain) {
		return lines
	}
	return slices.Insert(lines, slices.Index(lines, best[0].ask), best[0].line)
}

// plain 是能直接动手的，不是在问什么
func plain(l *Line) bool { return l.Ask == nil }

func (h *home) compare(a, b *Line) int {
	// 没有任务的那格是在问项目的事，从它换到这个状态排起
	at := func(l *Line) turn {
		if l.Task != nil {
			return turnOf(l.Task)
		}
		return turn{id: l.ID, projectID: l.ID, at: l.Project.Since}
	}
	return h.turns.compare(at(a), at(b))
}

// hero 是最前面的一格，放能动手的。只是它要是低，而有一件更要紧的正问你还做不做，就先问那件
func (h *home) hero(all []*Line) *Line {
	act := find(all, plain)
	if act == nil {
		return first(all)
	}
	return cmp.Or(find(all, func(l *Line) bool {
		return l.Ask != nil && l.state() == Open && h.Heft(l.Task) > h.Heft(act.Task) && h.compare(l, act) < 0
	}), act)
}

// split 把其余的分成放得下的和放不下的
func (h *home) split(others []*Line, most int) (rest, out []*Line) {
	due := func(l *Line) bool { return plain(l) && soonOf(l.Task, h.today) > 1 }
	// 你说了先做的、优先级高的还在前面，接着是今天到期的、到日子的回访，其余照先后
	lead := func(l *Line) int {
		switch {
		case h.Heft(l.Task) > 0 || l.Task != nil && (plain(l) && h.TipOf(l.Task, h.today) != "" || h.turns.IsSaid(l.Task.ID)):
			return 3
		case due(l) && h.Heft(l.Task) == 0:
			return 2
		}
		return toInt(l.Urgent)
	}
	others = sorted(others, func(a, b *Line) int { return lead(b) - lead(a) })
	// 标高的再多，也给要问的和今天到期的各留一格，靠前放，窗口小也看得到
	kept := filter([]*Line{
		find(others, func(l *Line) bool { return l.Urgent }),
		find(others, func(l *Line) bool { return due(l) && h.Heft(l.Task) >= 0 }),
	}, func(l *Line) bool { return l != nil })
	for i, l := range kept {
		slot, was := i+max(0, min(1, most-len(kept))), slices.Index(others, l)
		if slot < most && was > slot {
			others = slices.Insert(slices.Delete(others, was, was+1), slot, l)
		}
	}
	cut := min(most, len(others))
	return slices.Clone(others[:cut]), others[cut:]
}

// count 写上“另有几件”。同一个项目可能露出两格，只写在前面那格，露出来的不算
func (h *home) count(shown []*Line) {
	seen := map[string]bool{}
	for _, l := range shown {
		if l.Project == nil {
			continue
		}
		id := l.Project.ID
		l.Others = 0
		if !seen[id] {
			l.Others = len(h.Underway(id, h.today)) - len(filter(shown, func(x *Line) bool { return x.Project != nil && x.Project.ID == id && x.state() == Open }))
		}
		seen[id] = true
	}
}

// Day 是首页要说的话。
type Day struct {
	// Mood 是今天有多满：没有要做的、悠闲、不忙、有点忙、很忙。首页的月亮照它变圆
	Mood int
	// Line 说今天忙不忙，凭什么
	Line string
	// Ask 是先要你定的一件，有它就没有 First
	Ask *Line
	// First 是建议先做的。后面几件 Forced 时是今天也得做，不然是可以一起做
	First  []*Task
	Forced bool
	// Why 是为什么先做第一件，接在句子后面说。没什么可说的就空着
	Why string
	// Then 是也得今天做的，做完再接着
	Then []*Task
	// Spare 是有时间再做的
	Spare []*Task
	// Asks 是另外要你定的
	Asks []*Line
}

// DayIn 算首页要说的话。先后照 HomeOf，这里只定哪几件放在一句里说。
func (wb *Bench) DayIn(space *Space, now time.Time) Day {
	h := wb.HomeOf(space, now, AsksMost)
	today := ToDay(now)
	var lines []*Line
	if h.Hero != nil {
		lines = append(lines, h.Hero)
	}
	lines = append(append(lines, h.Rest...), h.Out...)
	asked := map[*Task]bool{}
	for _, l := range lines {
		if l.Ask != nil && l.Task != nil {
			asked[l.Task] = true
		}
	}
	var d Day
	d.Mood, d.Line = wb.mood(space, now, h.Hero == nil)
	var head *Task
	if h.Hero != nil {
		if h.Hero.Ask != nil {
			d.Ask = h.Hero
		} else {
			head = h.Hero.Task
		}
	}
	pool := filter(wb.Actionable(space, now), func(t *Task) bool { return t != head && !asked[t] })
	must := func(t *Task) bool { return soonOf(t, today) > 1 || wb.Heft(t) > 1 }
	plan := wb.PlanOf(space.ID, today)
	along := func(t *Task) bool {
		if must(t) {
			return true
		}
		if plan != nil {
			i := plan.pick(t)
			return i >= 0 && plan.Picks[i].With
		}
		// 没有 AI 的安排，只说有把握的：同一个项目里你也标了高的
		return head != nil && head.ProjectID != "" && t.ProjectID == head.ProjectID && t.Priority.Weight() > 0
	}
	d.Asks = filter(h.Rest, func(l *Line) bool { return l.Ask != nil })
	// AI 挑了几件就说几件，连要问的一共不超过 Most；没有它的安排，每句最多两件
	room, each := few, 2
	if plan != nil {
		room, each = Most-len(d.Asks)-toInt(d.Ask != nil), Most
	}
	take := func(all []*Task, n int) []*Task { return all[:max(0, min(n, len(all)))] }
	if head != nil {
		d.First = append([]*Task{head}, take(filter(pool, along), 2)...)
	}
	left := filter(pool, func(t *Task) bool { return !slices.Contains(d.First, t) })
	d.Then = take(filter(left, must), min(each, room-len(d.First)))
	// 你说了先做的、排好以后才标高的，AI 没写理由，也要说出来，不然排在前面却看不到
	var idle []*Task
	if plan != nil {
		o := wb.InTurn(space.ID, today)
		idle = filter(left, func(t *Task) bool { return !must(t) && (wb.TipOf(t, today) != "" || o.IsSaid(t.ID) || o.IsRaised(t)) })
	} else if len(d.Then) == 0 && d.Mood <= 3 {
		// 有今天得做的，或者已经很忙了，就不劝你多做
		for _, l := range append(slices.Clone(h.Rest), h.Out...) {
			if l.Task != nil && l.Ask == nil && !slices.Contains(d.First, l.Task) && !slices.Contains(idle, l.Task) {
				idle = append(idle, l.Task)
			}
		}
	}
	d.Spare = take(idle, min(each, room-len(d.First)-len(d.Then)))
	d.Forced = len(d.First) > 1 && !slices.ContainsFunc(d.First[1:], func(t *Task) bool { return !must(t) })
	if head == nil {
		return d
	}
	tip, level, by := wb.TipOf(head, today), wb.Heft(head), h.Why
	if tip != "" {
		// AI 说了为什么是它，就不再抄一遍当初写的理由
		bare := *head
		bare.Why = ""
		d.Why = Reasons(tip, &bare, now)
		return d
	}
	// “先记下的”“开始得早”只够排个先后，拿来劝人就太弱了
	if strings.HasSuffix(by, "早") || strings.Contains(by, "先记下") {
		by = ""
		if level > 0 {
			who := "项目"
			if head.Priority != "" {
				who = "你"
			}
			by = who + "标了" + map[bool]string{true: "紧急", false: "高"}[level > 1]
		}
	}
	d.Why = Reasons(by, head, now)
	return d
}

// mood 只数今天真要顾的：到期的、标了紧急的各算一件，明天到期的、该回访的各算半件。手上开着多少件不算忙
func (wb *Bench) mood(space *Space, now time.Time, none bool) (int, string) {
	today := ToDay(now)
	tomorrow := AddDays(today, 1)
	due, past, urgent, next, back, done := 0, 0, 0, 0, 0, 0
	for _, t := range wb.Actionable(space, now) {
		switch {
		case t.When != nil && t.When.To < today:
			past++
		case t.When != nil && t.When.To == today:
			due++
		case wb.Heft(t) > 1:
			urgent++
		case t.When != nil && t.When.To == tomorrow:
			next++
		}
	}
	for _, id := range wb.Ordered(space.ID) {
		if p := wb.Projects.Get(id); p != nil {
			if _, q := wb.arrivedOf(p, now); q != nil && !IsPaused(p) {
				back++
			}
		} else if t := wb.Tasks.Get(id); t.State == Waiting && t.Wait.Until <= today {
			back++
		}
	}
	for _, t := range wb.Tasks.All() {
		if t.SpaceID == space.ID && t.State == Done && t.ClosedAt != "" && DayOf(t.ClosedAt) == today {
			done++
		}
	}
	// 半件半件地数，免得有小数
	load := 2*(due+past+urgent) + next + back
	switch {
	case none && done > 0:
		return 0, fmt.Sprintf("今天做完了 %d 件，没有别的了。", done)
	case none:
		return 0, "今天没有要做的，可以歇一歇。"
	case load == 0 && done > 0:
		return 1, fmt.Sprintf("今天做完了 %d 件，剩下的都不急。", done)
	case load == 0:
		return 1, "今天很悠闲，没有赶着要的事。"
	}
	var facts []string
	for _, f := range []struct {
		n    int
		what string
	}{{due, "件今天到期"}, {past, "件过了日子"}, {urgent, "件标了紧急"}, {next, "件明天到期"}, {back, "件该回访了"}} {
		if f.n > 0 && len(facts) < 2 {
			facts = append(facts, fmt.Sprintf("%d %s", f.n, f.what))
		}
	}
	mood, line := 2, "今天不算忙"
	if load > 8 {
		mood, line = 4, "今天很忙"
	} else if load > 4 {
		mood, line = 3, "今天有点忙"
	}
	return mood, line + "，" + strings.Join(facts, "、") + "。"
}

// Actionable 是能动手的，收起的不算。
func (wb *Bench) Actionable(space *Space, now time.Time) []*Task {
	return filter(wb.Turn(space.ID, ToDay(now)), func(t *Task) bool { return !wb.IsFolded(t, now) })
}

// Front 是一个空间现在最前面那件，没有就是 nil。
func (wb *Bench) Front(spaceID string, now time.Time) *Task {
	return first(wb.Turn(spaceID, ToDay(now)))
}

// HeroLine 是最前面那件怎么说。
func HeroLine(l *Line, now time.Time) string {
	if l.Ask != nil {
		return l.Ask.Say
	}
	say, w := l.Task.Say, l.Task.When
	for _, lead := range []string{"先", "今天", "继续"} {
		if strings.HasPrefix(say, lead) {
			return stop(say)
		}
	}
	if today := ToDay(now); w != nil && w.From <= today && w.To >= today {
		return stop("今天" + say)
	}
	return stop("先" + say)
}
