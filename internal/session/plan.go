package session

import (
	"encoding/json"
	"log"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"moon-workspace/internal/assistant"
	"moon-workspace/internal/domain"
)

const (
	// calm：手停下这么久，才在眼前换先后，免得正要点的那件忽然挪走
	calm = 2 * time.Second
	// glance 是等手停下时，多久看一次
	glance = 200 * time.Millisecond
)

// planner 让每个空间每天第一次看首页时，AI 排一次先后，顺带定太久没动静的收不收。
// 改了空间的背景、手上多了事、在对话里说重新排，再排一次。排好自己换上，排好之前先照本机的规则。
type planner struct {
	s *Session
	// state 是正在排哪个空间，和排好了、等手停下来的那份
	state *ui.Signal[planning]
	// failed 是各空间上一次为什么没排成
	failed *ui.Signal[map[string]string]
	// tried 是已经试过的，没排成的不自己再试
	tried map[string]bool
	moved time.Time
}

type planning struct {
	busy, space string
	ready       *domain.Plan
}

func newPlanner(s *Session) *planner {
	return &planner{s: s, state: ui.NewSignal(planning{}), failed: ui.NewSignalFunc(map[string]string{}, nil), tried: map[string]bool{}}
}

// Planner 是一个空间的安排眼下的样子。
type Planner struct {
	// Can 是能不能排：接了 AI，而且有先后可排
	Can bool
	// Running 不管哪个空间，Busy 只说这个空间
	Running, Busy bool
	Plan          *domain.Plan
	Failed        string
}

// Planner 说眼前这个空间的安排。
func (s *Session) Planner() Planner {
	space, now := s.Space(), s.Now.Get()
	wb, st := s.Bench.Get(), s.planner.state.Get()
	return Planner{
		Can: s.planner.can(), Running: st.busy != "" || st.ready != nil,
		Busy:   st.busy == space.ID || st.ready != nil && st.space == space.ID,
		Plan:   wb.PlanOf(space.ID, domain.ToDay(now)),
		Failed: s.planner.failed.Get()[space.ID],
	}
}

// 只有一件能做，就没有先后可排，除非要定它收不收
func (p *planner) can() bool {
	s, now := p.s, p.s.Now.Get()
	if s.AI().Link != assistant.On {
		return false
	}
	wb := s.Bench.Get()
	doable := wb.Turn(s.Space().ID, domain.ToDay(now))
	return len(doable) > 1 || slices.ContainsFunc(doable, func(t *domain.Task) bool { return wb.IsStale(t, now) })
}

func (p *planner) turn() (key, more, again string) {
	space, today := p.s.Space(), domain.ToDay(p.s.Now.Get())
	wb := p.s.Bench.Get()
	var ids []string
	for _, t := range wb.Unseen(space.ID, today) {
		ids = append(ids, t.ID)
	}
	slices.Sort(ids)
	more = strings.Join(ids, ",")
	if kept := wb.Plans[space.ID]; kept != nil {
		again = kept.Again
	}
	return strings.Join([]string{space.ID, today, again, more, space.Background}, " "), more, again
}

// due 是该排一次了，返回照什么排的。不用排是空的。
func (p *planner) due() string {
	s := p.s
	if s.Route().Page != Home || s.Seeking.Get() || !p.can() || p.state.Get().busy != "" {
		return ""
	}
	space := s.Space()
	key, more, again := p.turn()
	plan := s.Bench.Get().PlanOf(space.ID, domain.ToDay(s.Now.Get()))
	// 对话还没说完，可能还要加，等说完一起排
	if plan != nil && (plan.Background == space.Background && more == "" && again == "" || s.AI().Busy() || s.AI().Waiting()) {
		return ""
	}
	if p.tried[key] {
		return ""
	}
	return key
}

func (p *planner) arrange(fresh bool) {
	s := p.s
	id := s.Space().ID
	key, _, _ := p.turn()
	p.tried[key] = true
	p.state.Set(planning{busy: id})
	p.fail(id, "")
	s.ai.Arrange(id, fresh, func(plan *domain.Plan, why string) {
		if s.gone {
			return
		}
		p.fail(id, why)
		if plan == nil {
			p.state.Set(planning{})
			return
		}
		p.state.Set(planning{space: id, ready: plan})
		p.swap()
	})
}

func (p *planner) fail(id, why string) {
	all := map[string]string{}
	for k, v := range p.failed.Peek() {
		all[k] = v
	}
	delete(all, id)
	if why != "" {
		all[id] = why
	}
	p.failed.Set(all)
}

// swap 等手停下来再换上排好的
func (p *planner) swap() {
	s, st := p.s, p.state.Peek()
	if st.ready == nil || s.gone {
		return
	}
	looking := s.Route().Page == Home && !s.Seeking.Peek() && !s.Chat.Peek() && s.Space().ID == st.space
	if looking && !s.w.hidden() && s.w.now().Sub(p.moved) <= calm {
		s.w.after(glance, p.swap)
		return
	}
	p.state.Set(planning{})
	wb := s.Bench.Peek()
	// 等到了第二天，或者空间没了，就不要了
	if st.ready.Day == domain.ToDay(s.w.now()) && wb.Spaces.Get(st.space) != nil {
		wb = wb.WithPlan(st.space, st.ready)
		s.keepPlans(wb.Plans)
		s.show(wb)
	}
}

// Arrange 是用户要重新排。
func (s *Session) Arrange() { s.planner.arrange(true) }

// Moved 是手刚动过。
func (s *Session) Moved() { s.planner.moved = s.w.now() }

// 今天的安排只记在这台 Mac。丢了也不要紧，再排一次。
func keptPlans(path string) map[string]*domain.Plan {
	all := map[string]*domain.Plan{}
	if path == "" {
		return all
	}
	if b, err := os.ReadFile(path); err != nil || json.Unmarshal(b, &all) != nil {
		return map[string]*domain.Plan{}
	}
	return all
}

func (s *Session) keepPlans(all map[string]*domain.Plan) {
	if s.w.Plans == "" {
		return
	}
	b, err := json.Marshal(all)
	if err == nil {
		err = os.WriteFile(s.w.Plans, b, 0o600)
	}
	if err != nil {
		log.Printf("今天的安排没有记下：%v", err)
	}
}
