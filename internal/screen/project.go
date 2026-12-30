package screen

import (
	"math"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"moon-workspace/internal/domain"
	"moon-workspace/internal/session"
)

// lastOf 跟着一行数据走。它没有了的那一刻，还给最后的样子，页面随后就换走。
func lastOf[T any](get func() *T) *ui.Memo[*T] {
	last := ui.Untrack(get)
	return ui.NewMemo(func() *T {
		if now := get(); now != nil {
			last = now
		}
		return last
	})
}

// stand 是一个项目此刻站在哪，页面上几处都照它。
type stand struct {
	title, note string
	ask         *domain.Question
	next        *domain.Task
	also        []*domain.Task
	answers     []domain.Answer
	held, ended bool
}

func (v *view) stand(p *domain.Project) stand {
	wb, now := v.s.Bench.Get(), v.s.Now.Get()
	today := domain.ToDay(now)
	// 暂停时下一步也停着：先问恢复到哪个，它列在下面
	st := stand{held: wb.ActivityOf(p) == domain.OnHold, ended: domain.IsEnded(p)}
	underway := wb.Underway(p.ID, today)
	if !st.held && len(underway) > 0 {
		st.next = underway[0]
	}
	if l := wb.LineOf(p, now); l != nil {
		st.ask = l.Ask
	}
	waiting := v.waiting(p)
	switch {
	case st.ask != nil:
		st.title, st.answers = st.ask.Say, st.ask.Answers
	case st.next != nil:
		st.title = "先" + strings.TrimPrefix(st.next.Say, "先") + "。"
	case st.held:
		st.title, st.answers = "已暂停。", domain.BackAnswers(p)
	case st.ended:
		st.title, st.answers = "项目已"+domain.StateOf(p.Kind, p.State).Name+"。", domain.BackAnswers(p)
	case len(waiting) > 0:
		w := waiting[0]
		st.title, st.answers = "等待"+w.Wait.On+"，"+domain.DayText(w.Wait.Until, now)+"回访。", domain.WaitAsk(w).Answers
	default:
		st.title = "维护中，" + domain.DayText(domain.ReviewDay(p), now) + "回访。"
	}
	// 手上不止一件时，说清这件凭什么在前
	switch {
	case st.ask != nil:
		st.note = st.ask.Note
	case st.held || st.ended:
		st.note = "接着做的话，换到哪个？"
	case st.next != nil:
		st.note = domain.Reasons(wb.ReasonOf(st.next, underway, today), st.next, now)
	}
	// 上面已经写着的那件不再列一遍
	st.also = underway
	if st.ask == nil && !st.held && len(underway) > 0 {
		st.also = underway[1:]
	}
	return st
}

func (v *view) waiting(p *domain.Project) []*domain.Task {
	out := v.tasksIn(p, domain.Waiting)
	slices.SortStableFunc(out, func(a, b *domain.Task) int { return strings.Compare(a.Wait.Until, b.Wait.Until) })
	return out
}

func (v *view) tasksIn(p *domain.Project, state domain.TaskState) []*domain.Task {
	var out []*domain.Task
	for _, t := range v.s.Bench.Get().TasksOf(p.ID) {
		if t.State == state {
			out = append(out, t)
		}
	}
	return out
}

// project 顶上是资料，中间照时间排：做完了、现在、在等、接下来；底下是说明。
func (v *view) project(id string) {
	mine := lastOf(func() *domain.Project { return v.s.Bench.Get().Projects.Get(id) })
	p := mine.Get
	now := ui.NewMemoFunc(func() stand { return v.stand(p()) }, same)
	edit := func(patch domain.Patch) string { return v.s.Run(domain.Op{Do: "edit-project", ID: id, Patch: &patch}) }
	narrow := func() bool { return v.wide() <= 960 }
	stopping := ui.NewSignal(false)

	v.scene(func() {
		v.projectHead(p, now, edit, stopping)
		v.cols4(id, p, now, narrow)

		foot := s.Of(big, s.FixedLineHeight(28))
		label := func(t string) { ui.Text(t).Role(ui.RoleHeading).Style(muted, s.FixedLineHeight(28)) }
		ui.Box().Style(s.Columns(func() s.TrackList {
			if narrow() {
				return s.Repeat(1, s.Fr(1))
			}
			return s.Tracks(s.Fr(2), s.Fr(1))
		}), s.GapX(40), s.GapY(24), s.PaddingTop(32), s.Align(s.Start)).Children(func() {
			ui.Column().Style(s.MinWidth(0), s.Align(s.Stretch)).Children(func() {
				label("说明")
				ui.Column().Style(s.Align(s.Stretch), foot).Children(func() {
					v.memo(func() string { return "说明" }, "写点背景、约定、别忘了的事", domain.MaxMemo, func() string { return p().Memo }, func(t string) string { return edit(domain.Patch{Memo: &t}) })
				})
			})
			ui.Show(func() bool { return p().Stop != "" || stopping.Get() }, func() {
				ui.Column().Style(s.MinWidth(0), s.Align(s.Stretch)).Children(func() {
					label("停止条件")
					v.editable(blank{
						label: "停止条件", hint: "到什么程度就停", start: ui.Untrack(p).Stop == "",
						value: func() string { return p().Stop }, save: func(t string) { edit(domain.Patch{Stop: &t}) },
					}).Style(foot)
				})
			})
			said := func() []*domain.Entry { return v.s.Bench.Get().EntriesOf(id) }
			ui.Show(func() bool { return len(said()) > 0 }, func() {
				open := ui.NewSignal(false)
				ui.Column().Style(s.ColumnSpan(-1), s.Align(s.Start)).Children(func() {
					v.saidButton(open).Style(s.MarginLeft(-12))
					ui.Show(open.Get, func() {
						ui.DynamicOn(func() string { return itoa(len(said())) }, func(string) { v.entries(ui.Untrack(said)) })
					})
				})
			})
		})
	}).Style(s.PaddingTop(func() float32 {
		if narrow() {
			return 80
		}
		return 96
	}))
}

// saidButton 看原话、收起原话，宽度按长的那个留。
func (v *view) saidButton(open *ui.Signal[bool]) ui.Element {
	return ui.ButtonBase().Expanded(open.Get).OnClick(func() { open.Set(!open.Peek()) }).Style(buttonBase, buttonTones[ghost]).Children(func() {
		ui.Text(func() string {
			if open.Get() {
				return "收起原话"
			}
			return "看原话"
		}).Style(s.Width(float32(math.Ceil(float64(v.c.ShapeText("收起原话", s.Of(s.FontSize(textMD), s.FontWeight(500)), 0).Width)))))
	})
}

func (v *view) projectHead(p func() *domain.Project, now *ui.Memo[stand], edit func(domain.Patch) string, stopping *ui.Signal[bool]) {
	menu := func() []choice {
		p, st, wb := p(), now.Get(), v.s.Bench.Get()
		remove := choice{label: "删除", icon: icTrash, risk: true, do: func() { v.s.Run(domain.Op{Do: "delete-project", ID: p.ID}) }}
		if st.ended {
			return []choice{remove}
		}
		var out []choice
		if st.next != nil && st.ask == nil && wb.Front(st.next.SpaceID, v.s.Now.Get()) != st.next {
			out = append(out, choice{label: "先做这件", icon: icTop, do: func() { v.s.Run(domain.Op{Do: "lead", ID: st.next.ID}) }})
		}
		for _, sp := range wb.SpaceList() {
			if sp.ID != p.SpaceID {
				out = append(out, choice{label: "移到" + sp.Name + "空间", icon: icPutIn, do: func() { v.s.Run(domain.Op{Do: "move-space", ID: p.ID, SpaceID: sp.ID}) }})
			}
		}
		if p.Stop == "" {
			out = append(out, choice{label: "设定停止条件", icon: icFinish, do: func() { stopping.Set(true) }})
		}
		return append(out, remove)
	}
	// 窗口矮时也小一点
	hero := func() float32 { return clamp(min(.03125*v.w(), .052*v.h()), 30, 40) }
	ui.Row().Style(s.Align(s.Start), s.Gap(12)).Children(func() {
		v.editable(blank{
			label: "项目名称", hint: "写个名字", max: 24, value: func() string { return p().Name },
			save: func(t string) {
				if t != "" {
					edit(domain.Patch{Name: &t})
				}
			},
		}).Style(s.FontSize(hero), s.FontWeight(600), s.FixedLineHeight(func() float32 { return hero() * 1.28 }), s.LetterSpacing(func() float32 { return -.017 * hero() }), s.Balance(true),
			// 改名时要有地方写，不按原来那几个字的宽
			s.FocusWithin(s.Grow(1)))
		open := ui.NewSignal(false)
		v.menu(func(m *ui.MenuParts) {
			v.moreButton(m, func() string { return "更多操作" }, open).Style(s.MarginTop(func() float32 { return (hero()*1.28 - control) / 2 }))
		}, open, menuLook{}, func() []choice { return ui.Untrack(menu) })
	})
	v.editable(blank{
		label: "目标", hint: "写一句目标", value: func() string { return p().Goal }, save: func(t string) { edit(domain.Patch{Goal: &t}) },
	}).Style(s.MarginTop(4), big, muted, s.FixedLineHeight(28))

	ui.Row().Style(s.Wrap(true), s.Align(s.Center), s.Gap(4), s.MarginTop(12), s.MarginLeft(-8)).Children(func() {
		one, zero := func() int { return 1 }, func() int { return 0 }
		pick(v, selectLook{label: "状态", hot: "s", first: one, chip: true}, func() []option[domain.State] {
			var out []option[domain.State]
			for _, st := range domain.States[p().Kind] {
				out = append(out, option[domain.State]{st.ID, st.Name, projectMarks[st.ID]})
			}
			return out
		}, func() domain.State { return p().State }, func(to domain.State) { v.s.Run(domain.Op{Do: "set-state", ID: p().ID, State: to}) })
		pick(v, selectLook{label: "优先级", hot: "p", first: zero, chip: true, shown: orElse(func() bool { return p().Priority == "" }, "优先级")},
			func() []option[domain.Priority] { return levels }, func() domain.Priority { return p().Priority }, func(to domain.Priority) { edit(domain.Patch{Priority: &to}) })
		ui.Show(func() bool { return len(v.areas()) > 1 }, func() {
			pick(v, selectLook{label: "领域", chip: true, shown: orElse(func() bool { return p().AreaID == "" }, "领域")},
				v.areas, func() string { return p().AreaID }, func(to string) { edit(domain.Patch{AreaID: &to}) })
		})
		pick(v, selectLook{label: "类型", chip: true}, kinds, func() domain.Kind { return p().Kind }, func(to domain.Kind) { edit(domain.Patch{Kind: &to}) })
		ui.Text(func() string { return domain.SinceOf(p(), v.s.Now.Get()) }).Style(s.MarginLeft(8), muted, s.FontSize(textSM))
		v.iconButton("Mindset：各状态是什么样子", icBook, func() { v.s.Go(session.Route{Page: session.Mindset, Kind: p().Kind}) })
	})
	v.links(func() []domain.Link { return p().Links }, func(all []domain.Link) string { return edit(domain.Patch{Links: &all}) })
}

func orElse(when func() bool, text string) func() string {
	return func() string {
		if when() {
			return text
		}
		return ""
	}
}

// cols4 是照时间排的四栏。地方窄时先看现在，其余三栏排在下面。
func (v *view) cols4(id string, p func() *domain.Project, now *ui.Memo[stand], narrow func() bool) {
	still := func() bool { st := now.Get(); return st.held || st.ended }
	names := []string{"done", "doing", "waiting", "later"}
	var spots [4]ui.Element
	at := ui.NewSignalFunc([]point(nil), slices.Equal)
	body := ui.Box().Style(
		s.Columns(func() s.TrackList {
			if narrow() {
				return s.Repeat(3, s.Fr(1))
			}
			return s.Tracks(s.Fr(1), s.Fr(2), s.Fr(1.25), s.Fr(1.1))
		}),
		s.GapX(32), s.GapY(32), s.MarginTop(32), s.When(narrow, s.GapX(24), s.GapY(20)), s.Align(s.Start),
	)
	// 正在做的那个圆大一圈，都是整格
	const nowR = 7 * pitch
	body.Children(func() {
		base := v.dots(body, func() []orb {
			var out []orb
			for i, o := range at.Get() {
				r, density := 12.0, []float64{1, 1, .5, .2}[i]
				if i == 1 {
					r = nowR
					if still() {
						density = .12
					}
				}
				out = append(out, orb{id: names[i], point: o, r: r, density: density, phase: 1, current: i == 1 && !still(), linked: true})
			}
			return out
		})
		// 圆画在哪看排好以后各栏的头在哪
		ui.AfterFrame(func() {
			b := base.el.LayoutBounds()
			var out []point
			for i, el := range spots {
				o, r := el.LayoutBounds(), 12.0
				if i == 1 {
					r = nowR
				}
				// 几个圆差的都是整格，每个才一样圆
				whole := func(v float32) float64 { return math.Round(float64(v)/pitch) * pitch }
				out = append(out, point{whole(o.X-b.X) + r, whole(o.Y-b.Y) + 20})
			}
			at.Set(out)
		})
		col := func(i int, name func() string, inside func()) ui.Element {
			return ui.Column().Style(s.MinWidth(0), s.Align(s.Stretch)).Children(func() {
				spots[i] = ui.Box().Style(s.Height(40), s.MarginBottom(8))
				ui.Text(name).Role(ui.RoleHeading).Style(muted, s.FixedLineHeight(28))
				inside()
			})
		}
		said := func(t string) func() string { return func() string { return t } }
		done := ui.NewMemoFunc(func() []*domain.Task {
			out := v.tasksIn(p(), domain.Done)
			slices.SortStableFunc(out, func(a, b *domain.Task) int { return strings.Compare(b.ClosedAt, a.ClosedAt) })
			return out
		}, same)
		col(0, func() string {
			if n := len(done.Get()); n > 0 {
				return "做完了 " + itoa(n) + " 件"
			}
			return "做完了"
		}, func() { v.few(done.Get, 3, said("还没有")) })
		col(1, said("现在"), func() {
			ui.Dynamic(func() { v.doing(now.Get()) })
			ui.Show(func() bool { return len(now.Get().also) > 0 }, func() {
				ui.Text(func() string {
					if st := now.Get(); st.ask != nil || st.held {
						return "手上的"
					}
					return "同时在做"
				}).Role(ui.RoleHeading).Style(s.MarginTop(20), muted, s.FixedLineHeight(28))
				v.few(func() []*domain.Task { return now.Get().also }, 3, nil)
			})
		}).Style(s.When(narrow, s.ColumnSpan(-1), s.Order(-1)))
		col(2, said("在等"), func() { v.few(func() []*domain.Task { return v.waiting(p()) }, 4, said("没有在等的")) })
		col(3, said("接下来"), func() {
			v.few(func() []*domain.Task { return v.s.Bench.Get().CandidatesOf(id, v.s.Now.Get()) }, 5, orElse(func() bool { return now.Get().ended }, "没有"))
			ui.Show(func() bool { return !now.Get().ended }, func() {
				v.addTask(func(say string) string {
					later := true
					return v.s.Run(domain.Op{Do: "task", SpaceID: p().SpaceID, ProjectID: id, Draft: &domain.Draft{Say: say}, Later: &later})
				})
			})
		})
	})
}

func (v *view) doing(st stand) {
	title := s.Of(s.FontSize(textTitle), s.FontWeight(600), s.FixedLineHeight(30), s.Balance(true), s.MinWidth(0))
	if st.next != nil && st.ask == nil {
		v.link(func() { v.s.Open(session.Task, st.next.ID) }, func() { ui.Text(st.title).Role(ui.RoleHeading).Style(title) }).Style(s.AlignSelf(s.Start), s.MaxWidth(s.Percent(100)))
	} else {
		ui.Text(st.title).Role(ui.RoleHeading).Style(title)
	}
	if st.note != "" {
		ui.Text(st.note).Style(s.MarginTop(4), muted, big)
	}
	answerRow(func() {
		if st.ask == nil && st.next != nil {
			do := func(what string) func() { return func() { v.s.Run(domain.Op{Do: what, ID: st.next.ID}) } }
			v.digit(1, "", v.button(primary, "完成", do("finish")), do("finish"))
			v.digit(2, "", v.button(secondary, "放回候选", do("defer")), do("defer"))
			return
		}
		look := answerLook{digits: true}
		if st.ask != nil {
			look.primary, look.say = true, func() { v.s.Speak("") }
		}
		v.answers(st.answers, look)
	}).Style(s.MarginTop(12))
}

// few 是几件任务，多了先收着。只多出一件，就不用点开。none 是一件也没有时写什么。
func (v *view) few(all func() []*domain.Task, most int, none func() string) {
	type row struct {
		id, say, fact string
		priority      domain.Priority
		wait          bool
	}
	whole := ui.NewSignal(false)
	jump := ""
	rows := ui.NewMemoFunc(func() []row {
		now := v.s.Now.Get()
		var out []row
		for _, t := range all() {
			r := row{id: t.ID, say: t.Say}
			if t.State != domain.Done {
				r.priority = t.Priority
				if t.State == domain.Waiting {
					r.wait, r.fact = true, t.Wait.On+"，"+domain.DayText(t.Wait.Until, now)+"回访"
				} else if t.When != nil {
					r.fact = domain.Deadline(t, now)
				}
			}
			out = append(out, r)
		}
		return out
	}, same)
	folded := func() bool { return !whole.Get() && len(rows.Get()) > most+1 }
	line := s.Of(big, s.FixedLineHeight(28))
	ui.Column().Role(ui.RoleList).Style(s.Align(s.Stretch), s.MinWidth(0)).Children(func() {
		ui.For(func() []row {
			if folded() {
				return rows.Get()[:most]
			}
			return rows.Get()
		}, func(r row) string { return r.id }, func(r row) {
			ui.Row().Role(ui.RoleListItem).Style(s.Wrap(true), s.Align(s.Baseline), s.MarginX(-8)).Children(func() {
				b := v.link(func() { v.s.Open(session.Task, r.id) }, func() { v.saidWith(r.say, r.priority) }).Style(line, s.MarginX(0), s.MaxWidth(s.Percent(100)))
				if jump == r.id {
					b.AutoFocus(quietly)
					jump = ""
				}
				if r.fact != "" {
					fact := ui.Text(r.fact).Style(muted, s.FontSize(textXS))
					if r.wait {
						fact.Style(s.Basis(s.Percent(100)), s.PaddingX(8), s.MarginBottom(4))
					} else {
						fact.Style(s.MarginLeft(0))
					}
				}
			})
		})
		ui.Show(folded, func() {
			v.link(func() {
				jump = rows.Peek()[most].id
				whole.Set(true)
			}, func() {
				ui.Text(func() string { return "还有 " + itoa(len(rows.Get())-most) + " 件" })
			}).Style(line, faint, s.AlignSelf(s.Start))
		})
		if none != nil {
			ui.Show(func() bool { return len(rows.Get()) == 0 && none() != "" }, func() { ui.Text(none).Style(line, faint) })
		}
	})
}

// addTask 想到一件就记一件，回车接着写下一件。
func (v *view) addTask(add func(string) string) {
	writing := ui.NewSignal(false)
	back := false
	line := s.Of(big, s.Height(28))
	ui.DynamicOn(writing.Get, func(on bool) {
		if !on {
			b := v.link(func() { writing.Set(true) }, func() {
				pic(icPlus, 14)
				ui.Text("加一件")
			}).Style(line, faint, s.Gap(4), s.AlignSelf(s.Start))
			if back {
				b.AutoFocus(quietly)
			}
			back = false
			return
		}
		text := ui.NewSignal("")
		v.typing(text)
		live := true
		end := func(keys bool) { live = false; back = keys; writing.Set(false) }
		put := func() {
			if t := domain.Trim(text.Peek()); t != "" && add(t) == "" {
				text.Set("")
			}
		}
		in := ui.TextInputBase(text).Placeholder("写一件，回车加上").MaxLength(200)
		in.OnTextKey(func(k ui.TextKey) bool {
			switch {
			case k.Key == ui.KeyEscape, k.Key == ui.KeyEnter && domain.Trim(text.Peek()) == "":
				end(true)
			case k.Key == ui.KeyEnter:
				put()
			default:
				return false
			}
			return true
		})
		in.OnFocus(func(on bool) {
			if !on && live {
				put()
				end(false)
			}
		})
		in.Label("加一件接下来要做的").AutoFocus(quietly).FocusRingOffset(2).Style(line, caret, s.Radius(radiusChip))
	})
}
