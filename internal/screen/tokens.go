// Package screen 是工作台的样子，全部用 mygo/ui 原生画。状态都在 internal/session，这里只读它、叫它做事。
package screen

import (
	"time"

	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 颜色都在这里定。放在主题里，系统开了“增强对比度”时一起换；几个名字借了主题里别的位置。
var (
	bgCanvas    = s.Palette.Background
	bgRaised    = s.Palette.Surface
	bgHover     = s.Palette.SurfaceHover
	bgSelected  = s.Palette.SurfacePressed
	bgActive    = s.Palette.Inverse
	lineSubtle  = s.Palette.Border
	lineStrong  = s.Palette.BorderStrong
	fgPrimary   = s.Palette.Text
	fgSecondary = s.Palette.TextMuted
	fgTertiary  = s.Palette.Warning
	accent      = s.Palette.Accent
	accentSolid = s.Palette.AccentPressed
	onAccent    = s.Palette.AccentText
	risk        = s.Palette.Danger
	doneInk     = s.Palette.Success
	dotHalo     = s.Palette.Scrollbar
	dotCore     = fgPrimary

	shadowSoft = s.LightDark(s.Hex("#1c1d2214"), s.Hex("#00000066"))
	glassFill  = s.LightDark(s.Hex("#ffffffb8"), s.Hex("#2c2e34b3"))
	glassLine  = s.LightDark(s.Hex("#1c1d221a"), s.Hex("#ffffff24"))
	// bgTrack 是分段按钮的底：和 bgSelected 垫在窗口底色上一样，但不透，番茄钟的海漫到这里字还看得清
	bgTrack    = s.LightDark(s.Hex("#eaeaeb"), s.Hex("#2c2d30"))
	glassShine = s.LightDark(s.Hex("#ffffffcc"), s.Hex("#ffffff1a"))
)

func themes(clear bool) (light, dark *ui.Theme) {
	l, d := *ui.LightTheme(), *ui.DarkTheme()
	l.Background, d.Background = s.Hex("#fafafb"), s.Hex("#17181b")
	l.Surface, d.Surface = s.Hex("#ffffff"), s.Hex("#212327")
	l.SurfaceHover, d.SurfaceHover = s.Hex("#1c1d220a"), s.Hex("#ffffff0d")
	l.SurfacePressed, d.SurfacePressed = s.Hex("#1c1d2212"), s.Hex("#ffffff17")
	l.Inverse, d.Inverse = s.Hex("#ffffff"), s.Hex("#44474f")
	l.Border, d.Border = s.Hex("#1c1d2214"), s.Hex("#ffffff14")
	l.BorderStrong, d.BorderStrong = s.Hex("#1c1d2224"), s.Hex("#ffffff26")
	l.Text, d.Text = s.Hex("#1c1d22"), s.Hex("#f2f2f4")
	l.TextMuted, d.TextMuted = s.Hex("#5f6169"), s.Hex("#a6a8b0")
	l.Warning, d.Warning = s.Hex("#676972"), s.Hex("#94969f")
	l.Accent, d.Accent = s.Hex("#4159de"), s.Hex("#7186ff")
	l.AccentPressed, d.AccentPressed = s.Hex("#4159de"), s.Hex("#5068ea")
	l.Selection, d.Selection = s.Hex("#4159de14"), s.Hex("#7186ff24")
	l.AccentText, d.AccentText = s.Hex("#ffffff"), s.Hex("#ffffff")
	l.Danger, d.Danger = s.Hex("#b54522"), s.Hex("#f08a63")
	l.Success, d.Success = s.Hex("#2b8252"), s.Hex("#5cc48b")
	l.Scrollbar, d.Scrollbar = s.Hex("#a3a5ae"), s.Hex("#5a5d66")
	if clear {
		l.Warning, d.Warning = s.Hex("#55575f"), s.Hex("#b0b2ba")
		l.TextMuted, d.TextMuted = l.Text, d.Text
		l.Border, d.Border = l.Warning, d.Warning
		l.BorderStrong, d.BorderStrong = l.Warning, d.Warning
	}
	for _, t := range []*ui.Theme{&l, &d} {
		t.Focus, t.FocusRingWidth, t.FocusRingOffset = t.Accent, 2, 2
		t.FontSize = textMD
		// 中文指明用苹方：系统自己接上的那种更窄更重
		t.Font = "system-ui, PingFang SC"
		t.DisableAutoDimming = true
		t.InactiveAccent = s.Color{}
	}
	return &l, &d
}

// 字号
const (
	textXS    = 11
	textSM    = 12
	textMD    = 13
	textLG    = 15
	textTitle = 22
	textHead  = 26
)

// 控件 28，顶栏的胶囊和列表行 36，浮着的按钮 44。内外圆角同心：24 − 8 = 16，16 − 8 = 8；菜单 12 − 4 = 8
const (
	control   = 28
	controlLG = 36
	controlXL = 44
	BarTall   = 56

	radiusPanel   = 24
	radiusCard    = 16
	radiusCanvas  = 12
	radiusControl = 8
	radiusChip    = 4
	radiusFull    = 999
)

const mono = "SF Mono, Menlo, monospace"

// 时长按动的东西多大来选：小东西走掉、按下、变色、小块出现、整页换内容
const (
	pressFor  = 120 * time.Millisecond
	leaveFor  = 100 * time.Millisecond
	fadeFor   = 160 * time.Millisecond
	riseFor   = 220 * time.Millisecond
	moveFor   = 260 * time.Millisecond
	settleFor = 280 * time.Millisecond
	stagger   = 24 * time.Millisecond
)

var (
	easeOut = ui.CubicBezier(.22, 1, .36, 1)

	lift  = s.BoxShadow{Y: 1, Blur: 2, Color: shadowSoft}
	float = s.BoxShadow{Y: 12, Blur: 32, Color: shadowSoft}
	rim   = s.BoxShadow{Spread: 1, Color: glassLine}
	shine = s.BoxShadow{Y: 1, Color: glassShine, Inset: true}

	// pressable 是能点的东西：变色快，按下小一点
	pressable = s.Of(ui.Animate(&ui.Transition{Colors: true, Opacity: true, Shadow: true, Pose: true, Animation: ui.Animation{Duration: pressFor, Ease: easeOut}}))
	sink      = s.Pressed(s.Scale(.97))
	// rowTint 是一整行、一整格能点的底色。直接变，不淡：一天扫过几百次，淡了就在后面拖一串
	rowTint = s.Of(s.Hover(s.Background(bgHover)), s.Pressed(s.Background(bgSelected)))
)

// outline 是里面一圈细线
func outline(c s.Color) s.BoxShadow { return s.BoxShadow{Spread: 1, Color: c, Inset: true} }

// timing 是一条标准的曲线
func timing(d, delay time.Duration) ui.Animation {
	return ui.Animation{Duration: d, Delay: delay, Ease: easeOut}
}

// rise 是换了内容：从下面 4px 淡入
func rise() s.Attr { return from(0, 4, riseFor, 0) }

// from 是从偏一点的地方淡入，没有就直接消失
func from(x, y float32, d, delay time.Duration) s.Attr {
	return s.Of(s.Enter(s.Opacity(0), s.Translate(x, y)), ui.Animate(&ui.Transition{Opacity: true, Pose: true, Animation: timing(d, delay)}))
}

var (
	// glide 是列表里的东西：换了位置就滑过去，新来的淡入，走了的原地很快淡掉
	glide = s.Of(s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)), ui.Animate(&ui.Transition{Position: true, Opacity: true, Animation: timing(moveFor, 0), ExitDuration: leaveFor}))
	// fold 是一段折起来、展开：下面的跟着它平移
	fold = s.Of(s.Overflow(s.Clip), s.Enter(s.Opacity(0), s.Collapse(true)), s.Exit(s.Opacity(0), s.Collapse(true)), ui.Animate(&ui.Transition{Opacity: true, Animation: timing(riseFor, 0), ExitDuration: fadeFor}))
)

// frost 是玻璃，只给浮在内容上面的控件：顶栏的按钮、菜单、对话。系统要少一点透明时，就是实的。
type frost struct{}

var blur24 = glass.Blur{Radius: 24}

func (frost) PaintMaterial(p *ui.Painter, box ui.Rect, radii [4]float32) {
	if pr := p.Preferences(); pr.ReduceTransparency || pr.HighContrast {
		p.FillRadii(box, radii, bgRaised)
		return
	}
	blur24.PaintMaterial(p, box, radii)
	p.FillRadii(box, radii, glassFill)
}

// 字的几种样子
var (
	muted = s.TextColor(fgSecondary)
	faint = s.TextColor(fgTertiary)
	big   = s.FontSize(textLG)
	nums  = s.FontFeatures("tnum")
	fill  = s.Of(s.Grow(1), s.Basis(0), s.MinWidth(0))
)

func clamp(v, lo, hi float32) float32 { return max(lo, min(v, hi)) }
