package screen

import (
	"math"
	"reflect"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"moon-workspace/internal/domain"
	"moon-workspace/internal/session"
)

// view 是一份开着的工作台的样子。
type view struct {
	root *session.Root
	s    *session.Session
	c    *ui.Context
	// size 是窗口多大
	size ui.Reader[ui.Size]
	// scroll 是眼前这页滚到哪
	scroll *ui.Signal[*ui.ScrollState]
	// keys 是这一页登记的键：数字对应第几个按钮，p 改优先级，s 改状态
	keys map[string]*func()
	// cat 是右下角那只小猫
	cat ui.Element
	// eyesOn 是要看着指针的，见 cat.go
	eyesOn []func(x, y float64, in bool)
	// sea 是番茄钟的背景，catBack 是小猫背后垫的那层，跟着水走
	sea     *sea
	catBack ui.Element
	// asked 是番茄钟的通知点过几次，已经照着给过焦点的
	asked int
	// pomoOpen 是番茄钟的面板开着
	pomoOpen *ui.Signal[bool]
}

// View 是窗口里的全部内容。
func View(r *session.Root) func() {
	return func() {
		c := ui.Current()
		ui.Watch(func() bool { return c.Preferences().HighContrast }, func(on, _ bool) { c.SetThemes(themes(on)) })
		// 悬停说明不淡入：头一个已经等了 0.6 秒，挨着看下一个时立刻换
		c.SetTooltipStyle(s.Of(
			s.Background(s.LightDark(s.Hex("#2a2b31"), s.Hex("#e8e8ec"))), s.TextColor(s.LightDark(s.Hex("#f5f5f7"), s.Hex("#1c1d22"))),
			s.FontSize(textSM), s.Radius(6), s.MaxWidth(320), s.Padding(5, 8),
		))
		r.Mount()
		ui.Box().Style(s.Size(s.Fill), s.Background(bgCanvas), s.FontSize(textMD), s.LineHeight(1.4), s.TextColor(fgPrimary)).Children(func() {
			// waited 是已经看到“正在打开”或者打不开的原因了
			waited := false
			ui.DynamicOn(r.Session.Get, func(now *session.Session) {
				if now == nil {
					failed(r, c, func() { waited = true })
					return
				}
				v := &view{root: r, s: now, c: c, asked: r.Pomo.Asked.Peek(), pomoOpen: ui.NewSignal(false), size: c.Size(), scroll: ui.NewSignal(ui.NewScrollState()), keys: map[string]*func(){}}
				// 等过了才淡入接上；平时一闪就开，直接到位
				var enter s.Attr
				if waited {
					enter = from(0, 0, settleFor, 0)
				}
				waited = false
				v.app(enter)
			})
		})
	}
}

// still 是系统开了“减弱动态效果”。
func (v *view) still() bool {
	return ui.Untrack(func() bool { return v.c.Preferences().ReduceMotion })
}

// instant 是该直接到位：键盘按出来的变化一天几百次，等动画只会显得慢。
func (v *view) instant() bool { return v.c.Instant() }

func (v *view) w() float32 { return v.size.Get().Width }
func (v *view) h() float32 { return v.size.Get().Height }

// 月亮和页名、首页的招呼在同一行，来回切时它在原地。几处都要量它，尺寸写在这里

func (v *view) top() float32  { return clamp(.158*v.h(), 104, 136) }
func (v *view) say() float32  { return clamp(min(.028*v.h(), .03*v.w()), 17, 24) }
func (v *view) line() float32 { return v.say() * 1.65 }
func (v *view) moon() float32 {
	return clamp(min(.093*v.h(), .078*v.w()), 56, 80)
}

// side 是侧边栏多宽。首页没有；窗口最窄 720，更窄是字放大了，只留图标
func (v *view) side() float32 {
	switch w := v.w(); {
	case v.s.Spot() == "":
		return 0
	case w <= 640:
		return 52
	case w <= 980:
		return 152
	}
	return 240
}

// left 是内容离侧边栏多远：有侧边栏时左边已经有一条界线，不用再空那么多
func (v *view) left() float32 {
	if v.s.Spot() == "" {
		return v.w() * .0625
	}
	return max(24, v.w()*.0375)
}

// room 是内容有多宽
func (v *view) room() float32 { return v.w() - v.side() - v.left() - v.w()*.0625 }

func (v *view) scrolled() float32 { return max(0, v.scroll.Get().Y()) }

func (v *view) onPointer(fn func(x, y float64, in bool)) { v.eyesOn = append(v.eyesOn, fn) }

func (v *view) today() *ui.Memo[domain.Day] {
	return ui.NewMemoFunc(func() domain.Day { return v.s.Bench.Get().DayIn(v.s.Space(), v.s.Now.Get()) }, same)
}

func same[T any](a, b T) bool { return reflect.DeepEqual(a, b) }

func (v *view) app(enter s.Attr) {
	v.s.Mount()
	v.s.Y = func() float32 { return ui.Untrack(v.scrolled) }
	today := v.today()
	all := ui.Box().Style(s.Size(s.Fill), enter).IgnoreInput(v.root.Still.Get)
	all.OnPointerMove(func(x, y float32) {
		v.s.Moved()
		for _, fn := range v.eyesOn {
			fn(float64(x), float64(y), true)
		}
	}).OnHover(func(in bool) {
		if !in {
			for _, fn := range v.eyesOn {
				fn(0, 0, false)
			}
		}
	}).OnScroll(func(ui.ScrollEvent) bool { v.s.Moved(); return false })
	all.ObserveInput(func(e ui.InputEvent) {
		v.s.Moved()
		// 在输入框里打字、回车说一句，不算命令：气泡和面板照常长出来
		if e.Kind == ui.InputKeyDown && (!v.c.FocusTakesText() || e.Key == ui.KeyEscape || e.Mods&(ui.Super|ui.Ctrl) != 0) {
			v.c.DisableAnimations()
		}
	})
	v.shortcuts()
	all.Children(func() {
		v.seaBack()
		v.pages(today)
		v.bar()
		v.moonLight(today)
		v.sidebar()
		v.chat()
		v.notices()
	})
}

func (v *view) shortcuts() {
	do := func(name string) func() {
		return func() { v.c.DisableAnimations(); v.s.Command(name) }
	}
	ui.Shortcut(ui.Super, ui.KeyF, do("search"))
	ui.Shortcut(ui.Super, ui.KeyK, do("search"))
	ui.Shortcut(ui.Super, ui.KeyN, do("chat"))
	// 正在打字时，⌘Z 先归输入框
	ui.Shortcut(ui.Super, ui.KeyZ, do("undo"))
	// 不用鼠标也能回答：数字对应第几个按钮。和 Linear 一样：P 改优先级，S 改状态
	hot := func(name string, key ui.Key) {
		ui.Shortcut(0, key, func() {
			if fn := v.keys[name]; fn != nil && !v.s.Chat.Peek() && !v.s.Seeking.Peek() && !v.c.FocusInOverlay() {
				v.c.DisableAnimations()
				(*fn)()
			}
		})
	}
	for n := 1; n <= 9; n++ {
		hot(string(rune('0'+n)), digitKey(n))
	}
	hot("p", ui.KeyP)
	hot("s", ui.KeyS)
	ui.Shortcut(0, ui.KeyEscape, func() {
		v.c.DisableAnimations()
		talking := v.s.Chat.Peek()
		// 正写着字，先只放下笔，写的还在；再按才离开
		v.s.Escape(func() bool {
			if v.c.FocusTakesText() {
				v.c.Root().Focus(ui.FocusOptions{PreventScroll: true, NoRing: true})
				return true
			}
			return false
		})
		// 用键盘收起的，焦点还给小猫
		if talking && !v.s.Chat.Peek() {
			v.cat.Focus(quietly)
		}
	})
}

// ———— 页面 ————

// where 是眼前这页。换了它，页面就整个重建。
type where struct {
	page  session.Page
	id    string
	kind  domain.Kind
	space string
}

func (v *view) pages(today *ui.Memo[domain.Day]) {
	last := ""
	// prev 是上一页，under 是搜索结果底下盖着的那页
	var prev, under where
	ui.DynamicOn(func() where {
		space := v.s.Space().ID
		if v.s.Searching() {
			return where{page: "search", space: space}
		}
		r := v.s.Route()
		return where{r.Page, r.ID, r.Kind, space}
	}, func(at where) {
		// 换了空间，就顺着方向进来：往右切，从右边进
		x, y, d := float32(0), float32(4), riseFor
		if all := v.s.Bench.Peek().SpaceList(); last != "" && last != at.space {
			was, now := 0, 0
			for i, sp := range all {
				if sp.ID == last {
					was = i
				}
				if sp.ID == at.space {
					now = i
				}
			}
			x, y, d = 16, 0, moveFor
			if now < was {
				x = -16
			}
		}
		last = at.space
		enter := from(x, y, d, 0)
		switch {
		case at.page == "search":
			// 结果是一个字一个字打出来的，直接换
			under, enter = prev, s.Attr{}
		case prev.page == "search" && at == under:
			// 清空了，回到原来那页，也直接换
			enter = s.Attr{}
		}
		prev = at
		state := ui.NewScrollState()
		ui.Watch(v.s.Land.Get, func(l, _ session.Land) {
			state.ScrollTo(0, l.Y)
			v.scroll.Set(state)
		})
		ui.ScrollView().Scrollbars(false).TrackScroll(state).Role(ui.RoleMain).Style(
			s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(v.side), enter,
		).Children(func() {
			switch at.page {
			case "search":
				v.found()
			case session.Tasks:
				v.tasks()
			case session.All:
				v.all()
			case session.Ended:
				v.ended()
			case session.Mindset:
				v.mindset(at.kind)
			case session.Project:
				v.project(at.id)
			case session.Task:
				v.task(at.id)
			case session.Spaces:
				v.spaces()
			case session.Settings:
				v.settings()
			default:
				v.home(today)
			}
		})
	})
}

// scene 是一页的底：四边留多少空。内容不够高时也占满一屏。
func (v *view) scene(inside func()) ui.Element {
	return ui.Column().Style(
		s.MinHeight(v.h), s.Shrink(0), s.PaddingTop(v.top), s.PaddingBottom(104),
		s.PaddingLeft(v.left), s.PaddingRight(func() float32 { return v.w() * .0625 }), s.Align(s.Stretch),
	).Children(inside)
}

// pageHead 是侧边栏里各页的页名，和月亮在同一行；内容从月亮下面开始。
func (v *view) pageHead(title string, more func()) {
	ui.Row().Style(
		s.Wrap(true), s.Align(s.Center), s.AlignContent(s.Center), s.Justify(s.SpaceBetween), s.GapY(8), s.GapX(32), s.Shrink(0), s.MinHeight(v.line),
		s.MarginBottom(func() float32 { return (v.moon()-v.line())/2 + 16 }), s.PaddingRight(func() float32 { return v.moon() + 40 }),
	).Children(func() {
		ui.Text(title).Role(ui.RoleHeading).Style(s.FontSize(textTitle), s.FontWeight(600), s.LineHeight(1.28), s.LetterSpacing(-.017*textTitle))
		if more != nil {
			more()
		}
	})
}

// ———— 顶栏 ————

func (v *view) bar() {
	inset := v.c.TitleBar()
	controls := func() float32 {
		if t := inset.Get(); t.Left > 0 {
			return t.ControlsLeft + t.Left + 8
		}
		return 20
	}
	ui.Row().DragWindow().Style(
		s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Height(BarTall), s.Align(s.Center), s.Justify(s.Center),
		ui.GradientFill(ui.LinearGradient{From: bgCanvas, To: s.LightDark(s.Hex("#fafafb00"), s.Hex("#17181b00")), Angle: 180, Start: .72, End: 1}),
	).Children(func() {
		ui.Show(v.s.CanBack, func() {
			capsule().Style(s.Padding(0), s.Position(s.Absolute), s.Top((BarTall-controlLG)/2), s.Left(func() float32 {
				if side := v.side(); side > 0 {
					return max(side+16, controls())
				}
				return controls()
			})).Children(func() {
				v.iconButton("返回", icBack, v.s.GoBack).Style(s.Size(controlLG), s.Radius(radiusFull))
			})
		})
		// 一直在窗口正中，侧边栏出来时不挪；两边给返回、测试标记和右边的按钮留出位置
		ui.Box().Style(s.Radius(radiusFull)).Material(veil{}).Children(func() {
			v.segmented("空间", func() []part {
				var out []part
				for _, sp := range v.s.Bench.Get().SpaceList() {
					out = append(out, part{id: sp.ID, name: sp.Name})
				}
				return out
			}, func() string { return v.s.Space().ID }, func(id string) { v.s.Visit(id, v.s.Spot()) }, func() float32 {
				w, least, tools := v.w(), float32(96), float32(312)
				if v.testing() {
					tools = 392
				}
				if v.s.Seeking.Get() {
					// 搜索框展开时最少也要 160，窄的窗口里切换让一让
					least, tools = 72, 472
				}
				return max(least, min(.6*w, w-tools, w-2*v.side()-32))
			})
		})
		if v.s.Test() {
			// 测试版的标记，免得和生产版弄混。月亮会停在番茄钟左边
			ui.Text("测试").Style(s.Position(s.Absolute), s.Right(108+pomoLeft), s.Top((BarTall-20)/2), s.PaddingX(8), s.Radius(radiusChip), s.Background(bgSelected), muted, s.FontSize(textXS), s.FixedLineHeight(20)).
				Hidden(func() bool { return !v.testing() })
		}
		v.pomoButton()
		v.seek()
	})
}

// testing 是顶栏里这会儿写着“测试”
func (v *view) testing() bool { return v.s.Test() && !v.s.Seeking.Get() && v.w() > 640 }

// veil 是空间切换的底：透着后面，深一点
type veil struct{}

func (veil) PaintMaterial(p *ui.Painter, box ui.Rect, radii [4]float32) {
	if !p.Preferences().ReduceTransparency {
		blur24.PaintMaterial(p, box, radii)
	} else {
		p.FillRadii(box, radii, bgCanvas)
	}
	p.FillRadii(box, radii, bgSelected)
}

// seek 是顶栏的放大镜，点开自己变宽成输入框。没写字就点到别处，收回去。
func (v *view) seek() {
	open := v.s.Seeking.Get
	wide := func() float32 {
		if !open() {
			return control
		}
		// 窗口窄时别压到中间的空间切换
		return clamp(v.w()/2-24-28-v.switchWide()/2, 160, 240)
	}
	capsule().Role(ui.RoleSearch).Style(s.Position(s.Absolute), s.Right(20), s.Top((BarTall-control-8)/2)).Children(func() {
		ui.Row().Style(s.Width(wide), s.Height(control), s.Overflow(s.Clip), s.Radius(radiusFull), ui.Animate(&ui.Transition{Width: true, Animation: timing(riseFor, 0)})).Children(func() {
			glass := v.iconButton("搜索", icSearch, func() { v.s.Command("search") }).KeepFocus().
				TabStop(true).Style(s.Radius(radiusFull)).Tooltip(func() string {
				if open() {
					return ""
				}
				return "搜索 ⌘F"
			})
			ui.Show(open, func() {
				text := ui.NewSignal(v.s.Query.Peek())
				ui.Watch(v.s.Query.Get, func(q, _ string) { text.Set(q) })
				in := ui.TextInputBase(text).Placeholder("项目、任务或原话")
				in.Label("搜索项目、任务或原话")
				in.OnChange(func() { v.s.Seek(text.Peek()) })
				in.OnTextKey(func(k ui.TextKey) bool {
					// 用键盘收起的，焦点还给放大镜
					if k.Key != ui.KeyEscape || in.Composing() {
						return false
					}
					v.c.DisableAnimations()
					v.s.Unseek()
					glass.Focus()
					return true
				})
				in.OnFocus(func(on bool) {
					if !on && strings.TrimSpace(text.Peek()) == "" {
						v.s.Unseek()
					}
				})
				in.Style(s.Width(200), s.Height(control), s.PaddingRight(8), s.PlaceholderColor(fgTertiary), s.CaretColor(accent), s.Enter(s.Opacity(0)), ui.Animate(&ui.Transition{Opacity: true, Animation: timing(fadeFor, 0)})).FocusRing(false).
					AutoFocus(ui.FocusOptions{PreventScroll: true, NoRing: true})
			})
		})
	})
}

func (v *view) switchWide() float32 {
	w := float32(6)
	for _, sp := range v.s.Bench.Get().SpaceList() {
		w += float32(math.Ceil(float64(v.c.ShapeText(sp.Name, s.Of(s.FontSize(textMD), s.FontWeight(500)), 0).Width))) + 34
	}
	return min(w, max(72, min(.6*v.w(), v.w()-472, v.w()-2*v.side()-32)))
}

// ———— 侧边栏 ————

type place struct {
	page session.Page
	name string
	icon *ui.SVG
}

var (
	placesTop = []place{{session.Home, "首页", icHome}, {session.Tasks, "全部任务", icTasks}, {session.All, "全部项目", icAll}, {session.Mindset, "Mindset", icMindset}, {session.Ended, "已结束", icEnded}}
	placesLow = []place{{session.Spaces, "管理空间", icSpaces}, {session.Settings, "设置", icSettings}}
)

// sidebar 只有几个去处。跟着正在看的那页，或者打开眼前这个项目、任务的那页；在首页就没有。
func (v *view) sidebar() {
	ui.Show(func() bool { return v.s.Spot() != "" }, func() {
		wide := func() bool { return v.w() > 980 }
		tight := func() bool { return v.w() <= 640 }
		ui.Column().DragWindow().Role(ui.RoleNavigation).Label("去处").Style(
			s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Left(0), s.Width(v.side), s.Justify(s.SpaceBetween), s.Gap(24),
			s.Padding(BarTall+8, 12, 16, 12), s.When(func() bool { return !wide() }, s.PaddingX(8)), s.Overflow(s.Clip),
			s.Background(bgCanvas), from(-16, 0, riseFor, 0),
		).Children(func() {
			ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Insets(0), s.Background(bgHover))
			ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Right(0), s.Width(1), s.Background(lineSubtle))
			for _, rows := range [][]place{placesTop, placesLow} {
				ui.Column().Style(s.Gap(2)).Children(func() {
					for _, p := range rows {
						at := func() bool { return v.s.Spot() == p.page }
						ui.ButtonBase().Label(p.name).AccessSelected(at).FocusRingOffset(-2).OnClick(func() {
							// 正看着的就是这页，不用动
							if v.s.Route().Page != p.page {
								v.s.Go(session.Route{Page: p.page})
							}
						}).Style(
							s.Width(s.Fill), s.Height(controlLG), s.Shrink(0), s.Justify(s.Start), s.Gap(12), s.PaddingX(12), s.Radius(radiusControl), big, muted,
							s.When(func() bool { return !wide() }, s.Gap(8), s.PaddingX(8)), s.When(tight, s.Justify(s.Center)),
							s.Hover(s.Background(bgHover), s.TextColor(fgPrimary)), s.Pressed(s.Background(bgSelected)),
							s.When(at, s.Background(bgSelected), s.TextColor(fgPrimary), s.FontWeight(500), s.Hover(s.Background(bgSelected))),
						).Children(func() {
							pic(p.icon, 16)
							ui.Text(p.name).Style(s.SingleLine(true)).Hidden(tight)
						})
					}
				})
			}
		})
	})
}
