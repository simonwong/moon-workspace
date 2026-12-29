package session

import (
	"slices"
	"strings"

	"moon-workspace/internal/domain"
)

// 在哪页：换页、返回、换空间、搜索。

func (s *Session) exists(r Route) bool {
	switch wb := s.Bench.Get(); {
	case r.ID == "":
		return true
	case r.Page == Project:
		return wb.Projects.Get(r.ID) != nil
	default:
		return wb.Tasks.Get(r.ID) != nil
	}
}

// 撤销可能让正在看的项目或任务消失，退到还在的那一页
func (s *Session) here() (kept []Route) {
	for _, r := range s.stack.Get() {
		if s.exists(r) {
			kept = append(kept, r)
		}
	}
	return kept
}

// Route 是正看着的那页。
func (s *Session) Route() Route {
	if kept := s.here(); len(kept) > 0 {
		return kept[len(kept)-1]
	}
	return Route{Page: Home}
}

// Spot 是侧边栏跟着的那页：正在看的，或者打开眼前这个项目、任务的。从首页打开的就没有。
func (s *Session) Spot() Page {
	kept := s.here()
	for _, k := range slices.Backward(kept) {
		if k.Page.IsSpot() {
			return k.Page
		}
	}
	return ""
}

// Project 是正看着的项目，Task 是正看着的任务，没在看就是 nil。
func (s *Session) Project() *domain.Project {
	if r := s.Route(); r.Page == Project {
		return s.Bench.Get().Projects.Get(r.ID)
	}
	return nil
}
func (s *Session) Task() *domain.Task {
	if r := s.Route(); r.Page == Task {
		return s.Bench.Get().Tasks.Get(r.ID)
	}
	return nil
}

// Space 是眼前这页属于哪个空间。
func (s *Session) Space() *domain.Space {
	wb := s.Bench.Get()
	id := wb.Active
	if p := s.Project(); p != nil {
		id = p.SpaceID
	} else if t := s.Task(); t != nil {
		id = t.SpaceID
	}
	if space := wb.Spaces.Get(id); space != nil {
		return space
	}
	return wb.SpaceList()[0]
}

// Searching 是页面已经换成了搜索结果。
func (s *Session) Searching() bool { return strings.TrimSpace(s.Query.Get()) != "" }

// CanBack 说顶栏有没有返回。
func (s *Session) CanBack() bool {
	r := s.Route()
	return r.Page != Home && !r.Page.IsSpot() || s.Searching()
}

func (s *Session) land(y float32) { s.Land.Update(func(l Land) Land { return Land{l.N + 1, y} }) }

func (s *Session) enter(id string) {
	if wb := s.Bench.Peek(); id != wb.Active {
		s.show(wb.Enter(id))
	}
}

func (s *Session) setStack(to []Route) {
	s.stack.Set(to)
	s.place.Stack = to
}

// remember 记下侧边栏里的这页滚到多高，再进来还在那里。离开以前调。
func (s *Session) remember() {
	if r := s.Route(); r.Page.IsSpot() {
		y := s.Y()
		if s.Searching() {
			y = s.under
		}
		s.heights[s.Space().ID+" "+string(r.Page)] = y
	}
}

// turnTo 换页。对话里的回应跟着对话走，换页不清。
func (s *Session) turnTo(to []Route, left *Left) {
	if len(to) == 0 {
		to = []Route{{Page: Home}}
	}
	s.setStack(to)
	if n := s.Last.Peek(); n != nil && !n.Spoken {
		s.Last.Set(nil)
	}
	s.under = 0
	query, y := "", float32(0)
	if left != nil {
		query, s.under, y = left.Query, left.Under, left.Y
	} else if next := to[len(to)-1]; next.Page.IsSpot() {
		y = s.heights[s.Bench.Peek().Active+" "+string(next.Page)]
	}
	s.Query.Set(query)
	s.Seeking.Set(query != "")
	s.land(y)
}

// Go 到一页去。
func (s *Session) Go(r Route) {
	s.remember()
	s.goTo(r)
}

func (s *Session) goTo(r Route) {
	wb := s.Bench.Peek()
	home := ""
	if p := wb.Projects.Get(r.ID); p != nil {
		home = p.SpaceID
	} else if t := wb.Tasks.Get(r.ID); t != nil {
		home = t.SpaceID
	}
	switch {
	case r.Page == Home:
		s.turnTo([]Route{r}, nil)
	case r.Page.IsSpot():
		// 侧边栏里的几页是并排的，在它们之间换，返回都是首页
		s.turnTo([]Route{{Page: Home}, r}, nil)
	default:
		left := &Left{Y: s.Y(), Space: wb.Active}
		if s.Searching() {
			left.Query, left.Under = s.Query.Peek(), s.under
		}
		var to []Route
		for i, past := 0, s.here(); i < len(past); i++ {
			x := past[i]
			if i == len(past)-1 {
				x.Left = left
			}
			if !x.same(r) {
				to = append(to, x)
			}
		}
		s.turnTo(append(to, r), nil)
	}
	// 从别的空间搜到的，打开就换到它的空间；返回时再换回来
	if home != "" {
		s.enter(home)
	}
}

// Open 打开一个项目或任务。
func (s *Session) Open(page Page, id string) { s.Go(Route{Page: page, ID: id}) }

// Visit 换到另一个空间。page 是留在哪页，空的就是首页。
func (s *Session) Visit(id string, page Page) {
	if s.Bench.Peek().Spaces.Get(id) == nil {
		return
	}
	if page == "" {
		page = Home
	}
	s.remember()
	s.enter(id)
	s.goTo(Route{Page: page})
}

// Flip 是点月亮：首页和全部任务之间来回。
func (s *Session) Flip() {
	s.Beat()
	if s.Route().Page == Home {
		s.Go(Route{Page: Tasks})
	} else {
		s.Go(Route{Page: Home})
	}
}

// Unseek 收起搜索，底下那页还在原来的地方。
func (s *Session) Unseek() {
	if s.Searching() {
		s.land(s.under)
	}
	s.Query.Set("")
	s.Seeking.Set(false)
}

// Seek 是搜索框里的字变了。
func (s *Session) Seek(q string) {
	on := strings.TrimSpace(q) != ""
	if was := s.Searching(); on && !was {
		s.under = s.Y()
		s.land(0)
	} else if was && !on {
		s.land(s.under)
	}
	s.Query.Set(q)
}

// GoBack 返回。
func (s *Session) GoBack() {
	if s.Searching() {
		s.Unseek()
		return
	}
	id, kept := s.Route().ID, s.here()
	if len(kept) > 0 {
		kept = kept[:len(kept)-1]
	}
	var left *Left
	if len(kept) > 0 {
		left = kept[len(kept)-1].Left
	}
	s.remember()
	s.turnTo(kept, left)
	if id != "" && left != nil && s.Bench.Peek().Spaces.Get(left.Space) != nil {
		s.enter(left.Space)
	}
}
