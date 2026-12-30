package domain

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
)

func (e *edit) newProject(op Op) Result {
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
	put(e, e.Projects, p.ID, p)
	e.say(op.Text, p.ID)
	if op.First != nil {
		e.newTask(p.SpaceID, p.ID, *op.First, Open)
	} else {
		e.propose(p.ID, nil)
	}
	return e.ok("已新建项目「%s」", p.Name)
}

func (e *edit) editProject(op Op) Result {
	patch := op.patch()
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

func (e *edit) setState(op Op) Result {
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
}

// deleteProject 删掉项目和它的全部任务，不留记录
func (e *edit) deleteProject(op Op) Result {
	p := e.Projects.Get(op.ID)
	if p == nil {
		return e.no("没有这个项目")
	}
	tasks := e.TasksOf(p.ID)
	for _, t := range tasks {
		put(e, e.Tasks, t.ID, nil)
	}
	put(e, e.Projects, p.ID, nil)
	if len(tasks) > 0 {
		return e.ok("已删除项目「%s」，连同 %d 个任务", p.Name, len(tasks))
	}
	return e.ok("已删除项目「%s」", p.Name)
}

// moveSpace 把项目连同它的任务，或者一个独立任务，移到另一个空间
func (e *edit) moveSpace(op Op) Result {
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
}

func (e *edit) noteState(op Op) Result {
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
}
