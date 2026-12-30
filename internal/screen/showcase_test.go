package screen

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"moon-workspace/internal/domain"
	"moon-workspace/internal/pomo"
	"moon-workspace/internal/session"
)

// README 里的图从这里画：真的界面，编的数据，不开窗口。跑 scripts/pictures.sh 重画。

const (
	showW, showH = 1200, 760
	// 窗口外面留给影子的，和窗口的圆角，单位都是两倍图的像素
	showPad, showRound = 88, 32
)

// framed 给画面加上窗口的圆角、红绿灯和影子，外面是透明的，放在深浅两种网页上都行。
func framed(m image.Image, dark bool) *image.NRGBA {
	b := m.Bounds()
	w, h := float64(b.Dx()), float64(b.Dy())
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx()+2*showPad, b.Dy()+2*showPad))
	// away 是到圆角框的距离，里面是负的
	away := func(x, y float64) float64 {
		dx, dy := math.Abs(x-w/2)-w/2+showRound, math.Abs(y-h/2)-h/2+showRound
		return math.Hypot(max(dx, 0), max(dy, 0)) + min(max(dx, dy), 0) - showRound
	}
	rim := color.NRGBA{0, 0, 0, 46}
	if dark {
		rim = color.NRGBA{255, 255, 255, 60}
	}
	lights := []color.NRGBA{{255, 95, 87, 255}, {254, 188, 46, 255}, {40, 200, 64, 255}}
	over := func(a, b color.NRGBA, k float64) color.NRGBA {
		k *= float64(b.A) / 255
		mix := func(x, y uint8) uint8 { return uint8(math.Round(float64(x)*(1-k) + float64(y)*k)) }
		return color.NRGBA{mix(a.R, b.R), mix(a.G, b.G), mix(a.B, b.B), 255}
	}
	for py := range out.Rect.Dy() {
		for px := range out.Rect.Dx() {
			x, y := float64(px-showPad)+.5, float64(py-showPad)+.5
			d := away(x, y)
			shade := .17 * math.Exp(-math.Pow(max(away(x, y-16)+20, 0)/42, 2))
			if d >= .5 {
				out.SetNRGBA(px, py, color.NRGBA{A: uint8(255 * shade)})
				continue
			}
			c := color.NRGBAModel.Convert(m.At(b.Min.X+int(x), b.Min.Y+int(y))).(color.NRGBA)
			for i, l := range lights {
				c = over(c, l, min(1, max(0, 12.5-math.Hypot(x-52-float64(i)*40, y-56))))
			}
			c = over(c, rim, min(1, max(0, 2+d)))
			if d > -.5 {
				in := .5 - d
				c.A = uint8(255 * (in + (1-in)*shade))
			}
			out.SetNRGBA(px, py, c)
		}
	}
	return out
}

func (g *stage) picture(name string, dark bool) {
	g.t.Helper()
	f, err := os.Create(filepath.Join(os.Getenv("SHOWCASE"), name+".png"))
	if err != nil {
		g.t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, framed(g.tt.Image(), dark)); err != nil {
		g.t.Fatal(err)
	}
}

// staged 是接了 AI、排好了今天的样子
func staged(t testing.TB, o setup) *stage {
	if os.Getenv("SHOWCASE") == "" {
		t.Skip("SHOWCASE=目录")
	}
	o.w, o.h, o.ai, o.real, o.name = showW, showH, true, true, "Moon"
	g := open(t, o)
	g.tt.SetScale(2)
	g.planned(nil,
		[2]string{"加上流星雨提醒", "下周就有一场象限仪流星雨，赶得上"},
		[2]string{"订周末露营的营地", "明天截止，五分钟就能订好"},
		[2]string{"写上架要用的介绍", "提醒做完就能送审"},
		[2]string{"给妈妈挑生日礼物", "寄过去要三天"},
		[2]string{"录第十二期", "周六前要录完"},
	)
	g.tap("对话")
	g.tap("今天的安排")
	g.arrange()
	return g
}

func TestShowcase(t *testing.T) {
	for _, dark := range []bool{false, true} {
		tint := map[bool]string{false: "light", true: "dark"}[dark]
		each := func(name string, o setup, do func(g *stage)) {
			t.Run(name+"-"+tint, func(t *testing.T) {
				o.dark = dark
				g := staged(t, o)
				do(g)
				g.tt.MoveTo(ui.Point{X: 600, Y: 100})
				g.wait(3 * time.Second)
				g.picture(name+"-"+tint, dark)
				g.clean()
			})
		}
		each("home", setup{moons: 3}, func(g *stage) { g.s().OpenChat(false) })
		each("plan", setup{}, func(*stage) {})
		each("tasks", setup{}, func(g *stage) { g.s().OpenChat(false); g.go_(session.Tasks) })
		each("project", setup{}, func(g *stage) {
			g.s().OpenChat(false)
			g.s().Go(session.Route{Page: session.Project, ID: g.find("观星手册")})
		})
		each("chat", setup{}, func(g *stage) {
			g.s().Back.Set(false)
			day := domain.AddDays(domain.ToDay(noon), 5)
			g.mind.set(func() {
				g.mind.turns = []string{calls(fmt.Sprintf(`[{"do":"finish","id":%q},{"do":"add_task","project":%q,"say":"再去郊外试用一晚","when":{"text":"周日","from":%q,"to":%q}},{"do":"edit_task","id":%q,"priority":"low"}]`,
					g.find("整理前十篇笔记"), g.find("观星手册"), day, day, g.find("给自行车打气")))}
			})
			g.rest()
			if err := g.tt.Click("问先做什么，或者说说进展"); err != nil {
				g.t.Fatal(err)
			}
			g.say("笔记校对完了。周日再去郊外试用一晚，打气不急")
		})
	}
}

// TestShowcaseFilm 是一个番茄钟从头到尾：水涨上来，到点退潮，多一枚小月亮。
func TestShowcaseFilm(t *testing.T) {
	g := staged(t, setup{moons: 2, dark: true})
	g.s().OpenChat(false)
	g.root.Command("pomo")
	g.s().StartPomo()
	g.tt.MoveTo(ui.Point{X: 500, Y: 700})
	n := 0
	snap := func() { g.picture(fmt.Sprintf("film-%03d", n), true); n++ }
	const rise = 46
	for range rise {
		g.skip(pomo.FocusFor/rise - time.Second)
		snap()
	}
	for g.pomo().State == pomo.Focus {
		g.tt.Advance(time.Second)
	}
	for range 40 {
		g.tt.Advance(100 * time.Millisecond)
		g.tt.Frame()
		snap()
	}
}
