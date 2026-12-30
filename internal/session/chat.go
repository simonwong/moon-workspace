package session

import (
	"errors"
	"slices"

	"moon-workspace/internal/assistant"
	"moon-workspace/internal/domain"
	"moon-workspace/internal/gemini"
)

// 对话面板：开关、草稿、小猫的样子、一句底下的按钮。

// OpenChat 开、关对话面板。
func (s *Session) OpenChat(on bool) {
	from := s.news.Peek()
	// 等着的事在另一个空间，就到那边去
	if s.ai.Waiting() {
		from = s.ai.Live.SpaceID
	}
	mood := s.Mood()
	s.Chat.Set(on)
	s.place.Chat = on
	s.Back.Set(false)
	if !on {
		s.Sheet.Set(false)
		return
	}
	s.news.Set("")
	if from != "" && from != s.Space().ID {
		s.Visit(from, Home)
	}
	// 它闭着眼在忙，点开就看它在忙什么
	if mood == MoodDream {
		s.Back.Set(true)
	}
}

// Outside 答外面的 AI 经 MCP 问的一句，见 assistant.Outside。改了的，还要等 Kept。
func (s *Session) Outside(from assistant.Caller, tool, args string) (body string, ok bool, err error) {
	if t := s.Trouble.Peek(); t != nil && tool == "change" {
		return "", true, errors.New(unkept(t) + "。这次没有改")
	}
	return s.ai.Outside(from, tool, args)
}

// Kept 等刚改的存进磁盘，再告诉 done。没存上时 err 说给外面的 AI 听。
func (s *Session) Kept(done func(err error)) {
	s.keep.settled(func(err error) {
		t := s.Trouble.Peek()
		switch {
		case err == nil:
		case t != nil && t.Stale:
			err = errors.New(unkept(t) + "。这次改的不算数")
		default:
			err = errors.New("改了，但还没存进磁盘，应用会接着存。不要再改一遍，请用户看一眼应用")
		}
		done(err)
	})
}

func unkept(t *Trouble) string {
	if t.Stale {
		return "数据在别处改过了，请用户先在应用里点“重新载入”"
	}
	return "应用里有改动还没存上，请用户先看一眼应用"
}

// ShowSheet 看上下文。
func (s *Session) ShowSheet() {
	s.Last.Set(nil)
	s.Sheet.Set(true)
}

// CloseSheet 从上下文回到对话。
func (s *Session) CloseSheet() {
	s.Last.Set(nil)
	s.Sheet.Set(false)
}

// Draft 是这个空间没发出去的话。
func (s *Session) Draft(spaceID string) string { return s.drafts.Get()[spaceID] }

// SetDraft 记下没发出去的话。
func (s *Session) SetDraft(spaceID, text string) {
	if text == "" {
		delete(s.place.Drafts, spaceID)
	} else {
		s.place.Drafts[spaceID] = text
	}
	s.drafts.Set(s.place.Drafts)
}

// Dreaming 是没人问，自己在忙：排今天的先后，整理对话。
func (s *Session) Dreaming() bool {
	st := s.planner.state.Get()
	return st.busy != "" || st.ready != nil || s.AI().Squeezing != ""
}

// Mood 是右下角的小猫该是什么样子。
type Mood string

const (
	MoodRest  Mood = "rest"
	MoodThink Mood = "think"
	MoodWrite Mood = "write"
	MoodWork  Mood = "work"
	// MoodAsk 在等你点头
	MoodAsk Mood = "ask"
	// MoodNews、MoodFailed 是答完了、没答上，你还没看
	MoodNews   Mood = "news"
	MoodFailed Mood = "failed"
	// MoodDream 是没人问，自己在整理
	MoodDream Mood = "dream"
	MoodOff   Mood = "off"
)

// Mood 说眼下是哪种。
func (s *Session) Mood() Mood {
	ai := s.AI()
	live, news := ai.Live, s.news.Get()
	switch {
	case ai.Waiting():
		return MoodAsk
	case ai.Acting:
		return MoodWork
	case ai.Busy() && live.Talk.Text != "":
		return MoodWrite
	case ai.Busy():
		return MoodThink
	case news != "" && live != nil && live.Talk.State == assistant.Failed:
		return MoodFailed
	case news != "":
		return MoodNews
	case s.Dreaming():
		return MoodDream
	case ai.Link == assistant.Off:
		return MoodOff
	}
	return MoodRest
}

// Away 是 AI 正忙着另一个空间的事。一次只答一句，在这里先别说，免得把那边的打断。
func (s *Session) Away() *domain.Space {
	ai := s.AI()
	if (ai.Busy() || ai.Waiting()) && ai.Live.SpaceID != s.Space().ID {
		return s.Bench.Get().Spaces.Get(ai.Live.SpaceID)
	}
	return nil
}

// Placeholder 是对话输入框里的提示。
func (s *Session) Placeholder() string {
	if p := s.Project(); p != nil {
		return "说说 " + p.Name + " 的进展"
	}
	switch {
	case s.Task() != nil:
		return "说说这个任务的进展"
	case s.AI().Link == assistant.On:
		return "问先做什么，或者说说进展"
	}
	return "说说进展，或者刚想到的事"
}

// Offer 是一句底下能做的事。
type Offer struct {
	// Entry 是哪句
	Entry *domain.Entry
	// Why 是没答完的原因
	Why string
	// Retry 重试，Take 直接记下，Fix 去设置，Undo 撤销这句做的事
	Retry, Take, Fix, Undo bool
	// Notice 是刚说的那句的回应，见 NoticeActions
	Notice *Notice
}

// Offers 说哪几句底下该放按钮：你最后说的那句，和它后面外面的 AI 改的。
func (s *Session) Offers() (out []Offer) {
	thread := s.Bench.Get().ThreadOf(s.Space().ID)
	for i, e := range slices.Backward(thread) {
		if e.By == "" {
			return append(out, s.offer(e))
		}
		if i == len(thread)-1 {
			out = append(out, Offer{Entry: e, Undo: s.undoes(e) && e.ID == s.asked.Get()})
		}
	}
	return out
}

// undoes 说撤销上一步，撤的是不是它改的
func (s *Session) undoes(e *domain.Entry) bool {
	all := s.Bench.Get().Changes
	return e.Tell != "" && len(all) > 0 && slices.Contains(all[len(all)-1].Entries, e.ID)
}

func (s *Session) offer(latest *domain.Entry) Offer {
	ai, last := s.AI(), s.Last.Get()
	var talk *assistant.Talk
	if ai.Live != nil && ai.Live.ID == latest.ID {
		talk = &ai.Live.Talk
	}
	undo := s.undoes(latest)
	// 没答上或没答完，都可以重来。已经改了的不会再改一遍，也还能撤销
	why, cut := latest.Cut, latest.Cut != ""
	if talk != nil {
		why, cut = talk.Why, talk.State == assistant.Failed
	}
	switch {
	case !latest.Undone && (cut || talk == nil && latest.Tell == "" && latest.Reply == ""):
		return Offer{
			Entry: latest, Why: why, Undo: undo,
			Retry: ai.Link == assistant.On && !ai.Busy(),
			Take:  latest.Tell == "",
			// 再试也一样，得先换密钥或型号
			Fix: cut && gemini.NeedsSettings(why),
		}
	case last != nil && last.Spoken && (last.Undo || last.AsTask != nil):
		return Offer{Entry: latest, Notice: last}
	case latest.ID == s.asked.Get() && talk == nil:
		return Offer{Entry: latest, Undo: undo}
	}
	return Offer{Entry: latest}
}
