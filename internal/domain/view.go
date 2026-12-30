package domain

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
)

// 只读：从存下来的数据算出界面要显示的东西，不改任何东西。

// EntriesOf 是说过的话，不含已撤销的。项目的包括它名下任务的。
func (wb *Bench) EntriesOf(id string) []*Entry {
	ids := map[string]bool{id: true}
	for _, t := range wb.TasksOf(id) {
		ids[t.ID] = true
	}
	return filter(wb.Entries, func(e *Entry) bool { return e.On != "" && ids[e.On] && !e.Undone })
}

// SaidIn 是一个空间里的对话。只有当面说的，导入的原话不算；改成任务会重记一遍，撤掉的那遍不重复显示。
func (wb *Bench) SaidIn(spaceID string) []*Entry {
	var out []*Entry
	for i, e := range wb.Entries {
		if e.SpaceID == "" || cmp.Or(wb.spaceOf(e.On), e.SpaceID) != spaceID {
			continue
		}
		if e.Undone && e.By == "" && i+1 < len(wb.Entries) && wb.Entries[i+1].Text == e.Text {
			continue
		}
		out = append(out, e)
	}
	return out
}

// ThreadOf 是最近的五十句。
func (wb *Bench) ThreadOf(spaceID string) []*Entry {
	all := wb.SaidIn(spaceID)
	return all[max(0, len(all)-50):]
}

func quiet(last string, now time.Time) int { return max(0, DaysBetween(DayOf(last), ToDay(now))) }

// QuietTask 是多少天没有进展：没说过话，也没动过任务。
func (wb *Bench) QuietTask(t *Task, now time.Time) int {
	at := max(t.At, t.Seen)
	// 每件任务都要问一遍，原话又多，直接比，不建表
	for _, e := range wb.Entries {
		if e.On == t.ID && !e.Undone {
			at = max(at, e.At)
		}
	}
	return quiet(at, now)
}

// QuietProject 见 QuietTask。
func (wb *Bench) QuietProject(p *Project, now time.Time) int {
	at := max(p.Since, p.Seen)
	for _, e := range wb.EntriesOf(p.ID) {
		at = max(at, e.At)
	}
	for _, t := range wb.TasksOf(p.ID) {
		at = max(at, t.At, t.ClosedAt, t.Seen)
	}
	return quiet(at, now)
}

// FoldDays 是独立任务多少天没动静，就可以收起了。
const FoldDays = 20

// IsStale 是可以收起的：太久没动静，也没标高。项目不会被收起。
func (wb *Bench) IsStale(t *Task, now time.Time) bool {
	if t.ProjectID != "" || t.State != Open || t.Priority.Weight() > 0 {
		return false
	}
	// 有日子的，从那天算起，不会刚过期就不见了
	if t.When != nil && DaysBetween(t.When.To, ToDay(now)) < FoldDays {
		return false
	}
	// 任务自己最近动过，就不用再翻原话
	return quiet(max(t.At, t.Seen), now) >= FoldDays && wb.QuietTask(t, now) >= FoldDays
}

// IsFolded 说收起了没有。收不收由 AI 定；它还没看过，或者没接 AI，到了天数就收。再提到就回来。
func (wb *Bench) IsFolded(t *Task, now time.Time) bool {
	if !wb.IsStale(t, now) {
		return false
	}
	p := wb.Plans[t.SpaceID]
	return p == nil || p.Folded == nil || slices.ContainsFunc(*p.Folded, func(b Born) bool { return b.is(t) })
}

const (
	// Most 是首页最多说几件。AI 排过的，在这以内由它定
	Most = 10
	// 没有 AI 的安排时说几件
	few = 4
	// 首页最多同时问几件，再多就成了一排问题
	AsksMost = 3
)

// ReviewDay 是维护中的，哪天来问。说过“照旧”的，从那天重新算。
func ReviewDay(p *Project) string {
	if p.State != Care {
		return ""
	}
	return AddDays(DayOf(max(p.Seen, p.Since)), CareDays)
}

// Answer 是一个可以点的回答。Choices 是点开再选的，自己没有 Op。
type Answer struct {
	Label   string   `json:"label"`
	Quiet   bool     `json:"quiet,omitempty"`
	Op      *Op      `json:"op,omitempty"`
	Choices []Answer `json:"choices,omitempty"`
}

// Question 是工作台要你定的一件事。
type Question struct {
	Say     string   `json:"say"`
	Note    string   `json:"note,omitempty"`
	Answers []Answer `json:"answers"`
}

// Line 是首页的一格：一个项目或一个独立任务。Ask 是要你定的，Task 是要你做的。
type Line struct {
	ID      string
	Project *Project
	Task    *Task
	Ask     *Question
	Urgent  bool
	// Others 是这个项目还有几件在进行，没露在这一格里
	Others int
}

func (l *Line) state() TaskState {
	if l.Task == nil {
		return ""
	}
	return l.Task.State
}
func setState(p *Project, s State) *Op { return &Op{Do: "set-state", ID: p.ID, State: s} }
func on1(do, id string) *Op            { return &Op{Do: do, ID: id} }

// BackAnswers 是暂停和结束以后，恢复到哪个。
func BackAnswers(p *Project) []Answer {
	var out []Answer
	for _, s := range Working {
		out = append(out, Answer{Label: StateOf(p.Kind, s).Name, Op: setState(p, s)})
	}
	return out
}

// ReviewOf 到了回访的日子才有。
func ReviewOf(p *Project, now time.Time) *Question {
	if day := ReviewDay(p); day == "" || ToDay(now) < day {
		return nil
	}
	return &Question{Say: "需要再迭代一轮吗？", Answers: []Answer{
		{Label: "保持现状", Op: setState(p, Care)},
		{Label: "迭代", Op: setState(p, Iterate)},
		{Label: "完结", Op: setState(p, Completed), Quiet: true},
	}}
}

// CandidatesOf 是一个项目的候选任务，先做的在前。
func (wb *Bench) CandidatesOf(projectID string, now time.Time) []*Task {
	return sorted(filter(wb.TasksOf(projectID), func(t *Task) bool { return t.State == Candidate }), ByPlan(ToDay(now)))
}

func endsLatin(s string) bool { return s != "" && s[len(s)-1] > ' ' && s[len(s)-1] < 0x7f }

// WaitAsk 问在等的那件，结果怎么样。没到日子也能先说。
func WaitAsk(t *Task) *Question {
	on, days, gap := t.Wait.On, 7, ""
	answers := []Answer{{Label: "有结果，继续", Op: on1("arrived", t.ID)}, {Label: "已完成", Op: on1("finish", t.ID)}}
	if IsAwaiting(t) {
		known := Awaits[t.Awaits]
		days = known.Days
		answers = []Answer{{Label: known.Yes, Op: on1("finish", t.ID)}, {Label: known.No, Op: on1("arrived", t.ID)}}
	}
	more := "再等一周"
	if days != 7 {
		if more = fmt.Sprintf("再等 %d 天", days); days%7 == 0 {
			more = fmt.Sprintf("再等 %d 周", days/7)
		}
	}
	if endsLatin(on) {
		gap = " "
	}
	return &Question{
		Say:     fmt.Sprintf("%s：%s%s有结果了吗？", t.Say, on, gap),
		Answers: append(answers, Answer{Label: more, Op: &Op{Do: "wait", ID: t.ID, On: on, Days: days}, Quiet: true}),
	}
}

// SkipLabel 是不要这条提议：还有别的候选才叫“换一件”。
func (wb *Bench) SkipLabel(t *Task) string {
	if slices.ContainsFunc(wb.TasksOf(t.ProjectID), func(x *Task) bool { return x.State == Candidate }) {
		return "换一件"
	}
	return "跳过"
}

// dueSoon：候选里有日子的，最晚到前一天就得问，不然过了都不知道
func dueSoon(t *Task, now time.Time) bool {
	today := ToDay(now)
	return t.State == Candidate && t.When != nil && t.When.To >= today && t.When.To <= AddDays(today, 1)
}
func setDay(t *Task, w *When) *Op { return &Op{Do: "edit-task", ID: t.ID, Patch: &Patch{When: &w}} }
func dueAsk(t *Task, now time.Time) *Question {
	return &Question{Say: fmt.Sprintf("%s：%s，现在开始吗？", t.Say, Deadline(t, now)), Answers: []Answer{
		{Label: "开始", Op: on1("accept", t.ID)},
		{Label: "已完成", Op: on1("finish", t.ID)},
		{Label: "去掉日期", Op: setDay(t, nil), Quiet: true},
	}}
}

// DayChoices 是改日子时点开的几个选择。写别的日子，去任务页改。
func DayChoices(t *Task, now time.Time) []Answer {
	today := ToDay(now)
	monday := MondayOf(today)
	set := func(label, to string) Answer {
		return Answer{Label: label, Op: setDay(t, &When{Text: DayText(to, time.Now()), From: to, To: to})}
	}
	out := []Answer{set("今天", today), set("明天", AddDays(today, 1))}
	if friday := AddDays(monday, 4); friday > AddDays(today, 1) {
		out = append(out, set("周五", friday))
	}
	return append(out, set("下周一", AddDays(monday, 7)), Answer{Label: "去掉日期", Op: setDay(t, nil)})
}

// overdueAsk：过了日子的，问一声。日子只由你改
func overdueAsk(t *Task, now time.Time, more int) *Question {
	say, note := "还做吗", Deadline(t, now)
	head, tail := Answer{Label: "开始", Op: on1("accept", t.ID)}, Answer{Label: "做完了", Op: on1("finish", t.ID), Quiet: true}
	if t.State == Open {
		say = "做完了吗"
		head, tail = Answer{Label: "做完了", Op: on1("finish", t.ID)}, Answer{Label: "还在做", Op: on1("keep", t.ID), Quiet: true}
	}
	if more > 0 {
		note += fmt.Sprintf("。另有 %d 件也过了日子", more)
	}
	return &Question{Say: fmt.Sprintf("%s：%s？", t.Say, say), Note: note, Answers: []Answer{
		head, {Label: "改日子", Choices: DayChoices(t, now)}, {Label: "不做了", Op: on1("drop-task", t.ID)}, tail,
	}}
}

// overdueIn：过了日子、该问的，先问要紧的，再问过得久的
func (wb *Bench) overdueIn(tasks []*Task, today string) []*Task {
	return sorted(filter(tasks, func(t *Task) bool { return IsOverdue(t, today) }), func(a, b *Task) int {
		return cmp.Or(wb.Heft(b)-wb.Heft(a), strings.Compare(a.When.To, b.When.To), ByAge(a, b))
	})
}

var whys = map[Reason]string{"said": "你说过先做它", "level": "你标了高", "today": "今天到期", "order": "你早先把它排在前面", "near": "日子近", "since": "开始得早"}

// ReasonOf 用一句话说清 a 为什么排在别的前面：只说赢过后面那件的那一项。没有别的，就不用说。
func (wb *Bench) ReasonOf(a *Task, among []*Task, today string) string {
	i := slices.Index(among, a)
	if i < 0 || i+1 >= len(among) {
		return ""
	}
	next := among[i+1]
	by := wb.InTurn(a.SpaceID, today).why(a, next)
	if by == "ai" {
		return cmp.Or(wb.TipOf(a, today), "AI 排在前面")
	}
	level := wb.Heft(a)
	// 自己没定、跟着项目走的，说清是项目标的
	who := "项目"
	if a.Priority != "" {
		who = "你"
	}
	switch {
	case by == "level" && level > 1:
		return who + "标了紧急"
	case by == "level" && level > 0:
		return who + "标了高"
	case by == "level":
		return "别的都不急"
	case by != "since":
		return whys[by]
	// 后面那件只是跟着项目才高，说“标高得早”就看不懂了
	case a.Priority != "" && level > 0 && next.Priority == "":
		if level > 1 {
			return "你标了紧急"
		}
		return "你标了高"
	case PickedAt(a) == PickedAt(next):
		return "先记下的"
	case a.Priority == "" || level < 1:
		return whys["since"]
	case level > 1:
		return "标紧急得早"
	}
	return "标高得早"
}

// TipOf 是 AI 今天为什么挑了这件，没挑就是空的。
func (wb *Bench) TipOf(t *Task, today string) string {
	p := wb.PlanOf(t.SpaceID, today)
	if i := p.pick(t); i >= 0 {
		return p.Picks[i].Why
	}
	return ""
}

// arrivedOf 是项目里等人、等回访等到日子的那一问。过了日子的任务排在它后面问
func (wb *Bench) arrivedOf(p *Project, now time.Time) (*Task, *Question) {
	today := ToDay(now)
	due := first(sorted(filter(wb.TasksOf(p.ID), func(t *Task) bool { return t.State == Waiting && t.Wait.Until <= today }), ByPlan(today)))
	if due != nil {
		return due, WaitAsk(due)
	}
	return nil, ReviewOf(p, now)
}

// LineOf 是一个项目此刻最该让你看到的一样东西。只是在等、已暂停、已结束的，没有。
func (wb *Bench) LineOf(p *Project, now time.Time) *Line {
	return wb.lineOf(p, now, first(wb.overdueIn(wb.TasksOf(p.ID), ToDay(now))))
}

// over 是过了日子要问的那件；首页一次只问一件，由它指定，没有就是这里先不问
func (wb *Bench) lineOf(p *Project, now time.Time, over *Task) *Line {
	activity, today := wb.ActivityOf(p), ToDay(now)
	if activity == OnHold || activity == Concluded {
		return nil
	}
	underway := wb.Underway(p.ID, today)
	l := &Line{ID: p.ID, Project: p, Others: len(underway)}
	with := func(t *Task, q *Question, urgent bool) *Line { l.Task, l.Ask, l.Urgent = t, q, urgent; return l }
	if t, q := wb.arrivedOf(p, now); q != nil {
		return with(t, q, true)
	}
	mine := sorted(wb.TasksOf(p.ID), ByPlan(today))
	if over != nil {
		return with(over, overdueAsk(over, now, 0), true)
	}
	pause := Answer{Label: "暂停项目", Op: setState(p, Paused), Quiet: true}
	next := first(underway)
	if dated := first(filter(mine, func(t *Task) bool { return dueSoon(t, now) })); dated != nil && wb.Heft(dated) >= wb.Heft(next) {
		return with(dated, dueAsk(dated, now), true)
	}
	if next != nil {
		l.Others--
		days := wb.QuietProject(p, now)
		// 标了高、日子就在眼前的，就是要做，不再问还做不做
		if p.State == Build && days >= QuietDays && wb.Heft(next) < 1 && (next.When == nil || DaysBetween(next.When.To, today) >= QuietDays) {
			return with(next, &Question{Say: fmt.Sprintf("%d 天没有进展，还继续吗？", days), Answers: []Answer{{Label: "继续", Op: setState(p, p.State)}, pause}}, false)
		}
		return with(next, nil, false)
	}
	if t := first(filter(mine, func(t *Task) bool { return t.State == Proposed })); t != nil {
		return with(t, &Question{Say: t.Say + "？", Note: t.Why, Answers: []Answer{
			{Label: "采纳", Op: on1("accept", t.ID)}, {Label: wb.SkipLabel(t), Op: on1("decline", t.ID)}, pause,
		}}, false)
	}
	if activity != Deciding {
		return nil
	}
	var answers []Answer
	all := wb.CandidatesOf(p.ID, now)
	for _, t := range all[:min(3, len(all))] {
		answers = append(answers, Answer{Label: t.Say, Op: on1("accept", t.ID)})
	}
	return with(nil, &Question{Say: "下一步是什么？", Answers: append(answers, pause)}, false)
}

func find[T any](all []*T, is func(*T) bool) *T {
	if i := slices.IndexFunc(all, is); i >= 0 {
		return all[i]
	}
	return nil
}

// ProjectGroup 是一个领域和里面没结束的项目。没分领域的那组 ID 是空的。
type ProjectGroup struct {
	ID, Name string
	Projects []*Project
}

// AllOf 是一个空间里没结束的项目，按领域分组，一个不漏。
func (wb *Bench) AllOf(space *Space) (groups []ProjectGroup, paused []*Project) {
	var going []*Project
	for _, id := range wb.Ordered(space.ID) {
		if p := wb.Projects.Get(id); IsPaused(p) {
			paused = append(paused, p)
		} else if p != nil {
			going = append(going, p)
		}
	}
	areas, name := wb.AreasOf(space.ID), "项目"
	for _, a := range areas {
		groups = append(groups, ProjectGroup{a.ID, a.Name, filter(going, func(p *Project) bool { return p.AreaID == a.ID })})
		name = "未分领域"
	}
	if none := filter(going, func(p *Project) bool { return p.AreaID == "" }); len(none) > 0 {
		groups = append(groups, ProjectGroup{"", name, none})
	}
	return groups, paused
}

// TaskGroup 是全部任务里的一组。
type TaskGroup struct {
	ID, Name string
	Tasks    []*Task
}

// TaskGroups 是一个空间里没结束的任务，每件恰好在一组里。手上的照先后，在等的照回访的日子，候选照打算什么时候做。
func (wb *Bench) TaskGroups(space *Space, now time.Time) []TaskGroup {
	today := ToDay(now)
	rest := filter(wb.Tasks.All(), func(t *Task) bool {
		return t.SpaceID == space.ID && IsLive(t) && !IsPaused(wb.projectOf(t))
	})
	state := func(s TaskState) []*Task { return filter(rest, func(t *Task) bool { return t.State == s }) }
	turn := wb.Turn(space.ID, today)
	var paused []*Task
	for _, id := range wb.Ordered(space.ID) {
		if IsPaused(wb.Projects.Get(id)) {
			paused = append(paused, sorted(filter(wb.TasksOf(id), IsLive), ByPlan(today))...)
		}
	}
	return filter([]TaskGroup{
		{"open", "进行中", filter(turn, func(t *Task) bool { return !wb.IsFolded(t, now) })},
		{"proposed", "提议", sorted(state(Proposed), ByPlan(today))},
		{"waiting", "在等", sorted(state(Waiting), func(a, b *Task) int {
			return cmp.Or(strings.Compare(a.Wait.Until, b.Wait.Until), ByAge(a, b))
		})},
		{"candidate", "候选", sorted(state(Candidate), ByPlan(today))},
		{"folded", "已收起", filter(turn, func(t *Task) bool { return wb.IsFolded(t, now) })},
		{"paused", "项目已暂停", paused},
	}, func(g TaskGroup) bool { return len(g.Tasks) > 0 })
}

// AreasOf 是一个空间里的领域，先建的在前。
func (wb *Bench) AreasOf(spaceID string) []*Area {
	return sorted(filter(wb.Areas.All(), func(a *Area) bool { return a.SpaceID == spaceID }), func(a, b *Area) int { return idNum(a.ID) - idNum(b.ID) })
}

// SpaceList 是全部空间，照你排的先后。
func (wb *Bench) SpaceList() []*Space {
	return sorted(wb.Spaces.All(), func(a, b *Space) int { return a.Pos - b.Pos })
}

// unasked 是没人点过头就作废的提议。早先存成了“放弃”，不该当成你放弃过的事
func (wb *Bench) unasked(t *Task) bool {
	return t.State == Declined || (t.State == GivenUp && t.Done != "" && t.Picked == "" && t.Seen == "" &&
		!slices.ContainsFunc(wb.Entries, func(e *Entry) bool { return e.On == t.ID }))
}

// Row 是列表里的一行。
type Row struct{ ID, Name, Note, At string }

// EndedIn 是已经结束的项目，和完成、放弃的任务，最近的在前。随项目一起结束的不单列。
func (wb *Bench) EndedIn(spaceID string) []Row {
	var out []Row
	for _, p := range wb.Projects.All() {
		if p.SpaceID == spaceID && IsEnded(p) {
			out = append(out, Row{p.ID, p.Name, "项目" + StateOf(p.Kind, p.State).Name, p.Since})
		}
	}
	for _, t := range wb.Tasks.All() {
		if t.SpaceID != spaceID || (t.State != Done && t.State != GivenUp) {
			continue
		}
		p, note := wb.projectOf(t), "独立任务"
		if p != nil {
			note = cmp.Or(p.Name, note)
		}
		if t.State == GivenUp {
			if wb.unasked(t) || (p != nil && p.Since == t.ClosedAt) {
				continue
			}
			note += "，已放弃"
		}
		out = append(out, Row{t.ID, t.Say, note, t.ClosedAt})
	}
	return sorted(out, func(a, b Row) int { return strings.Compare(b.At, a.At) })
}

// MeansOf 是一个状态的说明：你改写过就用你的。
func (wb *Bench) MeansOf(kind Kind, s StateInfo) string {
	if n, ok := wb.Notes[string(kind)+"."+string(s.ID)]; ok {
		return n
	}
	return s.Means
}

// SinceOf 说现在这个状态是从哪天起的；维护中的说哪天来问。
func SinceOf(p *Project, now time.Time) string {
	if day := ReviewDay(p); day != "" {
		return DayText(day, now) + "回访"
	}
	if n := last(p.Visits).Note; n != "" {
		return n
	}
	return DayText(DayOf(p.Since), now) + "起"
}

// Activities：状态之外，手上眼下有没有在动。
var Activities = map[Activity]string{Doing: "推进中", Awaiting: "等待中", Deciding: "待决定", OnHold: "已暂停", Concluded: "已结束"}

// Deadline 说最晚哪天。
func Deadline(t *Task, now time.Time) string {
	if t.When == nil {
		return ""
	}
	from, to, today := t.When.From, t.When.To, ToDay(now)
	left := DaysBetween(today, to)
	switch {
	case left < 0:
		return fmt.Sprintf("原定 %s，已过 %d 天", DayText(to, now), -left)
	case left == 0:
		return "最晚今天"
	case left == 1:
		return "最晚明天"
	}
	// 不照抄“下周五”：过了这周末，它指的就是另一天了
	name := func(day string) string {
		if MondayOf(day) == MondayOf(today) {
			return "周" + string([]rune("一二三四五六日")[DaysBetween(MondayOf(day), day)])
		}
		return DayText(day, now)
	}
	if from == to {
		return name(to)
	}
	if from > today && !strings.HasSuffix(t.When.Text, "前") {
		return name(from) + "至" + name(to)
	}
	return name(to) + "前"
}

// Reasons 是凭什么在前、日子、当初写的理由。日子已经说明了的，不说两遍。
func Reasons(why string, t *Task, now time.Time) string {
	day := Deadline(t, now)
	if day != "" && (why == whys["today"] || why == whys["near"]) {
		why = ""
	}
	return strings.Join(filter([]string{why, day, t.Why}, func(s string) bool { return s != "" }), "。")
}

func stop(s string) string {
	for _, end := range []string{"。", "？", "！", "?", "!"} {
		if strings.HasSuffix(s, end) {
			return s
		}
	}
	return s + "。"
}

// FindText 找项目、任务和说过的话。
func (wb *Bench) FindText(query string) []Row {
	q := strings.ToLower(Trim(query))
	if q == "" {
		return nil
	}
	has := func(s string) bool { return strings.Contains(strings.ToLower(s), q) }
	said := func(id string) *Entry {
		return find(wb.Entries, func(e *Entry) bool { return e.On == id && has(e.Text) })
	}
	where := func(id string) string { return wb.Spaces.Get(id).Name }
	var out []Row
	add := func(id, name, note string, e *Entry) {
		if e != nil {
			note += "：" + e.Text
		}
		out = append(out, Row{ID: id, Name: name, Note: note})
	}
	for _, p := range wb.Projects.All() {
		if e := said(p.ID); e != nil || has(p.Name) || slices.ContainsFunc(p.Aliases, has) {
			add(p.ID, p.Name, where(p.SpaceID)+" · 项目", e)
		}
	}
	for _, t := range wb.Tasks.All() {
		e := said(t.ID)
		if (e == nil && !has(t.Say)) || wb.unasked(t) {
			continue
		}
		note := where(t.SpaceID) + " · 独立任务"
		if p := wb.projectOf(t); p != nil {
			note = cmp.Or(p.Name, note)
		}
		if t.State == Done {
			note += "，已完成"
		} else if !IsLive(t) {
			note += "，已放弃"
		}
		add(t.ID, t.Say, note, e)
	}
	return out
}
