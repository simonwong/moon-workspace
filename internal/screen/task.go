package screen

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"moon-workspace/internal/domain"
	"moon-workspace/internal/session"
)

var stateNames = map[domain.TaskState]string{
	domain.Candidate: "候选", domain.Proposed: "提议", domain.Open: "进行中", domain.Waiting: "等待中",
	domain.Done: "已完成", domain.Declined: "已跳过", domain.GivenUp: "已放弃",
}

// toState：选了另一个状态，等于做哪件事。等待先写“对方”、一周后回访，下面都能改
func toState(t *domain.Task, to domain.TaskState) domain.Op {
	op := domain.Op{ID: t.ID}
	switch {
	case !domain.IsLive(t):
		op.Do, op.To = "reopen", "candidate"
		if to == domain.Open {
			op.To = "open"
		}
	case to == domain.Candidate:
		op.Do = "defer"
	case to == domain.Open && t.State == domain.Waiting:
		op.Do = "arrived"
	case to == domain.Open:
		op.Do = "accept"
	case to == domain.Waiting:
		op.Do, op.On, op.Days = "wait", "对方", 7
	case to == domain.Done:
		op.Do = "finish"
	default:
		op.Do = "drop-task"
	}
	return op
}

const dayHint = "可以写“周五前”“8 月 3 日”“3 天后”"

func (v *view) task(id string) {
	mine := lastOf(func() *domain.Task { return v.s.Bench.Get().Tasks.Get(id) })
	t := mine.Get
	home := func() *domain.Project { return v.s.Bench.Get().Projects.Get(t().ProjectID) }
	live := func() bool { return domain.IsLive(t()) }
	now := v.s.Now.Get
	folded := func() bool { return v.s.Bench.Get().IsFolded(t(), now()) }
	run := func(op domain.Op) { v.s.Run(op) }
	edit := func(p domain.Patch) { run(domain.Op{Do: "edit-task", ID: id, Patch: &p}) }
	low := func() bool { return v.h() <= 700 }

	v.scene(func() {
		ui.Column().Style(s.MaxWidth(640), s.Align(s.Stretch)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.MarginBottom(4), big, muted).Children(func() {
				type from struct{ id, name string }
				ui.DynamicOn(func() from {
					if p := home(); p != nil {
						return from{p.ID, p.Name}
					}
					return from{}
				}, func(p from) {
					if p.id == "" {
						ui.Text("独立任务")
						return
					}
					v.link(func() { v.s.Open(session.Project, p.id) }, func() { ui.Text(p.name).Style(s.SingleLine(true), s.MinWidth(0)) })
				})
				ui.Show(folded, func() {
					ui.Text(func() string {
						return "·  已收起，" + itoa(v.s.Bench.Get().QuietTask(t(), now())) + " 天没动静"
					}).Style(s.Shrink(0))
				})
			})
			title := s.Of(s.FontSize(textHead), s.FontWeight(600), s.FixedLineHeight(33), s.LetterSpacing(-.011*textHead), s.Balance(true))
			ui.Show(live, func() {
				v.editable(blank{label: "任务", hint: "写一句任务", value: func() string { return t().Say }, save: func(say string) {
					if say != "" {
						edit(domain.Patch{Say: &say})
					}
				}}).Style(title)
			}, func() { ui.Text(func() string { return t().Say }).Role(ui.RoleHeading).Style(title) })
			ui.Column().Style(s.Gap(16), s.MarginY(32), s.When(low, s.Gap(8), s.MarginY(20)), s.Align(s.Stretch)).Children(func() {
				v.taskFacts(t, home, live, run, edit)
			})
			open := ui.NewSignal(false)
			v.taskAnswers(t, home, folded, run, open)
			said := ui.NewMemoFunc(func() []*domain.Entry { return v.s.Bench.Get().EntriesOf(id) }, same)
			ui.Show(func() bool { return open.Get() && len(said.Get()) > 0 }, func() { ui.Dynamic(func() { v.entries(said.Get()) }) })
		})
	})
}

// fact 是任务页的一行：左边叫什么，右边是什么。
func (v *view) fact(name string, inside func()) {
	ui.Row().Style(s.Align(s.Start), s.FixedLineHeight(24)).Children(func() {
		ui.Text(name).Style(s.Width(88), s.Shrink(0), muted)
		ui.Column().Style(fill, big, s.Align(s.Stretch)).Children(inside)
	})
}

func (v *view) taskFacts(t func() *domain.Task, home func() *domain.Project, live func() bool, run func(domain.Op), edit func(domain.Patch)) {
	now := v.s.Now.Get
	dead := func() bool { p := home(); return p != nil && domain.IsEnded(p) }
	left := func(el ui.Element) { el.Style(s.AlignSelf(s.Start)) }
	text := func(get func() string) { ui.Text(get).Style(s.MinWidth(0)) }

	v.fact("状态", func() {
		ui.Show(dead, func() { text(func() string { return stateNames[t().State] }) }, func() {
			left(pick(v, selectLook{label: "状态", hot: "s", roomy: true, first: func() int {
				if t().State == domain.Proposed {
					return 0
				}
				return 1
			}}, func() []option[domain.TaskState] {
				// 提议、已跳过不能选回去，只在正是它时列出来
				all := []domain.TaskState{domain.Candidate, domain.Open}
				if live() {
					all = append(all, domain.Waiting, domain.Done, domain.GivenUp)
					if t().State == domain.Proposed {
						all = append([]domain.TaskState{domain.Proposed}, all...)
					}
				} else {
					all = append(all, t().State)
				}
				var out []option[domain.TaskState]
				for _, st := range all {
					out = append(out, option[domain.TaskState]{st, stateNames[st], taskMarks[st]})
				}
				return out
			}, func() domain.TaskState { return t().State }, func(to domain.TaskState) { run(toState(t(), to)) }))
		})
	})
	ui.Show(live, func() {
		v.fact("优先级", func() {
			left(pick(v, selectLook{label: "优先级", hot: "p", roomy: true, first: func() int { return 0 }}, func() []option[domain.Priority] { return levels },
				func() domain.Priority { return t().Priority }, func(to domain.Priority) { edit(domain.Patch{Priority: &to}) }))
		})
	})
	// words 是写的字：没结束的能改，结束了就只看
	words := func(b blank, none string) func() {
		return func() {
			ui.Show(live, func() { v.editable(b) }, func() {
				text(func() string {
					if t := b.value(); t != "" {
						return t
					}
					return none
				})
			})
		}
	}
	v.fact("完成标准", words(blank{label: "完成标准", hint: "写一句怎样算完成", value: func() string { return t().Done }, save: func(x string) { edit(domain.Patch{Done: &x}) }}, "没有写"))
	ui.Show(func() bool { return live() || t().Then != "" }, func() {
		v.fact("做完以后", words(blank{label: "做完以后", hint: "接着做什么", max: 200, value: func() string { return t().Then }, save: func(x string) { edit(domain.Patch{Then: &x}) }}, ""))
	})
	v.fact("执行者", func() {
		owners := []part{{id: "me", name: "我"}, {id: "ai", name: "AI"}}
		ui.Show(live, func() {
			v.slim("执行者", func() []part { return owners }, func() string { return t().Owner }, func(to string) {
				if to != t().Owner {
					edit(domain.Patch{Owner: &to})
				}
				// 比一行字高，往两边各让一半，中线才和标签对齐
			}, nil).Style(s.AlignSelf(s.Start), s.MarginY(-4))
		}, func() {
			text(func() string {
				if t().Owner == "me" {
					return "我"
				}
				return "AI"
			})
		})
	})
	ui.Show(func() bool { return t().Why != "" && live() }, func() { v.fact("优先理由", func() { text(func() string { return t().Why }) }) })

	readable := func(x string) string {
		if when, _ := domain.ParseWhen(x, v.s.Now.Peek()); x != "" && when == nil {
			return "没看懂这个日子，" + dayHint
		}
		return ""
	}
	ui.Show(live, func() {
		v.fact("日期", func() {
			v.editable(blank{
				label: "日期", hint: "写一个日子", check: readable,
				value: func() string {
					w := t().When
					if w == nil {
						return ""
					}
					if w.From == w.To {
						return domain.DayText(w.To, now())
					}
					return domain.DayText(w.To, now()) + "前"
				},
				shown: func() string { return domain.Deadline(t(), now()) },
				save: func(x string) {
					when, _ := domain.ParseWhen(x, v.s.Now.Peek())
					edit(domain.Patch{When: &when})
				},
			})
		})
	})
	ui.Show(func() bool { return t().Wait != nil }, func() {
		wait := func(on, until string) {
			run(domain.Op{Do: "wait", ID: t().ID, On: on, Days: max(0, domain.DaysBetween(domain.ToDay(v.s.Now.Peek()), until))})
		}
		// 不等了的那一刻，这几行正要收走
		at := lastOf(func() *domain.Wait { return t().Wait })
		v.fact("在等", func() {
			v.editable(blank{label: "在等", hint: "写一下在等谁", value: func() string { return at.Get().On }, save: func(on string) {
				if on != "" {
					wait(on, at.Peek().Until)
				}
			}})
		})
		v.fact("回访", func() {
			v.editable(blank{label: "回访", hint: "写一个日子", value: func() string { return domain.DayText(at.Get().Until, now()) }, check: func(x string) string {
				if x == "" {
					return "写一个回访的日子"
				}
				if no := readable(x); no != "" {
					return no
				}
				if when, _ := domain.ParseWhen(x, v.s.Now.Peek()); when.To <= domain.ToDay(v.s.Now.Peek()) {
					return "回访的日子要在今天以后"
				}
				return ""
			}, save: func(x string) {
				when, _ := domain.ParseWhen(x, v.s.Now.Peek())
				wait(at.Peek().On, when.To)
			}})
		})
	})
	ui.Show(func() bool { return !live() && t().ClosedAt != "" }, func() {
		ui.DynamicOn(func() bool { return t().State == domain.Done }, func(done bool) {
			name := "结束于"
			if done {
				name = "完成于"
			}
			v.fact(name, func() { text(func() string { return domain.DayText(domain.DayOf(t().ClosedAt), now()) }) })
		})
	})
}

func (v *view) taskAnswers(t func() *domain.Task, home func() *domain.Project, folded func() bool, run func(domain.Op), said *ui.Signal[bool]) {
	type look struct {
		state        domain.TaskState
		folded, dead bool
		skip         string
	}
	id := ui.Untrack(t).ID
	answerRow(func() {
		ui.DynamicOn(func() look {
			p := home()
			l := look{state: t().State, folded: folded(), dead: p != nil && domain.IsEnded(p)}
			if l.state == domain.Proposed {
				l.skip = v.s.Bench.Get().SkipLabel(t())
			}
			return l
		}, func(l look) {
			n := 0
			add := func(label, what string) {
				tone := secondary
				if n++; n == 1 && what != "reopen" {
					tone = primary
				}
				do := func() { run(domain.Op{Do: what, ID: id}) }
				v.digit(n, "", v.button(tone, label, do), do)
			}
			switch l.state {
			case domain.Open:
				if l.folded {
					add("继续", "keep")
				}
				add("完成", "finish")
				add("放回候选", "defer")
			case domain.Candidate:
				add("开始", "accept")
				add("已完成", "finish")
			case domain.Proposed:
				add("采纳", "accept")
				add(l.skip, "decline")
			case domain.Waiting:
				add("有结果，继续", "arrived")
				add("已完成", "finish")
			default:
				if !l.dead {
					add("恢复", "reopen")
				}
			}
		})
		ui.Show(func() bool { return len(v.s.Bench.Get().EntriesOf(id)) > 0 }, func() {
			v.saidButton(said)
		})
		menu := func() []choice { return v.taskMenu(t(), home()) }
		open := ui.NewSignal(false)
		v.menu(func(m *ui.MenuParts) { v.moreButton(m, func() string { return "更多操作" }, open) }, open, menuLook{up: true}, func() []choice { return ui.Untrack(menu) })
	}).Style(s.MarginTop(0))
}

func (v *view) taskMenu(t *domain.Task, p *domain.Project) []choice {
	wb := v.s.Bench.Get()
	remove := choice{label: "删除", icon: icTrash, risk: true, do: func() { v.s.Run(domain.Op{Do: "delete-task", ID: t.ID}) }}
	if !domain.IsLive(t) {
		return []choice{remove}
	}
	var out []choice
	add := func(label string, icon *ui.SVG, op domain.Op) {
		op.ID = t.ID
		out = append(out, choice{label: label, icon: icon, do: func() { v.s.Run(op) }})
	}
	if t.State == domain.Open && wb.Front(t.SpaceID, v.s.Now.Get()) != t {
		add("先做这件", icTop, domain.Op{Do: "lead"})
	}
	var homes []*domain.Project
	same := map[string]int{}
	for _, x := range wb.Projects.All() {
		if x.SpaceID == t.SpaceID && x.ID != t.ProjectID && !domain.IsEnded(x) {
			homes = append(homes, x)
			same[x.Name]++
		}
	}
	for _, x := range homes {
		name := x.Name
		// 同名的项目，带上领域或类型才分得清
		if same[name] > 1 {
			from := domain.Kinds[x.Kind]
			if a := wb.Areas.Get(x.AreaID); a != nil {
				from = a.Name
			}
			name += "（" + from + "）"
		}
		add("归入 "+name, icPutIn, domain.Op{Do: "assign", ProjectID: x.ID})
	}
	if p != nil {
		add("改为独立任务", icTakeOut, domain.Op{Do: "assign"})
		return append(out, remove)
	}
	for _, sp := range wb.SpaceList() {
		if sp.ID != t.SpaceID {
			add("移到"+sp.Name+"空间", icPutIn, domain.Op{Do: "move-space", SpaceID: sp.ID})
		}
	}
	return append(out, remove)
}
