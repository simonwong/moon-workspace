package screen

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 小月亮：圆的，光从左上来，右下背光，几片淡淡的暗斑、几个小坑，坑大了就像奶酪。两套尺寸，格子一样细：背景里和位子里的 19 格，面板窗里的 26 格。
// 一格一个字：a 亮处，b 月亮，m 淡淡的暗斑，c 背光的地方，o 小坑，- 是半格，把圆边做顺。点是不画。

// moonArt 是一套尺寸，一行一个字符串
type moonArt []string

// moonInks 是每种格子用什么颜色，没写的不画。
type moonInks map[byte]s.Color

var (
	// moonWarm 是面板里的，moonLit 是指着时亮一下
	moonWarm = moonInks{
		'a': s.LightDark(s.Hex("#f9ecbd"), s.Hex("#eee3bd")),
		'b': s.LightDark(s.Hex("#f3e0a0"), s.Hex("#e0d3a4")),
		'm': s.LightDark(s.Hex("#ead091"), s.Hex("#cfc090")),
		'c': s.LightDark(s.Hex("#e6ca84"), s.Hex("#c2b382")),
		'o': s.LightDark(s.Hex("#d8b86c"), s.Hex("#a99a6c")),
		'-': s.LightDark(s.Hex("#f3e0a0"), s.Hex("#e0d3a4")).Alpha(.45),
	}
	moonLit = moonInks{
		'a': s.LightDark(s.Hex("#fff7d6"), s.Hex("#fffae6")),
		'b': s.LightDark(s.Hex("#ffe996"), s.Hex("#f7ebc0")),
		'm': s.LightDark(s.Hex("#f9db7f"), s.Hex("#e8d9a6")),
		'c': s.LightDark(s.Hex("#f7d672"), s.Hex("#dfcf98")),
		'o': s.LightDark(s.Hex("#e8bd55"), s.Hex("#c4b27a")),
		'-': s.LightDark(s.Hex("#ffe996"), s.Hex("#f7ebc0")).Alpha(.45),
	}
	// moonDim 是还没亮的：同一枚，只剩一点影子
	moonDim = moonInks{
		'a': s.LightDark(s.Hex("#f4f5f7"), s.Hex("#303238")),
		'b': s.LightDark(s.Hex("#eff0f3"), s.Hex("#2c2e34")),
		'm': s.LightDark(s.Hex("#e9ebef"), s.Hex("#282a30")),
		'c': s.LightDark(s.Hex("#e7e9ed"), s.Hex("#28292f")),
		'o': s.LightDark(s.Hex("#dfe1e7"), s.Hex("#23252a")),
		'-': s.LightDark(s.Hex("#eff0f3"), s.Hex("#2c2e34")).Alpha(.45),
	}
	// moonFaint 是背景里的，衬在字底下，几档颜色挨得很近，见 sea.go
	moonFaint = moonInks{
		'a': moonGlow, 'b': moonPale, 'm': moonDusk, 'c': moonDusk,
		'o': moonPit, '-': moonPale.Alpha(.45),
	}
)

var (
	// smallMoon 边长 19 格，38 像素。两枚的暗斑和坑在同样的位置，看着是同一颗月亮
	smallMoon = moonArt{
		"......-bbbbb-......",
		"....-ababbbbbb-....",
		"...baaaaabbbbbbb...",
		"..baaaaaaabmmbbbb..",
		".-aaaaaoaammmmbbc-.",
		".abaaaaaaammmmmbbc.",
		"-baaaaaammammmmmbb-",
		"babaaaaaamaammmbbcc",
		"bbaammaaaaabbmmbbbc",
		"bbbmmmaaaabbbmmbbcc",
		"bbbbmmmbabbbbbmbccc",
		"bbbbmmmmbbbbbbbbbcc",
		"-bbbbmbmmbbbbboocc-",
		".bbbbbbbbbobbbbacc.",
		".-bbbbbbbomabbccc-.",
		"..bcbbbbbbabbcccc..",
		"...ccbbbbbcbcccc...",
		"....-ccccccccc-....",
		"......-ccccc-......",
	}
	// bigMoon 边长 26 格，52 像素
	bigMoon = moonArt{
		".........-bbbbbb-.........",
		".......ababbbbbbbbb.......",
		".....-ababababbbbbbb-.....",
		"....baaaaaaababbbbbbbc....",
		"...baaaaaaaaabammmbbbbc...",
		"..-aaaaaaaoaaammmmmbbbb-..",
		"..abaaaaaaaaaammmmmbbbcb..",
		".bbaaaaaaaaaaammmmmmmbbcc.",
		".baaaaaaaaaammammmmmmbbbc.",
		"-bbaaaaaaaaammaammmmmbbcc-",
		"bbabaaaaaaaaaaabmmmmmbbbcc",
		"bbbaammaaaaaaababmmmmbbccc",
		"bbbbmmmmaaaaababbbmmmbbbcc",
		"bbbbmmmmaaaababbbbmmmbbccc",
		"bbbbbmmmmbababbbbbbbbbcbcc",
		"bbbbbbmmmmbbbbbbbbbbbbbccc",
		"-bbbbbmmmmmmbbbbbbbbooccc-",
		".bbbbbbbbmmmbbbbbbbbbaccc.",
		".bbbbbbbbbbbbbbbbbbbcbccc.",
		"..bbbbbbbbbbbbobbbbcbccc..",
		"..-bbbbbbbbbbomabbcbccc-..",
		"...cbcbbbbbbbbabbcbcccc...",
		"....cbcbbbbbbbcbcccccc....",
		".....-ccbcbcbccccccc-.....",
		".......cccccccccccc.......",
		".........-cccccc-.........",
	}
)

// size 是边长，像素
func (a moonArt) size() float64 { return float64(len(a)) * finePitch }

// at 是一格，出了边是点
func (a moonArt) at(i, j int) byte {
	if j < 0 || j >= len(a) || i < 0 || i >= len(a[j]) {
		return '.'
	}
	return a[j][i]
}

// paintMoon 画一枚小月亮，中心在 x、y。art 是哪套尺寸，ink 是哪套颜色。
func paintMoon(p *ui.Painter, x, y float64, art moonArt, ink moonInks) {
	paintArt(p, x-art.size()/2, y-art.size()/2, art, ink)
}

// paintArt 一格一格画一张小图，左上角在 x、y
func paintArt(p *ui.Painter, x, y float64, rows []string, ink moonInks) {
	// 先把左上角对齐，格子之间的缝才一样宽
	x, y = snap(p, x), snap(p, y)
	g := make([][]byte, len(rows))
	for j, row := range rows {
		g[j] = []byte(row)
	}
	paintSeams(p, x, y, g, ink)
	for j, row := range g {
		for i, c := range row {
			if c, ok := ink[c]; ok {
				square(p, x+float64(i)*finePitch, y+float64(j)*finePitch, fineDot, c)
			}
		}
	}
}

// paintSeams 在缝里垫上淡一点的同一种颜色，不露出底下的白，小猫的黑才实、月亮才是一整个。
// 一行里同一种颜色连着的一起画。
func paintSeams(p *ui.Painter, x, y float64, g [][]byte, ink moonInks) {
	// 深色下底是黑的，垫得实一点，不然像铁丝网
	thick := float32(.6)
	if p.Theme().Dark {
		thick = .8
	}
	solid := func(i, j int) bool {
		return j < len(g) && i < len(g[j]) && g[j][i] != '-' && g[j][i] != '=' && ink[g[j][i]].IsSet()
	}
	for j, row := range g {
		for i := 0; i < len(row); {
			c, more, n := row[i], solid(i, j+1), i+1
			for n < len(row) && row[n] == c && solid(n, j+1) == more {
				n++
			}
			if solid(i, j) {
				// 右边、下面没有了，就不往外多垫那条缝
				w, h := float64(n-i)*finePitch, finePitch
				if !solid(n, j) {
					w -= finePitch - fineDot
				}
				if !more {
					h = fineDot
				}
				at := ui.Rect{X: float32(x + float64(i)*finePitch), Y: float32(y + float64(j)*finePitch), W: float32(snap(p, w)), H: float32(snap(p, h))}
				p.Fill(at, ink[c].Alpha(thick), 0)
			}
			i = n
		}
	}
}
