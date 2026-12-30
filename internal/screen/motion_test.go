package screen

import (
	"cmp"
	"errors"
	"image"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"moon-workspace/internal/domain"
	"moon-workspace/internal/session"
)

// differ 是两张图里有多少个点不一样，差一点点的不算
func differ(a, b *image.RGBA) (n int) {
	for i := 0; i < len(a.Pix); i += 4 {
		for k := range 3 {
			if d := int(a.Pix[i+k]) - int(b.Pix[i+k]); d > 6 || d < -6 {
				n++
				break
			}
		}
	}
	return n
}

// left 是两帧以后离停稳还差多少
func (g *stage) left() int {
	g.tt.Frame()
	g.tt.Frame()
	a := g.tt.Image()
	g.rest()
	return differ(a, g.tt.Image())
}

func (g *stage) part(role ui.AccessRole, name string) (ui.Rect, bool) {
	for _, a := range g.tt.AccessAll() {
		if a.Role == role && strings.HasPrefix(a.Name, name) {
			return a.Bounds, true
		}
	}
	return ui.Rect{}, false
}

func mid(r ui.Rect) ui.Point { return ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2} }

// TestStraight：一天几百次的直接到位，不淡。
func TestStraight(t *testing.T) {
	clear(shut)
	defer clear(shut)
	g := open(t, setup{ai: true})
	g.cmd(ui.KeyF)
	g.tt.Type("观")
	if n := g.left(); n > 200 {
		t.Errorf("打字搜索，结果还在淡入：%d", n)
	}
	g.esc()
	g.esc()
	for i := range 3 {
		g.tt.Resize(1180-float32(i)*20, 790-float32(i)*14)
		if n := g.left(); n > 500 {
			t.Errorf("首页拖窗口，整段话在闪：%d", n)
		}
	}
	g.tt.Resize(1200, 800)
	g.go_(session.Tasks)
	for range 40 {
		if g.key(0, ui.KeyTab); strings.HasPrefix(g.focus(), "进行中") {
			break
		}
	}
	was, _ := g.part(ui.RoleButton, "在等")
	g.tt.Key(0, ui.KeySpace)
	g.tt.Frame()
	now, _ := g.part(ui.RoleButton, "在等")
	g.rest()
	end, _ := g.part(ui.RoleButton, "在等")
	if now != end || was == end {
		t.Errorf("键盘折叠没有直接到位：%v %v %v", was, now, end)
	}
}

// TestFold：点组名，后面几组跟着平移，不来回晃，0.3 秒内停稳。
func TestFold(t *testing.T) {
	clear(shut)
	g := open(t, setup{})
	g.go_(session.Tasks)
	for _, way := range []float32{-1, 1} {
		head, _ := g.part(ui.RoleButton, "进行中")
		start, _ := g.part(ui.RoleButton, "在等")
		g.tt.ClickAt(mid(head))
		last, steps := start.Y, 0
		for range 18 {
			g.tt.Frame()
			at, _ := g.part(ui.RoleButton, "在等")
			if (at.Y-last)*way < -.1 {
				t.Errorf("往回晃了：%.1f → %.1f", last, at.Y)
			}
			if at.Y != last {
				steps++
			}
			last = at.Y
		}
		g.rest()
		if end, _ := g.part(ui.RoleButton, "在等"); math.Abs(float64(end.Y-last)) > .5 || steps < 4 {
			t.Errorf("0.3 秒还没停稳，或者一下就跳过去了：%.1f %.1f，走了 %d 步", last, end.Y, steps)
		}
	}
}

// TestReorder：改了优先级，别的行滑过去，不是一下跳到。
func TestReorder(t *testing.T) {
	g := open(t, setup{})
	g.go_(session.Tasks)
	before := g.tt.Image()
	hi := domain.High
	g.s().Run(domain.Op{Do: "edit-task", ID: g.find("给妈妈挑生日礼物"), Patch: &domain.Patch{Priority: &hi}})
	n := g.left()
	if differ(before, g.tt.Image()) == 0 || n < 1000 {
		t.Errorf("没有滑：%d", n)
	}
}

// TestPills：提示叠起来时，原来那枚让开，没动的不晃，空着的地方点得到底下。
func TestPills(t *testing.T) {
	g := open(t, setup{})
	g.data.set(func() { g.data.broken = errors.New("磁盘满了") })
	lo := domain.Low
	g.s().Run(domain.Op{Do: "edit-task", ID: g.find("给自行车打气"), Patch: &domain.Patch{Priority: &lo}})
	var ys []float32
	look := func() {
		if r, ok := g.part(ui.RoleStatus, ""); ok && (len(ys) == 0 || r.Y != ys[len(ys)-1]) {
			ys = append(ys, r.Y)
		}
	}
	g.until("没保存", func() bool { look(); return g.s().Trouble.Peek() != nil })
	for range 20 {
		g.tt.Frame()
		look()
	}
	if len(ys) < 5 || !slices.IsSortedFunc(ys, func(a, b float32) int { return cmp.Compare(b, a) }) {
		t.Errorf("没有平滑让开：%.1f", ys)
	}
	g.rest()
	// 它收回去时，底下那枚一动不动
	was, _ := g.part(ui.RoleAlert, "")
	g.s().Done(g.s().Last.Peek())
	for range 12 {
		g.tt.Frame()
		if at, _ := g.part(ui.RoleAlert, ""); at != was {
			t.Fatalf("没动的那枚晃了：%v %v", was, at)
		}
	}
	clear(shut)
	g.tt.Resize(720, 560)
	g.go_(session.Tasks)
	row := g.box("写上架要用的介绍")
	g.tt.ClickAt(ui.Point{X: 560, Y: row.Y + row.H/2})
	if g.rest(); g.page() != session.Task {
		t.Error("提示那一块挡住了底下的任务")
	}
}

// TestMenuSide：菜单从按钮那边长出来。往下开、往上开、底下放不下翻了面，都一样。
func TestMenuSide(t *testing.T) {
	for _, x := range []struct {
		what, name string
		w, h       float32
		to         func(g *stage)
		up         bool
	}{
		{"往下开", "类型：", 1000, 800, func(g *stage) { g.s().Open(session.Project, g.taskOf("加上流星雨提醒").ProjectID) }, false},
		{"往上开", "更多操作", 1000, 800, func(g *stage) { g.s().Open(session.Task, g.find("加上流星雨提醒")) }, true},
		{"翻了面", "恢复备份", 760, 420, func(g *stage) { g.go_(session.Settings) }, true},
	} {
		g := open(t, setup{w: x.w, h: x.h})
		x.to(g)
		g.rest()
		at := g.box(x.name)
		g.tt.ClickAt(mid(at))
		g.tt.Frame()
		first, ok := g.part(ui.RoleMenu, "")
		g.rest()
		end, _ := g.part(ui.RoleMenu, "")
		if !ok || end.Y < at.Y != x.up {
			t.Errorf("%s：菜单没开在该开的那边 %v %v", x.what, at, end)
			continue
		}
		// 先看靠按钮的那条边，再看另一条。近的只挪那 4px，远的长过去
		near, far := math.Abs(float64(first.Y-end.Y)), math.Abs(float64(first.Y+first.H-end.Y-end.H))
		if x.up {
			near, far = far, near
		}
		if near > 4.5 || near >= far {
			t.Errorf("%s：从另一头长出来了，近边差 %.1f，远边差 %.1f", x.what, near, far)
		}
	}
}

// TestWaited：等 iCloud 等到了，工作台淡入接上；平时一闪就开，直接到位。
func TestWaited(t *testing.T) {
	g := open(t, setup{late: "还在从 iCloud 下载"})
	if err := g.tt.Click("不等了，直接开始"); err != nil {
		t.Fatal(err)
	}
	g.until("打开", func() bool { return g.s() != nil })
	if n := g.left(); n < 5000 {
		t.Errorf("没有淡入：%d", n)
	}
	g.root.Start(false)
	was := g.s()
	g.until("重新读", func() bool { return g.s() != was })
	// 小猫会换个姿势，不算
	if n := g.left(); n > 2000 {
		t.Errorf("没等也淡了一次：%d", n)
	}
}
