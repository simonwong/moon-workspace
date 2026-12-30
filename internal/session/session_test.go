package session

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"moon-workspace/internal/assistant"
	"moon-workspace/internal/domain"
	"moon-workspace/internal/gemini"
	"moon-workspace/internal/workbench"
)

var noon = time.Date(2026, 12, 29, 12, 0, 0, 0, time.Local)

// brain 是假的 Gemini：每次都答 say。
type brain struct {
	sync.Mutex
	say   string
	on    bool
	asked int
}

func (b *brain) Connected() (bool, error)        { return b.on, nil }
func (b *brain) Shared() bool                    { return false }
func (b *brain) Connect(string) error            { b.on = true; return nil }
func (b *brain) Disconnect() error               { b.on = false; return nil }
func (b *brain) Models() ([]gemini.Model, error) { return nil, nil }
func (b *brain) Talk(_ context.Context, _ string, _ []byte, each func([]byte)) error {
	b.Lock()
	defer b.Unlock()
	b.asked++
	each([]byte(`{"candidates":[{"content":{"role":"model","parts":[{"text":` + domain.Encode(b.say) + `}]},"finishReason":"STOP"}]}`))
	return nil
}

// drawer 是真的库，存不存得上、iCloud 说什么可以换。
type drawer struct {
	*workbench.Service
	sync.Mutex
	broken   error
	conflict bool
	sync     []workbench.Sync
	saves    int
}

func (d *drawer) Save(rev int64, put []workbench.Row, del []workbench.Key) (workbench.Saved, error) {
	d.Lock()
	defer d.Unlock()
	d.saves++
	if d.broken != nil {
		return workbench.Saved{}, d.broken
	}
	if d.conflict {
		return workbench.Saved{Conflict: true}, nil
	}
	return d.Service.Save(rev, put, del)
}
func (d *drawer) SetName(name string) error {
	d.Lock()
	defer d.Unlock()
	if d.broken != nil {
		return d.broken
	}
	return d.Service.SetName(name)
}
func (d *drawer) set(f func(*drawer)) { d.Lock(); defer d.Unlock(); f(d) }
func (d *drawer) Sync(string) workbench.Sync {
	d.Lock()
	defer d.Unlock()
	if len(d.sync) == 0 {
		return workbench.Sync{State: "none"}
	}
	s := d.sync[0]
	d.sync = d.sync[1:]
	return s
}

type stage struct {
	t    *testing.T
	tt   *ui.Tester
	root *Root
	data *drawer
	mind *brain
	path string
	left int
	// said 有的话，番茄钟叫人的话记在这里
	said *[]string
}

func (g *stage) until(what string, ok func() bool) {
	g.t.Helper()
	for range 400 {
		if g.tt.Frame(); ok() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	g.t.Fatal("没有等到：" + what)
}
func (g *stage) s() *Session { return g.root.Session.Peek() }
func (g *stage) wb() *domain.Bench {
	return g.s().Bench.Peek()
}
func (g *stage) task(say string) *domain.Task {
	g.t.Helper()
	for _, t := range g.wb().Tasks.All() {
		if t.Say == say {
			return t
		}
	}
	g.t.Fatalf("没有任务 %q", say)
	return nil
}

func start(t *testing.T, set func(*stage)) *stage {
	g := &stage{t: t, mind: &brain{}, path: filepath.Join(t.TempDir(), "w.db")}
	g.data = &drawer{Service: workbench.NewService(g.path)}
	t.Cleanup(func() { _ = workbench.Shut(g.data.Service) })
	if set != nil {
		set(g)
	}
	g.root = NewRoot(World{
		Data: g.data, Keys: g.mind, Fresh: domain.Sample, Test: true, Plans: filepath.Join(filepath.Dir(g.path), "plans.json"),
		Who: func() string { return "Simon" }, Leave: func() { g.left++ },
	})
	if g.said != nil {
		ringing(g, g.said)
	}
	g.tt = ui.NewTesterWith(func() {
		g.root.Mount()
		ui.DynamicOn(g.root.Session.Get, func(s *Session) {
			if s != nil {
				s.Mount()
			}
		})
	}, 100, 100, ui.TesterOptions{Now: noon})
	t.Cleanup(g.tt.Close)
	g.until("打开", func() bool { return g.root.Session.Peek() != nil || g.root.Failure.Peek() != nil })
	return g
}

func TestKeeps(t *testing.T) {
	g := start(t, nil)
	if g.s().Name() != "Simon" {
		t.Error("没有问到怎么称呼")
	}
	if why := g.s().Run(domain.Op{Do: "finish", ID: g.task("给自行车打气").ID}); why != "" {
		t.Fatal(why)
	}
	if g.s().Pulse.Peek() != 1 {
		t.Error("做完一件，点阵该呼吸一次")
	}
	g.until("存上", func() bool { return g.s().keep.saved == g.wb() })
	old := g.s()
	g.s().Go(Route{Page: Tasks})
	g.s().Reload()
	g.until("重新打开", func() bool { return g.s() != old })
	if g.task("给自行车打气").State != domain.Done {
		t.Error("重新打开以后，改动没了")
	}
	if g.s().Route().Page != Tasks {
		t.Error("换了一份数据，人该留在原来那页")
	}
	g.s().Undo()
	if g.task("给自行车打气").State != domain.Open {
		t.Error("没有撤销")
	}
	if n := g.s().Last.Peek(); n == nil || n.Undo || n.Spoken {
		t.Errorf("撤销以后说的不对：%+v", n)
	}
}

func TestCall(t *testing.T) {
	g := start(t, nil)
	call := func(name string) (err error) {
		done := false
		g.s().Call(name, func(e error) { done, err = true, e })
		if g.s().Name() == "" || name != "" && g.s().Name() != name {
			t.Errorf("改了没有马上换上：%q", g.s().Name())
		}
		g.until("存上", func() bool { return done })
		return err
	}
	if err := call("小满"); err != nil {
		t.Fatal(err)
	}
	if name, _ := g.data.Name(); name != "小满" {
		t.Errorf("存的是 %q", name)
	}
	old := g.s()
	g.s().Reload()
	g.until("重新打开", func() bool { return g.s() != old })
	if g.s().Name() != "小满" {
		t.Error("换了一份数据，称呼没了")
	}
	g.data.set(func(d *drawer) { d.broken = errors.New("磁盘满了") })
	if err := call("小雪"); err == nil || g.s().Name() != "小满" {
		t.Errorf("没存上该换回来：%v，%q", err, g.s().Name())
	}
	g.data.set(func(d *drawer) { d.broken = nil })
	if err := call(""); err != nil || g.s().Name() != "Simon" {
		t.Errorf("空着该用账户名：%v，%q", err, g.s().Name())
	}
}

// 填过称呼的，下次打开就用它
func TestCalled(t *testing.T) {
	g := start(t, func(g *stage) {
		if err := g.data.Service.SetName("小满"); err != nil {
			t.Fatal(err)
		}
	})
	if g.s().Name() != "小满" {
		t.Errorf("叫成了 %q", g.s().Name())
	}
}

func TestTrouble(t *testing.T) {
	g := start(t, nil)
	g.data.set(func(d *drawer) { d.broken = errors.New("磁盘满了") })
	g.s().Run(domain.Op{Do: "finish", ID: g.task("给自行车打气").ID})
	g.until("说没存上", func() bool { return g.s().Trouble.Peek() != nil })
	g.s().Command("unsaved")
	g.until("拦下退出", g.s().Leaving.Peek)
	g.data.set(func(d *drawer) { d.broken = nil })
	g.tt.Advance(again)
	g.until("自己再试，存上了", func() bool { return g.s().Trouble.Peek() == nil && !g.s().Leaving.Peek() })
	g.s().Command("unsaved")
	g.until("走得掉", func() bool { return g.left == 1 })

	g.data.set(func(d *drawer) { d.conflict = true })
	g.s().Run(domain.Op{Do: "undo"})
	g.until("说别处改过", func() bool { x := g.s().Trouble.Peek(); return x != nil && x.Stale })
	n := g.data.saves
	g.s().Retry()
	g.tt.Advance(time.Minute)
	if g.data.saves != n {
		t.Error("别处改过以后不能再写")
	}
}

// 没存上的，不能对外面的 AI 说改好了
func TestOutsideKept(t *testing.T) {
	g := start(t, nil)
	add := func(title string) (err error) {
		if _, _, err = g.s().Outside(assistant.Caller{ID: "c", Name: "claude-code"}, "change", `{"changes":[{"op":"add_task","title":"`+title+`"}]}`); err != nil {
			return err
		}
		done := false
		g.s().Kept(func(e error) { err, done = e, true })
		g.until("说存没存上", func() bool { return done })
		return err
	}
	if err := add("一"); err != nil || g.s().keep.saved != g.wb() {
		t.Fatal(err)
	}
	g.data.set(func(d *drawer) { d.broken = errors.New("磁盘满了") })
	if err := add("二"); err == nil || !strings.Contains(err.Error(), "还没存进磁盘") {
		t.Error(err)
	}
	if err := add("三"); err == nil || !strings.Contains(err.Error(), "这次没有改") {
		t.Error(err)
	}
	g.data.set(func(d *drawer) { d.broken = nil })
	g.tt.Advance(again)
	g.until("存上了", func() bool { return g.s().Trouble.Peek() == nil })

	g.data.set(func(d *drawer) { d.conflict = true })
	if err := add("四"); err == nil || !strings.Contains(err.Error(), "这次改的不算数") {
		t.Error(err)
	}
	if err := add("五"); err == nil || !strings.Contains(err.Error(), "这次没有改") {
		t.Error(err)
	}
	g.data.set(func(d *drawer) { d.conflict = false })
	old := g.s()
	if g.s().Reload(); !g.root.Still.Peek() {
		t.Error("重新载入时还开着门")
	}
	g.until("重新打开", func() bool { return g.s() != old })
	if g.root.Still.Peek() || g.task("二") == nil {
		t.Error("重新载入以后不对")
	}
	if err := add("六"); err != nil {
		t.Error(err)
	}
}

func TestWaiting(t *testing.T) {
	g := start(t, func(g *stage) { g.data.broken = errors.New("写不了") })
	if f := g.root.Failure.Peek(); f == nil || f.Why != "写不了" || f.Waiting {
		t.Fatalf("该说打不开：%+v", f)
	}
	g.data.set(func(d *drawer) { d.broken = nil })
	g.root.Command("chat")
	g.root.Start(false)
	g.until("重试后打开", func() bool { return g.s() != nil })
	if !g.s().Chat.Peek() {
		t.Error("打开以前来的命令，打开后要做")
	}
}

func TestPages(t *testing.T) {
	g := start(t, nil)
	s := g.s()
	y := float32(0)
	s.Y = func() float32 { return y }
	home := s.Space().ID
	at := func(what string, page Page, spot Page, land float32) {
		t.Helper()
		if r := s.Route(); r.Page != page || s.Spot() != spot || s.Land.Peek().Y != land {
			t.Errorf("%s：在 %s，侧边栏 %q，滚到 %v；该在 %s，%q，%v", what, r.Page, s.Spot(), s.Land.Peek().Y, page, spot, land)
		}
	}
	s.Flip()
	at("点月亮", Tasks, Tasks, 0)
	y = 120
	task := g.task("写上架要用的介绍")
	s.Open(Task, task.ID)
	at("打开任务", Task, Tasks, 0)
	y = 30
	s.Open(Project, task.ProjectID)
	s.GoBack()
	at("回到任务", Task, Tasks, 30)
	s.GoBack()
	at("回到全部任务", Tasks, Tasks, 120)
	y = 90
	s.Go(Route{Page: All})
	at("换到全部项目", All, All, 0)
	s.Go(Route{Page: Tasks})
	at("再进来还在那里", Tasks, Tasks, 90)
	s.GoBack()
	at("并排的几页，返回都是首页", Home, "", 0)

	// 换空间，各记各的高度
	s.Go(Route{Page: Tasks})
	y = 70
	work := s.Bench.Peek().SpaceList()[0].ID
	s.Visit(work, s.Spot())
	at("另一个空间的同一页", Tasks, Tasks, 0)
	y = 10
	s.Visit(home, Tasks)
	at("换回来", Tasks, Tasks, 70)

	// 搜索
	y = 55
	s.Seeking.Set(true)
	s.Seek("首页")
	at("搜索从头看", Tasks, Tasks, 0)
	y = 5
	other := g.task("写完首页的文案")
	s.Open(Task, other.ID)
	if s.Space().ID != work || s.Searching() {
		t.Error("从别的空间搜到的，打开就换到它的空间")
	}
	s.GoBack()
	at("回到搜索结果", Tasks, Tasks, 5)
	if s.Query.Peek() != "首页" || s.Space().ID != home {
		t.Error("返回时搜索和空间都要照原样")
	}
	s.GoBack()
	at("收起搜索", Tasks, Tasks, 55)

	// 眼前的任务做完了，回到它的项目
	s.Open(Task, task.ID)
	s.Run(domain.Op{Do: "finish", ID: task.ID})
	at("做完回到项目", Project, Tasks, 0)
	s.Undo()
	at("撤销不换页", Project, Tasks, 0)
}

func TestSay(t *testing.T) {
	g := start(t, nil)
	s := g.s()
	s.OpenChat(true)
	if why := s.Say("自行车打好气了"); why != "" {
		t.Fatal(why)
	}
	if n := s.Last.Peek(); n == nil || !n.Spoken {
		t.Errorf("对话里说的，在对话里回：%+v", n)
	}
	if o := s.Offers()[0]; o.Notice == nil {
		t.Errorf("该能撤销：%+v", o)
	}
	s.SetDraft(s.Space().ID, "写了一半")
	if s.Draft(s.Space().ID) != "写了一半" || s.Draft("别的") != "" {
		t.Error("草稿各归各的空间")
	}
	// 撤到底了，说明原因
	if why := s.Run(domain.Op{Do: "finish", ID: "没有"}); why == "" || !s.Last.Peek().Refused {
		t.Error("没做成要说原因")
	}
	if n := 0; !s.Escape(func() bool { n++; return false }) || s.Chat.Peek() || n != 0 {
		t.Error("Esc 先收对话")
	}
	if s.Escape(func() bool { return false }) {
		t.Error("首页上没有可退的了")
	}
}

func TestSync(t *testing.T) {
	g := start(t, func(g *stage) { g.data.sync = []workbench.Sync{{State: "ok"}} })
	g.until("问到了", func() bool { x := g.s().Sync.Peek(); return x != nil && x.State == "ok" })
	old := g.s()
	half := true
	off := old.Watch(func() bool { return half })
	g.data.set(func(d *drawer) {
		d.sync = []workbench.Sync{{State: "newer", From: "另一台"}, {State: "newer"}, {State: "ok"}}
	})
	old.LookSync()
	g.until("有更新，可是字写了一半", func() bool { return old.Sync.Peek().State == "newer" })
	if g.s() != old {
		t.Fatal("写了一半不能换")
	}
	half = false
	off()
	old.LookSync()
	g.until("换上了", func() bool { return g.s() != nil && g.s() != old && !g.root.Still.Peek() })

	g.s().KeepSync("mine", func(error) {})
	g.until("另一边没有时不换", func() bool { return g.s().Sync.Peek() != nil && !g.root.Still.Peek() })
}

func TestArrange(t *testing.T) {
	g := start(t, func(g *stage) { g.mind.on = true })
	id := g.task("加上流星雨提醒").ID
	g.mind.Lock()
	g.mind.say = `{"picks":[{"id":"` + id + `","why":"上架前就差它"}],"fold":[]}`
	g.mind.Unlock()
	// 刚打开就问了一次，那时还没有准备好说什么
	g.until("先试过一次", func() bool { return g.s().Planner().Failed != "" || g.s().Planner().Plan != nil })
	g.s().Moved()
	g.s().Arrange()
	g.until("排好了，等手停", func() bool { return g.s().planner.state.Peek().busy == "" })
	g.tt.Advance(calm + time.Second)
	p := g.s().Planner()
	if p.Plan == nil || p.Plan.Picks[0].ID != id || p.Busy {
		t.Fatalf("没有换上：%+v", p)
	}
	if got := keptPlans(g.s().w.Plans); got[g.s().Space().ID] == nil {
		t.Error("没有记在本机")
	}
	n := g.mind.asked
	g.tt.Advance(time.Minute)
	if g.mind.asked != n {
		t.Error("排好了不该再排")
	}
	// 不接了，安排也不算了
	g.s().ai.Disconnect(func(error) {})
	g.until("清掉", func() bool { return len(g.wb().Plans) == 0 })
}

func TestTalk(t *testing.T) {
	g := start(t, func(g *stage) { g.mind.on = true; g.mind.say = "先写介绍。" })
	g.until("接上了", func() bool { return g.s().AI().Link == 2 })
	s := g.s()
	s.OpenChat(true)
	s.Say("先做什么")
	g.until("答完了", func() bool { return !s.AI().Busy() })
	all := g.wb().ThreadOf(s.Space().ID)
	if e := all[len(all)-1]; e.Reply != "先写介绍。" {
		t.Errorf("没有记下回答：%+v", e)
	}
	if s.Mood() == "news" {
		t.Error("开着面板看着答完的，不算新消息")
	}
	s.OpenChat(false)
	s.Say("还有呢")
	g.until("又答完了", func() bool { return !s.AI().Busy() })
	if s.Mood() != "news" {
		t.Errorf("没看见的回答要亮着，现在是 %s", s.Mood())
	}
	s.OpenChat(true)
	if s.Mood() == "news" {
		t.Error("看过了就不亮了")
	}
}
