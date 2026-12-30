package screen

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"moon-workspace/internal/pomo"
)

// skip 过一段很长的时间。窗口先收着，计时照走，只是不一帧一帧地画
func (g *stage) skip(d time.Duration) {
	g.tt.SetWindowHidden(true)
	g.tt.Advance(d)
	g.tt.SetWindowHidden(false)
	g.rest()
}

// panelAt 打开面板，停在某个样子。
func panelAt(t testing.TB, name string, dark bool, o setup) *stage {
	o.dark = dark
	if o.w == 0 {
		o.w, o.h = 1000, 700
	}
	g := open(t, o)
	g.tt.SetScale(2)
	p := g.root.Pomo
	switch name {
	case "专注", "暂停", "到点", "休息":
		g.s().StartPomo()
		g.skip(12*time.Minute + 24*time.Second)
	}
	switch name {
	case "暂停":
		p.Hold()
	case "到点", "休息":
		g.skip(12*time.Minute + 37*time.Second)
	}
	if name == "休息" {
		p.Rest()
		g.wait(105 * time.Second)
	}
	g.root.Command("pomo")
	g.tt.MoveTo(ui.Point{X: 500, Y: 600})
	g.wait(4 * time.Second)
	return g
}

// cut 是面板那一块，四边多留一点影子
func (g *stage) cut(pad int) *image.RGBA {
	g.t.Helper()
	a, ok := g.tt.AccessByRole(ui.RoleDialog, "番茄钟")
	if !ok {
		g.t.Fatal("面板没开")
	}
	b := a.Bounds
	r := image.Rect(int(b.X)*2-pad*2, int(b.Y)*2-pad*2, int(b.X+b.W)*2+pad*2, int(b.Y+b.H)*2+pad*2)
	m := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(m, m.Bounds(), g.tt.Image(), r.Min, draw.Src)
	return m
}

func savePNG(t testing.TB, m image.Image, name string) {
	t.Helper()
	f, err := os.Create(filepath.Join(os.Getenv("SHOTS"), name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, m); err != nil {
		t.Fatal(err)
	}
}

var panelLooks = []struct {
	name string
	o    setup
}{{"没开始", setup{}}, {"专注", setup{moons: 2}}, {"暂停", setup{moons: 2}}, {"到点", setup{moons: 2}}, {"休息", setup{moons: 2}}, {"满了", setup{moons: 8}}}

// TestPomoPanelPictures 把面板的六个样子画出来给人看。
func TestPomoPanelPictures(t *testing.T) {
	if os.Getenv("SHOTS") == "" {
		t.Skip("SHOTS=目录")
	}
	for _, dark := range []bool{false, true} {
		for _, l := range panelLooks {
			t.Run(l.name, func(t *testing.T) {
				g := panelAt(t, l.name, dark, l.o)
				tint := map[bool]string{false: "浅", true: "深"}[dark]
				savePNG(t, g.cut(16), "面板-"+l.name+tint)
				g.clean()
			})
		}
	}
}

// sheet 把几张图拼成一张，每张下面写一句。
func sheet(t testing.TB, out string, cols int, cells [][2]string) {
	t.Helper()
	b, err := os.Open(filepath.Join(os.Getenv("SHOTS"), cells[0][0]+".png"))
	if err != nil {
		t.Skip(err)
	}
	c, _ := png.DecodeConfig(b)
	b.Close()
	w, h := float32(c.Width)/2, float32(c.Height)/2
	rows := (len(cells) + cols - 1) / cols
	const gap, line = 20, 26
	tt := ui.NewTesterWith(func() {
		light, _ := themes(false)
		ui.Current().SetTheme(light)
		ui.Column().Style(s.Size(s.Fill), s.Background(s.Hex("#e4e6ea")), s.Padding(gap), s.Gap(gap)).Children(func() {
			for r := range rows {
				ui.Row().Style(s.Gap(gap)).Children(func() {
					for _, c := range cells[r*cols : min(len(cells), (r+1)*cols)] {
						b, err := os.ReadFile(filepath.Join(os.Getenv("SHOTS"), c[0]+".png"))
						if err != nil {
							t.Fatal(err)
						}
						bmp, err := ui.DecodeBitmap(b)
						if err != nil {
							t.Fatal(err)
						}
						ui.Column().Style(s.Gap(6), s.Width(w)).Children(func() {
							ui.Image(bmp).Style(s.Width(w), s.Height(h), s.Radius(12))
							ui.Text(c[1]).Style(s.FontSize(13), s.FixedLineHeight(20), s.TextColor(s.Hex("#1c1d22")))
						})
					}
				})
			}
		})
	}, float32(cols)*(w+gap)+gap, float32(rows)*(h+line+gap)+gap, ui.TesterOptions{Now: noon})
	defer tt.Close()
	tt.SetScale(2)
	for range 5 {
		tt.Frame()
	}
	savePNG(t, tt.Image(), out)
}

func TestPomoPanelSheet(t *testing.T) {
	if os.Getenv("SHOTS") == "" {
		t.Skip("SHOTS=目录")
	}
	for _, tint := range []string{"浅", "深"} {
		var cells [][2]string
		for _, l := range panelLooks {
			cells = append(cells, [2]string{"面板-" + l.name + tint, l.name})
		}
		sheet(t, "六个样子-"+tint, 3, cells)
	}
}

// TestPomoPanelMore：到点落下来的那一下、指着看、过了八个、放在整个窗口里。
func TestPomoPanelMore(t *testing.T) {
	if os.Getenv("SHOTS") == "" {
		t.Skip("SHOTS=目录")
	}
	for tint, dark := range map[string]bool{"浅": false, "深": true} {
		// 放在整个窗口里，真实大小
		g := panelAt(t, "专注", dark, setup{moons: 2, w: 1200, h: 800})
		savePNG(t, g.tt.Image(), "窗口里-专注"+tint)
		g = panelAt(t, "暂停", dark, setup{moons: 10})
		savePNG(t, g.cut(16), "面板-第十一个"+tint)
		b, _ := g.tt.AccessByRole(ui.RoleDialog, "番茄钟")
		g.tt.MoveTo(ui.Point{X: b.Bounds.X + 250, Y: b.Bounds.Y + b.Bounds.H - 30})
		g.wait(time.Second)
		savePNG(t, g.cut(16), "面板-指着停下"+tint)
		g = panelAt(t, "休息", dark, setup{moons: 2})
		b, _ = g.tt.AccessByRole(ui.RoleDialog, "番茄钟")
		x, y := seatAt(2)
		g.tt.MoveTo(ui.Point{X: b.Bounds.X + float32(x), Y: b.Bounds.Y + float32(y)})
		g.wait(time.Second)
		savePNG(t, g.cut(16), "面板-指着月亮"+tint)
		sheet(t, "另外几个样子-"+tint, 3, [][2]string{
			{"面板-指着月亮" + tint, "指着一枚：亮一下，下面写是哪一次"}, {"面板-指着停下" + tint, "指着“停下”，先说清楚后果"}, {"面板-第十一个" + tint, "第 11 个，停着：前四枚收成一排小点"},
		})
	}
	// 月出：从刚开始到快结束
	for tint, dark := range map[string]bool{"浅": false, "深": true} {
		var cells [][2]string
		for i, m := range []int{0, 6, 12, 18, 24} {
			g := open(t, setup{gone: time.Duration(m)*time.Minute + 30*time.Second, moons: 1, w: 1000, h: 700, dark: dark})
			g.tt.SetScale(2)
			g.root.Command("pomo")
			g.wait(4 * time.Second)
			name := fmt.Sprint("月出-", i, tint)
			savePNG(t, g.cut(16), name)
			cells = append(cells, [2]string{name, []string{"刚开始", "走了四分之一", "走了一半", "走了四分之三", "最后半分钟"}[i]})
		}
		sheet(t, "月出-"+tint, 5, cells)
	}
}

// TestPomoPanelFilm 把到点那一下一帧一帧存下来。
func TestPomoPanelFilm(t *testing.T) {
	dir := os.Getenv("FILM")
	if dir == "" {
		t.Skip("FILM=目录")
	}
	g := open(t, setup{gone: 24*time.Minute + 53*time.Second, moons: 2, w: 1000, h: 700, dark: os.Getenv("DARK") != ""})
	g.tt.SetScale(2)
	g.root.Command("pomo")
	g.tt.MoveTo(ui.Point{X: 500, Y: 600})
	g.wait(3500 * time.Millisecond)
	n, was := 0, os.Getenv("SHOTS")
	defer os.Setenv("SHOTS", was)
	os.Setenv("SHOTS", dir)
	for range 270 {
		g.tt.Advance(17 * time.Millisecond)
		savePNG(t, g.cut(16), fmt.Sprintf("%04d", n))
		n++
	}
}

// TestPomoPanelKeys：只用键盘走完一轮：打开、开始、暂停、继续、到点歇、不歇了，焦点一直在面板里；Esc 收起，焦点回到小圆窗。
func TestPomoPanelKeys(t *testing.T) {
	g := open(t, setup{})
	if err := g.tt.Focus("番茄钟，专注 25 分钟"); err != nil {
		t.Fatal(err)
	}
	at := func(want pomo.State, on string) {
		t.Helper()
		if g.pomo().State != want || !g.focused(on) {
			t.Fatalf("现在是 %q，焦点在 %q；要的是 %q、%q", g.pomo().State, g.focus(), want, on)
		}
	}
	g.enter()
	at(pomo.Idle, "开始")
	g.enter()
	at(pomo.Focus, "暂停")
	g.skip(5 * time.Minute)
	g.enter()
	at(pomo.Held, "继续")
	g.skip(time.Hour)
	if !g.has("20:00") && !g.has("19:59") && !g.has("19:58") {
		t.Error("停着时钟还在走")
	}
	g.enter()
	at(pomo.Focus, "暂停")
	g.key(0, ui.KeyTab)
	if !g.focused("停下，这个不算") || !g.has("停下的话，这个不算") {
		t.Errorf("Tab 到了 %q", g.focus())
	}
	g.skip(20*time.Minute + time.Second)
	at(pomo.Rang, "歇 5 分钟")
	// 面板开着，小猫旁边不再问一遍
	if g.has("到点了，多了一枚小月亮") {
		t.Error("同一句问了两处")
	}
	g.key(0, ui.KeyTab)
	g.key(0, ui.KeyTab)
	if !g.focused("不歇了") {
		t.Errorf("Tab 到了 %q", g.focus())
	}
	g.esc()
	if _, ok := g.tt.AccessByRole(ui.RoleDialog, "番茄钟"); ok || !g.focused("番茄钟，到点了") {
		t.Errorf("没有收起来，焦点在 %q", g.focus())
	}
	if !g.has("到点了，多了一枚小月亮") {
		t.Error("面板收了，小猫旁边该问")
	}
	g.clean()
}

// TestPomoPanelStill：停着时画面不变；减弱动态效果时，专注中的窗里也不动，只有钟在走。
func TestPomoPanelStill(t *testing.T) {
	g := panelAt(t, "暂停", false, setup{})
	one := g.cut(0)
	g.wait(30 * time.Second)
	if !slices.Equal(one.Pix, g.cut(0).Pix) {
		t.Error("停着时还在动")
	}
	g = panelAt(t, "专注", false, setup{still: true})
	pool := func() (out []uint8) {
		m := g.cut(0)
		for y := 160; y < 250; y++ {
			out = append(out, m.Pix[y*m.Stride:y*m.Stride+m.Stride]...)
		}
		return out
	}
	was := pool()
	g.wait(10 * time.Second)
	if !slices.Equal(was, pool()) {
		t.Error("减弱动态效果时窗里还在动")
	}
}

// TestPomoPanelThrift：平时一秒只画几下；停着、窗口看不见时不画。
func TestPomoPanelThrift(t *testing.T) {
	for _, c := range []struct {
		name   string
		hidden bool
		most   int
	}{{"没开始", false, 40}, {"专注", false, 480}, {"到点", false, 120}, {"休息", false, 480}, {"暂停", false, 5}, {"专注", true, 80}, {"没开始", true, 5}} {
		g := panelAt(t, c.name, false, setup{})
		g.tt.SetWindowHidden(c.hidden)
		g.wait(time.Second)
		n := g.tt.Stats().Frames
		g.wait(time.Minute)
		d := g.tt.Stats().Frames - n
		t.Logf("%s（看不见：%v）一分钟画 %d 次", c.name, c.hidden, d)
		if int(d) > c.most {
			t.Errorf("%s（看不见：%v）一分钟画了 %d 次，最多 %d", c.name, c.hidden, d, c.most)
		}
	}
}

// TestPomoPanelSays：平时不说话，正走着这一排最后一枚时才说能歇多久。
func TestPomoPanelSays(t *testing.T) {
	const say = "走完这个就满一排，能歇 15 分钟"
	if g := panelAt(t, "专注", false, setup{moons: 2}); g.has(say) {
		t.Error("第三枚就说了")
	}
	if g := panelAt(t, "专注", false, setup{moons: 3}); !g.has(say) {
		t.Error("第四枚没说")
	}
	if g := panelAt(t, "到点", false, setup{moons: 3}); !g.has("满一排了，多歇一会儿") || !g.has("歇 15 分钟") {
		t.Error("满了一排没说")
	}
}

// TestPomoPanelInks：窗里的字只衬在天上，从白天到夜里、停着淡一档时，都有 4.5:1；水涨到最高也碰不到字。
func TestPomoPanelInks(t *testing.T) {
	light, dark := themes(false)
	for night, th := range map[bool]*ui.Theme{false: light, true: dark} {
		least := map[string]float64{"正文": 99, "次要": 99}
		for up := 0.0; up <= 1; up += .02 {
			look := lookAt(up, night)
			for y := 12.0; y <= faceEnds; y += 4 {
				for _, veil := range []float32{0, pausedFade} {
					bg := look.skyAt(y).Mix(th.Surface, veil)
					for ink, c := range map[string]s.Color{"正文": th.Text, "次要": th.TextMuted} {
						least[ink] = min(least[ink], float64(ratio(color.RGBA{c.R, c.G, c.B, 255}, color.RGBA{bg.R, bg.G, bg.B, 255})))
					}
				}
			}
		}
		t.Logf("深色 %v：最低 %v", night, least)
		for ink, r := range least {
			if r < 4.5 {
				t.Errorf("深色 %v：%s字最低只有 %.2f", night, ink, r)
			}
		}
	}
	// 浪最多高 3.6，远的那层再高两格
	if top := poolTall*(1-poolHigh) - 3.6 - 2*finePitch; top < faceEnds-2 {
		t.Errorf("水涨到 %.0f，字写到 %.0f", top, faceEnds)
	}
}

// TestPomoPanelSpaces：换到别的空间，面板里今天的小月亮一枚不少，写明是哪个空间的；小窗口里也整个露得出来。
func TestPomoPanelSpaces(t *testing.T) {
	g := open(t, setup{moons: 3, w: 720, h: 520})
	g.tt.SetScale(2)
	was := g.s().Space()
	for _, sp := range g.s().Bench.Peek().SpaceList() {
		if sp.ID != was.ID {
			g.s().Visit(sp.ID, "")
			break
		}
	}
	g.rest()
	g.root.Command("pomo")
	g.rest()
	if g.s().Space().ID == was.ID || len(g.s().Moons()) != 0 {
		t.Fatal("没有换过去")
	}
	if _, ok := g.tt.AccessNamed("11:45（" + was.Name + "）"); !ok {
		t.Error("没写是哪个空间的")
	}
	a, _ := g.tt.AccessByRole(ui.RoleDialog, "番茄钟")
	if b := a.Bounds; b.X < 0 || b.Y < BarTall-8 || b.X+b.W > 720 || b.Y+b.H > 520 {
		t.Errorf("面板出了窗口：%+v", b)
	}
	g.shot("小窗口")
}
