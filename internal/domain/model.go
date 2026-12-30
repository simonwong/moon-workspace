// Package domain 是工作台的规则：空间 > 领域（可不填）> 项目 > 任务，谁先谁后，一句话怎么听懂。
// 只算，不存也不画。用词见 GLOSSARY.md。
package domain

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync/atomic"
)

// Space 是最外层的边界。
type Space struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Pos 是排第几
	Pos int `json:"pos"`
	// Background 是你写给 AI 的前提：这个空间是怎么回事、眼下什么要紧。每次都带上
	Background string `json:"background,omitempty"`
	// Order 是你早先排过的项目和独立任务的先后，还照着用。现在改先后用“先做这件”
	Order []string `json:"order"`
}

// Area 是领域。
type Area struct {
	ID      string `json:"id"`
	SpaceID string `json:"spaceId"`
	Name    string `json:"name"`
}

// Visit 是哪天换到哪个状态。
type Visit struct {
	State State  `json:"state"`
	At    string `json:"at"`
	Note  string `json:"note,omitempty"`
}

// Commits 是从仓库导入的提交次数，只到 Until 那天；键是那周的周一。
type Commits struct {
	Until string         `json:"until"`
	Weeks map[string]int `json:"weeks"`
}

// Project 是项目。
type Project struct {
	ID      string `json:"id"`
	SpaceID string `json:"spaceId"`
	AreaID  string `json:"areaId,omitempty"`
	Name    string `json:"name"`
	Kind    Kind   `json:"kind"`
	Goal    string `json:"goal,omitempty"`
	// Stop 是出现什么情况就停
	Stop string `json:"stop,omitempty"`
	// Links 是仓库、网站这些地址，只存着给你点开
	Links []Link `json:"links,omitempty"`
	// Memo 是你自己写给自己看的，见 memo.go
	Memo string `json:"memo,omitempty"`
	// Priority：名下没定优先级的任务跟着它。Ranked 是哪天定的
	Priority Priority `json:"priority,omitempty"`
	Ranked   string   `json:"ranked,omitempty"`
	// State 只有这一栏，暂停、结束也在里面。手上有没有在做的由任务算出来，不另存
	State State `json:"state"`
	// Since 是什么时候换到这个状态的
	Since  string  `json:"since"`
	Visits []Visit `json:"visits"`
	// Seen 是你确认过“照旧”的时间
	Seen    string   `json:"seen,omitempty"`
	Aliases []string `json:"aliases,omitempty"`
	Commits *Commits `json:"commits,omitempty"`
}

// TaskState 是任务走到哪了。Open 是进行中，一个项目可以同时有好几件；排在最前的那件叫下一步，见 Underway。
type TaskState string

const (
	Candidate TaskState = "candidate"
	Proposed  TaskState = "proposed"
	Open      TaskState = "open"
	Waiting   TaskState = "waiting"
	Done      TaskState = "done"
	Declined  TaskState = "declined"
	GivenUp   TaskState = "dropped"
)

// Priority 分四档；不写是没定，排先后时和中一样。
type Priority string

const (
	Urgent Priority = "urgent"
	High   Priority = "high"
	Medium Priority = "medium"
	Low    Priority = "low"
)

// PriorityList 从最急的排起。
var PriorityList = []Priority{Urgent, High, Medium, Low}

// Priorities 是各档怎么叫。
var Priorities = map[Priority]string{Urgent: "紧急", High: "高", Medium: "中", Low: "低"}

func (p Priority) Weight() int {
	switch p {
	case Urgent:
		return 2
	case High:
		return 1
	case Low:
		return -1
	}
	return 0
}

// Wait 是在等什么，哪天来问。
type Wait struct {
	On    string `json:"on"`
	Until string `json:"until"`
}

// Task 是任务。
type Task struct {
	ID        string    `json:"id"`
	SpaceID   string    `json:"spaceId"`
	ProjectID string    `json:"projectId,omitempty"`
	Say       string    `json:"say"`
	Done      string    `json:"done,omitempty"`
	Owner     string    `json:"owner"`
	State     TaskState `json:"state"`
	Priority  Priority  `json:"priority,omitempty"`
	// Picked 是从什么时候排起的：开始做，或者改了优先级
	Picked string `json:"picked,omitempty"`
	// First 是你说了先做它，从这时起算。可以是以后的某天
	First string `json:"first,omitempty"`
	Why   string `json:"why,omitempty"`
	When  *When  `json:"when,omitempty"`
	// Awaits 和 Ships 见 Draft。换了说法、挪了项目，就不算了
	Awaits string `json:"awaits,omitempty"`
	Ships  bool   `json:"ships,omitempty"`
	// Then 是做完它，接着做什么。做完时变成下一件任务，那件的 From 记着是从谁来的
	Then string `json:"then,omitempty"`
	From string `json:"from,omitempty"`
	Wait *Wait  `json:"wait,omitempty"`
	// Pooled 是提议来自候选任务，没采纳就放回去
	Pooled   bool     `json:"pooled,omitempty"`
	Aliases  []string `json:"aliases,omitempty"`
	At       string   `json:"at"`
	ClosedAt string   `json:"closedAt,omitempty"`
	Seen     string   `json:"seen,omitempty"`
}

// Entry 是一句原话。
type Entry struct {
	ID     string `json:"id"`
	At     string `json:"at"`
	Text   string `json:"text"`
	On     string `json:"on,omitempty"`
	Undone bool   `json:"undone,omitempty"`
	// Tell 是工作台因为这句话改了什么，SpaceID 是当时在哪个空间。导入的原话没有
	Tell    string `json:"tell,omitempty"`
	SpaceID string `json:"spaceId,omitempty"`
	// Reply 是接了 AI 时，它怎么回答的
	Reply string `json:"reply,omitempty"`
	// Cut 是没答完的原因。Reply 里是断开以前说出来的
	Cut string `json:"cut,omitempty"`
	// About 是说这句时正看着哪个项目或任务，重试时还按它
	About string `json:"about,omitempty"`
	// By 是外面哪个 AI 经 MCP 来改的，这时 Text 不是你说的话
	By string `json:"by,omitempty"`
}

// Memory 是以后聊天一直用得上的一句话。各空间记各自的。
type Memory struct {
	ID      string `json:"id"`
	SpaceID string `json:"spaceId"`
	Text    string `json:"text"`
	At      string `json:"at"`
}

// Digest 是更早的对话压成的摘要，发给 AI 时代替原文。原话都还在，去掉摘要就回到原样，所以不算一步改动。
type Digest struct {
	Text string `json:"text"`
	// Upto 是压到哪一句为止，含这句
	Upto string `json:"upto"`
	// Count 是一共压了几句
	Count int `json:"count"`
}

// Born 指着一件任务。Born 是那件任务的 At：换了一份数据，同一个编号可能是另一件。
type Born struct {
	ID   string `json:"id"`
	Born string `json:"born"`
}

func (b Born) is(t *Task) bool { return b.ID == t.ID && b.Born == t.At }

// Pick 是今天的安排里的一件。
type Pick struct {
	ID   string `json:"id"`
	Born string `json:"born"`
	Why  string `json:"why"`
	// With 是可以和第一件一起做
	With bool `json:"with,omitempty"`
}

// Plan 是今天先做哪几件，AI 排的。只记在这台 Mac，不进数据库：两台各排各的，不能算两边都改过。
type Plan struct {
	Day   string `json:"day"`
	At    string `json:"at"`
	Picks []Pick `json:"picks"`
	// Folded 是太久没动静的独立任务里，AI 看过以后要收起的。过了今天也照它的，直到下次再排。没看过是 nil
	Folded *[]Born `json:"folded,omitempty"`
	// Background 是排的时候背景是怎么写的。后来改了，就得重排
	Background string `json:"background,omitempty"`
	// Saw 是排的时候能动手的有哪些。后来多出来的它没看过，得重排。以前存下的没有这一栏
	Saw *[]Born `json:"saw,omitempty"`
	// Again 是你在对话里说了重新排，是什么时候说的
	Again string `json:"again,omitempty"`
}

func (p *Plan) pick(t *Task) int {
	if p == nil {
		return -1
	}
	return slices.IndexFunc(p.Picks, func(x Pick) bool { return x.ID == t.ID && x.Born == t.At })
}

// Table 是一张表，记得写入的先后。
type Table[T any] struct {
	// name 是存进数据库时的表名
	name string
	ids  []string
	rows map[string]*T
	// 任务按项目分好的组。一页里每个项目都要问好几遍，用了几年有几千条任务，不能每问一次扫一遍
	groups atomic.Pointer[map[string][]*Task]
}

func newTable[T any](name string) *Table[T] { return &Table[T]{name: name, rows: map[string]*T{}} }
func (t *Table[T]) clone() *Table[T] {
	return &Table[T]{name: t.name, ids: slices.Clone(t.ids), rows: maps.Clone(t.rows)}
}

// Get 取一行，没有就是 nil。取到的不能改。
func (t *Table[T]) Get(id string) *T { return t.rows[id] }

// Len 是有几行。
func (t *Table[T]) Len() int { return len(t.ids) }

// All 照写入先后列出来。
func (t *Table[T]) All() []*T {
	out := make([]*T, len(t.ids))
	for i, id := range t.ids {
		out[i] = t.rows[id]
	}
	return out
}
func (t *Table[T]) put(id string, row *T) {
	t.groups.Store(nil)
	_, had := t.rows[id]
	switch {
	case row == nil && had:
		delete(t.rows, id)
		t.ids = slices.DeleteFunc(t.ids, func(x string) bool { return x == id })
	case row != nil:
		if !had {
			t.ids = append(t.ids, id)
		}
		t.rows[id] = row
	}
}

// Before 是一行原来的样子，Was 是 nil 就是原来没有。
type Before struct {
	Table string `json:"table"`
	ID    string `json:"id"`
	// Was 是 *Space、*Area、*Project、*Task、*Memory 之一，或者 nil
	Was any `json:"was"`
}

// UnmarshalJSON 照 table 认出是哪种。
func (b *Before) UnmarshalJSON(data []byte) error {
	var x struct {
		Table, ID string
		Was       json.RawMessage
	}
	if err := json.Unmarshal(data, &x); err != nil {
		return err
	}
	b.Table, b.ID, b.Was = x.Table, x.ID, nil
	if len(x.Was) == 0 || string(x.Was) == "null" {
		return nil
	}
	switch x.Table {
	case "spaces":
		b.Was = &Space{}
	case "areas":
		b.Was = &Area{}
	case "projects":
		b.Was = &Project{}
	case "tasks":
		b.Was = &Task{}
	case "memories":
		b.Was = &Memory{}
	default:
		return fmt.Errorf("不认识的表：%s", x.Table)
	}
	return json.Unmarshal(x.Was, b.Was)
}

// Change 是一步改动，撤销靠它。
type Change struct {
	At      string   `json:"at"`
	Before  []Before `json:"before"`
	Entries []string `json:"entries"`
	// Tell 是改了什么，撤销时说得出撤的是哪一处
	Tell string `json:"tell,omitempty"`
	// Active、Digests、Notes：顺带换了空间、清了摘要的，记下原来的样子
	Active  string             `json:"active,omitempty"`
	Digests *map[string]Digest `json:"digests,omitempty"`
	Notes   *map[string]string `json:"notes,omitempty"`

	// 存进数据库时的编号，见 rows.go
	row string
}

// Bench 是整个工作台。只经过 Apply 这些函数换成新的一份，旧的那份不动。
type Bench struct {
	Active   string
	Spaces   *Table[Space]
	Areas    *Table[Area]
	Projects *Table[Project]
	Tasks    *Table[Task]
	Memories *Table[Memory]
	// Digests 按空间
	Digests map[string]Digest
	// Notes 是你改写过的状态说明，键是“类型.状态”。没写的用 lifecycle.go 里的
	Notes map[string]string
	// Plans 按空间，见 Plan
	Plans   map[string]*Plan
	Entries []*Entry
	Changes []*Change
	Seq     int
}

const (
	// MaxChanges 是能撤销多少步。再往前的丢掉，免得越存越大
	MaxChanges = 500
	// MaxMemories 是一个空间最多记多少条。每次对话都会带上，太多了就没有重点
	MaxMemories = 40
	// MaxNote：状态说明每次对话也会带上
	MaxNote = 200
	// MaxBackground：空间的背景，同样每次都带上
	MaxBackground = 1000
	// AskAgain 是过了日子，说过“还在做”以后，几天再问一次
	AskAgain = 3
)

// Empty 是什么都没有的工作台。
func Empty() *Bench {
	return &Bench{
		Spaces: newTable[Space]("spaces"), Areas: newTable[Area]("areas"), Projects: newTable[Project]("projects"), Tasks: newTable[Task]("tasks"), Memories: newTable[Memory]("memories"),
		Digests: map[string]Digest{}, Notes: map[string]string{},
	}
}

// fork 复制一份来改，原来的不动。各行共用，要改哪行就换上新的一行
func (wb *Bench) fork() *Bench {
	n := *wb
	n.Spaces, n.Areas, n.Projects, n.Tasks, n.Memories = wb.Spaces.clone(), wb.Areas.clone(), wb.Projects.clone(), wb.Tasks.clone(), wb.Memories.clone()
	n.Entries = slices.Clone(wb.Entries)
	return &n
}

// Space 是现在看着的空间。
func (wb *Bench) Space() *Space { return wb.Spaces.Get(wb.Active) }

// Enter 换到另一个空间。
func (wb *Bench) Enter(spaceID string) *Bench {
	n := *wb
	n.Active = spaceID
	return &n
}

// WithPlan 换上一个空间今天的安排。
func (wb *Bench) WithPlan(spaceID string, p *Plan) *Bench {
	n := *wb
	n.Plans = maps.Clone(wb.Plans)
	if n.Plans == nil {
		n.Plans = map[string]*Plan{}
	}
	n.Plans[spaceID] = p
	return &n
}

// projectOf 是这件任务的项目，独立任务没有
func (wb *Bench) projectOf(t *Task) *Project { return wb.Projects.Get(t.ProjectID) }

// IsAwaiting：自己这步做完了，在等结果。等别人帮忙的不算。
func IsAwaiting(t *Task) bool {
	return t.Awaits != "" && t.Wait != nil && t.Wait.On == Awaits[t.Awaits].On
}

// IsLive 说任务还没结束。
func IsLive(t *Task) bool {
	return t.State == Candidate || t.State == Proposed || t.State == Open || t.State == Waiting
}

// TasksOf 是一个项目名下的全部任务，照写入先后。
func (wb *Bench) TasksOf(projectID string) []*Task {
	groups := wb.Tasks.groups.Load()
	if groups == nil {
		g := map[string][]*Task{}
		for _, t := range wb.Tasks.All() {
			g[t.ProjectID] = append(g[t.ProjectID], t)
		}
		groups = &g
		wb.Tasks.groups.Store(groups)
	}
	return (*groups)[projectID]
}

func filter[T any](all []T, keep func(T) bool) []T {
	var out []T
	for _, x := range all {
		if keep(x) {
			out = append(out, x)
		}
	}
	return out
}
func sorted[T any](all []T, by func(a, b T) int) []T {
	out := slices.Clone(all)
	slices.SortStableFunc(out, by)
	return out
}
func first[T any](all []*T) *T {
	if len(all) == 0 {
		return nil
	}
	return all[0]
}
func last[T any](all []T) (x T) {
	if len(all) > 0 {
		x = all[len(all)-1]
	}
	return x
}
func toInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Heft 是这件有多要紧。自己没定的，跟着项目走。
func (wb *Bench) Heft(t *Task) int {
	if t == nil {
		return 0
	}
	return wb.heft(turn{Task: t, projectID: t.ProjectID})
}
func (wb *Bench) heft(t turn) int {
	if t.Task != nil && t.Priority != "" {
		return t.Priority.Weight()
	}
	if p := wb.Projects.Get(t.projectID); p != nil {
		return p.Priority.Weight()
	}
	return 0
}

// PickedAt 是从什么时候排起的。
func PickedAt(t *Task) string { return cmp.Or(t.Picked, t.At) }

// raisedAt 是从什么时候起这么要紧
func (wb *Bench) raisedAt(t turn) string {
	if t.Task != nil && t.Priority != "" {
		return t.picked()
	}
	if p := wb.Projects.Get(t.projectID); p != nil {
		return max(t.picked(), p.Ranked)
	}
	return t.picked()
}

// PlanOf 是今天的安排，过了今天就不算。
func (wb *Bench) PlanOf(spaceID, today string) *Plan {
	if p := wb.Plans[spaceID]; p != nil && p.Day == today {
		return p
	}
	return nil
}

// soon 是日子有多近：2 是今天到期，1 是前后三天内，0 是还早、过了更久，或没有日子
func soon(w *When, today string) int {
	if w == nil {
		return 0
	}
	if w.To == today {
		return 2
	}
	// “下周五前”从今天就算起，看的是最晚那天；“周二周三”看的是头一天
	near := w.From
	if strings.HasSuffix(w.Text, "前") || strings.HasSuffix(w.Text, "内") {
		near = w.To
	}
	return toInt(w.To >= AddDays(today, -3) && near <= AddDays(today, 3))
}
func soonOf(t *Task, today string) int {
	if t == nil {
		return 0
	}
	return soon(t.When, today)
}

// leads 是你说了先做、现在还算数的那几件，和说的时间。后来有别的标了高或紧急，比它要紧，就先让给那件
func (wb *Bench) leads(spaceID, today string) map[string]string {
	at := map[string]string{}
	var raised []*Task
	for _, t := range wb.Tasks.All() {
		if t.SpaceID != spaceID || t.State != Open {
			continue
		}
		if t.First != "" && DayOf(t.First) <= today {
			at[t.ID] = t.First
		}
		if wb.Heft(t) > 0 {
			raised = append(raised, t)
		}
	}
	for id, said := range at {
		own := wb.Heft(wb.Tasks.Get(id))
		if slices.ContainsFunc(raised, func(t *Task) bool { return wb.Heft(t) > own && wb.raisedAt(turnOf(t)) > said }) {
			delete(at, id)
		}
	}
	return at
}

// Reason 是凭哪一项排在前面。比先后时逐项看，前一项一样才看下一项。首页、项目页、发给 AI 的都用这一个。
type Reason string

// turn 是排先后的一件。首页上问你的那格可能没有任务，只有项目
type turn struct {
	*Task
	id, projectID, at string
}

func turnOf(t *Task) turn { return turn{Task: t, id: t.ID, projectID: t.ProjectID, at: t.At} }
func (t turn) when() *When {
	if t.Task == nil {
		return nil
	}
	return t.When
}
func (t turn) picked() string {
	if t.Task == nil {
		return t.at
	}
	return PickedAt(t.Task)
}

type step struct {
	why Reason
	by  func(a, b turn) int
}

// Order 比一个空间里谁先谁后。
type Order struct {
	wb    *Bench
	said  map[string]string
	plan  *Plan
	steps []step
}

func idNum(id string) int {
	if len(id) < 2 {
		return 0
	}
	return num(id[1:])
}

// InTurn 是一个空间今天的先后。
func (wb *Bench) InTurn(spaceID, today string) *Order {
	o := &Order{wb: wb, said: wb.leads(spaceID, today), plan: wb.PlanOf(spaceID, today)}
	var order []string
	if s := wb.Spaces.Get(spaceID); s != nil {
		order = s.Order
	}
	spot := func(t turn) int {
		if wb.heft(t) > 0 {
			return len(order)
		}
		i := slices.Index(order, cmp.Or(t.projectID, t.id))
		if i < 0 {
			return len(order)
		}
		return i
	}
	day := func(t turn) string {
		if soon(t.when(), today) == 1 {
			return t.when().To
		}
		return ""
	}
	picked := func(t turn) int {
		if o.plan == nil {
			return 0
		}
		if o.raised(t) {
			return -1
		}
		if t.Task != nil {
			if i := o.plan.pick(t.Task); i >= 0 {
				return i
			}
		}
		return len(o.plan.Picks)
	}
	o.steps = []step{
		{"said", func(a, b turn) int { return strings.Compare(o.said[b.id], o.said[a.id]) }},
		// 急事不归 AI 排
		{"level", func(a, b turn) int { return toInt(wb.heft(b) > 1) - toInt(wb.heft(a) > 1) }},
		{"ai", func(a, b turn) int { return picked(a) - picked(b) }},
		{"level", func(a, b turn) int { return wb.heft(b) - wb.heft(a) }},
		{"today", func(a, b turn) int { return toInt(soon(b.when(), today) > 1) - toInt(soon(a.when(), today) > 1) }},
		{"order", func(a, b turn) int { return spot(a) - spot(b) }},
		{"near", func(a, b turn) int {
			return cmp.Or(soon(b.when(), today)-soon(a.when(), today), strings.Compare(day(a), day(b)))
		}},
		{"since", func(a, b turn) int {
			return cmp.Or(strings.Compare(a.picked(), b.picked()), idNum(a.id)-idNum(b.id))
		}},
	}
	return o
}

// IsSaid：你说过先做它，现在还算数。
func (o *Order) IsSaid(id string) bool { return o.said[id] != "" }

// IsRaised：今天排好以后你才标的高，AI 排的时候没看到。不等下次重排，先提到前面。
func (o *Order) IsRaised(t *Task) bool { return o.raised(turnOf(t)) }
func (o *Order) raised(t turn) bool {
	return o.plan != nil && o.wb.heft(t) > 0 && o.wb.raisedAt(t) > o.plan.At
}
func (o *Order) compare(a, b turn) int {
	for _, s := range o.steps {
		if n := s.by(a, b); n != 0 {
			return n
		}
	}
	return 0
}

// Compare 比两件任务，先做的在前。
func (o *Order) Compare(a, b *Task) int { return o.compare(turnOf(a), turnOf(b)) }

// why 是 a 凭哪一项排在 b 前面
func (o *Order) why(a, b *Task) Reason {
	for _, s := range o.steps {
		if s.by(turnOf(a), turnOf(b)) != 0 {
			return s.why
		}
	}
	return ""
}

// Underway 是一个项目里进行中的，按先后。总有一件是最优先的。
func (wb *Bench) Underway(projectID, today string) []*Task {
	open := filter(wb.TasksOf(projectID), func(t *Task) bool { return t.State == Open })
	if len(open) > 1 {
		slices.SortStableFunc(open, wb.InTurn(open[0].SpaceID, today).Compare)
	}
	return open
}

// Turn 是一个空间里此刻能动手的，按先后。暂停的项目不算。
func (wb *Bench) Turn(spaceID, today string) []*Task {
	return sorted(filter(wb.Tasks.All(), func(t *Task) bool {
		return t.SpaceID == spaceID && t.State == Open && !IsPaused(wb.projectOf(t))
	}), wb.InTurn(spaceID, today).Compare)
}

// Unseen 是今天排好以后手上才多出来的，AI 排的时候没看到。
func (wb *Bench) Unseen(spaceID, today string) []*Task {
	plan := wb.PlanOf(spaceID, today)
	if plan == nil {
		return nil
	}
	return filter(wb.Turn(spaceID, today), func(t *Task) bool {
		if plan.Saw == nil {
			return t.At > plan.At
		}
		return !slices.ContainsFunc(*plan.Saw, func(b Born) bool { return b.is(t) })
	})
}

// GoesLater：没说现在做不做的新任务，要不要先放候选。手上有事就先放着；要紧的、三天内到日子的直接开始。暂停着的项目不替你恢复。
func (wb *Bench) GoesLater(projectID string, d Draft, today string) bool {
	p := wb.Projects.Get(projectID)
	return p != nil && (IsPaused(p) || (wb.Next(p.ID, today) != nil && d.Priority.Weight() < 1 && soon(d.When, today) == 0))
}

// Next 是下一步：进行中排在最前的那件。
func (wb *Bench) Next(projectID, today string) *Task { return first(wb.Underway(projectID, today)) }

// IsEnded 说项目结束了没有。
func IsEnded(p *Project) bool { return IsEnd(p.State) }

// IsPaused 说项目是不是暂停着。没有项目的不算。
func IsPaused(p *Project) bool { return p != nil && p.State == Paused }

// backTo：只说“恢复”没说到哪个，就是上一个还在动的状态
func backTo(p *Project) State {
	for _, v := range slices.Backward(p.Visits) {
		if isWorking(v.State) {
			return v.State
		}
	}
	return firstState(p.Kind)
}

// Activity 是项目眼下有没有人在推。由状态和手上的任务现算出来，不能直接改。
type Activity string

const (
	Doing     Activity = "doing"
	Awaiting  Activity = "waiting"
	Deciding  Activity = "deciding"
	OnHold    Activity = "paused"
	Concluded Activity = "ended"
)

// ActivityOf 见 Activity。
func (wb *Bench) ActivityOf(p *Project) Activity {
	if IsEnded(p) {
		return Concluded
	}
	if IsPaused(p) {
		return OnHold
	}
	mine := wb.TasksOf(p.ID)
	has := func(s TaskState) bool {
		return slices.ContainsFunc(mine, func(t *Task) bool { return t.State == s })
	}
	switch {
	case has(Open):
		return Doing
	case has(Waiting) || p.State == Care:
		return Awaiting
	}
	return Deciding
}

// older：先记下的在前。撤销会打乱表里的次序，所以不能靠表
func older(aAt, aID, bAt, bID string) int {
	return cmp.Or(strings.Compare(aAt, bAt), idNum(aID)-idNum(bID))
}
func ByAge(a, b *Task) int { return older(a.At, a.ID, b.At, b.ID) }

// IsOverdue 是过了日子要问一声的。说过还在做，或者过了以后才开始的，隔几天再问。
func IsOverdue(t *Task, today string) bool {
	if t.When == nil || t.When.To >= today || (t.State != Open && t.State != Candidate) {
		return false
	}
	if t.Seen == "" {
		return true
	}
	told := DayOf(t.Seen)
	return told <= t.When.To || AddDays(told, AskAgain) <= today
}

// ByPlan：还没开始的谁先做：优先级高的，日子近的，先记下的
func ByPlan(today string) func(a, b *Task) int {
	return func(a, b *Task) int {
		return cmp.Or(b.Priority.Weight()-a.Priority.Weight(), soonOf(b, today)-soonOf(a, today), ByAge(a, b))
	}
}

// MemoriesOf 是一个空间记着的，先记的在前。
func (wb *Bench) MemoriesOf(spaceID string) []*Memory {
	return sorted(filter(wb.Memories.All(), func(m *Memory) bool { return m.SpaceID == spaceID }), func(a, b *Memory) int { return older(a.At, a.ID, b.At, b.ID) })
}

// spaceOf 是这个项目或任务现在在哪个空间
func (wb *Bench) spaceOf(id string) string {
	if p := wb.Projects.Get(id); p != nil {
		return p.SpaceID
	}
	if t := wb.Tasks.Get(id); t != nil {
		return t.SpaceID
	}
	return ""
}

// Name 是项目的名字，或者任务说的那句。都不是就是空的。
func (wb *Bench) Name(id string) string {
	if p := wb.Projects.Get(id); p != nil {
		return p.Name
	}
	if t := wb.Tasks.Get(id); t != nil {
		return t.Say
	}
	return ""
}

// Ordered 是一个空间里还没结束的项目和独立任务，按你早先排过的先后。
func (wb *Bench) Ordered(spaceID string) []string {
	var order []string
	if s := wb.Spaces.Get(spaceID); s != nil {
		order = s.Order
	}
	rank := func(id string) int {
		if i := slices.Index(order, id); i >= 0 {
			return i
		}
		return len(order)
	}
	var ids []string
	for _, p := range sorted(filter(wb.Projects.All(), func(p *Project) bool { return p.SpaceID == spaceID && !IsEnded(p) }), func(a, b *Project) int { return idNum(a.ID) - idNum(b.ID) }) {
		ids = append(ids, p.ID)
	}
	for _, t := range sorted(filter(wb.Tasks.All(), func(t *Task) bool { return t.SpaceID == spaceID && t.ProjectID == "" && IsLive(t) }), ByAge) {
		ids = append(ids, t.ID)
	}
	slices.SortStableFunc(ids, func(a, b string) int { return rank(a) - rank(b) })
	return ids
}

// SpaceIn 是这一行属于哪个空间：看改以前的样子，原来没有的看现在的。
func (b Before) SpaceIn(wb *Bench) string {
	row := b.Was
	if b.Table == "spaces" {
		return b.ID
	}
	if row == nil {
		switch b.Table {
		case "areas":
			row = wb.Areas.Get(b.ID)
		case "projects":
			row = wb.Projects.Get(b.ID)
		case "tasks":
			row = wb.Tasks.Get(b.ID)
		case "memories":
			row = wb.Memories.Get(b.ID)
		}
	}
	switch x := row.(type) {
	case *Area:
		if x != nil {
			return x.SpaceID
		}
	case *Project:
		if x != nil {
			return x.SpaceID
		}
	case *Task:
		if x != nil {
			return x.SpaceID
		}
	case *Memory:
		if x != nil {
			return x.SpaceID
		}
	}
	return ""
}
