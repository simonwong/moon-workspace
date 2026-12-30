package screen

import (
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"moon-workspace/internal/assistant"
	"moon-workspace/internal/domain"
	"moon-workspace/internal/pomo"
	"moon-workspace/internal/session"
)

const (
	// chatEdge 是小猫离窗口右边和底边多远
	chatEdge = 24
	// gapTime：隔了这么久，再说就写上时间
	gapTime = time.Hour
)

// says 是入口现在的样子，用话说一遍
var says = map[session.Mood]string{
	session.MoodRest: "对话", session.MoodThink: "对话，正在想", session.MoodWrite: "对话，正在回答", session.MoodWork: "对话，正在改", session.MoodAsk: "对话，等你确认",
	session.MoodNews: "对话，有新的回答", session.MoodFailed: "对话，没有答上", session.MoodDream: "对话，AI 正在整理", session.MoodOff: "对话，没接 AI",
}

var (
	// flow 是对话里的字：一行 20 高
	flow = s.FixedLineHeight(20)
	grow = s.Of(s.Grow(1), s.Shrink(1), s.MinHeight(0))
)

// chat 是右下角常驻的一只小猫，点开在它上方展开对话。只占内容需要的高度，不挤动页面；点外面就收起。
// 没发出去的字存在 session 里，收起来也不会丢。
func (v *view) chat() {
	open := v.s.Chat.Get
	ui.Box().Style(s.Position(s.Absolute), s.Right(chatEdge), s.Bottom(chatEdge), s.Size(catWide, catTall)).Children(func() {
		// 底下淡淡垫一层底色，字和点滚到这里就让开
		v.catBack = ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Insets(-chatEdge)).Draw(v.catPad)
		ui.Show(open, v.chatPanel)
		b := ui.ButtonBase()
		v.cat = b
		b.Label(func() string {
			if open() {
				return "关闭对话"
			}
			return says[v.s.Mood()]
		}).Tooltip(func() string {
			if open() {
				return "关闭"
			}
			return says[v.s.Mood()] + " ⌘N"
		}).Expanded(open).OnClick(func() { v.s.OpenChat(!v.s.Chat.Peek()) }).
			Style(s.Size(catWide, catTall), s.Radius(radiusControl), pressable, sink).
			Children(func() {
				v.kitten(b, func() session.Mood {
					if open() {
						return openMood
					}
					return v.s.Mood()
				}, func() bool { n := v.s.Last.Get(); return n != nil && !n.Spoken || v.pomoAsks() != pomo.Idle })
			})
	}).OnPressOutside(func() {
		if v.s.Chat.Peek() {
			v.s.OpenChat(false)
		}
	})
}

func (v *view) chatPanel() {
	type inside struct {
		space string
		sheet bool
	}
	ui.Column().Role(ui.RoleDialog).Label("对话").Style(
		s.Position(s.Absolute), s.Right(0), s.Bottom(catTall+12), s.Gap(12), s.Padding(8), s.Overflow(s.Clip),
		s.Width(func() float32 { return min(360, v.w()-2*chatEdge) }), s.MaxHeight(func() float32 { return min(560, v.h()-152) }),
		s.Radius(radiusPanel), s.Background(bgRaised), s.Shadow(rim, shine, lift, float), s.Align(s.Stretch),
		// 从小猫那里长出来。多了一句，从眼前的高度长过去
		s.Origin(.91, 1.08), s.Enter(s.Opacity(0), s.Scale(.9)), s.Exit(s.Opacity(0), s.Scale(.9)),
		ui.Animate(&ui.Transition{Opacity: true, Pose: true, Height: true, Animation: timing(riseFor, 0), ExitDuration: fadeFor}),
	).Children(func() {
		ui.DynamicOn(func() inside { return inside{v.s.Space().ID, v.s.Sheet.Get() && v.s.AI().Link == assistant.On} }, func(at inside) {
			if at.sheet {
				v.context(at.space)
			} else {
				v.talk(at.space)
			}
		})
	})
}

// talk 是说过的话和输入框，或者 AI 自己在做的事。
func (v *view) talk(space string) {
	linked := func() bool { return v.s.AI().Link == assistant.On }
	// 看着“今天的安排”，不是对话。接了 AI 才有，才能切换
	back := func() bool { return linked() && v.s.Back.Get() }
	why := ui.NewSignal("")
	text := ui.NewSignal(ui.Untrack(func() string { return v.s.Draft(space) }))
	var in *ui.TextAreaElement
	focus := func() { in.Focus(quietly) }

	ui.Show(linked, func() {
		v.segmented("看什么", func() []part {
			return []part{{id: "talk", name: "对话"}, {id: "back", name: "今天的安排", busy: v.s.Dreaming()}}
		}, func() string {
			if v.s.Back.Get() {
				return "back"
			}
			return "talk"
		}, func(id string) { v.s.Back.Set(id == "back") }, nil).Style(s.AlignSelf(s.Center), s.Background(bgSelected))
	})
	ui.Show(back, v.background, func() { v.thread(space, why, focus) })
	ui.Show(func() bool { return !back() }, v.chatHint)

	// 先不能说：AI 在答别处的。正在回答时，发送换成停止，字先留着
	held := func() bool { return v.s.Away() != nil }
	busy := func() bool { return v.s.AI().Busy() && !held() }
	send := func() {
		if strings.TrimSpace(text.Peek()) == "" || ui.Untrack(busy) || ui.Untrack(held) {
			return
		}
		v.s.Back.Set(false)
		no := v.s.Say(text.Peek())
		why.Set(no)
		if no != "" {
			v.c.Announce(no)
			return
		}
		// 发出去的话可能把人带到新空间，要清的仍是说它的那个
		text.Set("")
		v.s.SetDraft(space, "")
	}
	ui.Row().Style(s.Shrink(0), s.Align(s.End), s.Gap(8), s.Padding(8), s.Radius(radiusCard), s.Background(bgRaised), s.Shadow(outline(lineStrong))).Children(func() {
		in = ui.TextAreaBase(text).Lines(1, 6).Placeholder(v.s.Placeholder)
		in.OnChange(func() { why.Set(""); v.s.SetDraft(space, text.Peek()) })
		in.OnTextKey(func(k ui.TextKey) bool {
			if k.Key != ui.KeyEnter || k.Mods&ui.Shift != 0 {
				return false
			}
			send()
			return true
		})
		in.SetTextSelection(1<<30, 1<<30)
		in.Label(v.s.Placeholder).FocusRing(false).AutoFocus(quietly).Style(fill, s.MinHeight(0), s.Padding(4, 8), big, flow, caret)
		ui.Show(linked, v.ring)
		look := s.Of(s.Size(control), s.Shrink(0), s.Radius(radiusControl), s.Background(accentSolid), s.TextColor(onAccent), pressable, sink, s.Disabled(s.Background(bgSelected), s.TextColor(fgTertiary)))
		ui.Show(busy, func() {
			ui.ButtonBase().Label("停止").Tooltip("停止").OnClick(func() { v.s.AI().Stop(); focus() }).Style(look).Children(func() { pic(icHalt, 12) })
		}, func() {
			ui.ButtonBase().Label("发送").OnClick(func() { send(); focus() }).Disabled(func() bool { return strings.TrimSpace(text.Get()) == "" || held() }).Style(look).Children(func() { pic(icSend, 16) })
		})
	})
	first := true
	ui.Watch(v.s.Focus.Get, func(int, int) {
		if !first {
			focus()
		}
		first = false
	})
}

// chatHint 是输入框上面那一行：AI 正忙着别处，或者还没接。
func (v *view) chatHint() {
	hint := func(text func() string, label string, do func()) {
		ui.Row().Style(s.Shrink(0), s.Align(s.Center), s.Justify(s.SpaceBetween), s.PaddingTop(4), s.PaddingLeft(12), muted).Children(func() {
			ui.Text(text).Style(fill)
			v.button(ghost, label, do)
		})
	}
	ui.DynamicOn(func() string {
		ai := v.s.AI()
		switch away := v.s.Away(); {
		case away != nil && ai.Waiting():
			return "wait"
		case away != nil:
			return "busy"
		case ai.Link == assistant.Off:
			return "off"
		}
		return ""
	}, func(at string) {
		name := func(more string) func() string {
			return func() string {
				if a := v.s.Away(); a != nil {
					return "「" + a.Name + "」" + more
				}
				return ""
			}
		}
		switch at {
		case "wait":
			hint(name("有改动等你确认"), "去看看", func() {
				if a := v.s.Away(); a != nil {
					v.s.Visit(a.ID, session.Home)
				}
			})
		case "busy":
			hint(name("还在回答"), "停止", func() { v.s.AI().Stop() })
		case "off":
			hint(func() string { return "没接 AI，一次说一件，如“买牛奶”“首页写完了”" }, "接入 Gemini", func() { v.s.Command("settings") })
		}
	})
}

// fadeEnds 让滚过去的字在上下两边淡掉，不被硬切。
func fadeEnds(top, bottom float32) func(ui.Element, func() float32) {
	return func(el ui.Element, tall func() float32) {
		ui.Effect(func() {
			h := tall()
			if h <= 0 {
				el.Mask()
				return
			}
			black := s.RGB(0, 0, 0)
			el.Mask(ui.Mask{Image: ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
				{Color: s.Transparent, At: 0}, {Color: black, At: min(.5, top/h)}, {Color: black, At: max(.5, 1-bottom/h)}, {Color: s.Transparent, At: 1},
			}}})
		})
	}
}

// ———— 说过的话 ————

// turn 是一句，stamp 是要写上的时间，by 是外面哪个 AI 来改的。
type turn struct{ id, stamp, text, by string }

func (v *view) thread(space string, why *ui.Signal[string], focus func()) {
	turns := ui.NewMemoFunc(func() []turn {
		var out []turn
		var last time.Time
		now := v.s.Now.Get()
		for _, e := range v.s.Bench.Get().ThreadOf(space) {
			t, at := turn{id: e.ID, text: e.Text, by: e.By}, domain.At(e.At)
			if last.IsZero() || at.Sub(last) > gapTime {
				t.stamp = domain.Clock(e.At, now)
			}
			last = at
			out = append(out, t)
		}
		return out
	}, same)
	ui.Show(func() bool { return len(turns.Get()) > 0 || why.Get() != "" }, func() {
		tall := ui.NewSignal(float32(0))
		list := ui.ScrollView().Scrollbars(false).FollowEnd().Role(ui.RoleLog).Style(
			grow, s.Gap(12), s.PaddingTop(12), s.PaddingBottom(8), s.MarginBottom(-8), s.Align(s.Stretch),
		).Selectable()
		ui.AfterFrame(func() { tall.Set(list.LayoutBounds().H) })
		fadeEnds(12, 8)(list, tall.Get)
		list.Children(func() {
			offers := ui.NewMemoFunc(v.s.Offers, slices.Equal[[]session.Offer])
			ui.For(turns, func(t turn) string { return t.id }, func(t turn) {
				v.turn(t, func() session.Offer {
					for _, o := range offers.Get() {
						if o.Entry.ID == t.id {
							return o
						}
					}
					return session.Offer{}
				}, focus)
			})
			ui.Show(func() bool { return why.Get() != "" }, func() { v.aside(icInfo, func() string { return why.Get() }, false) })
		})
	})
}

// aside 是工作台说的一小句，前面有个图标。
func (v *view) aside(svg *ui.SVG, text func() string, done bool) {
	ui.Row().Style(s.Align(s.Start), s.Gap(8), s.PaddingX(4), muted, flow, s.Shrink(0)).Children(func() {
		pic(svg, 16).Style(s.MarginTop(2), faint, s.When(done, s.TextColor(doneInk)))
		ui.Text(text).Style(fill)
	})
}

func (v *view) turn(t turn, offer func() session.Offer, focus func()) {
	entry := func() *domain.Entry {
		if e := v.s.Bench.Get().Entry(t.id); e != nil {
			return e
		}
		return &domain.Entry{}
	}
	talk := func() *assistant.Talk {
		if l := v.s.AI().Live; l != nil && l.ID == t.id {
			return &l.Talk
		}
		return nil
	}
	undone := func() bool { return entry().Undone }
	ui.Column().Style(s.Gap(8), s.Align(s.Stretch), s.Shrink(0)).Children(func() {
		if t.stamp != "" {
			ui.Text(t.stamp).Style(s.AlignSelf(s.Center), faint, s.FontSize(textXS), nums)
		}
		if t.by != "" {
			// 外面的 AI 来改的，不是你说的话，不装进气泡
			v.aside(icPencil, func() string { return t.text }, false)
		} else {
			// 新说的一句从发送键那边弹进来
			ui.Text(t.text).Style(
				s.AlignSelf(s.End), s.MaxWidth(s.Percent(85)), s.Padding(8, 12), s.Radius(radiusCard), s.Background(bgSelected), flow,
				s.When(undone, s.Background(bgHover), faint), s.Origin(1, 1), s.Enter(s.Opacity(0), s.Scale(.96)),
				ui.Animate(&ui.Transition{Opacity: true, Pose: true, Animation: timing(settleFor, 0)}),
			)
		}
		v.response(entry, talk, undone)
		// 点完按钮就没了，光标回到输入框，接着说
		v.chatActions(offer, focus)
	})
}

// response 是一句话的回应：AI 说了什么、要不要点头、工作台改了什么。
func (v *view) response(entry func() *domain.Entry, talk func() *assistant.Talk, undone func() bool) {
	reply := func() string {
		if t := talk(); t != nil {
			return t.Text
		}
		return entry().Reply
	}
	// AI 的话不装进气泡：气泡留给你说的，它的直接写在面板上
	ui.Show(func() bool { return reply() != "" }, func() {
		ui.Text(reply).Style(s.PaddingX(4), flow, s.When(undone, faint))
	})
	// look 是下面该有什么。话一段段长出来时，这些不用重画
	type look struct {
		tell, why, asks string
		undone, dots    bool
	}
	ui.DynamicOn(func() look {
		e, t := entry(), talk()
		out := look{tell: e.Tell, undone: e.Undone}
		switch {
		case t != nil && t.State == assistant.Asking:
			out.asks = strings.Join(t.Changes, "\x00")
		case t != nil && t.State == assistant.Running:
			out.dots = t.Text == ""
		case t != nil && t.State == assistant.Failed:
			out.why = t.Why
		case t == nil && e.Cut != "" && !e.Undone:
			out.why = e.Cut
		case t == nil && e.Tell == "" && !e.Undone && e.Reply == "" && e.Cut == "":
			out.why = "没有回答"
		}
		return out
	}, func(l look) {
		if l.undone {
			v.aside(icUndo, func() string { return "已撤销" }, false)
		} else if l.tell != "" {
			v.aside(icCheck, func() string { return l.tell }, true)
		}
		if l.asks != "" {
			v.changes(strings.Split(l.asks, "\x00"))
		}
		if l.dots {
			// 第一个字正好落在三个点的位置
			v.thinking().Role(ui.RoleStatus).Label("正在回答").Style(s.PaddingX(4))
		}
		if l.why != "" {
			v.aside(icInfo, func() string { return l.why }, false)
		}
	})
}

// changes 是要改好几处时先列出来的，等你点头。
func (v *view) changes(all []string) {
	ui.Column().Role(ui.RoleList).Style(s.Gap(8), s.Padding(12), s.Radius(radiusCard), s.Background(bgHover)).Children(func() {
		for i, c := range all {
			ui.Row().Role(ui.RoleListItem).Style(s.Align(s.Start), s.Gap(8), flow, from(0, 4, riseFor, time.Duration(min(i, 3))*stagger)).Children(func() {
				ui.Box().Style(s.Size(4), s.Shrink(0), s.MarginTop(8), s.Radius(radiusFull), s.Background(dotCore))
				ui.Text(c).Style(fill)
			})
		}
	})
	decide := func(yes bool) func() {
		return func() {
			v.s.AI().Decide(yes)
			v.s.Focus.Update(func(n int) int { return n + 1 })
		}
	}
	ui.Row().Style(s.Gap(4)).Children(func() {
		v.button(primary, "采纳", decide(true))
		v.button(ghost, "不用", decide(false))
	})
}

// thinking 是正在想：三个点轮流变深。
func (v *view) thinking() ui.Element {
	return ui.Row().Style(s.Gap(4), s.Height(20), s.Shrink(0), s.Align(s.Center)).Children(func() {
		for i := range 3 {
			v.think(ui.Box().Style(s.Shrink(0)), time.Duration(i)*160*time.Millisecond)
		}
	})
}

// chatActions 是一句底下还能做什么：撤销、改为任务、重试。
func (v *view) chatActions(offer func() session.Offer, focus func()) {
	ui.DynamicOn(offer, func(o session.Offer) {
		if !o.Retry && !o.Take && !o.Fix && !o.Undo && o.Notice == nil {
			return
		}
		do := func(fn func()) func() { return func() { fn(); focus() } }
		// 和上面那句的文字左对齐
		ui.Row().Style(s.Shrink(0), s.MarginTop(-4), s.MarginLeft(16)).Children(func() {
			if o.Notice != nil {
				v.noticeActions(o.Notice, s.Attr{}, focus)
				return
			}
			if o.Retry {
				v.button(ghost, "重试", do(func() { v.s.Again(o.Entry) }))
			}
			if o.Take {
				v.button(ghost, "直接记下", do(func() { v.s.TakeDown(o.Entry) }))
			}
			if o.Fix {
				v.button(ghost, "去设置", func() { v.s.Command("settings") })
			}
			if o.Undo {
				v.button(ghost, "撤销", do(v.s.UndoSaid))
			}
		})
	})
}
