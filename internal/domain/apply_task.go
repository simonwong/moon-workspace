package domain

import (
	"fmt"
)

// live 找一个还没结束的任务，没有就是 nil
func (e *edit) live(id string) *Task {
	if t := e.Tasks.Get(id); t != nil && IsLive(t) {
		return t
	}
	return nil
}
func (e *edit) over() Result { return e.no("这个任务已经结束") }

// short：回应里提到刚结束的那件：它从眼前消失了，要叫得出名字，又不能长到把“接着是”挤没
func short(say string) string { return Clip(say, 24) }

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

func (e *edit) editTask(op Op) Result {
	patch := op.patch()
	t := e.Tasks.Get(op.ID)
	if t == nil {
		return e.no("没有这个任务")
	}
	if !IsLive(t) {
		return e.over()
	}
	e.say(op.Text, t.ID)
	e.task(t.ID, func(n *Task) {
		set(&n.Say, patch.Say)
		set(&n.Done, patch.Done)
		set(&n.Owner, patch.Owner)
		set(&n.Priority, patch.Priority)
		set(&n.When, patch.When)
		set(&n.Then, patch.Then)
		set(&n.First, patch.First)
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

func (e *edit) assign(op Op) Result {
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
}

func (e *edit) accept(op Op) Result {
	t := e.Tasks.Get(op.ID)
	if t == nil || (t.State != Proposed && t.State != Candidate) {
		return e.no("这个任务已经不能采纳")
	}
	e.start(t.ID)
	return e.ok("%s", e.started(t.ID))
}

func (e *edit) decline(op Op) Result {
	t := e.Tasks.Get(op.ID)
	if t == nil || t.State != Proposed {
		return e.no("这条提议已经失效")
	}
	e.withdraw(t.ProjectID)
	if t.Pooled {
		return e.ok("已放回候选任务")
	}
	return e.ok("已跳过这条提议")
}

func (e *edit) deferTask(op Op) Result {
	t := e.Tasks.Get(op.ID)
	if t == nil || !IsLive(t) || t.State == Candidate {
		return e.no("这个任务已经在候选里")
	}
	e.say(op.Text, t.ID)
	e.task(t.ID, func(t *Task) { t.State, t.First, t.Pooled, t.Wait = Candidate, "", false, nil })
	return e.ok("已放回候选任务")
}

func (e *edit) dropTask(op Op) Result {
	t := e.live(op.ID)
	if t == nil {
		return e.over()
	}
	e.say(op.Text, t.ID)
	e.shut(t.ID, GivenUp)
	// 放弃的就是一条提议，别马上又提一条
	if t.ProjectID != "" && t.State != Candidate && t.State != Proposed {
		e.propose(t.ProjectID, nil)
	}
	return e.ok("已放弃「%s」", short(t.Say))
}

// deleteTask 删掉一件，不留记录。手上那件没了，和放弃一样接着提议
func (e *edit) deleteTask(op Op) Result {
	t := e.Tasks.Get(op.ID)
	if t == nil {
		return e.no("没有这个任务")
	}
	put(e, e.Tasks, t.ID, nil)
	if t.ProjectID != "" && (t.State == Open || t.State == Waiting) {
		e.propose(t.ProjectID, nil)
	}
	return e.ok("已删除「%s」", short(t.Say))
}

func (e *edit) wait(op Op) Result {
	t := e.live(op.ID)
	if t == nil {
		return e.over()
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
}

func (e *edit) arrived(op Op) Result {
	t := e.Tasks.Get(op.ID)
	if t == nil || t.State != Waiting {
		return e.no("这个任务不在等待")
	}
	e.say(op.Text, t.ID)
	e.start(t.ID)
	return e.ok("等待结束，可以继续")
}

func (e *edit) keep(op Op) Result {
	t := e.live(op.ID)
	if t == nil {
		return e.over()
	}
	e.task(t.ID, func(t *Task) { t.Seen = e.now })
	if t.When != nil && t.When.To < e.today {
		return e.ok("继续做，还没做完的话 %d 天后再问", AskAgain)
	}
	return e.ok("继续推进")
}

// lead 先做这件，或者这个项目手上的那件
func (e *edit) lead(op Op) Result {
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
}

func (e *edit) finish(op Op) Result {
	t := e.live(op.ID)
	if t == nil {
		return e.over()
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
