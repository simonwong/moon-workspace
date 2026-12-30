package session

import (
	"slices"
	"strings"

	"moon-workspace/internal/assistant"
	"moon-workspace/internal/domain"
)

// 做事：点的、说的、菜单和快捷键来的，都从这里改工作台。

func (s *Session) stamp() string { return domain.Stamp(s.w.now()) }

func (s *Session) runOn(from *domain.Bench, op domain.Op, asTask *domain.Op, spoken bool) string {
	r := domain.Apply(from, op, s.stamp())
	if r.Refused {
		if !spoken {
			s.Last.Set(&Notice{Tell: r.Tell, Refused: true})
		}
		return r.Tell
	}
	n := &Notice{Tell: r.Tell, Undo: op.Do != "undo", AsTask: asTask, Spoken: spoken}
	if op.Do == "edit-task" && op.Patch != nil && op.Patch.Priority != nil && *op.Patch.Priority == domain.High {
		if t := r.Bench.Tasks.Get(op.ID); t != nil && t.State == domain.Open {
			if all := r.Bench.Turn(t.SpaceID, domain.ToDay(s.w.now())); len(all) == 0 || all[0].ID != t.ID {
				n.Lead = t.ID
			}
		}
	}
	task := s.Task()
	s.Last.Set(n)
	s.show(r.Bench)
	s.ai.Stray()
	if task == nil || op.Do == "undo" || op.ID != task.ID {
		return ""
	}
	// 眼前的任务结束了，回到它的项目
	if t := r.Bench.Tasks.Get(task.ID); t != nil && (t.State == domain.Done || t.State == domain.GivenUp || t.State == domain.Declined) {
		kept := slices.DeleteFunc(slices.Clone(s.stack.Peek()), func(x Route) bool { return x.ID == t.ID })
		if t.ProjectID != "" && !slices.ContainsFunc(kept, func(x Route) bool { return x.ID == t.ProjectID }) {
			kept = append(kept, Route{Page: Project, ID: t.ProjectID})
		}
		s.setStack(kept)
		y := float32(0)
		if len(kept) > 0 && kept[len(kept)-1].Left != nil {
			y = kept[len(kept)-1].Left.Y
		}
		s.land(y)
	}
	return ""
}

// Run 做一处改动。做不成就返回原因，页面底下也会说。
func (s *Session) Run(op domain.Op) string { return s.runOn(s.Bench.Peek(), op, nil, false) }

// Keep 是看上下文时做的事，回应也留在那里。
func (s *Session) Keep(op domain.Op) string { return s.runOn(s.Bench.Peek(), op, nil, true) }

// Undo 撤销上一步。对话收着时，结果写在页面上，不然撤销了也看不出来。
func (s *Session) Undo() {
	n := s.Last.Peek()
	s.runOn(s.Bench.Peek(), domain.Op{Do: "undo"}, nil, s.Chat.Peek() && n != nil && n.Spoken)
}

// UndoSaid 撤销对话里刚说的那句做的事。
func (s *Session) UndoSaid() { s.runOn(s.Bench.Peek(), domain.Op{Do: "undo"}, nil, true) }

func (s *Session) spoken() bool { n := s.Last.Peek(); return n != nil && n.Spoken }

// LeadWith 是“先做这件”。
func (s *Session) LeadWith(id string) {
	s.runOn(s.Bench.Peek(), domain.Op{Do: "lead", ID: id}, nil, s.spoken())
}

// AsTask 把刚记下的一笔改成任务。
func (s *Session) AsTask(op domain.Op) {
	s.runOn(domain.Apply(s.Bench.Peek(), domain.Op{Do: "undo"}, s.stamp()).Bench, op, nil, s.spoken())
}

// Done 收回页面上的那句。换成了新的就不动。
func (s *Session) Done(n *Notice) {
	if s.Last.Peek() == n {
		s.Last.Set(nil)
	}
}

// Say 是在对话里说一句。没听懂就返回怎么说才行。
func (s *Session) Say(text string) string {
	wb, route := s.Bench.Peek(), s.Route()
	heard := domain.Listen(wb, text, s.w.now(), route.ID)
	leave := s.Seeking.Peek() || route.Page == Ended
	// 新建空间本机就听得懂，其余的接了 AI 就交给它
	if s.ai.Link == assistant.On && heard.Op.Do != "space" {
		space := s.Space().ID
		next, id := domain.Ask(wb, space, strings.TrimSpace(text), s.stamp(), route.ID)
		s.show(next)
		s.Last.Set(nil)
		s.asked.Set(id)
		s.ai.Start(id, space, route.ID)
		if leave {
			s.Go(Route{Page: Home})
		}
		return ""
	}
	if why := s.runOn(wb, heard.Op, heard.AsTask, true); why != "" {
		return why
	}
	if heard.Op.Do == "space" || leave {
		s.Go(Route{Page: Home})
	}
	return ""
}

// TakeDown 把没答上的那句照本机的固定说法处理。“明天”从说的那天算，“它”是说的时候看着的那个。
func (s *Session) TakeDown(e *domain.Entry) {
	wb := s.Bench.Peek()
	op := domain.Listen(wb, e.Text, domain.At(e.At), e.About).Op
	op.Text = ""
	r := domain.ApplyFor(wb, e.ID, []domain.Op{op}, s.stamp(), "")
	if r.Refused {
		s.Last.Set(&Notice{Tell: r.Tell, Refused: true, Spoken: true})
		return
	}
	s.ai.Forget()
	s.Last.Set(nil)
	s.asked.Set(e.ID)
	s.show(domain.Answered(r.Bench, e.ID, e.Reply, ""))
}

// Again 重答一句。
func (s *Session) Again(e *domain.Entry) {
	s.asked.Set(e.ID)
	s.Last.Set(nil)
	s.ai.Start(e.ID, s.Space().ID, e.About)
}

// Restate 去掉摘要，回到原文。
func (s *Session) Restate() { s.show(domain.Condense(s.Bench.Peek(), s.Space().ID, nil)) }

// Speak 说某个项目的下一步，就先到它那页，说的才算它的。
func (s *Session) Speak(projectID string) {
	if p := s.Project(); projectID != "" && (p == nil || p.ID != projectID) {
		s.Open(Project, projectID)
	}
	s.Command("chat")
}

// Command 是菜单栏和快捷键走的同一条路。
func (s *Session) Command(name string) {
	if s.still() || s.gone {
		return
	}
	switch name {
	case "unsaved":
		// 先再存一次，存上了就走
		s.keep.settled(func(err error) {
			if err == nil {
				s.Quit()
			} else {
				s.Leaving.Set(true)
			}
		})
	case "undo":
		s.Undo()
	case "chat":
		s.OpenChat(true)
		s.Focus.Update(func(n int) int { return n + 1 })
	case "pomo":
		s.openPomo()
	case "rang":
		s.answerPomo()
	case "search":
		s.OpenChat(false)
		s.Seeking.Set(true)
	default:
		s.OpenChat(false)
		s.Go(Route{Page: Page(name)})
	}
}

// Escape 一层一层往外退。放下笔由界面自己做，返回 false 是没有可退的了。
func (s *Session) Escape(writing func() bool) bool {
	switch {
	case s.Sheet.Peek():
		s.CloseSheet()
	case s.Chat.Peek():
		s.OpenChat(false)
	case s.Searching():
		s.Unseek()
	case writing():
	case s.Route().Page != Home:
		s.GoBack()
	default:
		return false
	}
	return true
}
