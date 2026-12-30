package screen

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"moon-workspace/internal/domain"
	"moon-workspace/internal/pomo"
	"moon-workspace/internal/session"
)

// moonsOf 是今天早上做完的 n 个
func moonsOf(space string, n int) (out []pomo.Done) {
	for i := range n {
		out = append(out, pomo.Done{ID: fmt.Sprint("m", i), At: noon.Add(time.Duration(i-n) * 5 * time.Minute), Space: space})
	}
	return out
}

func (g *stage) pomo() pomo.Running { return g.root.Pomo.Run.Peek() }

// TestSeaPictures 把番茄钟的几个样子画出来给人看：走到几成、几枚小月亮、大中小窗口、深浅。
func TestSeaPictures(t *testing.T) {
	if os.Getenv("SHOTS") == "" {
		t.Skip("SHOTS=目录")
	}
	for _, win := range []struct {
		name string
		w, h float32
	}{{"大", 1600, 1000}, {"中", 1000, 700}, {"小", 720, 520}} {
		for tint, dark := range map[string]bool{"浅": false, "深": true} {
			for part := range 5 {
				g := open(t, setup{w: win.w, h: win.h, dark: dark, gone: max(time.Second, pomo.FocusFor*time.Duration(part)/4-3*time.Second), moons: 3})
				g.tt.SetScale(2)
				g.shot(fmt.Sprintf("海-%s%s-%03d", win.name, tint, part*25))
				if part == 2 {
					g.s().Go(session.Route{Page: session.Tasks})
					g.rest()
					g.shot(fmt.Sprintf("海-%s%s-任务", win.name, tint))
				}
				g.clean()
			}
		}
	}
}

// TestPomodoro 走一整个：打开面板，点开始，水涨，到点退潮、多一枚小月亮、问歇不歇，歇完又回到没开始。
func TestPomodoro(t *testing.T) {
	var rings []string
	g := open(t, setup{moons: 2})
	g.root.World.Ring = func(title, body string) { rings = append(rings, title+"："+body) }
	g.tap("番茄钟，专注 25 分钟")
	g.tap("开始")
	g.esc()
	if g.pomo().State != pomo.Focus || !g.has("番茄钟，还剩 25 分钟") {
		t.Fatal("没有开始")
	}
	if g.pomo().Task == "" {
		t.Error("没有记下做的是哪件")
	}
	g.wait(13 * time.Minute)
	if !g.has("番茄钟，还剩 12 分钟") {
		t.Error("剩余时间不对")
	}
	g.shot("番茄-13分")
	g.wait(12*time.Minute + time.Second)
	if g.pomo().State != pomo.Rang || len(g.s().Moons()) != 3 || !g.has("到点了，多了一枚小月亮") {
		t.Fatalf("没有到点：%+v", g.pomo())
	}
	g.wait(3 * time.Second)
	g.shot("番茄-到点")
	g.tap("歇 5 分钟")
	if g.pomo().State != pomo.Rest || g.has("到点了，多了一枚小月亮") {
		t.Fatal("没有去歇")
	}
	g.shot("番茄-歇着")
	g.wait(5*time.Minute + time.Second)
	if g.pomo().State != pomo.Idle || !g.has("歇好了") {
		t.Fatal("没有歇好")
	}
	g.shot("番茄-歇好")
	g.wait(stayRefused + time.Second)
	if g.has("歇好了") {
		t.Error("歇好了那句没有自己收")
	}
	if len(rings) != 2 || !strings.HasPrefix(rings[0], "到点了：多了") || !strings.HasPrefix(rings[1], "歇好了") {
		t.Errorf("叫人叫得不对：%q", rings)
	}
	g.clean()
}

// TestEbb：到点以后水是一点点退下去的，月亮从底下升起来，不是一下子没了。
func TestEbb(t *testing.T) {
	g := open(t, setup{gone: pomo.FocusFor - time.Second, moons: 2})
	for g.pomo().State == pomo.Focus {
		g.tt.Advance(50 * time.Millisecond)
	}
	// 右边一条里，水从多高开始
	top := func() int {
		m := g.tt.Image()
		x := m.Bounds().Dx() - 8
		dry := m.RGBAAt(x, 2)
		for y := range m.Bounds().Dy() {
			if m.RGBAAt(x, y) != dry {
				return y
			}
		}
		return m.Bounds().Dy()
	}
	// 照到点以后过了多久量，不照测试自己走了几步：机器忙的时候，发现到点会晚零点几秒
	var was []int
	for i := range 4 {
		g.tt.Advance(time.Duration(500+350*i)*time.Millisecond - g.root.Now().Sub(g.root.Pomo.Last().At))
		was = append(was, top())
		if len(was) == 2 {
			g.shot("番茄-退潮")
		}
	}
	for i := 1; i < len(was); i++ {
		if was[i] <= was[i-1] {
			t.Fatalf("水没有一路退下去：%v", was)
		}
	}
	if was[0] > 300 || was[3] < 600 {
		t.Fatalf("退得不对：%v", was)
	}
	// 新的那枚升到自己的位置就停，和一打开就有三枚的画面一样
	shine := func(g *stage) (n int) {
		at, m := moonSpots(1200, 800, 3)[2], g.tt.Image()
		for y := range int(moonBox) {
			for x := range int(moonBox) {
				if c := m.RGBAAt(int(at.x)+x, int(at.y)+y); c == (color.RGBA{0xf6, 0xeb, 0xcb, 255}) {
					n++
				}
			}
		}
		return n
	}
	half := shine(g)
	g.wait(time.Second)
	if done, want := shine(g), shine(open(t, setup{moons: 3})); want == 0 || done != want || half == done {
		t.Errorf("新的小月亮没有升到位：半路 %d，停下 %d，应该 %d", half, done, want)
	}
}

// TestStopPomo：中途停下，画面和没开始过一模一样；撤销碰不到小月亮。
func TestStopPomo(t *testing.T) {
	g := open(t, setup{moons: 2})
	snap := func() []uint8 { return append([]uint8{}, g.tt.Image().Pix...) }
	away := func() { g.tt.MoveTo(ui.Point{X: 600, Y: 700}); g.wait(4 * time.Second) }
	away()
	plain := snap()
	g.tap("番茄钟，专注 25 分钟")
	g.tap("开始")
	g.esc()
	g.wait(10 * time.Minute)
	steps := len(g.s().Bench.Peek().Changes)
	g.tap("番茄钟，还剩 15 分钟")
	g.tap("停下，这个不算")
	away()
	g.tt.Key(0, ui.KeyEscape)
	away()
	if g.pomo().State != pomo.Idle || len(g.s().Moons()) != 2 {
		t.Fatal("没有停下")
	}
	bad := 0
	for i, v := range snap() {
		if v != plain[i] {
			bad++
		}
	}
	if bad > 0 {
		g.shot("停下以后")
		t.Errorf("停下以后和原来差 %d 处", bad)
	}
	g.s().Run(domain.Op{Do: "task", SpaceID: g.s().Space().ID, Draft: &domain.Draft{Say: "一件"}})
	g.s().Undo()
	g.s().Undo()
	if len(g.s().Moons()) != 2 || steps > 0 && len(g.s().Bench.Peek().Changes) > steps {
		t.Error("撤销动到了小月亮，或者番茄钟占了撤销的位置")
	}
}

// TestSeaSleeps：窗口看不见时不画，回来直接是当时的样子。
func TestSeaSleeps(t *testing.T) {
	g := open(t, setup{gone: time.Minute})
	g.tt.SetWindowHidden(true)
	n := g.tt.Stats().Frames
	g.wait(23 * time.Minute)
	// 二十秒一次的是核对时间，不是海
	if d := g.tt.Stats().Frames - n; d > 80 {
		t.Errorf("收着 23 分钟画了 %d 次", d)
	}
	g.wait(time.Minute + time.Second)
	if g.pomo().State != pomo.Rang {
		t.Fatal("窗口收着时没有到点")
	}
	g.wait(time.Minute)
	g.tt.SetWindowHidden(false)
	g.tt.Frame()
	if d := g.sea(); d.level != 0 || d.next != 0 {
		t.Errorf("回来时还在退潮：%+v", d)
	}
}

// sea 是海眼下该是什么样
func (g *stage) sea() (d tide) {
	return tideAt(g.root.Now(), g.pomo(), g.root.Pomo.Last(), false)
}

// TestStillSea：减弱动态效果时，一分钟里画面不变，过了一分钟才换一张。
func TestStillSea(t *testing.T) {
	g := open(t, setup{still: true, gone: 10*time.Minute + 5*time.Second})
	one := append([]uint8{}, g.tt.Image().Pix...)
	diff := func() (n int) {
		for i, v := range g.tt.Image().Pix {
			if v != one[i] {
				n++
			}
		}
		return n
	}
	g.wait(30 * time.Second)
	if n := diff(); n > 0 {
		t.Errorf("半分钟里变了 %d 处", n)
	}
	g.wait(time.Minute)
	if diff() == 0 {
		t.Error("过了一分多钟，水没有涨")
	}
}

// TestMoonsStay：加第 n+1 枚，前 n 枚一枚都不动，也都在窗口里。
func TestMoonsStay(t *testing.T) {
	for _, at := range [][2]float64{{1600, 1000}, {1280, 860}, {720, 520}, {480, 640}, {2560, 1300}} {
		for n := range len(moonSeats) {
			a, b := moonSpots(at[0], at[1], n), moonSpots(at[0], at[1], n+1)
			if len(b) != n+1 || b[n].x < 0 || b[n].x+moonBox > at[0] || b[n].y < BarTall || b[n].y+moonBox > at[1] {
				t.Fatalf("%v 第 %d 枚没放好：%v", at, n+1, b[len(b)-1])
			}
			for i := range a {
				if a[i] != b[i] {
					t.Errorf("%v 加第 %d 枚时，第 %d 枚从 %v 挪到 %v", at, n+1, i+1, a[i], b[i])
				}
			}
		}
	}
	if n := len(moonSpots(1280, 860, 99)); n != len(moonSeats) {
		t.Errorf("太多时画了 %d 枚", n)
	}
}

func lum(c color.RGBA) float64 {
	f := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= .04045 {
			return x / 12.92
		}
		return math.Pow((x+.055)/1.055, 2.4)
	}
	return .2126*f(c.R) + .7152*f(c.G) + .0722*f(c.B)
}

func ratio(a, b color.RGBA) float64 {
	x, y := lum(a), lum(b)
	return (max(x, y) + .05) / (min(x, y) + .05)
}

// TestSeaInks：衬在海和小月亮上，每种字都还有 4.5:1。
func TestSeaInks(t *testing.T) {
	light, dark := themes(false)
	for side, th := range []*ui.Theme{light, dark} {
		for name, back := range map[string]s.Color{"水": seaDeep, "花纹": seaLine, "小月亮": moonPale, "小月亮的亮处": moonGlow, "小月亮的边": moonDusk, "环形山": moonPit} {
			l, d, _ := back.Pair()
			bg := []s.Color{l, d}[side]
			for ink, c := range map[string]s.Color{"正文": th.Text, "次要": th.TextMuted, "最淡": th.Warning, "蓝": th.Accent, "红": th.Danger} {
				if r := ratio(color.RGBA{c.R, c.G, c.B, 255}, color.RGBA{bg.R, bg.G, bg.B, 255}); r < 4.5 {
					t.Errorf("%s字在%s上只有 %.2f", ink, name, r)
				}
			}
		}
	}
}

// TestSeaRead：有海和没有海各画一张，逐像素比：每段字照真的画出来的颜色算，都还有 4.5:1；实心的字和线没被盖住。
func TestSeaRead(t *testing.T) {
	wins := [][2]float32{{1000, 700}}
	if os.Getenv("ALL") != "" {
		wins = [][2]float32{{1600, 1000}, {1000, 700}, {720, 520}}
	}
	texts, worst, where := 0, 99.0, ""
	for _, win := range wins {
		for _, dark := range []bool{false, true} {
			for _, page := range []session.Page{session.Home, session.Tasks, session.All, session.Mindset, session.Project, session.Task} {
				label := fmt.Sprintf("%v 深=%v %s", win, dark, page)
				shot := func(o setup) (*image.RGBA, *stage) {
					o.w, o.h, o.dark, o.fresh = win[0], win[1], dark, rich
					g := open(t, o)
					to, wb := session.Route{Page: page}, g.s().Bench.Peek()
					if page == session.Project || page == session.Task {
						p := wb.Projects.All()
						i := slices.IndexFunc(p, func(p *domain.Project) bool { return p.SpaceID == wb.Active })
						if to.ID = p[i].ID; page == session.Task {
							to.ID = wb.TasksOf(to.ID)[0].ID
						}
					}
					g.s().Go(to)
					g.rest()
					g.tt.SetScale(2)
					return g.tt.Image(), g
				}
				plain, _ := shot(setup{})
				with, g := shot(setup{gone: pomo.FocusFor - 80*time.Second, moons: 16})
				bg := plain.RGBAAt(plain.Bounds().Dx()*2/3, plain.Bounds().Dy()-3)
				for i := 0; i < len(plain.Pix); i += 4 {
					a, b := color.RGBA{plain.Pix[i], plain.Pix[i+1], plain.Pix[i+2], 255}, color.RGBA{with.Pix[i], with.Pix[i+1], with.Pix[i+2], 255}
					x, y := i/4%plain.Bounds().Dx()/2, i/4/plain.Bounds().Dx()/2
					// 顶栏里那扇小圆窗本来就不一样
					if a != b && ratio(a, bg) > 7 && ratio(a, b) > 1.35 && y > BarTall {
						t.Errorf("%s：(%d,%d) 被盖住了，%v→%v", label, x, y, a, b)
						break
					}
				}
				for _, x := range g.tt.Texts() {
					r, ok := g.tt.Find(x)
					box := image.Rect(int(r.X*2), int(r.Y*2), int((r.X+r.W)*2), int((r.Y+r.H)*2)).Intersect(plain.Bounds())
					if !ok || r.W < 2 || r.Y < BarTall || box.Empty() {
						continue
					}
					count := map[color.RGBA]int{}
					for y := box.Min.Y; y < box.Max.Y; y++ {
						for q := box.Min.X; q < box.Max.X; q++ {
							count[plain.RGBAAt(q, y)]++
						}
					}
					var flat color.RGBA
					for c, n := range count {
						if n > count[flat] {
							flat = c
						}
					}
					ink, far := flat, 1.0
					for c := range count {
						if k := ratio(c, flat); k > far {
							ink, far = c, k
						}
					}
					if far < 4.5 {
						continue
					}
					texts++
					was, own := worst, 99.0
					for y := box.Min.Y; y < box.Max.Y; y++ {
						for q := box.Min.X; q < box.Max.X; q++ {
							if plain.RGBAAt(q, y) == flat {
								if k := ratio(ink, with.RGBAAt(q, y)); k < own {
									own = k
								}
							}
						}
					}
					if own < was {
						worst, where = own, label+" "+x
					}
					if own < 4.5 {
						t.Errorf("%s：%q 从 %.2f 变成 %.2f，底色 %v，字 %v", label, x, far, own, flat, ink)
					}
				}
			}
		}
	}
	t.Logf("看了 %d 段字，最低 %.2f：%s", texts, worst, where)
	if texts < 100 {
		t.Error("没看到几段字")
	}
}
