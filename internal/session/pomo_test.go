package session

import (
	"errors"
	"strings"
	"testing"
	"time"

	"moon-workspace/internal/pomo"
	"moon-workspace/internal/workbench"
)

func (d *drawer) KeepPomo(run pomo.Running, more []pomo.Done) error {
	d.Lock()
	defer d.Unlock()
	if d.broken != nil {
		return d.broken
	}
	return d.Service.KeepPomo(run, more)
}

// ringing 把番茄钟叫人的话都记下来
func ringing(g *stage, said *[]string) {
	g.root.World.Ring = func(title, body string) { *said = append(*said, title+"："+body) }
}

// kept 等存好了，再看库里是什么
func (g *stage) kept(state pomo.State, moons int) {
	g.t.Helper()
	g.until("存好", func() bool {
		run, all, err := g.data.Pomo()
		return err == nil && run.State == state && len(all) == moons
	})
}

// again 像退出再打开：同一个库，时间到了 now
func (g *stage) again(now time.Duration, said *[]string) *stage {
	g.t.Helper()
	old := noon
	noon = noon.Add(now)
	defer func() { noon = old }()
	return start(g.t, func(n *stage) {
		n.path, n.data = g.path, g.data
		n.said = said
	})
}

// TestPomoReopens：退出再打开，没到点的接着走，跨过结束的马上说，同一个只算一枚。
func TestPomoReopens(t *testing.T) {
	g := start(t, nil)
	g.s().StartPomo()
	if run := g.root.Pomo.Run.Peek(); run.State != pomo.Focus || run.Task == "" || run.Space != g.s().Space().ID {
		t.Fatalf("开始得不对：%+v", run)
	}
	g.kept(pomo.Focus, 0)

	var said []string
	half := g.again(10*time.Minute+10*time.Second, &said)
	if p := half.root.Pomo; p.Run.Peek().State != pomo.Focus || p.Left.Peek() != 15 || len(said) > 0 {
		t.Fatalf("没有接着走：%+v 还剩 %d，%v", p.Run.Peek(), p.Left.Peek(), said)
	}
	late := g.again(40*time.Minute, &said)
	if p := late.root.Pomo; p.Run.Peek().State != pomo.Rang || len(p.Moons.Peek()) != 1 || len(said) != 1 || !strings.Contains(said[0], "12:25") {
		t.Fatalf("跨过结束：%+v，%v", p.Run.Peek(), said)
	}
	late.kept(pomo.Rang, 1)
	more := g.again(50*time.Minute, &said)
	if len(more.root.Pomo.Moons.Peek()) != 1 || len(said) != 1 {
		t.Fatalf("又算了一遍：%v", said)
	}
	if n := len(g.again(26*time.Hour, &said).s().Moons()); n != 0 {
		t.Fatalf("第二天该从头攒，还有 %d 枚", n)
	}
}

// TestPomoThroughSync：iCloud 换上另一台 Mac 的数据，正在走的不断，小月亮不丢。
func TestPomoThroughSync(t *testing.T) {
	g := start(t, func(g *stage) { g.data.sync = []workbench.Sync{{State: "ok"}} })
	g.until("问到了", func() bool { x := g.s().Sync.Peek(); return x != nil })
	g.s().StartPomo()
	g.kept(pomo.Focus, 0)
	old, run := g.s(), g.root.Pomo.Run.Peek()
	g.data.set(func(d *drawer) { d.sync = []workbench.Sync{{State: "newer", From: "另一台"}, {State: "ok"}} })
	old.LookSync()
	g.until("换上了", func() bool { return g.s() != nil && g.s() != old && !g.root.Still.Peek() })
	if now := g.s().Pomo().Run.Peek(); now != run {
		t.Fatalf("换了数据，番茄断了：%+v → %+v", run, now)
	}
}

// TestPomoSaves：存不上就过一会儿再试，不丢。
func TestPomoSaves(t *testing.T) {
	g := start(t, nil)
	g.data.set(func(d *drawer) { d.broken = errors.New("满了") })
	g.s().StartPomo()
	for range 20 {
		g.tt.Frame()
		time.Sleep(time.Millisecond)
	}
	g.data.set(func(d *drawer) { d.broken = nil })
	g.tt.Advance(again + time.Second)
	g.kept(pomo.Focus, 0)
}

// TestPomoAnswers：点到点的通知回到“歇不歇”，不进对话；菜单里的“番茄钟”只打开面板。
func TestPomoAnswers(t *testing.T) {
	g := start(t, nil)
	g.root.Command("pomo")
	if g.root.Pomo.Run.Peek().State != pomo.Idle || g.root.Pomo.Called.Peek() != 1 {
		t.Fatal("自己开始了，或者没打开面板")
	}
	g.s().StartPomo()
	g.tt.Advance(pomo.FocusFor)
	g.root.Command("rang")
	if g.s().Chat.Peek() || g.root.Pomo.Asked.Peek() != 1 || g.root.Pomo.Run.Peek().State != pomo.Rang {
		t.Fatal("点了通知没有回到番茄钟")
	}
	g.root.Pomo.Rest()
	g.tt.Advance(pomo.RestFor)
	g.root.Pomo.Rested.Set(false)
	g.root.Command("rang")
	if !g.root.Pomo.Rested.Peek() {
		t.Fatal("歇好的通知点了没有反应")
	}
}
