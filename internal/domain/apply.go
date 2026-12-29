package domain

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Result 是改完的样子。Refused 是没做成，Tell 说为什么，工作台原样没动。
type Result struct {
	Bench   *Bench
	Tell    string
	Refused bool
}

// edit 是正在做的一步改动
type edit struct {
	*Bench
	was    *Bench
	now    string
	today  string
	before []Before
	said   []string
	// 换了摘要、状态说明的，要记下原来的
	digested, noted bool
}

func (e *edit) newID() string { e.Seq++; return fmt.Sprintf("x%d", e.Seq) }
func put[T any](e *edit, table string, t *Table[T], id string, row *T) {
	if !slices.ContainsFunc(e.before, func(b Before) bool { return b.Table == table && b.ID == id }) {
		b := Before{Table: table, ID: id}
		if was := t.Get(id); was != nil {
			b.Was = was
		}
		e.before = append(e.before, b)
	}
	t.put(id, row)
}
func change[T any](e *edit, table string, t *Table[T], id string, by func(*T)) {
	row := *t.Get(id)
	by(&row)
	put(e, table, t, id, &row)
}
func (e *edit) task(id string, by func(t *Task)) { change(e, "tasks", e.Tasks, id, by) }
func (e *edit) project(id string, by func(p *Project)) {
	change(e, "projects", e.Projects, id, by)
}
func (e *edit) space(id string, by func(s *Space)) { change(e, "spaces", e.Spaces, id, by) }
func (e *edit) area(id string, by func(a *Area))   { change(e, "areas", e.Areas, id, by) }

func (e *edit) say(text, on string) {
	if text == "" {
		return
	}
	x := &Entry{ID: e.newID(), At: e.now, Text: text, On: on}
	e.Entries = append(e.Entries, x)
	e.said = append(e.said, x.ID)
}
func (e *edit) no(f string, a ...any) Result {
	return Result{Bench: e.was, Tell: fmt.Sprintf(f, a...), Refused: true}
}
func (e *edit) ok(f string, a ...any) Result {
	tell := fmt.Sprintf(f, a...)
	for _, x := range e.Entries[len(e.was.Entries):] {
		x.Tell, x.SpaceID = tell, cmp.Or(e.spaceOf(x.On), e.Active)
	}
	c := &Change{At: e.now, Before: e.before, Entries: e.said, Tell: tell}
	if c.Before == nil {
		c.Before = []Before{}
	}
	if c.Entries == nil {
		c.Entries = []string{}
	}
	if e.Active != e.was.Active {
		c.Active = e.was.Active
	}
	if e.digested {
		c.Digests = &e.was.Digests
	}
	if e.noted {
		c.Notes = &e.was.Notes
	}
	e.Changes = keepLast(append(slices.Clone(e.was.Changes), c))
	return Result{Bench: e.Bench, Tell: tell}
}
func keepLast(all []*Change) []*Change { return all[max(0, len(all)-MaxChanges):] }

func (e *edit) newTask(spaceID, projectID string, d Draft, state TaskState) *Task {
	name := ""
	if p := e.Projects.Get(projectID); p != nil {
		name = p.Name
	}
	t := &Task{
		ID: e.newID(), SpaceID: spaceID, ProjectID: projectID, Say: named(d.Say, name), Done: d.Done, Owner: cmp.Or(d.Owner, "me"), State: state,
		Priority: d.Priority, Why: d.Why, When: d.When, Awaits: d.Awaits, Ships: d.Ships, Then: d.Then, Aliases: d.Aliases, At: e.now,
	}
	put(e, "tasks", e.Tasks, t.ID, t)
	return t
}
func named(say, name string) string { return strings.ReplaceAll(say, "{name}", name) }

func (e *edit) moveTo(id string, state State) {
	e.project(id, func(p *Project) {
		p.State, p.Since = state, e.now
		p.Visits = append(slices.Clone(p.Visits), Visit{State: state, At: e.now})
	})
}
func (e *edit) hold(id, on string, days int) {
	e.task(id, func(t *Task) { t.State, t.Pooled, t.Wait = Waiting, false, &Wait{on, AddDays(e.today, days)} })
}
func (e *edit) shut(id string, state TaskState) {
	e.task(id, func(t *Task) { t.State, t.ClosedAt, t.Wait, t.Pooled = state, e.now, nil, false })
}

// follow：写过“做完以后”的，接着那件变成任务：手上没有别的就直接开始，不然先放候选。返回接上的那句
func (e *edit) follow(id string) string {
	t := e.Tasks.Get(id)
	p := e.projectOf(t)
	// 恢复过又做完的，上次接上的那件还在，不再来一件
	if t.Then == "" || (p != nil && IsEnded(p)) || slices.ContainsFunc(e.Tasks.All(), func(x *Task) bool { return x.From == id }) {
		return ""
	}
	n := e.newTask(t.SpaceID, t.ProjectID, Draft{Say: t.Then}, Candidate)
	e.task(n.ID, func(n *Task) { n.From = id })
	if p == nil || (!IsPaused(p) && e.next(p.ID) == nil) {
		e.start(n.ID)
	}
	return t.Then
}

// unfollow：点错了完成又恢复：接上的那件还没动过，就一起收回
func (e *edit) unfollow(id string) {
	for _, x := range e.Tasks.All() {
		if x.From == id && x.Say == e.Tasks.Get(id).Then && (x.State == Candidate || x.State == Open || x.State == Proposed) &&
			!slices.ContainsFunc(e.Entries, func(n *Entry) bool { return n.On == x.ID }) {
			put(e, "tasks", e.Tasks, x.ID, nil)
		}
	}
}

// withdraw 收回提议：来自候选的放回候选，其余作废。人没点过头的，不算放弃
func (e *edit) withdraw(projectID string) {
	for _, t := range e.TasksOf(projectID) {
		if t.State != Proposed {
			continue
		}
		if t.Pooled {
			e.task(t.ID, func(t *Task) { t.State, t.Pooled = Candidate, false })
		} else {
			e.shut(t.ID, Declined)
		}
	}
}
func (e *edit) next(projectID string) *Task { return e.Next(projectID, e.today) }

// start 开始做。手上别的照样进行，谁在最前由 Underway 排
func (e *edit) start(id string) {
	// 等到了、换了项目的，还在原来的位置，不因为耽搁了就排到后面
	e.task(id, func(t *Task) {
		if t.State == Open || t.State == Waiting {
			t.Picked = PickedAt(t)
		} else {
			t.Picked = e.now
		}
		t.State, t.Pooled, t.Wait, t.Seen = Open, false, nil, e.now
	})
	p := e.projectOf(e.Tasks.Get(id))
	if p == nil {
		return
	}
	e.withdraw(p.ID)
	if IsPaused(p) {
		e.moveTo(p.ID, backTo(p))
	}
}

// started：开始暂停着的项目里的事，项目也就恢复了，要说一声
func (e *edit) started(id string) string {
	p := e.projectOf(e.Tasks.Get(id))
	if p == nil {
		return "已开始这个任务"
	}
	lead := e.next(p.ID)
	if lead == nil {
		return "已开始这个任务"
	}
	tell := fmt.Sprintf("已开始，排在「%s」后面", lead.Say)
	if lead.ID == id {
		tell = fmt.Sprintf("已设为「%s」的下一步", p.Name)
	}
	if IsPaused(e.was.Projects.Get(p.ID)) {
		tell += "，项目已恢复"
	}
	return tell
}

// fixed：固定的那几件轮着提：没提过的先提，都提过就挑隔得最久的
func (e *edit) fixed(p *Project) *Draft {
	lastAt := func(d Draft) (at string) {
		for _, t := range e.TasksOf(p.ID) {
			if t.Say == named(d.Say, p.Name) {
				at = max(at, cmp.Or(t.ClosedAt, t.At))
			}
		}
		return at
	}
	all := sorted(StateOf(p.Kind, p.State).Propose, func(a, b Draft) int { return strings.Compare(lastAt(a), lastAt(b)) })
	if len(all) == 0 {
		return nil
	}
	return &all[0]
}

// propose：手上没有在做的才提议，最多一个。候选任务比固定的那几件具体，先用候选。维护、暂停、结束的不提议
func (e *edit) propose(projectID string, d *Draft) {
	p := e.Projects.Get(projectID)
	if p.State != Build && p.State != Iterate {
		return
	}
	mine := e.TasksOf(projectID)
	busy := slices.ContainsFunc(mine, func(t *Task) bool { return t.State == Open || t.State == Proposed })
	if d != nil {
		state := Proposed
		if busy {
			state = Candidate
		}
		e.newTask(p.SpaceID, projectID, *d, state)
		return
	}
	// 第一版已经交上去，就等结果，不催别的，提过的也收回
	if p.State == Build && slices.ContainsFunc(mine, func(t *Task) bool { return t.Ships && IsAwaiting(t) }) {
		e.withdraw(projectID)
		return
	}
	if busy {
		return
	}
	if pooled := first(sorted(filter(mine, func(t *Task) bool { return t.State == Candidate }), ByPlan(e.today))); pooled != nil {
		e.task(pooled.ID, func(t *Task) { t.State, t.Pooled = Proposed, true })
		return
	}
	if e.ActivityOf(p) == Deciding {
		if d := e.fixed(p); d != nil {
			e.newTask(p.SpaceID, projectID, *d, Proposed)
		}
	}
}

// enter 换状态。done 是刚做成、带着第一版出来的那件。返回要接着说的话
func (e *edit) enter(id string, state State, done string) string {
	p := e.Projects.Get(id)
	ended := IsEnded(p)
	// 已经结束的只是换个说法，什么时候结束的、带走了哪几件都不变
	if ended && IsEnd(state) {
		e.project(id, func(p *Project) {
			p.State = state
			p.Visits = append(slices.Clone(p.Visits), Visit{State: state, At: e.now})
		})
		return ""
	}
	var back []*Task
	if ended {
		back = filter(e.TasksOf(id), func(t *Task) bool { return t.State == GivenUp && t.ClosedAt == p.Since })
	}
	// 第一版出来了，促它出来的那件也就做完了
	out := p.State == Build && (state == Iterate || state == Care)
	var did []string
	if done != "" {
		did = append(did, done)
	}
	if out {
		for _, t := range e.TasksOf(id) {
			if IsLive(t) && t.Ships {
				did = append(did, t.ID)
			}
		}
	}
	for _, x := range did {
		if IsLive(e.Tasks.Get(x)) {
			e.shut(x, Done)
		}
	}
	e.withdraw(id)
	e.moveTo(id, state)
	if IsEnd(state) {
		lost := 0
		for _, t := range filter(e.TasksOf(id), IsLive) {
			e.shut(t.ID, GivenUp)
			if was := e.was.Tasks.Get(t.ID); was == nil || was.State != Proposed {
				lost++
			}
		}
		if lost > 0 {
			return fmt.Sprintf("，%d 件没做完的一起结束", lost)
		}
		return ""
	}
	for _, t := range back {
		e.task(t.ID, func(t *Task) { t.State, t.ClosedAt = Candidate, "" })
	}
	for _, x := range did {
		e.follow(x)
	}
	if after := shipped[p.Kind]; out && state == Iterate && after != nil {
		e.propose(id, after)
	}
	e.propose(id, nil)
	if len(back) > 0 {
		return fmt.Sprintf("，%d 件任务放回候选", len(back))
	}
	return ""
}

func countLine(projects, tasks int) string {
	var s []string
	if projects > 0 {
		s = append(s, fmt.Sprintf("%d 个项目", projects))
	}
	if tasks > 0 {
		s = append(s, fmt.Sprintf("%d 个独立任务", tasks))
	}
	return strings.Join(s, "、")
}

// short：回应里提到刚结束的那件：它从眼前消失了，要叫得出名字，又不能长到把“接着是”挤没
func short(say string) string { return Clip(say, 24) }

// Apply 是所有改动都经过的地方。做不成就原样退回，并说明原因。
func Apply(wb *Bench, op Op, now string) Result {
	if op.Do == "undo" {
		return undo(wb)
	}
	next := *wb
	next.Spaces, next.Areas, next.Projects, next.Tasks, next.Memories = wb.Spaces.clone(), wb.Areas.clone(), wb.Projects.clone(), wb.Tasks.clone(), wb.Memories.clone()
	next.Entries = slices.Clone(wb.Entries)
	e := &edit{Bench: &next, was: wb, now: now, today: DayOf(now)}
	return e.do(op)
}

func (e *edit) do(op Op) Result {
	sameSpace := func(name string, but *Space) bool {
		return slices.ContainsFunc(e.Spaces.All(), func(s *Space) bool { return s != but && s.Name == name })
	}
	sameArea := func(spaceID, name string, but *Area) bool {
		return slices.ContainsFunc(e.Areas.All(), func(a *Area) bool { return a != but && a.SpaceID == spaceID && a.Name == name })
	}
	patch := op.Patch
	if patch == nil {
		patch = &Patch{}
	}
	switch op.Do {
	case "space":
		if sameSpace(op.Name, nil) {
			return e.no("已经有同名的空间")
		}
		id, pos := e.newID(), 0
		for _, s := range e.Spaces.All() {
			pos = max(pos, s.Pos+1)
		}
		put(e, "spaces", e.Spaces, id, &Space{ID: id, Name: op.Name, Pos: pos, Order: []string{}})
		e.Active = id
		e.say(op.Text, "")
		return e.ok("已新建空间「%s」", op.Name)
	case "rename-space":
		s := e.Spaces.Get(op.ID)
		if s == nil {
			return e.no("没有这个空间")
		}
		if sameSpace(op.Name, s) {
			return e.no("已经有同名的空间")
		}
		e.space(s.ID, func(s *Space) { s.Name = op.Name })
		return e.ok("空间已改名为「%s」", op.Name)
	case "set-background":
		s := e.Spaces.Get(op.ID)
		if s == nil {
			return e.no("没有这个空间")
		}
		background := Trim(op.Background)
		if Len(background) > MaxBackground {
			return e.no("背景最多 %d 个字", MaxBackground)
		}
		e.space(s.ID, func(s *Space) { s.Background = background })
		if background == "" {
			return e.ok("「%s」的背景已清空", s.Name)
		}
		return e.ok("「%s」的背景已保存", s.Name)
	case "space-up":
		all := e.SpaceList()
		i := slices.IndexFunc(all, func(s *Space) bool { return s.ID == op.ID })
		if i < 1 {
			return e.no("已经在最前面")
		}
		a, b := all[i-1], all[i]
		e.space(a.ID, func(s *Space) { s.Pos = b.Pos })
		e.space(b.ID, func(s *Space) { s.Pos = a.Pos })
		return e.ok("「%s」已前移", b.Name)
	case "merge-space", "remove-space":
		return e.dropSpace(op)
	case "area":
		if e.Spaces.Get(op.SpaceID) == nil {
			return e.no("没有这个空间")
		}
		if sameArea(op.SpaceID, op.Name, nil) {
			return e.no("已经有同名的领域")
		}
		id := e.newID()
		put(e, "areas", e.Areas, id, &Area{ID: id, SpaceID: op.SpaceID, Name: op.Name})
		if p := e.Projects.Get(op.ProjectID); p != nil && p.SpaceID == op.SpaceID {
			e.project(p.ID, func(p *Project) { p.AreaID = id })
		}
		return e.ok("已新建领域「%s」", op.Name)
	case "rename-area":
		a := e.Areas.Get(op.ID)
		if a == nil {
			return e.no("没有这个领域")
		}
		if sameArea(a.SpaceID, op.Name, a) {
			return e.no("已经有同名的领域")
		}
		e.area(a.ID, func(a *Area) { a.Name = op.Name })
		return e.ok("领域已改名为「%s」", op.Name)
	case "drop-area":
		a := e.Areas.Get(op.ID)
		if a == nil {
			return e.no("没有这个领域")
		}
		for _, p := range e.Projects.All() {
			if p.AreaID == a.ID {
				e.project(p.ID, func(p *Project) { p.AreaID = "" })
			}
		}
		put(e, "areas", e.Areas, a.ID, nil)
		return e.ok("已解散领域「%s」，项目仍保留", a.Name)
	case "project":
		if e.Spaces.Get(op.SpaceID) == nil {
			return e.no("没有这个空间")
		}
		if op.AreaID != "" && !e.areaIn(op.AreaID, op.SpaceID) {
			return e.no("领域不在这个空间里")
		}
		state := cmp.Or(op.State, firstState(op.Kind))
		if !isWorking(state) {
			return e.no("新项目不能从暂停或结束开始")
		}
		p := &Project{ID: e.newID(), SpaceID: op.SpaceID, AreaID: op.AreaID, Name: op.Name, Kind: op.Kind, State: state, Since: e.now, Visits: []Visit{{State: state, At: e.now}}}
		put(e, "projects", e.Projects, p.ID, p)
		e.say(op.Text, p.ID)
		if op.First != nil {
			e.newTask(p.SpaceID, p.ID, *op.First, Open)
		} else {
			e.propose(p.ID, nil)
		}
		return e.ok("已新建项目「%s」", p.Name)
	case "edit-project":
		return e.editProject(op, patch)
	case "task":
		return e.addTask(op)
	case "edit-task":
		return e.editTask(op, patch)
	case "assign":
		t, p := e.Tasks.Get(op.ID), e.Projects.Get(op.ProjectID)
		if t == nil || !IsLive(t) {
			return e.no("这个任务已经结束")
		}
		if t.ProjectID == op.ProjectID {
			return e.no("不用移动")
		}
		if op.ProjectID != "" && (p == nil || IsEnded(p) || p.SpaceID != t.SpaceID) {
			return e.no("不能放进这个项目")
		}
		wasNext, state := t.State == Open, t.State
		if t.State == Proposed || (wasNext && IsPaused(p)) {
			state = Candidate
		}
		e.task(t.ID, func(t *Task) {
			t.ProjectID, t.State, t.Pooled, t.Awaits, t.Ships = op.ProjectID, state, false, "", false
		})
		if p != nil && state == Open {
			e.start(t.ID)
		}
		if t.ProjectID != "" && wasNext {
			e.propose(t.ProjectID, nil)
		}
		if p == nil {
			return e.ok("已改为独立任务")
		}
		if IsPaused(p) {
			return e.ok("已归入「%s」，项目还暂停着", p.Name)
		}
		return e.ok("已归入「%s」", p.Name)
	case "note":
		if op.On != "" && e.Projects.Get(op.On) == nil && e.Tasks.Get(op.On) == nil {
			return e.no("没有这个对象")
		}
		e.say(op.Text, op.On)
		if op.Hint != "" {
			return e.ok("已记录。%s", op.Hint)
		}
		return e.ok("已记录")
	case "accept":
		t := e.Tasks.Get(op.ID)
		if t == nil || (t.State != Proposed && t.State != Candidate) {
			return e.no("这个任务已经不能采纳")
		}
		e.start(t.ID)
		return e.ok("%s", e.started(t.ID))
	case "decline":
		t := e.Tasks.Get(op.ID)
		if t == nil || t.State != Proposed {
			return e.no("这条提议已经失效")
		}
		e.withdraw(t.ProjectID)
		if t.Pooled {
			return e.ok("已放回候选任务")
		}
		return e.ok("已跳过这条提议")
	case "defer":
		t := e.Tasks.Get(op.ID)
		if t == nil || !IsLive(t) || t.State == Candidate {
			return e.no("这个任务已经在候选里")
		}
		e.say(op.Text, t.ID)
		e.task(t.ID, func(t *Task) { t.State, t.First, t.Pooled, t.Wait = Candidate, "", false, nil })
		return e.ok("已放回候选任务")
	case "drop-task":
		t := e.Tasks.Get(op.ID)
		if t == nil || !IsLive(t) {
			return e.no("这个任务已经结束")
		}
		e.say(op.Text, t.ID)
		e.shut(t.ID, GivenUp)
		// 放弃的就是一条提议，别马上又提一条
		if t.ProjectID != "" && t.State != Candidate && t.State != Proposed {
			e.propose(t.ProjectID, nil)
		}
		return e.ok("已放弃「%s」", short(t.Say))
	case "wait":
		t := e.Tasks.Get(op.ID)
		if t == nil || !IsLive(t) {
			return e.no("这个任务已经结束")
		}
		e.say(op.Text, t.ID)
		e.hold(t.ID, op.On, op.Days)
		if t.ProjectID != "" && t.State == Open {
			e.propose(t.ProjectID, nil)
		}
		gap := ""
		if op.On != "" && op.On[0] > ' ' && op.On[0] < 0x7f {
			gap = " "
		}
		return e.ok("等待%s%s，%d 天后回访", gap, op.On, op.Days)
	case "arrived":
		t := e.Tasks.Get(op.ID)
		if t == nil || t.State != Waiting {
			return e.no("这个任务不在等待")
		}
		e.say(op.Text, t.ID)
		e.start(t.ID)
		return e.ok("等待结束，可以继续")
	case "finish":
		return e.finish(op)
	case "set-state":
		p := e.Projects.Get(op.ID)
		if p == nil {
			return e.no("没有这个项目")
		}
		name := StateOf(p.Kind, op.State).Name
		if p.State == op.State {
			if !isWorking(p.State) {
				return e.no("「%s」已经%s了", p.Name, name)
			}
			e.say(op.Text, p.ID)
			e.project(p.ID, func(p *Project) { p.Seen = e.now })
			if op.State == Care {
				return e.ok("「%s」继续维护，%d 天后再问", p.Name, CareDays)
			}
			return e.ok("继续推进")
		}
		e.say(op.Text, p.ID)
		also := e.enter(p.ID, op.State, "")
		if !isWorking(op.State) {
			return e.ok("「%s」已%s%s", p.Name, name, also)
		}
		from := ""
		if IsEnded(p) {
			from = "已重新开始，"
		} else if IsPaused(p) {
			from = "已恢复，"
		}
		if op.State == Care {
			also += fmt.Sprintf("，%d 天后回访", CareDays)
		}
		return e.ok("「%s」%s进入「%s」%s", p.Name, from, name, also)
	case "keep":
		t := e.Tasks.Get(op.ID)
		if t == nil || !IsLive(t) {
			return e.no("这个任务已经结束")
		}
		e.task(t.ID, func(t *Task) { t.Seen = e.now })
		if t.When != nil && t.When.To < e.today {
			return e.ok("继续做，还没做完的话 %d 天后再问", AskAgain)
		}
		return e.ok("继续推进")
	case "reopen":
		return e.reopen(op)
	case "move-space":
		to, p, t := e.Spaces.Get(op.SpaceID), e.Projects.Get(op.ID), e.Tasks.Get(op.ID)
		if to == nil || e.spaceOf(op.ID) == to.ID || (p == nil && (t == nil || t.ProjectID != "")) {
			return e.no("不能移到这个空间")
		}
		// 不记在它名下，不然这句话也跟着去了那边，这里看不到，也撤不了
		e.say(op.Text, "")
		if p != nil {
			e.project(p.ID, func(p *Project) { p.SpaceID, p.AreaID = to.ID, "" })
			for _, x := range e.TasksOf(p.ID) {
				e.task(x.ID, func(t *Task) { t.SpaceID = to.ID })
			}
		} else {
			e.task(op.ID, func(t *Task) { t.SpaceID = to.ID })
		}
		return e.ok("已移到「%s」", to.Name)
	case "lead":
		p, t := e.Projects.Get(op.ID), e.Tasks.Get(op.ID)
		if p != nil {
			if t = e.next(p.ID); t == nil {
				return e.no("「%s」手上没有在做的任务，先说下一步", p.Name)
			}
		}
		if t == nil || !IsLive(t) {
			return e.no("这个任务已经结束")
		}
		e.say(op.Text, t.ID)
		if t.State != Open || IsPaused(e.projectOf(t)) {
			e.start(t.ID)
		}
		later := op.From > e.today
		e.task(t.ID, func(n *Task) {
			n.Seen, n.First = e.now, e.now
			// 从以后哪天起的，到那天再提前，现在还照原来的先后
			if later {
				n.First = dayStart(op.From)
			}
			if op.High && !later && t.Priority.Weight() < 1 {
				n.Priority, n.Picked = High, e.now
			}
		})
		if later {
			return e.ok("%s起先做「%s」", DayText(op.From, At(e.now)), t.Say)
		}
		return e.ok("接下来先做「%s」", t.Say)
	case "remember":
		text, mine := Trim(op.Text), e.MemoriesOf(op.SpaceID)
		switch {
		case e.Spaces.Get(op.SpaceID) == nil:
			return e.no("没有这个空间")
		case text == "":
			return e.no("没有要记的内容")
		case slices.ContainsFunc(mine, func(m *Memory) bool { return m.Text == text }):
			return e.no("已经记着了")
		case len(mine) >= MaxMemories:
			return e.no("记忆最多 %d 条，先删掉用不上的", MaxMemories)
		}
		id := e.newID()
		put(e, "memories", e.Memories, id, &Memory{ID: id, SpaceID: op.SpaceID, Text: text, At: e.now})
		return e.ok("已记住")
	case "edit-memory":
		m, text := e.Memories.Get(op.ID), Trim(op.Text)
		switch {
		case m == nil:
			return e.no("没有这条记忆")
		case text == "":
			return e.no("没有要记的内容")
		case slices.ContainsFunc(e.MemoriesOf(m.SpaceID), func(x *Memory) bool { return x.ID != m.ID && x.Text == text }):
			return e.no("已经记着了")
		}
		change(e, "memories", e.Memories, m.ID, func(m *Memory) { m.Text = text })
		return e.ok("记忆已更新")
	case "note-state":
		i := slices.IndexFunc(States[op.Kind], func(s StateInfo) bool { return s.ID == op.State })
		if i < 0 {
			return e.no("没有这个状态")
		}
		s, text := States[op.Kind][i], Trim(op.Text)
		if Len(text) > MaxNote {
			return e.no("最多 %d 个字", MaxNote)
		}
		key := string(op.Kind) + "." + string(op.State)
		e.Notes, e.noted = maps.Clone(e.Notes), true
		if text != "" && text != s.Means {
			e.Notes[key] = text
			return e.ok("「%s」的说明已保存", s.Name)
		}
		delete(e.Notes, key)
		return e.ok("「%s」已换回原来的说明", s.Name)
	case "forget":
		if e.Memories.Get(op.ID) == nil {
			return e.no("没有这条记忆")
		}
		put(e, "memories", e.Memories, op.ID, nil)
		return e.ok("已删除这条记忆")
	}
	return e.no("不认识的改动：%s", op.Do)
}

func (e *edit) areaIn(id, spaceID string) bool {
	a := e.Areas.Get(id)
	return a != nil && a.SpaceID == spaceID
}

func (e *edit) dropSpace(op Op) Result {
	from := e.Spaces.Get(op.ID)
	var into *Space
	merge := op.Do == "merge-space"
	if merge {
		into = e.Spaces.Get(op.Into)
	}
	if from == nil || from == into || (merge && into == nil) {
		return e.no("没有这个空间")
	}
	if e.Spaces.Len() < 2 {
		return e.no("至少留一个空间")
	}
	ps := len(filter(e.Projects.All(), func(p *Project) bool { return p.SpaceID == from.ID }))
	ts := len(filter(e.Tasks.All(), func(t *Task) bool { return t.SpaceID == from.ID && t.ProjectID == "" }))
	if merge {
		// 两边同名的领域并成一个
		twin := map[string]string{}
		var gone []string
		for _, a := range e.Areas.All() {
			if a.SpaceID != from.ID {
				continue
			}
			for _, b := range e.Areas.All() {
				if b.SpaceID == into.ID && b.Name == a.Name {
					twin[a.ID] = b.ID
					gone = append(gone, a.ID)
					break
				}
			}
		}
		for _, p := range e.Projects.All() {
			if to := twin[p.AreaID]; to != "" {
				e.project(p.ID, func(p *Project) { p.AreaID = to })
			}
		}
		for _, id := range gone {
			put(e, "areas", e.Areas, id, nil)
		}
	}
	for _, a := range e.Areas.All() {
		if a.SpaceID == from.ID {
			if merge {
				e.area(a.ID, func(a *Area) { a.SpaceID = into.ID })
			} else {
				put(e, "areas", e.Areas, a.ID, nil)
			}
		}
	}
	for _, p := range e.Projects.All() {
		if p.SpaceID == from.ID {
			if merge {
				e.project(p.ID, func(p *Project) { p.SpaceID = into.ID })
			} else {
				put(e, "projects", e.Projects, p.ID, nil)
			}
		}
	}
	for _, t := range e.Tasks.All() {
		if t.SpaceID == from.ID {
			if merge {
				e.task(t.ID, func(t *Task) { t.SpaceID = into.ID })
			} else {
				put(e, "tasks", e.Tasks, t.ID, nil)
			}
		}
	}
	for _, m := range e.Memories.All() {
		if m.SpaceID == from.ID {
			if merge {
				change(e, "memories", e.Memories, m.ID, func(m *Memory) { m.SpaceID = into.ID })
			} else {
				put(e, "memories", e.Memories, m.ID, nil)
			}
		}
	}
	if merge {
		e.space(into.ID, func(s *Space) {
			s.Background = strings.Join(filter([]string{s.Background, from.Background}, func(s string) bool { return s != "" }), "\n")
			s.Order = append(slices.Clone(s.Order), from.Order...)
		})
	}
	put(e, "spaces", e.Spaces, from.ID, nil)
	// 两边的先后接不上了，重新压
	e.Digests, e.digested = maps.Clone(e.Digests), true
	delete(e.Digests, from.ID)
	if merge {
		delete(e.Digests, into.ID)
	}
	if e.Active == from.ID {
		e.Active = e.Spaces.ids[0]
		if merge {
			e.Active = into.ID
		}
	}
	if merge {
		return e.ok("「%s」已合并到「%s」", from.Name, into.Name)
	}
	if ps+ts > 0 {
		return e.ok("已删除空间「%s」，连同 %s", from.Name, countLine(ps, ts))
	}
	return e.ok("已删除空间「%s」", from.Name)
}

func (e *edit) editProject(op Op, patch *Patch) Result {
	p := e.Projects.Get(op.ID)
	if p == nil {
		return e.no("没有这个项目")
	}
	if patch.AreaID != nil && *patch.AreaID != "" && !e.areaIn(*patch.AreaID, p.SpaceID) {
		return e.no("领域不在这个空间里")
	}
	var links []Link
	if patch.Links != nil {
		for _, l := range *patch.Links {
			url := WebURL(l.URL)
			if url == "" {
				return e.no("这不是网址，写成 github.com/… 这样")
			}
			if slices.ContainsFunc(links, func(x Link) bool { return x.URL == url }) {
				return e.no("已经有这个链接了")
			}
			links = append(links, Link{URL: url, Name: Trim(l.Name)})
		}
		if len(links) > MaxLinks {
			return e.no("链接最多 %d 个", MaxLinks)
		}
	}
	memo := ""
	if patch.Memo != nil {
		if memo = Trim(*patch.Memo); Len(memo) > MaxMemo {
			return e.no("说明最多 %d 个字", MaxMemo)
		}
	}
	e.say(op.Text, p.ID)
	e.project(p.ID, func(p *Project) {
		set(&p.Name, patch.Name)
		set(&p.Goal, patch.Goal)
		set(&p.Stop, patch.Stop)
		set(&p.AreaID, patch.AreaID)
		if patch.Links != nil {
			p.Links = links
		}
		if patch.Memo != nil {
			p.Memo = memo
		}
		if patch.Priority != nil {
			p.Priority, p.Ranked = *patch.Priority, e.now
		}
	})
	name := e.Projects.Get(p.ID).Name
	switch {
	case patch.Kind != nil && *patch.Kind != p.Kind:
		// 状态不变，换掉的只是提议什么
		e.withdraw(p.ID)
		e.project(p.ID, func(p *Project) { p.Kind = *patch.Kind })
		e.propose(p.ID, nil)
		return e.ok("「%s」的类型已改为「%s」", name, Kinds[*patch.Kind])
	case patch.Priority != nil && *patch.Priority != "":
		return e.ok("「%s」优先级已改为%s，没定优先级的任务跟着它", p.Name, Priorities[*patch.Priority])
	case patch.Priority != nil:
		return e.ok("「%s」已去掉优先级", p.Name)
	case patch.Links != nil && len(links) < len(p.Links):
		return e.ok("链接已删除")
	case patch.Links != nil:
		return e.ok("链接已保存")
	case patch.Memo != nil && memo != "":
		return e.ok("说明已保存")
	case patch.Memo != nil:
		return e.ok("说明已清空")
	}
	return e.ok("已更新「%s」", name)
}
func set[T any](to *T, v *T) {
	if v != nil {
		*to = *v
	}
}

func (e *edit) addTask(op Op) Result {
	p := e.Projects.Get(op.ProjectID)
	if op.ProjectID != "" && p == nil {
		return e.no("没有这个项目")
	}
	if p != nil && IsEnded(p) {
		return e.no("「%s」已结束，不能再加任务", p.Name)
	}
	if e.Spaces.Get(op.SpaceID) == nil || (p != nil && p.SpaceID != op.SpaceID) {
		return e.no("空间对不上")
	}
	later := e.GoesLater(op.ProjectID, *op.Draft, e.today)
	set(&later, op.Later)
	t := e.newTask(op.SpaceID, op.ProjectID, *op.Draft, Candidate)
	e.say(op.Text, t.ID)
	if op.Wait != nil {
		e.hold(t.ID, op.Wait.On, op.Wait.Days)
		if p != nil {
			e.propose(p.ID, nil)
		}
		return e.ok("已记下「%s」，接下来等%s，%d 天后回访", short(t.Say), op.Wait.On, op.Wait.Days)
	}
	if later {
		if IsPaused(p) {
			return e.ok("已加入候选任务，项目还暂停着")
		}
		return e.ok("已加入候选任务")
	}
	e.start(t.ID)
	if p != nil {
		return e.ok("%s", e.started(t.ID))
	}
	return e.ok("已记为独立任务")
}

func (e *edit) editTask(op Op, patch *Patch) Result {
	t := e.Tasks.Get(op.ID)
	if t == nil {
		return e.no("没有这个任务")
	}
	if !IsLive(t) {
		return e.no("这个任务已经结束")
	}
	e.say(op.Text, t.ID)
	e.task(t.ID, func(n *Task) {
		set(&n.Say, patch.Say)
		set(&n.Done, patch.Done)
		set(&n.Owner, patch.Owner)
		set(&n.Priority, patch.Priority)
		set(&n.When, patch.When)
		set(&n.Then, patch.Then)
		// 说法换了就是另一件事，不再等于提交了审核、发了第一版
		if patch.Say != nil && *patch.Say != "" && *patch.Say != t.Say {
			n.Awaits, n.Ships = "", false
		}
	})
	if patch.Priority != nil {
		level := *patch.Priority
		e.task(t.ID, func(n *Task) {
			// 没定和中一样重，互相换不用重新排
			if level.Weight() != t.Priority.Weight() {
				n.Picked = e.now
			}
			// 后说了不急，前面那句“先做它”就不算了
			if level == Low {
				n.First = ""
			}
		})
		if level == "" {
			return e.ok("已去掉优先级")
		}
		tell := "优先级已改为" + Priorities[level]
		if level.Weight() > 0 {
			if t.State == Candidate || t.State == Proposed {
				tell += "，还没开始"
			} else if top := first(e.Turn(t.SpaceID, e.today)); t.State == Open && top != nil && top.ID != t.ID {
				tell += "，排在「" + top.Say + "」后面"
			}
		}
		return e.ok("%s", tell)
	}
	if patch.Then != nil {
		if *patch.Then != "" {
			return e.ok("已记下，做完它就接着这件")
		}
		return e.ok("已去掉做完以后的事")
	}
	if patch.When != nil {
		if w := *patch.When; w != nil {
			return e.ok("日期已改为 %s", DayText(w.To, At(e.now)))
		}
		return e.ok("已去掉日期")
	}
	if n := e.Tasks.Get(t.ID); n.Awaits == "" && !n.Ships {
		if t.Awaits != "" {
			return e.ok("已更新任务，完成它不再等%s", Awaits[t.Awaits].On)
		}
		if t.Ships {
			return e.ok("已更新任务，完成它不再带着项目进到迭代")
		}
	}
	return e.ok("已更新任务")
}

func (e *edit) finish(op Op) Result {
	t := e.Tasks.Get(op.ID)
	if t == nil || !IsLive(t) {
		return e.no("这个任务已经结束")
	}
	e.say(op.Text, t.ID)
	p := e.projectOf(t)
	did := "已完成「" + short(t.Say) + "」"
	// 提交了审核不等于过了：自己这步做完，还要等结果
	if w, ok := Awaits[t.Awaits]; ok && !IsAwaiting(t) {
		e.hold(t.ID, w.On, w.Days)
		if p != nil {
			e.propose(p.ID, nil)
		}
		return e.ok("%s，接下来等%s，%d 天后回访", did, w.On, w.Days)
	}
	e.shut(t.ID, Done)
	if p != nil && t.Ships && p.State == Build {
		e.enter(p.ID, Iterate, t.ID)
		did += fmt.Sprintf("，%s 进入「%s」", p.Name, StateOf(p.Kind, Iterate).Name)
		if lead := e.next(p.ID); lead != nil {
			did += "，接着是「" + lead.Say + "」"
		}
		return e.ok("%s", did)
	}
	more := e.follow(t.ID)
	if p == nil {
		if more != "" {
			did += "，接着是「" + more + "」"
		}
		return e.ok("%s", did)
	}
	e.propose(p.ID, nil)
	var then *Task
	if !IsPaused(p) {
		then = e.next(p.ID)
	}
	if then != nil {
		did += "，接着是「" + then.Say + "」"
	}
	if more != "" && (then == nil || then.Say != more) {
		did += "，「" + more + "」放进了候选"
	}
	return e.ok("%s", did)
}

func (e *edit) reopen(op Op) Result {
	t := e.Tasks.Get(op.ID)
	if t == nil || IsLive(t) {
		return e.no("任务没有结束")
	}
	on := e.projectOf(t)
	if on != nil && IsEnded(on) {
		return e.no("「%s」已结束", on.Name)
	}
	e.unfollow(t.ID)
	e.say(op.Text, t.ID)
	e.task(t.ID, func(t *Task) { t.State, t.ClosedAt = Candidate, "" })
	// 点错了发第一版那件的完成，项目也跟着退回去
	if on != nil && len(on.Visits) > 1 && t.State == Done && t.Ships {
		was, last := on.Visits[len(on.Visits)-2], on.Visits[len(on.Visits)-1]
		if last.At == t.ClosedAt && last.State == on.State {
			e.withdraw(on.ID)
			e.project(on.ID, func(p *Project) { p.State, p.Since, p.Visits = was.State, was.At, on.Visits[:len(on.Visits)-1] })
			if op.To != "candidate" {
				e.start(t.ID)
			}
			return e.ok("任务已恢复，「%s」退回「%s」", on.Name, StateOf(on.Kind, was.State).Name)
		}
	}
	// 点错了完成的，接着做；放弃过的，手上有别的事就先放进候选。项目暂停着，就不替你开始
	later := on != nil && (IsPaused(on) || (t.State != Done && e.next(on.ID) != nil))
	if op.To != "" {
		later = op.To == "candidate"
	}
	if later {
		return e.ok("已恢复到候选任务")
	}
	e.start(t.ID)
	if on != nil {
		return e.ok("任务已恢复，%s", e.started(t.ID))
	}
	return e.ok("任务已恢复")
}

// Ask 是对话里问 AI 的一句。先记下原话，答不答得上来都不会丢；没改东西，所以不算一步。
func Ask(wb *Bench, spaceID, text, now, about string) (*Bench, string) {
	n := *wb
	n.Seq++
	e := &Entry{ID: fmt.Sprintf("x%d", n.Seq), At: now, Text: text, SpaceID: spaceID, About: about}
	n.Entries = append(slices.Clone(wb.Entries), e)
	return &n, e.ID
}

func (wb *Bench) entry(id string) *Entry {
	for _, e := range slices.Backward(wb.Entries) {
		if e.ID == id {
			return e
		}
	}
	return nil
}

// Entry 找一句原话。
func (wb *Bench) Entry(id string) *Entry { return wb.entry(id) }

func (wb *Bench) setEntry(id string, by func(e *Entry)) *Bench {
	n := *wb
	n.Entries = slices.Clone(wb.Entries)
	for i, e := range n.Entries {
		if e.ID == id {
			x := *e
			by(&x)
			n.Entries[i] = &x
		}
	}
	return &n
}

// TellOn：这句话让工作台做了一件不算改动的事，只写明做了什么。
func TellOn(wb *Bench, id, tell string) *Bench {
	return wb.setEntry(id, func(e *Entry) { e.Tell = tell })
}

// Answer 记下 AI 的回答。cut 是没答完的原因。
func Answered(wb *Bench, id, reply, cut string) *Bench {
	return wb.setEntry(id, func(e *Entry) { e.Reply, e.Cut = reply, cut })
}

// Condense 换上新的摘要；nil 是去掉，回到原文。
func Condense(wb *Bench, spaceID string, d *Digest) *Bench {
	n := *wb
	n.Digests = maps.Clone(wb.Digests)
	if d != nil {
		n.Digests[spaceID] = *d
	} else {
		delete(n.Digests, spaceID)
	}
	return &n
}

// ApplyFor 是因为一句话做的几处改动，算一步，一起撤销。有一处做不成就都不做。
func ApplyFor(wb *Bench, entryID string, ops []Op, now, summary string) Result {
	fresh := *wb
	fresh.Changes = nil
	cur := &fresh
	var tells []string
	on := ""
	for _, op := range ops {
		// 这句话已经记过了，不用再记一遍
		if op.Do == "note" {
			x := cur.Name(op.On)
			if op.On != "" && x == "" {
				return Result{wb, "没有这个对象", true}
			}
			on = cmp.Or(on, op.On)
			if x != "" {
				tells = append(tells, "已记到「"+x+"」")
			} else {
				tells = append(tells, "已记录")
			}
			continue
		}
		r := Apply(cur, op, now)
		if r.Refused {
			return Result{wb, r.Tell, true}
		}
		about := ""
		if op.ID != "" && (cur.Projects.Get(op.ID) != nil || cur.Tasks.Get(op.ID) != nil) {
			about = op.ID
		} else {
			for _, b := range last(r.Bench.Changes).Before {
				if (b.Table == "projects" || b.Table == "tasks") && b.Was == nil {
					about = b.ID
					break
				}
			}
		}
		on = cmp.Or(on, about)
		tells = append(tells, r.Tell)
		cur = r.Bench
	}
	same := last(wb.Changes)
	if same != nil && !slices.Contains(same.Entries, entryID) {
		same = nil
	}
	c := &Change{At: now, Before: []Before{}, Entries: []string{entryID}}
	did := cmp.Or(summary, strings.Join(tells, "；"))
	kept := wb.Changes
	if same != nil {
		c.Before = slices.Clone(same.Before)
		c.Tell, c.Notes, c.Active, c.Digests = same.Tell, same.Notes, same.Active, same.Digests
		kept = wb.Changes[:len(wb.Changes)-1]
	}
	c.Tell = joinLines(c.Tell, did)
	for _, x := range cur.Changes {
		for _, b := range x.Before {
			if !slices.ContainsFunc(c.Before, func(y Before) bool { return y.Table == b.Table && y.ID == b.ID }) {
				c.Before = append(c.Before, b)
			}
		}
		if c.Notes == nil {
			c.Notes = x.Notes
		}
		if c.Digests == nil {
			c.Digests = x.Digests
		}
		c.Active = cmp.Or(c.Active, x.Active)
	}
	next := *cur
	next.Changes = keepLast(append(slices.Clone(kept), c))
	was := wb.entry(entryID)
	if was == nil {
		was = &Entry{}
	}
	at := next.spaceOf(on)
	// 这句话把它移到了别的空间：话留在说的地方，不跟过去
	stay := was.SpaceID != "" && at != "" && at != was.SpaceID
	home := cmp.Or(at, was.SpaceID)
	if stay {
		home = was.SpaceID
	}
	// 把说话的这个空间删了、并走了：话跟到接下来看的那个，不然看不到也撤不了
	if home != "" && next.Spaces.Get(home) == nil {
		home = next.Active
	}
	return Result{Bench: next.setEntry(entryID, func(e *Entry) {
		if e.Undone {
			e.Tell = ""
		}
		e.Tell, e.SpaceID, e.Undone = joinLines(e.Tell, did), home, false
		if stay {
			e.On = ""
		} else {
			e.On = cmp.Or(e.On, on)
		}
	}), Tell: did}
}
func joinLines(all ...string) string {
	return strings.Join(filter(all, func(s string) bool { return s != "" }), "\n")
}

// whatWas 说撤的是什么：只留第一句，去掉“已”。“已撤销：任务已完成”会读成任务完成了。引号里的名字不动
func whatWas(tell string) string {
	var out []rune
	r, cut := []rune(tell), false
	for i := 0; i < len(r); i++ {
		if r[i] == '「' {
			if n := slices.Index(r[i:], '」'); n > 0 {
				out = append(out, r[i:i+n+1]...)
				i += n
				continue
			}
		}
		if r[i] == '，' || r[i] == '。' {
			break
		}
		if r[i] == '已' && !cut {
			cut = true
			continue
		}
		out = append(out, r[i])
	}
	return string(out)
}

// undo 退回上一步。结构回到原样，说过的话留着，只标成已撤销
func undo(wb *Bench) Result {
	c := last(wb.Changes)
	if c == nil {
		return Result{wb, "没有可以撤销的改动", true}
	}
	n := *wb
	n.Spaces, n.Areas, n.Projects, n.Tasks, n.Memories = wb.Spaces.clone(), wb.Areas.clone(), wb.Projects.clone(), wb.Tasks.clone(), wb.Memories.clone()
	n.Changes = wb.Changes[:len(wb.Changes)-1]
	for _, b := range c.Before {
		switch b.Table {
		case "spaces":
			back(n.Spaces, b)
		case "areas":
			back(n.Areas, b)
		case "projects":
			back(n.Projects, b)
		case "tasks":
			back(n.Tasks, b)
		case "memories":
			back(n.Memories, b)
		}
	}
	if c.Active != "" && n.Spaces.Get(c.Active) != nil {
		n.Active = c.Active
	}
	if c.Digests != nil {
		n.Digests = *c.Digests
	}
	if c.Notes != nil {
		n.Notes = *c.Notes
	}
	// 说话的那个空间回来了，话也回去
	revived := ""
	if c.Active != "" && wb.Spaces.Get(c.Active) == nil && n.Spaces.Get(c.Active) != nil {
		revived = c.Active
	}
	n.Entries = slices.Clone(wb.Entries)
	for i, e := range n.Entries {
		if !slices.Contains(c.Entries, e.ID) {
			continue
		}
		x := *e
		if revived != "" && x.SpaceID != "" {
			x.SpaceID = revived
		}
		// 一句话分几次改的，只撤了后一次，前面的还算数
		left := filter(n.Changes, func(c *Change) bool { return slices.Contains(c.Entries, e.ID) })
		if len(left) > 0 {
			var tells []string
			for _, c := range left {
				tells = append(tells, c.Tell)
			}
			x.Tell = cmp.Or(joinLines(tells...), x.Tell)
		} else {
			x.Undone = true
		}
		n.Entries[i] = &x
	}
	if n.Spaces.Get(n.Active) == nil {
		n.Active = ""
		if all := n.SpaceList(); len(all) > 0 {
			n.Active = all[0].ID
		}
	}
	if c.Tell == "" {
		return Result{Bench: &n, Tell: "已撤销"}
	}
	var was []string
	for s := range strings.SplitSeq(c.Tell, "\n") {
		was = append(was, whatWas(s))
	}
	return Result{Bench: &n, Tell: "已撤销：" + strings.Join(was, "；")}
}
func back[T any](t *Table[T], b Before) {
	row, _ := b.Was.(*T)
	t.put(b.ID, row)
}
