package domain

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

func (e *edit) sameSpace(name string, but *Space) bool {
	return slices.ContainsFunc(e.Spaces.All(), func(s *Space) bool { return s != but && s.Name == name })
}
func (e *edit) sameArea(spaceID, name string, but *Area) bool {
	return slices.ContainsFunc(e.Areas.All(), func(a *Area) bool { return a != but && a.SpaceID == spaceID && a.Name == name })
}
func (e *edit) areaIn(id, spaceID string) bool {
	a := e.Areas.Get(id)
	return a != nil && a.SpaceID == spaceID
}

func (e *edit) newSpace(op Op) Result {
	if e.sameSpace(op.Name, nil) {
		return e.no("已经有同名的空间")
	}
	id, pos := e.newID(), 0
	for _, s := range e.Spaces.All() {
		pos = max(pos, s.Pos+1)
	}
	put(e, e.Spaces, id, &Space{ID: id, Name: op.Name, Pos: pos, Order: []string{}})
	e.Active = id
	e.say(op.Text, "")
	return e.ok("已新建空间「%s」", op.Name)
}

func (e *edit) renameSpace(op Op) Result {
	s := e.Spaces.Get(op.ID)
	if s == nil {
		return e.no("没有这个空间")
	}
	if e.sameSpace(op.Name, s) {
		return e.no("已经有同名的空间")
	}
	e.space(s.ID, func(s *Space) { s.Name = op.Name })
	return e.ok("空间已改名为「%s」", op.Name)
}

func (e *edit) setBackground(op Op) Result {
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
}

func (e *edit) spaceUp(op Op) Result {
	all := e.SpaceList()
	i := slices.IndexFunc(all, func(s *Space) bool { return s.ID == op.ID })
	if i < 1 {
		return e.no("已经在最前面")
	}
	a, b := all[i-1], all[i]
	e.space(a.ID, func(s *Space) { s.Pos = b.Pos })
	e.space(b.ID, func(s *Space) { s.Pos = a.Pos })
	return e.ok("「%s」已前移", b.Name)
}

// dropSpace 删掉一个空间，或者并到另一个里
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
			put(e, e.Areas, id, nil)
		}
	}
	empty(e, e.Areas, from.ID, into, func(a *Area) *string { return &a.SpaceID })
	empty(e, e.Projects, from.ID, into, func(p *Project) *string { return &p.SpaceID })
	empty(e, e.Tasks, from.ID, into, func(t *Task) *string { return &t.SpaceID })
	empty(e, e.Memories, from.ID, into, func(m *Memory) *string { return &m.SpaceID })
	if merge {
		e.space(into.ID, func(s *Space) {
			s.Background = strings.Join(filter([]string{s.Background, from.Background}, func(s string) bool { return s != "" }), "\n")
			s.Order = append(slices.Clone(s.Order), from.Order...)
		})
	}
	put(e, e.Spaces, from.ID, nil)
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

// empty 把一个空间在这张表里的都挪到 into，没有 into 就删掉
func empty[T any](e *edit, t *Table[T], from string, into *Space, space func(*T) *string) {
	for _, id := range slices.Clone(t.ids) {
		switch {
		case *space(t.Get(id)) != from:
		case into == nil:
			put(e, t, id, nil)
		default:
			change(e, t, id, func(row *T) { *space(row) = into.ID })
		}
	}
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

func (e *edit) newArea(op Op) Result {
	if e.Spaces.Get(op.SpaceID) == nil {
		return e.no("没有这个空间")
	}
	if e.sameArea(op.SpaceID, op.Name, nil) {
		return e.no("已经有同名的领域")
	}
	id := e.newID()
	put(e, e.Areas, id, &Area{ID: id, SpaceID: op.SpaceID, Name: op.Name})
	if p := e.Projects.Get(op.ProjectID); p != nil && p.SpaceID == op.SpaceID {
		e.project(p.ID, func(p *Project) { p.AreaID = id })
	}
	return e.ok("已新建领域「%s」", op.Name)
}

func (e *edit) renameArea(op Op) Result {
	a := e.Areas.Get(op.ID)
	if a == nil {
		return e.no("没有这个领域")
	}
	if e.sameArea(a.SpaceID, op.Name, a) {
		return e.no("已经有同名的领域")
	}
	e.area(a.ID, func(a *Area) { a.Name = op.Name })
	return e.ok("领域已改名为「%s」", op.Name)
}

func (e *edit) dropArea(op Op) Result {
	a := e.Areas.Get(op.ID)
	if a == nil {
		return e.no("没有这个领域")
	}
	for _, p := range e.Projects.All() {
		if p.AreaID == a.ID {
			e.project(p.ID, func(p *Project) { p.AreaID = "" })
		}
	}
	put(e, e.Areas, a.ID, nil)
	return e.ok("已解散领域「%s」，项目仍保留", a.Name)
}

func (e *edit) remember(op Op) Result {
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
	put(e, e.Memories, id, &Memory{ID: id, SpaceID: op.SpaceID, Text: text, At: e.now})
	return e.ok("已记住")
}

func (e *edit) editMemory(op Op) Result {
	m, text := e.Memories.Get(op.ID), Trim(op.Text)
	switch {
	case m == nil:
		return e.no("没有这条记忆")
	case text == "":
		return e.no("没有要记的内容")
	case slices.ContainsFunc(e.MemoriesOf(m.SpaceID), func(x *Memory) bool { return x.ID != m.ID && x.Text == text }):
		return e.no("已经记着了")
	}
	change(e, e.Memories, m.ID, func(m *Memory) { m.Text = text })
	return e.ok("记忆已更新")
}

func (e *edit) forget(op Op) Result {
	if e.Memories.Get(op.ID) == nil {
		return e.no("没有这条记忆")
	}
	put(e, e.Memories, op.ID, nil)
	return e.ok("已删除这条记忆")
}
