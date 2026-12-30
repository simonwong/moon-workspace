package session

import (
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"moon-workspace/internal/assistant"
	"moon-workspace/internal/domain"
	"moon-workspace/internal/workbench"
)

// Notice 是工作台说的一句：刚做了什么，或者为什么没做成。
type Notice struct {
	Tell string
	// Refused 是没做成的，没有可撤销的
	Refused, Undo bool
	// AsTask：只记了一笔的，可以改成任务
	AsTask *domain.Op
	// Lead：标了高，前面还有别的，可以直接说先做它
	Lead string
	// Spoken 是在对话里说的，就在对话里回，页面上不再提示
	Spoken bool
}

// Land 是换了页以后滚到哪。N 每次加一，同样的高度也算新的一次。
type Land struct {
	N int
	Y float32
}

// Session 是开着的一份工作台。
type Session struct {
	root  *Root
	w     *World
	keep  *keeper
	place *Place
	ai    *assistant.Assistant

	Bench *ui.Signal[*domain.Bench]
	// Now 每分钟走一次，回到窗口时也走一次
	Now   *ui.Signal[time.Time]
	stack *ui.Signal[[]Route]
	// Seeking 是搜索框开着，Query 是搜着什么。写了字，页面就换成结果
	Seeking *ui.Signal[bool]
	Query   *ui.Signal[string]
	Chat    *ui.Signal[bool]
	// Back 是对话面板里看着“今天的安排”，不是对话；Sheet 是看着上下文
	Back, Sheet *ui.Signal[bool]
	Last        *ui.Signal[*Notice]
	// asked 是这次打开以后问过的最后一句
	asked *ui.Signal[string]
	// news 是哪个空间里有还没看到的回答
	news    *ui.Signal[string]
	Trouble *ui.Signal[*Trouble]
	// Leaving 是要退出，可是还有改动没存上
	Leaving *ui.Signal[bool]
	Sync    *ui.Signal[*workbench.Sync]
	Land    *ui.Signal[Land]
	// Pulse 加一，点阵就呼吸一次
	Pulse *ui.Signal[int]
	// Focus 加一，焦点就到对话的输入框
	Focus  *ui.Signal[int]
	drafts *ui.Signal[map[string]string]
	// told 加一，说明 ai 变了
	told *ui.Signal[int]

	planner *planner
	// Y 说现在滚到多高，由界面给
	Y func() float32
	// under 是搜索结果底下那页滚到多高；heights 是侧边栏里的各页上次滚到多高
	under   float32
	heights map[string]float32
	writers map[int]func() bool
	writer  int
	// looking 是正在和 iCloud 对；gone 是已经换了一份数据
	looking, gone bool
	stops         []func()
}

func newSession(r *Root, k *keeper) *Session {
	w, p := r.World, r.place
	wb := *k.saved
	wb.Plans = keptPlans(w.Plans)
	s := &Session{
		root: r, w: w, keep: k, place: p,
		Bench: ui.NewSignal(&wb), Now: ui.NewSignal(w.now()), stack: ui.NewSignalFunc(p.Stack, nil),
		Seeking: ui.NewSignal(false), Query: ui.NewSignal(""), Chat: ui.NewSignal(p.Chat), Back: ui.NewSignal(false), Sheet: ui.NewSignal(false),
		Last: ui.NewSignal[*Notice](nil), asked: ui.NewSignal(""), news: ui.NewSignal(""),
		Trouble: ui.NewSignal[*Trouble](nil), Leaving: ui.NewSignal(false), Sync: ui.NewSignal[*workbench.Sync](nil),
		Land: ui.NewSignal(Land{}), Pulse: ui.NewSignal(0), Focus: ui.NewSignal(0), drafts: ui.NewSignalFunc(p.Drafts, nil), told: ui.NewSignal(0),
		Y: func() float32 { return 0 }, heights: map[string]float32{}, writers: map[int]func() bool{},
	}
	k.saved, k.want = &wb, &wb
	k.report = func(t *Trouble) {
		if s.gone {
			return
		}
		s.Trouble.Set(t)
		if t == nil {
			s.Leaving.Set(false)
		}
		// 没存上的，退出时要拦一下。别处改过的再等也存不上，不拦
		r.unsaved(t != nil && !t.Stale)
	}
	s.planner = newPlanner(s)
	s.ai = assistant.New(assistant.Host{
		Bench: s.Bench.Peek,
		Commit: func(wb *domain.Bench) {
			// AI 刚改了一处，页面上那条“撤销”说的已经不是最后一步了
			if len(wb.Changes) != len(s.Bench.Peek().Changes) || len(wb.Changes) > 0 && wb.Changes[len(wb.Changes)-1] != s.Bench.Peek().Changes[len(wb.Changes)-1] {
				s.Last.Set(nil)
			}
			s.show(wb)
		},
		Settled: s.settled,
		Saved: func() {
			done := make(chan struct{})
			w.post(func() { k.settled(func(error) { close(done) }) })
			<-done
		},
		Changed: func() { s.told.Update(func(n int) int { return n + 1 }) },
		Post:    w.post,
		Now:     w.now,
	}, w.Keys, w.Data)
	return s
}

// Mount 在界面里调一次，跟着状态变的事都从这里起头。
func (s *Session) Mount() {
	s.every(time.Minute, func() { s.Now.Set(s.w.now()) })
	s.every(time.Minute, s.LookSync)
	s.LookSync()
	ui.Watch(s.planner.due, func(due, _ string) {
		if due != "" {
			s.planner.arrange(false)
		}
	})
	// 不接 AI 了，它以前定的收不收也不再算
	ui.Watch(func() bool { return s.AI().Link == assistant.Off }, func(off, _ bool) {
		wb := s.Bench.Peek()
		if !off || len(wb.Plans) == 0 {
			return
		}
		s.keepPlans(nil)
		next := *wb
		next.Plans = nil
		s.show(&next)
	})
	// 一发消息就让系统问要不要允许通知，这时人还在窗口前；问过的，系统不会再问
	ui.Watch(func() bool { return s.AI().Busy() }, func(busy, _ bool) {
		if busy && s.w.Allow != nil {
			s.w.Allow()
		}
	})
	ui.Watch(func() bool { return s.AI().Waiting() }, func(on, was bool) {
		if s.w.Badge != nil && on != was {
			s.w.Badge(on)
		}
	})
	ui.OnCleanup(s.leave)
}

// leave 放手，由新的那份来接。
func (s *Session) leave() {
	s.gone = true
	s.ai.Leave()
	for _, stop := range s.stops {
		stop()
	}
	s.stops = nil
}

func (s *Session) every(d time.Duration, fn func()) {
	stop := func() {}
	var next func()
	next = func() {
		stop = s.w.after(d, func() {
			if !s.gone {
				fn()
				next()
			}
		})
	}
	next()
	s.stops = append(s.stops, func() { stop() })
}

// returned 是人回到了窗口。
func (s *Session) returned() {
	s.Now.Set(s.w.now())
	s.LookSync()
	s.ai.Look()
}

// AI 是对话里的 AI 眼下的样子。读它的地方会跟着变。
func (s *Session) AI() *assistant.Assistant {
	s.told.Get()
	return s.ai
}

// Test 说明是测试版。
func (s *Session) Test() bool { return s.w.Test }

// World 是窗口外面的事。
func (s *Session) World() *World { return s.w }

// Name 是怎么称呼你：填了用填的，没填用账户名。
func (s *Session) Name() string {
	if name := s.Called(); name != "" {
		return name
	}
	return s.Account()
}

// Account 是这台 Mac 的账户名，没填称呼时用它。
func (s *Session) Account() string { return s.root.account }

// Called 是你自己填的称呼，没填是空的。
func (s *Session) Called() string { return s.root.name.Get() }

// Call 改称呼，马上换上。没存上就换回来，done 说原因。
func (s *Session) Call(name string, done func(error)) {
	r := s.root
	was := r.name.Peek()
	r.name.Set(name)
	away(r.World, func() error { return r.World.Data.SetName(name) }, func(err error) {
		if err != nil && r.name.Peek() == name {
			r.name.Set(was)
		}
		done(err)
	})
}

// Restored 是刚恢复过哪份备份。
func (s *Session) Restored() *Restored { return s.place.Restored }

func finished(wb *domain.Bench) (n int) {
	for _, t := range wb.Tasks.All() {
		if t.State == domain.Done {
			n++
		}
	}
	return n
}

// show 换上新的工作台，存下去。多做完一件，点阵就呼吸一次。
func (s *Session) show(wb *domain.Bench) {
	if finished(wb) > finished(s.Bench.Peek()) {
		s.Beat()
	}
	s.Bench.Set(wb)
	s.keep.save(wb)
}

// Beat 让点阵呼吸一次。
func (s *Session) Beat() { s.Pulse.Update(func(n int) int { return n + 1 }) }

// Retry 再存一次。
func (s *Session) Retry() { s.keep.push() }

// Reload 重新读一遍数据。
func (s *Session) Reload() {
	s.root.Still.Set(true)
	s.root.Start(false)
}

// still 说正在换数据，什么都先不收。
func (s *Session) still() bool { return s.root.Still.Peek() }

// Quit 是看过说明，仍要退出。
func (s *Session) Quit() {
	if s.w.Leave != nil {
		s.w.Leave()
	}
}

// settled 是答完了、没答完、或者要点头。
func (s *Session) settled(l assistant.Live) {
	if s.gone {
		return
	}
	s.asked.Set(l.ID)
	if !s.Chat.Peek() || s.Space().ID != l.SpaceID {
		s.news.Set(l.SpaceID)
	}
	// 外面的 AI 改的，它在那边已经说过了
	if e := s.Bench.Peek().Entry(l.ID); e != nil && e.By != "" {
		return
	}
	// 窗口收着的时候，用系统通知说一声；等确认的，窗口开着但人不在也说
	asking := l.Talk.State == assistant.Asking
	if s.w.Tell == nil || !s.w.hidden() && !(asking && !s.w.active()) {
		return
	}
	switch l.Talk.State {
	case assistant.Asking:
		s.w.Tell(strconv.Itoa(len(l.Talk.Changes))+" 处改动等你确认", strings.Join(l.Talk.Changes, "\n"))
	case assistant.Failed:
		s.w.Tell("没有答完", l.Talk.Why)
	default:
		title, body := "答完了", l.Talk.Text
		if body == "" {
			title = "改好了"
			if e := s.Bench.Peek().Entry(l.ID); e != nil && !e.Undone {
				body = e.Tell
			}
		}
		if body != "" {
			r := []rune(body)
			s.w.Tell(title, string(r[:min(80, len(r))]))
		}
	}
}

// Watch 登记一个输入框，换数据以前会问它有没有写了一半的字。返回的函数用来取消。
func (s *Session) Watch(half func() bool) (off func()) {
	s.writer++
	id := s.writer
	s.writers[id] = half
	return func() { delete(s.writers, id) }
}

// Writing 说有没有写了一半的字，换了数据就没了。
func (s *Session) Writing() bool {
	for _, half := range s.writers {
		if half() {
			return true
		}
	}
	return false
}
