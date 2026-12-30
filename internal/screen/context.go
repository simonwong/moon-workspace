package screen

import (
	"fmt"
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"moon-workspace/internal/assistant"
	"moon-workspace/internal/domain"
)

// share 是说下一句会带上的一类。从左到右的次序不变，对话放最后：它长了就往空的地方长，压缩了就退回来
type share struct {
	name string
	load func(assistant.Load) float64
	// deep 是点有多深，几类靠深浅分
	deep float32
}

var shares = [...]share{
	{"说明", func(l assistant.Load) float64 { return l.Guide }, .24},
	{"工作台", func(l assistant.Load) float64 { return l.Bench }, .44},
	{"记忆", func(l assistant.Load) float64 { return l.Memory }, .68},
	{"对话", func(l assistant.Load) float64 { return l.Chat }, 1},
}

const (
	fieldCols, fieldRows = 40, 8
	fieldDots            = fieldCols * fieldRows
	// 一格 6 像素，隔 2 像素
	fieldPitch, fieldDot = 8.0, 6.0
	// ripple 是变化从头传到尾要多久
	ripple = 120 * time.Millisecond
	// vacant 是还空着的点
	vacant = -1
)

func inK(n float64) string { return fmt.Sprintf("%.1fK", n/1000) }

func (v *view) meter() *assistant.Meter {
	return v.s.AI().Meter(v.s.Bench.Get(), v.s.Space(), v.s.Route().ID, v.s.Now.Get())
}

// owners 说每个点属于哪一类。有内容的至少占一个点，看得到。
func owners(m assistant.Meter) (out [fieldDots]int) {
	at := 0
	for k, p := range shares {
		n := p.load(m.Load)
		if n <= 0 {
			continue
		}
		for range max(1, int(math.Round(n/m.Limit*fieldDots))) {
			if at < fieldDots {
				out[at] = k
				at++
			}
		}
	}
	for ; at < fieldDots; at++ {
		out[at] = vacant
	}
	return out
}

// dotField 是用了多少：一个点 100 token，按列填满。换了主人的点依次变过去，像一道波。
func (v *view) dotField(meter *ui.Memo[assistant.Meter], hot *ui.Signal[int]) ui.Element {
	now := owners(meter.Peek())
	was, since := now, time.Time{}
	// 指着哪一类，别的就淡下去
	var dim [len(shares) + 1]*ui.Animated
	for i := range dim {
		dim[i] = ui.AnimateTo(func() float32 {
			if h := hot.Get(); h != vacant && h != i-1 {
				return .24
			}
			return 1
		}, ui.Animation{Duration: pressFor, Ease: easeOut, NonMotion: true})
	}
	el := ui.Box().Style(s.Size(fieldCols*fieldPitch-2, fieldRows*fieldPitch-2), s.Shrink(0)).AccessHidden(true).Draw(func(p *ui.Painter, r ui.Rect) {
		first, last := -1, 0
		for i := range now {
			if now[i] != was[i] {
				if first < 0 {
					first = i
				}
				last = i
			}
		}
		gone, moving := p.Now().Sub(since), false
		for i, k := range now {
			show, size := float32(1), float32(1)
			if k != was[i] {
				late := time.Duration(float64(ripple) * float64(i-first) / float64(max(1, last-first)))
				t := clamp01(float64(gone-late) / float64(fadeFor))
				if moving = moving || t < 1; t < 1 {
					show = easeOut(float32(t))
					if !p.ReduceMotion() {
						size = .9 + .1*show
					}
				}
			}
			ink := bgSelected
			if k != vacant {
				ink = dotCore
				show *= shares[k].deep
			}
			show *= dim[k+1].Peek()
			d := fieldDot * size
			x, y := r.X+float32(i/fieldRows)*fieldPitch+(fieldDot-d)/2, r.Y+float32(i%fieldRows)*fieldPitch+(fieldDot-d)/2
			p.Fill(ui.Rect{X: x, Y: y, W: d, H: d}, ink.Alpha(show), 0)
		}
		if moving {
			p.AnimationFrame()
		}
	})
	ui.Watch(func() [fieldDots]int { return owners(meter.Get()) }, func(to, _ [fieldDots]int) {
		if to != now {
			was, now, since = now, to, v.c.Now()
			el.Repaint()
		}
	})
	ui.Watch(func() (sum float32) {
		for _, d := range dim {
			sum += d.Get()
		}
		return sum
	}, func(float32, float32) { el.Repaint() })
	return el.OnPointer(func(e ui.PointerEvent) {}).OnPointerMove(func(x, y float32) {
		b := el.Bounds()
		at := int((x-b.X)/fieldPitch)*fieldRows + min(fieldRows-1, max(0, int((y-b.Y)/fieldPitch)))
		hot.Set(now[min(fieldDots-1, max(0, at))])
	}).OnHover(func(in bool) {
		if !in {
			hot.Set(vacant)
		}
	})
}

// context 是说下一句会带上什么：各占多少，记住了什么，更早的压成了什么。
func (v *view) context(space string) {
	meter := ui.NewMemo(func() assistant.Meter {
		if m := v.meter(); m != nil {
			return *m
		}
		return assistant.Meter{Limit: assistant.Limit}
	})
	digest := func() *domain.Digest {
		if d, ok := v.s.Bench.Get().Digests[space]; ok {
			return &d
		}
		return nil
	}
	squeezing := func() bool { return v.s.AI().Squeezing == space }
	hot, why, press := ui.NewSignal(vacant), ui.NewSignal(""), ui.NewAnimated(1, timing(140*time.Millisecond, 0))
	// 做不成就写原因
	try := func(no string) bool { why.Set(no); return no == "" }

	ui.ScrollView().Scrollbars(false).Role(ui.RoleGroup).Label("上下文").Style(
		grow, s.Gap(16), s.PaddingX(8), s.PaddingBottom(8), s.Align(s.Stretch), s.Enter(s.Opacity(0)), ui.Animate(&ui.Transition{Opacity: true, Animation: timing(fadeFor, 0)}),
	).Children(func() {
		ui.Row().Style(s.Shrink(0), s.Align(s.Center), s.Gap(4), s.MarginLeft(-4)).Children(func() {
			v.iconButton("回到对话", icBack, v.s.CloseSheet)
			ui.Text("上下文").Role(ui.RoleHeading).Style(fill, big, s.FontWeight(600))
			ui.Show(func() bool { return meter.Get().Foldable > 0 || squeezing() || digest() == nil }, func() {
				v.buttonOf(secondary, func() {
					why.Set("")
					v.s.AI().Squeeze(space, func(no string) {
						if try(no) && !v.still() {
							// 压好了，整块轻轻收一下
							press.Set(.94)
							v.c.After(110*time.Millisecond, func() { press.Set(1) })
						}
					})
				}, func() {
					ui.Text(func() string {
						if squeezing() {
							return "正在压缩"
						}
						return "压缩对话"
					})
				}).Disabled(func() bool { return squeezing() || meter.Get().Foldable == 0 })
			}, func() { v.button(ghost, "恢复原文", v.s.Restate) })
		})

		used := func() string { return inK(meter.Get().Load.Total()) }
		ui.Row().Style(s.Shrink(0), s.Align(s.Baseline), s.Gap(8), muted).Label(func() string {
			m, h := meter.Get(), hot.Get()
			if h != vacant {
				return shares[h].name + "约 " + inK(shares[h].load(m.Load)) + "，上限 " + inK(m.Limit)
			}
			return "一共约 " + used() + "，上限 " + inK(m.Limit)
		}).Children(func() {
			number := s.Of(s.MinWidth(64), nums, s.TextColor(fgPrimary), s.FontSize(textTitle), s.FontWeight(600), s.FixedLineHeight(28))
			// 用量变了才滚；指着看各类占多少，来回划很快，直接换
			ui.Show(func() bool { return hot.Get() == vacant }, func() {
				ui.Text(used).Style(number).ContentTransition(ui.ContentTransition{Numeric: true, Animation: timing(riseFor, 0)})
			}, func() {
				ui.Text(func() string {
					if h := hot.Get(); h != vacant {
						return inK(shares[h].load(meter.Get().Load))
					}
					return ""
				}).Style(number)
			})
			ui.Text(func() string {
				if h := hot.Get(); h != vacant {
					return shares[h].name
				}
				return fmt.Sprintf("共 %gK token，满了自动压缩", meter.Get().Limit/1000)
			})
		})
		v.dotField(meter, hot).Style(s.ScaleY(press.Get))
		ui.Row().Role(ui.RoleList).Style(s.Shrink(0), s.Gap(4), s.Margin(-8, -8, 0, -8)).Children(func() {
			for i, p := range shares {
				on := func() bool { return hot.Get() == i }
				ui.ButtonBase().Label(func() string { return p.name + "，约 " + inK(p.load(meter.Get().Load)) }).OnHover(func(in bool) {
					if in {
						hot.Set(i)
					} else if hot.Peek() == i {
						hot.Set(vacant)
					}
				}).OnFocus(func(in bool) {
					if in {
						hot.Set(i)
					} else {
						hot.Set(vacant)
					}
				}).Style(
					s.Height(control), s.PaddingX(8), s.Gap(8), s.Radius(radiusControl), muted, pressable, s.When(on, s.Background(bgHover), s.TextColor(fgPrimary)),
				).Children(func() {
					ui.Box().Style(s.Size(6), s.Shrink(0), s.Background(dotCore), s.Opacity(p.deep))
					ui.Text(p.name)
				})
			}
		})

		head := func(text func() string) {
			ui.Text(text).Role(ui.RoleHeading).Style(s.MarginBottom(4), muted, s.FontSize(textSM))
		}
		v.memories(space, try, why, head)
		ui.Show(func() bool { return digest() != nil }, func() {
			ui.Column().Selectable().Style(s.Shrink(0), s.Align(s.Stretch)).Children(func() {
				now := func() domain.Digest {
					if d := digest(); d != nil {
						return *d
					}
					return domain.Digest{}
				}
				head(func() string { return fmt.Sprintf("更早的 %d 句，已压成摘要", now().Count) })
				ui.Text(func() string {
					if t := now().Text; t != "" {
						return t
					}
					return "没有值得留下的内容。"
				}).Style(flow)
			})
		})
		// 刚删了一条之类，可以撤销
		note := s.Of(s.Shrink(0), s.Align(s.Center), s.Gap(8), muted, flow)
		undo := func() string {
			if n := v.s.Last.Get(); n != nil && n.Spoken && n.Undo {
				return n.Tell
			}
			return ""
		}
		ui.Show(func() bool { return why.Get() != "" }, func() {
			ui.Row().Role(ui.RoleAlert).Style(note).Children(func() {
				pic(icInfo, 16)
				ui.Text(why.Get).Style(fill)
			})
		}, func() {
			ui.Show(func() bool { return undo() != "" }, func() {
				ui.Row().Role(ui.RoleStatus).Style(note).Children(func() {
					ui.Text(undo).Style(fill)
					v.button(ghost, "撤销", v.s.Undo)
				})
			})
		})
	})
}

func (v *view) memories(space string, try func(string) bool, why *ui.Signal[string], head func(func() string)) {
	all := func() []string {
		var out []string
		for _, m := range v.s.Bench.Get().MemoriesOf(space) {
			out = append(out, m.ID)
		}
		return out
	}
	ui.Column().Style(s.Shrink(0), s.Align(s.Stretch)).Children(func() {
		head(func() string { return "记忆" })
		ui.Column().Role(ui.RoleList).Style(s.Align(s.Stretch)).Children(func() {
			ui.For(all, func(id string) string { return id }, func(id string) {
				mine := lastOf(func() *domain.Memory {
					for _, m := range v.s.Bench.Get().MemoriesOf(space) {
						if m.ID == id {
							return m
						}
					}
					return nil
				})
				text := func() string { return mine.Get().Text }
				edit := func(t string) domain.Op {
					if t == "" {
						return domain.Op{Do: "forget", ID: id}
					}
					return domain.Op{Do: "edit-memory", ID: id, Text: t}
				}
				ui.Row().Role(ui.RoleListItem).Style(s.Align(s.Start), s.Justify(s.SpaceBetween), s.Gap(4), s.MarginRight(-8)).Children(func() {
					ui.Box().Style(fill, s.PaddingY(4), flow).Children(func() {
						v.editable(blank{label: "记忆", value: text, max: 200, check: func(t string) string {
							// 先试一遍，做不成就留在这里接着改
							if r := domain.Apply(v.s.Bench.Peek(), edit(t), domain.Stamp(v.c.Now())); r.Refused {
								return r.Tell
							}
							return ""
						}, save: func(t string) { try(v.s.Keep(edit(t))) }})
					})
					v.iconButton("删除", icClose, func() { try(v.s.Keep(edit(""))) }).Label(func() string { return "删除「" + text() + "」" }).
						Style(s.Opacity(0), s.GroupHover(s.Opacity(1)), s.GroupFocusWithin(s.Opacity(1)))
				}).Group()
			})
		})
		ui.Show(func() bool { return len(all()) < domain.MaxMemories }, func() {
			text := ui.NewSignal("")
			v.typing(text)
			do := func() {
				if t := domain.Trim(text.Peek()); t != "" && try(v.s.Keep(domain.Op{Do: "remember", SpaceID: space, Text: text.Peek()})) {
					text.Set("")
				}
			}
			ui.Row().Style(
				s.Height(controlLG), s.Shrink(0), s.Align(s.Center), s.PaddingRight(4), s.PaddingLeft(12), s.Margin(8, -8, 0, -8), s.Radius(radiusCanvas),
				s.Background(bgRaised), s.Shadow(outline(lineStrong)), s.FocusWithin(s.Shadow(outline(accent))),
			).Children(func() {
				in := ui.TextInputBase(text).MaxLength(200).Placeholder(func() string {
					if len(all()) > 0 {
						return "再记一条"
					}
					return "记一条，比如常用的技术栈"
				}).OnChange(func() { why.Set("") }).OnSubmit(do)
				in.Label("新的记忆").FocusRing(false).Style(fill, s.Height(control), caret)
				v.iconButton("记住", icPlus, do).Disabled(func() bool { return domain.Trim(text.Get()) == "" })
			})
		})
	})
}

// ring 是输入框里的小圆环：用了多少。点开看详情。
func (v *view) ring() {
	// 要把整份资料过一遍，圆环、名字、悬停说明一起用这一次算的
	part := ui.NewMemo(func() float32 {
		if m := v.meter(); m != nil {
			return float32(min(1, m.Load.Total()/m.Limit))
		}
		return 0
	}).Get
	name := func() string { return fmt.Sprintf("上下文，已用 %.0f%%", part()*100) }
	at := ui.AnimateTo(part, timing(settleFor, 0))
	b := ui.ButtonBase()
	b.Label(name).Tooltip(name).OnClick(v.s.ShowSheet).Style(iconStyle).Children(func() {
		el := ui.Box().Style(s.Size(16), s.Shrink(0)).AccessHidden(true).Draw(func(p *ui.Painter, r ui.Rect) {
			x, y := r.X+8, r.Y+8
			p.StrokePath(new(ui.Path).Circle(x, y, 6), 2, lineStrong)
			if part := at.Peek(); part > 0 {
				ink := fgSecondary
				if p.Hovered() {
					ink = fgPrimary
				}
				arc := new(ui.Path).MoveTo(x, y-6)
				for i := range 49 {
					turn := 2 * math.Pi * float64(part) * float64(i) / 48
					arc.LineTo(x+6*float32(math.Sin(turn)), y-6*float32(math.Cos(turn)))
				}
				p.StrokePath(arc.Cap(ui.RoundCap), 2, ink)
			}
		})
		ui.Watch(at.Get, func(float32, float32) { el.Repaint() })
	})
}
