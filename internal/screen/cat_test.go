package screen

import (
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"moon-workspace/internal/session"
)

var catMoods = []session.Mood{
	session.MoodRest, seeMood, alertMood, petMood, session.MoodThink, session.MoodWrite, session.MoodWork,
	session.MoodDream, session.MoodAsk, session.MoodNews, session.MoodFailed, session.MoodOff, openMood,
}

// TestCatPoses：每种样子都不一样，用的都是有颜色的格子；没在忙就停得下来。
func TestCatPoses(t *testing.T) {
	seen := map[catPic]session.Mood{}
	for _, m := range catMoods {
		g, _ := catPose(m, look{}, 0, 0)
		if was, ok := seen[g]; ok {
			t.Errorf("%s 和 %s 画得一样", m, was)
		}
		seen[g] = m
		busy := m == session.MoodThink || m == session.MoodWrite || m == session.MoodWork || m == session.MoodDream
		for at := range 200 {
			for lid := range 3 {
				g, next := catPose(m, look{at%3 - 1, at/3%3 - 1}, float64(at)*50, lid)
				if next <= 0 {
					t.Fatalf("%s 没有往前走：%v", m, next)
				}
				if at > 100 && math.IsInf(next, 1) == busy {
					t.Fatalf("%s 过了一会儿，还画不画：%v", m, next)
				}
				for _, row := range g {
					for _, c := range row {
						if _, ok := catInks[c]; c != 0 && !ok {
							t.Fatalf("%s 里有不认识的格子 %q", m, c)
						}
					}
				}
			}
		}
	}
}

// TestCatArt：头和身子左右一样，每一行一样长，眼睛不会画出脸去。
func TestCatArt(t *testing.T) {
	for name, rows := range map[string][]string{"头": catHead, "坐": catSit, "趴": catLie, "桌子": catDesk, "耷着的耳朵": catEars} {
		for j, row := range rows {
			if len(row) != catCols-catLeft {
				t.Errorf("%s第 %d 行有 %d 格", name, j, len(row))
				continue
			}
			for i := range len(row) {
				if a, b := row[i], row[len(row)-1-i]; (a == '#') != (b == '#') || (a == '.' || a == ' ') != (b == '.' || b == ' ') {
					t.Errorf("%s的 (%d,%d) 左右不一样", name, i, j)
				}
			}
		}
	}
	for _, m := range catMoods {
		for at := range 9 {
			for lid := range 3 {
				g, _ := catPose(m, look{at%3 - 1, at/3 - 1}, 0, lid)
				for j, row := range g {
					for i := catLeft; i < catCols; i++ {
						inside := i > catLeft && i < catCols-1 && j > 0 && j < catRows-1
						if c := row[i]; (c == 'e' || c == 'l' || c == 'p') && !(inside && row[i-1] != 0 && row[i+1] != 0 && g[j-1][i] != 0 && g[j+1][i] != 0) {
							t.Fatalf("%s 的 %q 画到边上了：(%d,%d)", m, c, i, j)
						}
					}
				}
			}
		}
	}
}

// TestCatBlink：换姿势都藏在眨眼里，眨完就是新样子。
func TestCatBlink(t *testing.T) {
	for _, from := range catMoods {
		for _, to := range catMoods {
			if from == to {
				continue
			}
			steps, since := 0, 0.0
			for ; since < lidDown+lidHold+lidUp; steps++ {
				_, now, next := catBlink(from, to, since, 0, look{})
				if want := map[bool]session.Mood{true: from, false: to}[since < lidDown]; now != want {
					t.Fatalf("%s 到 %s，%v 毫秒时是 %s", from, to, since, now)
				}
				since += next
			}
			if steps > 12 {
				t.Errorf("%s 到 %s 画了 %d 次", from, to, steps)
			}
		}
	}
}

// TestCatMinds：远远就看过来，靠近就笑，摸到就眯眼，走远了接着打盹；停下来以后不再画。
func TestCatMinds(t *testing.T) {
	g := open(t, setup{ai: true})
	at := g.box("对话")
	x, y := at.X+at.W/2, at.Y+at.H/2
	stop := func(where string) {
		t.Helper()
		g.tt.Advance(3 * time.Second)
		g.rest()
		if g.tt.FrameRequested() {
			t.Error(where + "还在画")
		}
	}
	look := func(name string) image.Image { stop(name); g.shot("猫" + name); return g.tt.Image() }
	same := func(a, b image.Image) bool {
		k := int(g.tt.Image().Bounds().Dx() / 1200)
		for j := int(at.Y) * k; j < int(at.Y+at.H)*k; j++ {
			for i := int(at.X) * k; i < int(at.X+at.W)*k; i++ {
				if a.At(i, j) != b.At(i, j) {
					return false
				}
			}
		}
		return true
	}
	far := look("平时")
	g.tt.MoveTo(ui.Point{X: at.X - 250, Y: y})
	seen := look("远远看见")
	g.tt.MoveTo(ui.Point{X: at.X - 60, Y: y})
	left := look("靠近")
	g.tt.MoveTo(ui.Point{X: x, Y: at.Y - 60})
	up := look("上面")
	g.tt.MoveTo(ui.Point{X: x, Y: y})
	pet := look("摸到")
	g.tt.MoveTo(ui.Point{X: at.X - 330, Y: y})
	if !same(look("退到边上"), seen) {
		t.Error("还没走远就不看了")
	}
	g.tt.MoveTo(ui.Point{X: 300, Y: 300})
	back := look("走远")
	for _, p := range []struct {
		name string
		a, b image.Image
	}{{"远远的没睁眼", far, seen}, {"靠近没笑", seen, left}, {"没看上面", left, up}, {"摸到没眯眼", up, pet}} {
		if same(p.a, p.b) {
			t.Error(p.name)
		}
	}
	if !same(far, back) {
		t.Error("走远了没有回到平时")
	}
}

// TestCatSheet 把各种样子排在一张图上，给了 SHOTS 目录才存。
func TestCatSheet(t *testing.T) {
	dir := os.Getenv("SHOTS")
	if dir == "" {
		t.Skip("没给 SHOTS")
	}
	for _, dark := range []bool{false, true} {
		light, night := themes(false)
		tt := ui.NewTesterWith(func() {
			ui.Current().SetThemes(light, night)
			ui.Row().Style(s.Wrap(true), s.Gap(24), s.Padding(24), s.Background(bgCanvas), s.Size(s.Fill)).Children(func() {
				for _, m := range catMoods {
					ui.Box().Style(s.Size(catWide, catTall)).Draw(func(p *ui.Painter, r ui.Rect) {
						g, _ := catPose(m, look{}, 500, 0)
						g.draw(p, float64(r.X), float64(r.Y), catInk(m))
					})
				}
			})
		}, 408, 312, ui.TesterOptions{Now: noon, Dark: dark})
		tt.SetScale(4)
		tt.Frame()
		name := map[bool]string{false: "小猫", true: "小猫深"}[dark]
		save(t, filepath.Join(dir, name+".png"), tt.Image())
		tt.Close()
	}
}

func save(t *testing.T, path string, img image.Image) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}
