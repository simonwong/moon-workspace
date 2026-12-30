package screen

import (
	"context"
	"errors"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"moon-workspace/internal/domain"
	"moon-workspace/internal/gemini"
	"moon-workspace/internal/pomo"
	"moon-workspace/internal/session"
	"moon-workspace/internal/workbench"
)

var noon = time.Date(2026, 12, 29, 12, 0, 0, 0, time.Local)

// brain 是假的 Gemini。对话照 turns 一轮一轮答，用完了就说 say；别的（排今天、压缩）答 plan。
type brain struct {
	sync.Mutex
	on    bool
	say   string
	plan  string
	turns []string
	// hold 不为空时，说完头一段就停在那里，等它关上
	hold chan struct{}
	// wrong 是答不上来的原因
	wrong error
	asked int
}

func (b *brain) set(f func()) { b.Lock(); defer b.Unlock(); f() }

func (b *brain) Connected() (bool, error) { return b.on, nil }
func (b *brain) Shared() bool             { return true }
func (b *brain) Connect(key string) error {
	if key != "good" {
		return errors.New("这个密钥用不了")
	}
	b.on = true
	return nil
}
func (b *brain) Disconnect() error { b.on = false; return nil }
func (b *brain) Models() ([]gemini.Model, error) {
	return []gemini.Model{{ID: "gemini-helium", Name: "Gemini Helium"}, {ID: "gemini-3.5-flash-lite", Name: "Gemini 3.5 Flash-Lite"}}, nil
}
func said(text string) string {
	return `{"candidates":[{"content":{"role":"model","parts":[{"text":` + domain.Encode(text) + `}]},"finishReason":"STOP"}]}`
}
func (b *brain) Talk(ctx context.Context, _ string, body []byte, each func([]byte)) error {
	b.Lock()
	talking := strings.Contains(string(body), `"tools"`)
	out, hold, wrong := said(b.plan), b.hold, b.wrong
	if talking {
		b.asked++
		if out = said(b.say); len(b.turns) > 0 {
			out, b.turns = b.turns[0], b.turns[1:]
		}
	}
	b.Unlock()
	if !talking {
		each([]byte(out))
		return nil
	}
	if wrong != nil {
		return wrong
	}
	if hold != nil {
		select {
		case <-hold:
		case <-ctx.Done():
			return context.Cause(ctx)
		}
	}
	each([]byte(out))
	return nil
}

// drawer 是真的库，iCloud 和备份说什么可以换。
type drawer struct {
	*workbench.Service
	sync.Mutex
	broken error
	at     workbench.Sync
	kept   []workbench.Backup
	// shut 是打不开的原因，late 是库空着、iCloud 里的又没读到的原因
	shut error
	late string
}

func (d *drawer) set(f func()) { d.Lock(); defer d.Unlock(); f() }
func (d *drawer) Load() (workbench.Snapshot, error) {
	d.Lock()
	defer d.Unlock()
	if d.shut != nil {
		return workbench.Snapshot{}, d.shut
	}
	s, err := d.Service.Load()
	if s.Rev == 0 {
		s.Waiting = d.late
	}
	return s, err
}
func (d *drawer) Save(rev int64, put []workbench.Row, del []workbench.Key) (workbench.Saved, error) {
	d.Lock()
	defer d.Unlock()
	if d.broken != nil {
		return workbench.Saved{}, d.broken
	}
	return d.Service.Save(rev, put, del)
}
func (d *drawer) Sync(keep string) workbench.Sync {
	d.Lock()
	defer d.Unlock()
	if d.at.State == "newer" && keep == "newer" {
		d.at.State = "ok"
	}
	return d.at
}
func (d *drawer) SetSync(on bool) (workbench.Sync, error) {
	d.Lock()
	defer d.Unlock()
	d.at.State = map[bool]string{true: "ok", false: "off"}[on]
	return d.at, nil
}
func (d *drawer) Backups() ([]workbench.Backup, error) { return d.kept, nil }
func (d *drawer) Rescue() ([]workbench.Backup, error)  { return d.kept, nil }

type stage struct {
	t    *testing.T
	tt   *ui.Tester
	root *session.Root
	mind *brain
	data *drawer
}

type setup struct {
	w, h  float32
	dark  bool
	still bool
	fresh func(time.Time) *domain.Bench
	name  string
	// ai 是接了 Gemini，shut 是数据打不开的原因
	ai   bool
	shut error
	late string
	// gone 不为零，就是专注走了这么久；moons 是今天已经有几枚小月亮
	gone  time.Duration
	moons int
	// real 是生产版的样子，顶栏没有“测试”
	real bool
	// renew 是能更新自己
	renew *session.Renewal
}

func open(t testing.TB, o setup) *stage {
	if o.w == 0 {
		o.w, o.h = 1200, 800
	}
	if o.fresh == nil {
		o.fresh = domain.Sample
	}
	if o.name == "" {
		o.name = "Simon"
	}
	tt, _ := t.(*testing.T)
	g := &stage{t: tt, mind: &brain{on: o.ai, say: "先补隐私政策里的联系邮箱。它挡着提交审核，补完当天就能送审；其余两件都可以等，这周之内看一眼就行，不急着今天做。"}}
	data := workbench.NewService(filepath.Join(t.TempDir(), "w.db"))
	t.Cleanup(func() { _ = workbench.Shut(data) })
	if o.gone > 0 || o.moons > 0 {
		space := o.fresh(noon).Active
		var run pomo.Running
		if o.gone > 0 {
			run = pomo.Running{State: pomo.Focus, Began: noon.Add(-o.gone), Ends: noon.Add(pomo.FocusFor - o.gone), Space: space}
		}
		if err := data.KeepPomo(run, moonsOf(space, o.moons)); err != nil {
			t.Fatal(err)
		}
	}
	g.data = &drawer{Service: data, shut: o.shut, late: o.late, at: workbench.Sync{State: "ok", At: domain.Stamp(noon)}}
	for i := range 12 {
		g.data.kept = append(g.data.kept, workbench.Backup{Name: fmt.Sprint("b", i), At: domain.Stamp(noon.AddDate(0, 0, -i)), Kind: "daily"})
	}
	g.root = session.NewRoot(session.World{Data: g.data, Command: func() (string, error) { return "/Applications/Moon Workspace.app/Contents/MacOS/moon-workspace", nil }, Keys: g.mind, Fresh: o.fresh, Test: !o.real, Renewal: o.renew, Who: func() string { return o.name }})
	g.tt = ui.NewTesterWith(View(g.root), o.w, o.h, ui.TesterOptions{Now: noon, Dark: o.dark, ReduceMotion: o.still})
	t.Cleanup(g.tt.Close)
	g.tt.SetTitleBar(ui.TitleBar{Height: 56, Left: 72, Bottom: 36, ControlsLeft: 20})
	g.until("打开", func() bool { return g.root.Session.Peek() != nil || g.root.Failure.Peek() != nil })
	g.rest()
	return g
}

func (g *stage) until(what string, ok func() bool) {
	g.t.Helper()
	for n := range 800 {
		if g.tt.Frame(); ok() {
			return
		}
		// 机器忙的时候多等一会儿
		time.Sleep(time.Duration(2+n/400*20) * time.Millisecond)
	}
	g.t.Fatal("没有等到：" + what)
}

// rest 等动效放完
func (g *stage) rest() {
	for range 60 {
		g.tt.Frame()
	}
}
func (g *stage) s() *session.Session { return g.root.Session.Peek() }

// shot 存一张图，只在给了 SHOTS 目录时。
func (g *stage) shot(name string) {
	dir := os.Getenv("SHOTS")
	if dir == "" {
		return
	}
	g.t.Helper()
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		g.t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, g.tt.Image()); err != nil {
		g.t.Fatal(err)
	}
}

func (g *stage) clean() {
	g.t.Helper()
	for _, x := range g.tt.Untracked() {
		g.t.Error("没有跟着变的读法：", x)
	}
	for _, x := range g.tt.OwnedWrites() {
		g.t.Error("画的时候改了状态：", x)
	}
	for _, x := range g.tt.DisposedMemos() {
		g.t.Error("读了已经没了的 memo：", x)
	}
}

// find 照名字找编号
func (g *stage) find(name string) string {
	g.t.Helper()
	wb := g.s().Bench.Peek()
	for _, p := range wb.Projects.All() {
		if p.Name == name {
			return p.ID
		}
	}
	for _, t := range wb.Tasks.All() {
		if t.Say == name {
			return t.ID
		}
	}
	g.t.Fatal("没有：" + name)
	return ""
}

// looks 是每页都要看的几种样子：浅、深、小窗口。
var looks = []struct {
	name string
	o    setup
}{{"", setup{}}, {"深", setup{dark: true}}, {"小", setup{w: 760, h: 560}}}

// TestPages 把每页都画一遍，图存下来给人看。
func TestPages(t *testing.T) {
	pages := []struct {
		name string
		at   session.Route
	}{
		{"首页", session.Route{Page: session.Home}}, {"全部任务", session.Route{Page: session.Tasks}}, {"全部项目", session.Route{Page: session.All}},
		{"Mindset", session.Route{Page: session.Mindset}}, {"已结束", session.Route{Page: session.Ended}}, {"管理空间", session.Route{Page: session.Spaces}},
		{"设置", session.Route{Page: session.Settings}},
		{"项目", session.Route{Page: session.Project, ID: "观星手册"}}, {"任务", session.Route{Page: session.Task, ID: "加上流星雨提醒"}},
	}
	for _, p := range pages {
		for _, l := range looks {
			t.Run(p.name+l.name, func(t *testing.T) {
				g := open(t, l.o)
				g.tt.SetScale(2)
				at := p.at
				if at.ID != "" {
					at.ID = g.find(at.ID)
					// 从列表点进来的，左边才有侧边栏
					if at.Page == session.Project {
						g.s().Go(session.Route{Page: session.All})
					} else {
						g.s().Go(session.Route{Page: session.Tasks})
					}
				}
				g.s().Go(at)
				g.rest()
				g.shot(p.name + l.name)
				g.clean()
			})
		}
	}
}

// TestPanels 把对话、上下文、今天的安排、提示和打不开的样子都画一遍。
func TestPanels(t *testing.T) {
	talk := func(g *stage, text string) {
		g.t.Helper()
		g.tt.Type(text)
		g.tt.Key(0, ui.KeyEnter)
		g.until("答完", func() bool { return !g.s().AI().Busy() })
		g.rest()
	}
	all := []struct {
		name string
		o    setup
		do   func(g *stage)
	}{
		{"对话空", setup{ai: true}, func(g *stage) { g.tap("对话") }},
		{"对话", setup{ai: true}, func(g *stage) { g.tap("对话"); talk(g, "提醒我明天买牛奶") }},
		{"上下文", setup{ai: true}, func(g *stage) { g.tap("对话"); talk(g, "提醒我明天买牛奶"); g.s().ShowSheet() }},
		{"安排", setup{ai: true}, func(g *stage) { g.tap("对话"); g.tap("今天的安排") }},
		{"对话本机", setup{}, func(g *stage) { g.tap("对话，没接 AI"); talk(g, "买牛奶") }},
		{"提示", setup{}, func(g *stage) { g.tap("已完成") }},
		{"没存上", setup{}, func(g *stage) {
			g.data.set(func() { g.data.broken = errors.New("磁盘满了") })
			g.tap("已完成")
			g.until("说没存上", func() bool { return g.s().Trouble.Peek() != nil })
		}},
		{"打不开", setup{shut: errors.New("数据库读不出来")}, func(g *stage) {
			g.until("备份", func() bool { return g.tt.HasText("在访达中显示") || g.tt.HasText("选别的备份") })
		}},
	}
	for _, p := range all {
		for _, l := range looks {
			t.Run(p.name+l.name, func(t *testing.T) {
				o := p.o
				o.w, o.h, o.dark = l.o.w, l.o.h, l.o.dark
				g := open(t, o)
				g.tt.SetScale(2)
				p.do(g)
				g.rest()
				g.shot(p.name + l.name)
				g.clean()
			})
		}
	}
}

func (g *stage) tap(name string) {
	g.t.Helper()
	// 在屏幕外面的，先滚到看得见
	err := g.tt.Click(name)
	if err != nil && g.s().Y() > 0 {
		g.tt.Scroll(ui.Point{X: 600, Y: 300}, 0, -1e6)
		g.rest()
		err = g.tt.Click(name)
	}
	for at := float32(-1); err != nil; err = g.tt.Click(name) {
		if g.s().Y() == at {
			g.t.Fatal(err)
		}
		at = g.s().Y()
		g.tt.Scroll(ui.Point{X: 600, Y: 300}, 0, 160)
		g.rest()
	}
	g.rest()
}
