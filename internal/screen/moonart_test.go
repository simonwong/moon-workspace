package screen

import (
	"os"
	"path/filepath"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestMoonArt：两套都是正圆、上下左右对称，每一格在每一套颜色里都有。
func TestMoonArt(t *testing.T) {
	for _, a := range []moonArt{smallMoon, bigMoon} {
		n := len(a)
		out := func(i, j int) bool { return a.at(i, j) == '.' }
		for j, row := range a {
			if len(row) != n {
				t.Fatalf("%d 格的第 %d 行有 %d 格", n, j, len(row))
			}
			for i := range n {
				if out(i, j) != out(n-1-i, j) || out(i, j) != out(i, n-1-j) || out(i, j) != out(j, i) {
					t.Errorf("%d 格的 (%d,%d) 不对称", n, i, j)
				}
				for name, ink := range map[string]moonInks{"暖": moonWarm, "亮": moonLit, "没亮": moonDim, "淡": moonFaint} {
					if _, ok := ink[a.at(i, j)]; !ok && !out(i, j) {
						t.Errorf("%s的颜色里没有 %q", name, a.at(i, j))
					}
				}
			}
		}
	}
}

// TestMoonSheet 把两套尺寸、每套颜色排在一张图上，给了 SHOTS 目录才存。
func TestMoonSheet(t *testing.T) {
	dir := os.Getenv("SHOTS")
	if dir == "" {
		t.Skip("没给 SHOTS")
	}
	for name, dark := range map[string]bool{"月亮-浅": false, "月亮-深": true} {
		tt := ui.NewTesterWith(func() {
			light, night := themes(false)
			ui.Current().SetThemes(light, night)
			ui.Box().Style(s.Size(s.Fill), s.Background(bgRaised)).Draw(func(p *ui.Painter, r ui.Rect) {
				for i, ink := range []moonInks{moonWarm, moonLit, moonDim, moonFaint} {
					x := 36 + float64(i)*64
					paintMoon(p, x, 36, bigMoon, ink)
					paintMoon(p, x, 92, smallMoon, ink)
				}
			})
		}, 264, 120, ui.TesterOptions{Now: noon, Dark: dark})
		tt.SetScale(2)
		tt.Frame()
		save(t, filepath.Join(dir, name+".png"), tt.Image())
		tt.Close()
	}
}
