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
func put[T any](e *edit, t *Table[T], id string, row *T) {
	if !slices.ContainsFunc(e.before, func(b Before) bool { return b.Table == t.name && b.ID == id }) {
		b := Before{Table: t.name, ID: id}
		if was := t.Get(id); was != nil {
			b.Was = was
		}
		e.before = append(e.before, b)
	}
	t.put(id, row)
}
func change[T any](e *edit, t *Table[T], id string, by func(*T)) {
	row := *t.Get(id)
	by(&row)
	put(e, t, id, &row)
}
func (e *edit) task(id string, by func(t *Task))       { change(e, e.Tasks, id, by) }
func (e *edit) project(id string, by func(p *Project)) { change(e, e.Projects, id, by) }
func (e *edit) space(id string, by func(s *Space))     { change(e, e.Spaces, id, by) }
func (e *edit) area(id string, by func(a *Area))       { change(e, e.Areas, id, by) }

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
	put(e, e.Tasks, t.ID, t)
	return t
}
func named(say, name string) string { return strings.ReplaceAll(say, "{name}", name) }

// set 有给才换
func set[T any](to *T, v *T) {
	if v != nil {
		*to = *v
	}
}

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
			put(e, e.Tasks, x.ID, nil)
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

// Apply 是所有改动都经过的地方。做不成就原样退回，并说明原因。
func Apply(wb *Bench, op Op, now string) Result {
	if op.Do == "undo" {
		return undo(wb)
	}
	e := &edit{Bench: wb.fork(), was: wb, now: now, today: DayOf(now)}
	return e.do(op)
}

func (e *edit) do(op Op) Result {
	switch op.Do {
	case "space":
		return e.newSpace(op)
	case "rename-space":
		return e.renameSpace(op)
	case "set-background":
		return e.setBackground(op)
	case "space-up":
		return e.spaceUp(op)
	case "merge-space", "remove-space":
		return e.dropSpace(op)
	case "area":
		return e.newArea(op)
	case "rename-area":
		return e.renameArea(op)
	case "drop-area":
		return e.dropArea(op)
	case "project":
		return e.newProject(op)
	case "edit-project":
		return e.editProject(op)
	case "task":
		return e.addTask(op)
	case "edit-task":
		return e.editTask(op)
	case "assign":
		return e.assign(op)
	case "note":
		return e.note(op)
	case "accept":
		return e.accept(op)
	case "decline":
		return e.decline(op)
	case "defer":
		return e.deferTask(op)
	case "drop-task":
		return e.dropTask(op)
	case "delete-task":
		return e.deleteTask(op)
	case "delete-project":
		return e.deleteProject(op)
	case "wait":
		return e.wait(op)
	case "arrived":
		return e.arrived(op)
	case "finish":
		return e.finish(op)
	case "set-state":
		return e.setState(op)
	case "keep":
		return e.keep(op)
	case "reopen":
		return e.reopen(op)
	case "move-space":
		return e.moveSpace(op)
	case "lead":
		return e.lead(op)
	case "remember":
		return e.remember(op)
	case "edit-memory":
		return e.editMemory(op)
	case "note-state":
		return e.noteState(op)
	case "forget":
		return e.forget(op)
	}
	return e.no("不认识的改动：%s", op.Do)
}

func (e *edit) note(op Op) Result {
	if op.On != "" && e.Projects.Get(op.On) == nil && e.Tasks.Get(op.On) == nil {
		return e.no("没有这个对象")
	}
	e.say(op.Text, op.On)
	if op.Hint != "" {
		return e.ok("已记录。%s", op.Hint)
	}
	return e.ok("已记录")
}

// Ask 是对话里问 AI 的一句。先记下原话，答不答得上来都不会丢；没改东西，所以不算一步。
func Ask(wb *Bench, spaceID, text, now, about string) (*Bench, string) {
	n := *wb
	n.Seq++
	e := &Entry{ID: fmt.Sprintf("x%d", n.Seq), At: now, Text: text, SpaceID: spaceID, About: about}
	n.Entries = append(slices.Clone(wb.Entries), e)
	return &n, e.ID
}

// Knock 是外面的 AI 来改东西，先记一笔，改了什么由 ApplyFor 写上。by 是它叫什么。
func Knock(wb *Bench, spaceID, by, text, now string) (*Bench, string) {
	n, id := Ask(wb, spaceID, text, now, "")
	return n.setEntry(id, func(e *Entry) { e.By = by }), id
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
	was := wb.entry(entryID)
	if was == nil {
		was = &Entry{}
	}
	var tells []string
	on := ""
	for _, op := range ops {
		// 这句话已经记过了，不用再记一遍。外面的 AI 写的进展是另外的话，照样记
		if op.Do == "note" && was.By == "" {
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
		c.Before, c.Entries = slices.Clone(same.Before), slices.Clone(same.Entries)
		c.Tell, c.Notes, c.Active, c.Digests = same.Tell, same.Notes, same.Active, same.Digests
		kept = wb.Changes[:len(wb.Changes)-1]
	}
	c.Tell = joinLines(c.Tell, did)
	for _, x := range cur.Changes {
		if was.By != "" {
			c.Entries = append(c.Entries, x.Entries...)
		}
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
	out := &next
	// 顺带记下的话只归到项目和任务名下，不进对话
	if was.By != "" {
		for _, e := range cur.Entries[len(wb.Entries):] {
			out = out.setEntry(e.ID, func(e *Entry) { e.Tell, e.SpaceID, e.By = "", "", was.By })
		}
	}
	return Result{Bench: out.setEntry(entryID, func(e *Entry) {
		if e.Undone {
			e.Tell = ""
		}
		e.Tell, e.SpaceID, e.Undone = joinLines(e.Tell, did), home, false
		if stay || e.By != "" {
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
	n := wb.fork()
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
	// 正看着的空间跟着没了，或者原来那个回来了，才换过去看。人已经在别处的不动
	if c.Active != "" && n.Spaces.Get(c.Active) != nil && (n.Spaces.Get(wb.Active) == nil || wb.Spaces.Get(c.Active) == nil) {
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
		return Result{Bench: n, Tell: "已撤销"}
	}
	var was []string
	for s := range strings.SplitSeq(c.Tell, "\n") {
		was = append(was, whatWas(s))
	}
	return Result{Bench: n, Tell: "已撤销：" + strings.Join(was, "；")}
}
func back[T any](t *Table[T], b Before) {
	row, _ := b.Was.(*T)
	t.put(b.ID, row)
}
