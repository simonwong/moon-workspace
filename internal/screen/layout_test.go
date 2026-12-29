package screen

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"moon-workspace/internal/domain"
	"moon-workspace/internal/session"
)

var sets = []struct {
	name  string
	fresh func(time.Time) *domain.Bench
}{{"难", worst}, {"很长", long}, {"很忙", moods(4)}, {"丰富", rich}, {"一件", one}, {"空的", blanked}, {"很多", heavy}}

// spill 是横着跑出窗口的字
func (g *stage) spill(w float32) []string {
	var out []string
	for _, x := range g.tt.Texts() {
		// 能自己横着滚的不算：空间切换、配置
		if r, ok := g.tt.Find(x); ok && r.W > 0 && (r.X+r.W > w+1 || r.X < -1) && !strings.Contains(x, "mcp") && r.Y > BarTall {
			out = append(out, fmt.Sprintf("%.14s %v", x, r))
		}
	}
	return out
}

func (g *stage) moonAt() ui.Rect {
	for _, a := range g.tt.AccessAll() {
		if strings.HasPrefix(a.Name, "全部任务。") || strings.HasPrefix(a.Name, "回首页。") {
			return a.Bounds
		}
	}
	return ui.Rect{}
}

// TestHard：真会出现、但最难摆的内容，每页在几种窗口里都走一遍。
func TestHard(t *testing.T) {
	for _, set := range sets {
		if testing.Short() && set.name == "很多" {
			continue
		}
		t.Run(set.name, func(t *testing.T) {
			g := open(t, setup{fresh: set.fresh})
			wb := g.s().Bench.Peek()
			routes := []session.Route{{Page: session.Home}, {Page: session.Tasks}, {Page: session.All}, {Page: session.Mindset}, {Page: session.Ended}, {Page: session.Spaces}, {Page: session.Settings}}
			if p := wb.Projects.All(); len(p) > 0 {
				i := slices.IndexFunc(p, func(p *domain.Project) bool { return p.SpaceID == wb.Active })
				routes = append(routes, session.Route{Page: session.Project, ID: p[i].ID})
				routes = append(routes, session.Route{Page: session.Task, ID: wb.TasksOf(p[i].ID)[0].ID})
			}
			for _, r := range routes {
				g.go_(session.Home)
				g.s().Go(r)
				for _, at := range [][2]float32{{1280, 860}, {720, 520}, {480, 640}, {2560, 1300}} {
					g.tt.Resize(at[0], at[1])
					g.rest()
					where := fmt.Sprintf("%s %s %v×%v", set.name, r.Page, at[0], at[1])
					if bad := g.spill(at[0]); len(bad) > 0 {
						t.Errorf("%s 撑出窗口：%q", where, bad[:min(3, len(bad))])
					}
					g.shot("难-" + strings.ReplaceAll(where, " ", "-"))
				}
			}
			g.clean()
		})
	}
}

// TestOneScreen：首页正好一屏，看得见的都是整个的，也没有被眼睛盖住的。
func TestOneScreen(t *testing.T) {
	for _, set := range sets {
		for _, space := range []string{"", "跳过提议"} {
			if space != "" && set.name != "难" {
				continue
			}
			g := open(t, setup{fresh: set.fresh})
			if space != "" {
				for _, sp := range g.s().Bench.Peek().SpaceList() {
					if sp.Name == space {
						g.s().Visit(sp.ID, session.Home)
					}
				}
				g.rest()
			}
			for _, at := range [][2]float32{{720, 520}, {1280, 520}, {1600, 520}, {720, 860}, {1000, 640}, {1280, 700}, {1280, 760}, {1280, 860}, {2560, 1300}} {
				g.tt.Resize(at[0], at[1])
				g.rest()
				where := fmt.Sprintf("%s%s %v×%v", set.name, space, at[0], at[1])
				eye := g.box(g.eyes())
				d := g.s().Bench.Peek().DayIn(g.s().Space(), g.s().Now.Peek())
				seen := 0
				for _, a := range g.tt.AccessAll() {
					if a.Role != ui.RoleButton || a.Bounds.Y < BarTall || strings.HasPrefix(a.Name, "对话") || strings.HasPrefix(a.Name, "全部任务。") {
						continue
					}
					r, _ := g.tt.Find(a.Name)
					if r.Y+r.H > at[1] {
						t.Errorf("%s：%s 压到底边 %v", where, a.Name, r)
					}
					if r.X+r.W > eye.X && r.Y+r.H > eye.Y {
						t.Errorf("%s：%s 被眼睛盖住 %v", where, a.Name, r)
					}
				}
				for _, l := range d.Asks {
					if g.has(l.Ask.Say) {
						seen++
					}
				}
				if len(d.Asks) > 0 && seen == 0 {
					t.Errorf("%s：有要你定的，至少露出一件", where)
				}
				g.tt.Scroll(ui.Point{X: 400, Y: 300}, 0, 200)
				if g.rest(); g.y() != 0 {
					t.Errorf("%s：首页不该滚", where)
				}
			}
			g.clean()
		}
	}
	// 拖窗口高矮时不忽然跳
	g := open(t, setup{fresh: days})
	last := float32(0)
	for h := float32(520); h <= 900; h += 10 {
		g.tt.Resize(1280, h)
		g.tt.Frame()
		y := g.box("相册").Y
		if last > 0 && abs(y-last) > 14 {
			t.Errorf("高 %v 时跳了 %v", h, y-last)
		}
		last = y
	}
}

// TestMoonClear：滚到哪里，月亮都不盖着字，四周还空 4px。
func TestMoonClear(t *testing.T) {
	for _, set := range sets {
		g := open(t, setup{fresh: set.fresh})
		for _, at := range [][2]float32{{720, 520}, {860, 620}, {981, 700}, {1280, 860}, {1920, 1080}} {
			g.tt.Resize(at[0], at[1])
			for _, p := range []session.Page{session.Home, session.Tasks, session.All, session.Ended, session.Mindset, session.Spaces, session.Settings} {
				g.go_(p)
				last := float32(-1)
				for range 6 {
					y := g.y()
					if y == last {
						break
					}
					last = y
					var moon ui.Rect
					for _, a := range g.tt.AccessAll() {
						if strings.HasPrefix(a.Name, "全部任务。") || strings.HasPrefix(a.Name, "回首页。") {
							moon = a.Bounds
						}
					}
					full := clamp(min(.093*at[1], .078*at[0]), 56, 80)
					x, mid, r := moon.X+moon.W/2, moon.Y+moon.H/2, moon.W/2*full/(full+2*moonPad)+4
					for _, a := range g.tt.AccessAll() {
						b := a.Bounds
						if a.Role != ui.RoleText && a.Role != ui.RoleHeading && a.Role != ui.RoleLink || b.Y < BarTall || b.W < 1 || a.Name == "" {
							continue
						}
						dx, dy := max(b.X-x, 0, x-b.X-b.W), max(b.Y+2-mid, 0, mid-b.Y-b.H+2)
						if dx*dx+dy*dy < r*r {
							t.Errorf("%s %s %v×%v 滚 %v：月亮盖住 %q %v", set.name, p, at[0], at[1], y, a.Name, b)
						}
					}
					if p == session.Home {
						break
					}
					g.tt.Scroll(ui.Point{X: at[0] / 2, Y: at[1] / 2}, 0, 32)
					g.rest()
				}
			}
		}
		g.clean()
	}
}

// TestMotion：键盘引出的直接到位，鼠标引出的不超过 0.3 秒。
func TestMotion(t *testing.T) {
	g := open(t, setup{ai: true})
	g.wait(3 * time.Second)
	same := func(what string, act func()) {
		t.Helper()
		g.rest()
		act()
		g.tt.Frame()
		g.tt.Frame()
		one := g.places()
		g.rest()
		if two := g.places(); one != two {
			t.Errorf("%s 没有直接到位\n%s\n%s", what, one, two)
		}
	}
	key := func(mods ui.Modifiers, k ui.Key) func() { return func() { g.tt.Key(mods, k) } }
	same("⌘F 打开搜索", key(ui.Super, ui.KeyF))
	same("Esc 收起搜索", key(0, ui.KeyEscape))
	same("⌘N 打开对话", key(ui.Super, ui.KeyN))
	same("Esc 收起对话", key(0, ui.KeyEscape))
	g.s().Open(session.Task, g.find("加上结束时的提示音"))
	same("S 打开菜单", key(0, ui.KeyS))
	same("Esc 收起菜单", key(0, ui.KeyEscape))
	same("Esc 回首页", key(0, ui.KeyEscape))

	for _, still := range []bool{false, true} {
		g := open(t, setup{ai: true, still: still})
		g.wait(3 * time.Second)
		for _, name := range []string{"对话", "关闭对话", "搜索", "番茄钟", "状态：开发"} {
			g.rest()
			if err := g.tt.Click(name); err != nil {
				t.Fatal(err)
			}
			g.tt.Advance(340 * time.Millisecond)
			one := g.places()
			g.tt.Advance(time.Second)
			if two := g.places(); one != two {
				t.Errorf("点%s 超过 0.3 秒还在动\n%s\n%s", name, one, two)
			}
		}
	}
}

// places 是画面上每样东西在哪
func (g *stage) places() string {
	var out strings.Builder
	for _, a := range g.tt.AccessAll() {
		if a.Bounds.H > 0 {
			fmt.Fprintf(&out, "%.12s %.0f %.0f %.0f %.0f\n", a.Name, a.Bounds.X, a.Bounds.Y, a.Bounds.W, a.Bounds.H)
		}
	}
	return out.String()
}

// TestSpeed：用了几年以后，点下去到画出来也不能让人觉得慢。
func TestSpeed(t *testing.T) {
	if os.Getenv("SPEED") == "" {
		t.Skip("加上 SPEED=1 单独跑：和别的一起跑、带 -race 时量不准")
	}
	g := open(t, setup{fresh: heavy})
	took := func(what string, act func()) {
		var all []time.Duration
		for range 3 {
			g.go_(session.Home)
			at := time.Now()
			act()
			g.tt.Frame()
			all = append(all, time.Since(at))
		}
		slices.Sort(all)
		t.Logf("%s %v", what, all[1])
		if all[1] > 150*time.Millisecond {
			t.Errorf("%s 用了 %v", what, all[1])
		}
	}
	took("全部任务", func() { g.s().Go(session.Route{Page: session.Tasks}) })
	took("全部项目", func() { g.s().Go(session.Route{Page: session.All}) })
	took("搜索一个字", func() { g.s().Seek("进") })
	g.s().Unseek()
	took("撤销", func() {
		g.s().Run(domain.Op{Do: "task", SpaceID: g.s().Space().ID, Draft: &domain.Draft{Say: "一件"}})
		g.s().Undo()
	})
	g.tap("对话，没接 AI")
	took("打一个字", func() { g.tt.Type("字") })
}
