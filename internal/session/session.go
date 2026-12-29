package session

import (
	"regexp"
	"slices"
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

// Name 是怎么称呼你。
func (s *Session) Name() string { return s.root.name }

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
func (s *Session) Reload() { s.root.Start(false) }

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

// ———— 在哪页 ————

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
	for i := len(kept) - 1; i >= 0; i-- {
		if kept[i].Page.IsSpot() {
			return kept[i].Page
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

// ———— 做事 ————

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

// ———— 对话面板 ————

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
	if mood == "dream" {
		s.Back.Set(true)
	}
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

// Mood 是眼睛该是什么样子。
func (s *Session) Mood() string {
	ai := s.AI()
	live, news := ai.Live, s.news.Get()
	switch {
	case ai.Waiting():
		return "ask"
	case ai.Acting:
		return "work"
	case ai.Busy() && live.Talk.Text != "":
		return "write"
	case ai.Busy():
		return "think"
	case news != "" && live != nil && live.Talk.State == assistant.Failed:
		return "failed"
	case news != "":
		return "news"
	case s.Dreaming():
		return "dream"
	case ai.Link == assistant.Off:
		return "off"
	}
	return "rest"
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

// Offer 是最后一句底下能做的事。
type Offer struct {
	// Entry 是最后那句
	Entry *domain.Entry
	// Why 是没答完的原因
	Why string
	// Retry 重试，Take 直接记下，Fix 去设置，Undo 撤销这句做的事
	Retry, Take, Fix, Undo bool
	// Notice 是刚说的那句的回应，见 NoticeActions
	Notice *Notice
}

var settingsWhy = regexp.MustCompile("密钥|型号")

// Offer 说最后一句底下该放哪几个按钮。
func (s *Session) Offer() Offer {
	wb, ai, last := s.Bench.Get(), s.AI(), s.Last.Get()
	thread := wb.ThreadOf(s.Space().ID)
	if len(thread) == 0 {
		return Offer{}
	}
	latest := thread[len(thread)-1]
	var talk *assistant.Talk
	if ai.Live != nil && ai.Live.ID == latest.ID {
		talk = &ai.Live.Talk
	}
	undo := latest.Tell != "" && len(wb.Changes) > 0 && slices.Contains(wb.Changes[len(wb.Changes)-1].Entries, latest.ID)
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
			Fix: cut && settingsWhy.MatchString(why),
		}
	case last != nil && last.Spoken && (last.Undo || last.AsTask != nil):
		return Offer{Entry: latest, Notice: last}
	case latest.ID == s.asked.Get() && talk == nil:
		return Offer{Entry: latest, Undo: undo}
	}
	return Offer{Entry: latest}
}

// ———— 写了一半的字 ————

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
