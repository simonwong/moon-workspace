package screen

import (
	"encoding/json"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"moon-workspace/internal/assistant"
	"moon-workspace/internal/domain"
	"moon-workspace/internal/gemini"
	"moon-workspace/internal/workbench"
)

const keyPage = "https://aistudio.google.com/apikey"

// doing 是一件要等的事：等的时候不能再点，没做成就写原因。
type doing struct {
	busy *ui.Signal[bool]
	why  *ui.Signal[string]
	gone bool
}

func newDoing() *doing {
	d := &doing{busy: ui.NewSignal(false), why: ui.NewSignal("")}
	ui.OnCleanup(func() { d.gone = true })
	return d
}

// start 开始做，返回做完时要调的。上次的原因留到有结果再换，不先收起来。
func (d *doing) start(then func(ok bool)) func(error) {
	d.busy.Set(true)
	return func(err error) {
		if d.gone {
			return
		}
		d.busy.Set(false)
		why := ""
		if err != nil {
			why = err.Error()
		}
		d.why.Set(why)
		if then != nil {
			then(err == nil)
		}
	}
}

// settings 是接哪个 AI、要不要同步、恢复到哪天、外面的 AI 怎么接。每项的图标说明现在怎样。
func (v *view) settings() {
	v.scene(func() {
		v.pageHead("设置", v.callPart)
		ui.Box().Style(s.Columns(v.cardCols), s.GapY(56), s.GapX(func() float32 { return v.room() * .08 }), s.Align(s.Start)).Children(func() {
			v.geminiPart()
			v.syncPart()
			v.backupPart()
			v.mcpPart()
		})
	})
}

// callPart 是首页怎么称呼你。空着就用这台 Mac 的账户名。
func (v *view) callPart() {
	act := newDoing()
	ui.Column().Style(s.Align(s.End), s.MinWidth(0)).Children(func() {
		ui.Row().Style(s.Align(s.Start), s.Gap(16), s.MinWidth(0), s.FixedLineHeight(24)).Children(func() {
			ui.Text("怎么称呼你").Style(s.Shrink(0), muted)
			v.editable(blank{
				label: "怎么称呼你", hint: "写个称呼", max: 14, wide: 216, value: v.s.Called, shown: v.s.Name,
				save: func(t string) { v.s.Call(t, act.start(nil)) },
			})
		})
		ui.Show(func() bool { return act.why.Get() != "" }, func() {
			ui.Text(act.why.Get).Role(ui.RoleAlert).Style(s.FontSize(textSM), s.TextColor(risk))
		})
	})
}

func (v *view) cardCols() s.TrackList {
	switch w := v.wide(); {
	case w <= 640:
		return s.Repeat(1, s.Fr(1))
	case w <= 960:
		return s.Repeat(2, s.Fr(1))
	}
	return s.Repeat(3, s.Fr(1))
}

// setPart 是设置里的一项：图标、名字、现在怎样，右上角可以有菜单。
func (v *view) setPart(as func() string, of func(string) shape, name string, state func() string, menu, inside func()) ui.Element {
	return ui.Column().Role(ui.RoleRegion).Label(name).Style(s.MinWidth(0), s.Align(s.Stretch)).Children(func() {
		figure(as, of)
		ui.Row().Style(s.Align(s.Center), s.Justify(s.SpaceBetween), s.MarginBottom(16)).Children(func() {
			ui.Column().Style(fill, s.Align(s.Stretch)).Children(func() {
				ui.Text(name).Role(ui.RoleHeading).Style(s.FontSize(textTitle), s.FontWeight(600), s.FixedLineHeight(36))
				// 状态还没问到时先占着一行
				ui.Text(func() string {
					if t := state(); t != "" {
						return t
					}
					return " "
				}).Role(ui.RoleStatus).Style(muted)
			})
			if menu != nil {
				menu()
			}
		})
		inside()
	})
}

// moreMenu 是“更多操作”那三个点。
func (v *view) moreMenu(label string, items func() []choice) {
	open := ui.NewSignal(false)
	v.menu(func(m *ui.MenuParts) { v.moreButton(m, func() string { return label }, open) }, open, menuLook{end: true}, items)
}

// setting 是一行：左边名字，右边现在的值。
func setting(name string, value func()) {
	ui.Row().Style(s.Height(44), s.Shrink(0), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(16), s.BorderWidth(0, 0, 1, 0), s.BorderColor(lineSubtle), muted).Children(func() {
		if name != "" {
			ui.Text(name).Style(s.Shrink(0))
		}
		ui.Row().Style(s.MinWidth(0), s.MarginRight(-4), s.TextColor(fgPrimary)).Children(value)
	})
}

// setNote 是说明，出了错就换成原因。两样占同一块地方，出了错不把别的推开。
func setNote(why, say func() string) {
	note := s.Of(s.MinWidth(0), s.FontSize(textSM), s.LineHeight(1.4))
	ui.Box().Style(s.MarginTop(16), s.Shrink(0), s.Columns(s.Repeat(1, s.Fr(1)))).Children(func() {
		at := s.Of(s.ColumnStart(1), s.RowStart(1))
		ui.Text(say).Style(note, at, faint, s.When(func() bool { return why() != "" }, s.Opacity(0)))
		ui.Show(func() bool { return why() != "" }, func() { ui.Text(why).Role(ui.RoleAlert).Style(note, at, s.TextColor(risk)) })
	})
}

// setAnswers 是说明底下的一排按钮。quiet 是头一个没有底，字和上面的文字左对齐。
func setAnswers(quiet bool, inside func()) {
	ui.Row().Style(s.Wrap(true), s.Gap(8), s.MarginTop(16), s.When(quiet, s.MarginLeft(-12))).Children(inside)
}

func (v *view) geminiPart() {
	key := ui.NewSignal("")
	v.typing(key)
	// changing 是已经接上，正在换密钥。removing：移除不能撤销，还会带上别的 Mac，先问一句
	changing, removing := ui.NewSignal(false), ui.NewSignal(false)
	models := ui.NewSignalFunc[[]gemini.Model](nil, same)
	asked := ui.NewSignal(false)
	connect, list := newDoing(), newDoing()
	link := func() assistant.Link { return v.s.AI().Link }
	look := func() {
		done := list.start(nil)
		v.root.World.Models(func(all []gemini.Model, err error) {
			if !list.gone && err == nil {
				models.Set(all)
				asked.Set(true)
			}
			done(err)
		})
	}
	ui.Watch(link, func(now, _ assistant.Link) {
		if now == assistant.On {
			look()
		} else {
			models.Set(nil)
			asked.Set(false)
		}
	})
	using := func() string {
		if m := v.s.AI().Picked; m != "" {
			return m
		}
		return assistant.Default
	}
	known := func() bool {
		for _, m := range models.Get() {
			if m.ID == using() {
				return true
			}
		}
		return false
	}
	form := func() bool { return link() != assistant.On || changing.Get() }
	submit := func() {
		if strings.TrimSpace(key.Peek()) == "" || connect.busy.Peek() {
			return
		}
		was := ui.Untrack(link) == assistant.On
		v.s.AI().Connect(key.Peek(), connect.start(func(ok bool) {
			if !ok {
				return
			}
			key.Set("")
			changing.Set(false)
			if was {
				look()
			}
		}))
	}

	v.setPart(func() string {
		switch link() {
		case assistant.On:
			return "on"
		case assistant.Off:
			return "off"
		}
		return ""
	}, func(as string) shape { return twins(as == "on") }, "Gemini", func() string {
		switch {
		case connect.busy.Get():
			return "正在核对…"
		case link() == assistant.On:
			return "已接入"
		case link() == assistant.Off:
			return "没有接入"
		}
		return ""
	}, func() {
		// 主体不管接没接都是一行高，换状态时下面不动
		ui.DynamicOn(func() string {
			switch {
			case link() == assistant.Unsure:
				return ""
			case changing.Get():
				return "changing"
			case link() == assistant.Off:
				return "off"
			}
			return "on"
		}, func(at string) {
			switch at {
			case "changing":
				v.button(ghost, "取消", func() { changing.Set(false); key.Set(""); connect.why.Set("") })
			case "off":
				v.button(ghost, "获取密钥", func() { v.c.OpenURL(keyPage) }).Role(ui.RoleLink)
			case "on":
				v.moreMenu("Gemini 的更多操作", func() []choice {
					remove := "移除密钥"
					if ui.Untrack(v.s.AI).Shared {
						remove = "从所有 Mac 移除密钥"
					}
					return []choice{
						{label: "更换密钥", icon: icKey, do: func() { changing.Set(true) }},
						{label: remove, icon: icTrash, risk: true, do: func() { removing.Set(true) }},
					}
				})
			}
		})
	}, func() {
		ui.DynamicOn(func() [2]bool { return [2]bool{link() == assistant.Unsure, form()} }, func(at [2]bool) {
			switch {
			case at[0]:
				setting("", func() {})
			case at[1]:
				had := ui.Untrack(link) == assistant.On
				hint, do := "粘贴 API 密钥", "接入"
				if had {
					hint, do = "粘贴新的 API 密钥", "更换"
				}
				v.form("Gemini API 密钥", nil, func() {
					in := ui.TextInputBase(key).Password(true).Placeholder(hint).Autocorrect(false).OnSubmit(submit)
					in.OnChange(func() { connect.why.Set("") })
					in.Label("Gemini API 密钥").FocusRing(false).Style(fill, s.Height(control), s.PaddingX(8), caret)
					if had {
						in.AutoFocus(quietly)
					}
					v.button(primary, do, submit).Disabled(func() bool { return connect.busy.Get() || strings.TrimSpace(key.Get()) == "" })
				})
			default:
				setting("模型", func() {
					pick(v, selectLook{label: "模型", end: true}, func() []option[string] {
						var out []option[string]
						// 列表里没有的也写出来，不然看不出现在用的是哪个
						if !known() {
							out = append(out, option[string]{value: using(), name: using()})
						}
						for _, m := range models.Get() {
							out = append(out, option[string]{value: m.ID, name: m.Name})
						}
						return out
					}, using, func(id string) { v.s.AI().Pick(id, list.start(nil)) })
				})
			}
		})
		setNote(func() string {
			switch {
			case connect.why.Get() != "":
				return connect.why.Get()
			case form():
				return ""
			case list.why.Get() != "":
				return list.why.Get()
			case asked.Get() && !known():
				return "这个密钥用不了 " + using() + "，换一个型号。"
			}
			return ""
		}, func() string {
			return "对话时，当前空间的项目、任务、说明、链接和原话会发给 Google。免费额度下，Google 会用这些内容改进产品。"
		})
		ui.Show(func() bool { return !form() && removing.Get() }, func() {
			ui.Text(func() string {
				if v.s.AI().Shared {
					return "移除后，每台 Mac 都要重新粘贴密钥才能对话。"
				}
				return "移除后，要重新粘贴密钥才能对话。"
			}).Style(s.MarginTop(16), faint, s.FontSize(textSM), s.LineHeight(1.4))
			setAnswers(false, func() {
				v.button(secondary, "移除", func() {
					v.s.AI().Disconnect(connect.start(func(bool) { removing.Set(false); changing.Set(false) }))
				}).Disabled(connect.busy.Get)
				v.button(ghost, "取消", func() { removing.Set(false) })
			})
		})
		ui.Show(func() bool { return !form() && !removing.Get() && list.why.Get() != "" }, func() {
			setAnswers(true, func() { v.button(ghost, "重试", look).Disabled(list.busy.Get) })
		})
	})
}

func syncText(at *workbench.Sync, now time.Time) string {
	if at == nil {
		return ""
	}
	switch at.State {
	case "ok":
		if at.At == "" || strings.HasPrefix(at.At, "0001") {
			return "开着"
		}
		if now.Sub(domain.At(at.At)) < 2*time.Minute {
			return "刚刚同步"
		}
		return domain.Clock(at.At, now) + " 同步"
	case "off":
		return "没有开"
	case "none":
		if at.Why != "" {
			return "没有开"
		}
		return "这台 Mac 没有开 iCloud 云盘"
	case "newer":
		return at.From + " 有更新"
	case "split":
		return "这台和 " + at.From + " 都改过"
	case "failed":
		return "没有同步成"
	}
	return ""
}

func (v *view) syncPart() {
	act := newDoing()
	at := func() workbench.Sync {
		if n := v.s.Sync.Get(); n != nil {
			return *n
		}
		return workbench.Sync{}
	}
	is := func(state string) func() bool { return func() bool { return at().State == state } }
	v.setPart(func() string {
		switch st := at().State; st {
		case "":
			return ""
		case "split", "failed":
			return st
		case "ok", "newer":
			return "on"
		}
		return "off"
	}, cloud, "iCloud 同步", func() string { return syncText(v.s.Sync.Get(), v.s.Now.Get()) }, nil, func() {
		ui.Show(func() bool { return at().State != "none" }, func() {
			setting("同步", func() {
				ui.Show(func() bool { return at().State != "" }, func() {
					pick(v, selectLook{label: "同步", end: true}, func() []option[bool] { return []option[bool]{{value: true, name: "开"}, {value: false, name: "关"}} },
						func() bool { return at().State != "off" }, func(on bool) { v.s.SetSync(on, act.start(nil)) })
				})
			})
		})
		ui.Show(is("split"), func() {
			ui.Text(func() string {
				return at().From + " 那份是" + domain.Clock(at().At, v.s.Now.Get()) + " 改的。留哪一份？另一份会存进备份。"
			}).Style(s.MarginTop(16), faint, s.FontSize(textSM), s.LineHeight(1.4))
			setAnswers(false, func() {
				keep := func(which string) func() { return func() { v.s.KeepSync(which, act.start(nil)) } }
				v.button(secondary, "留这台的", keep("mine")).Disabled(act.busy.Get)
				v.buttonOf(secondary, keep("theirs"), func() { ui.Text(func() string { return "用 " + at().From + " 的" }) }).Disabled(act.busy.Get)
			})
		})
		why := func() string {
			if t := act.why.Get(); t != "" {
				return t
			}
			if n := at(); n.State == "failed" {
				return n.Why
			}
			return ""
		}
		ui.Show(func() bool { return at().State != "" && (at().State != "split" || why() != "") }, func() {
			setNote(why, func() string {
				switch n := at(); {
				case n.State == "split":
					return ""
				case n.State == "none" && n.Why != "":
					return n.Why
				case n.State == "none":
					return "在“系统设置”里登录 iCloud 并打开云盘后，会自动开始。"
				case v.s.AI().Shared:
					return "存在 iCloud 云盘的 Moon Workspace 文件夹。密钥由 iCloud 钥匙串同步。"
				}
				return "存在 iCloud 云盘的 Moon Workspace 文件夹。密钥不同步。"
			})
		})
		ui.Show(func() bool { return act.why.Get() != "" || at().State == "failed" }, func() {
			setAnswers(true, func() {
				v.button(ghost, "重试", func() { act.why.Set(""); v.s.LookSync() }).Disabled(act.busy.Get)
				ui.Show(func() bool { return at().Bad != "" }, func() {
					v.button(ghost, "不再等那台", func() { v.s.ForgetMac(at().Bad, act.start(nil)) }).Disabled(act.busy.Get).Tooltip("把它那份移到“不再同步”，不删")
				})
			})
		})
	})
}

func (v *view) backupPart() {
	all := ui.NewSignalFunc[[]workbench.Backup](nil, same)
	// unkept 是今天为什么没备份成
	got, unkept, act := ui.NewSignal(false), ui.NewSignal(""), newDoing()
	v.c.Post(func() {
		done := act.start(nil)
		v.s.Backups(func(list []workbench.Backup, trouble string, err error) {
			if act.gone {
				return
			}
			if done(err); err == nil {
				all.Set(list)
				got.Set(true)
			}
			unkept.Set(trouble)
		})
	})
	restore := func(name, tell string) { v.s.Restore(name, tell, act.start(nil)) }
	v.setPart(func() string {
		if !got.Get() {
			return ""
		}
		// 最近 30 天，右下角是今天
		days, today, out := map[string]bool{}, domain.ToDay(v.s.Now.Get()), ""
		for _, b := range all.Get() {
			if b.Kind == "daily" {
				days[domain.DayOf(b.At)] = true
			}
		}
		for i := range 30 {
			if days[domain.AddDays(today, i-29)] {
				out += "1"
			} else {
				out += "0"
			}
		}
		return out
	}, func(as string) shape {
		month := make([]bool, len(as))
		for i := range as {
			month[i] = as[i] == '1'
		}
		return calendar(month)
	}, "备份", func() string { return "每天一份，留 30 份" }, func() {
		v.moreMenu("备份的更多操作", func() []choice {
			return []choice{{label: "在访达中显示", icon: icFolder, do: func() {
				if show := v.root.World.ShowBackups; show != nil {
					act.start(nil)(show())
				}
			}}}
		})
	}, func() {
		setting("恢复到", func() {
			ui.DynamicOn(func() int {
				if !got.Get() {
					return -1
				}
				return len(all.Get())
			}, func(n int) {
				switch n {
				case -1:
				case 0:
					ui.Text("还没有").Style(muted, s.MarginRight(4))
				default:
					pick(v, selectLook{label: "恢复到", empty: "选一份", end: true}, func() []option[string] {
						var out []option[string]
						for _, b := range all.Get() {
							out = append(out, option[string]{value: b.Name, name: backupName(b, v.s.Now.Get())})
						}
						return out
					}, func() string { return "" }, func(name string) {
						for _, b := range all.Peek() {
							if b.Name == name {
								restore(name, domain.Clock(b.At, v.s.Now.Peek()))
							}
						}
					})
				}
			})
		})
		if was := v.s.Restored(); was != nil {
			setNote(act.why.Get, func() string { return "已恢复到" + was.Tell + "。" })
			if was.Undo != "" {
				// 撤销一次恢复，就是恢复到换掉以前留的那份，不再接着说能撤销
				setAnswers(true, func() { v.button(ghost, "撤销", func() { restore(was.Undo, "") }).Disabled(act.busy.Get) })
			}
			return
		}
		setNote(func() string {
			if t := act.why.Get(); t != "" {
				return t
			}
			if t := unkept.Get(); t != "" {
				return "今天还没有备份成：" + t
			}
			return ""
		}, func() string { return "恢复前，现在的数据也会留一份。" })
	})
}

// client 是一个主流的 AI 怎么接 MCP。2026-12-25 用它们自己的命令写过一遍配置，照着抄的
type client struct {
	id, name string
	// user 是全局的配置文件，project 是项目里的，从项目文件夹算起
	user, project string
	code          func(name, command string) string
}

func quoted(t string) string { b, _ := json.Marshal(t); return string(b) }

func mcpJSON(name, command string) string {
	return "{\n  \"mcpServers\": {\n    \"" + name + "\": {\n      \"command\": " + quoted(command) + ",\n      \"args\": [\"mcp\"]\n    }\n  }\n}"
}

var clients = []client{
	{"claude", "Claude Code", "~/.claude.json", ".mcp.json", mcpJSON},
	{"agy", "agy", "~/.gemini/config/mcp_config.json", ".agents/mcp_config.json", mcpJSON},
	// TOML 的双引号字符串和 JSON 的写法一样
	{"codex", "Codex", "~/.codex/config.toml", ".codex/config.toml", func(name, command string) string {
		return "[mcp_servers." + name + "]\ncommand = " + quoted(command) + "\nargs = [\"mcp\"]"
	}},
}

// mcpPart 让 Claude Code 这些看工作台。配置照抄就能用。独占一行：左边和别的几项一样，右边两栏给配置。
func (v *view) mcpPart() {
	which, command, copied := ui.NewSignal("claude"), ui.NewSignal(""), ui.NewSignal(false)
	act := newDoing()
	v.c.Post(func() {
		done := act.start(nil)
		v.root.World.Program(func(at string, err error) {
			if done(err); !act.gone {
				command.Set(at)
			}
		})
	})
	at := func() client {
		for _, c := range clients {
			if c.id == which.Get() {
				return c
			}
		}
		return clients[0]
	}
	name := "moon-workspace"
	if v.s.Test() {
		name = "moon-workspace-test"
	}
	code := func() string {
		if command.Get() == "" {
			return ""
		}
		return at().code(name, command.Get())
	}
	stop := func() {}
	ui.OnCleanup(func() { stop() })
	copyIt := func() {
		if t := ui.Untrack(code); t != "" {
			v.c.WriteClipboard(t)
			copied.Set(true)
			v.c.Announce("已复制")
			stop()
			stop = v.c.After(1600*time.Millisecond, func() { copied.Set(false) })
		}
	}
	v.setPart(func() string { return "on" }, func(string) shape { return plug() }, "MCP", func() string { return "只能看，不能改" }, nil, func() {
		setNote(act.why.Get, func() string {
			return "让 Claude Code 这类 AI 看所有空间的项目、任务和记忆。内容会发给它背后的公司。用的时候工作台要开着。"
		})
	}).Style(s.ColumnStart(1))
	code12 := s.Of(s.Font(mono), s.FontSize(textSM))
	narrow := func() bool { return v.wide() <= 640 }
	ui.Column().Style(s.ColumnSpan(2), s.When(narrow, s.ColumnSpan(1)), s.MinWidth(0), s.MarginTop(16), s.When(func() bool { return v.wide() <= 960 }, s.MarginTop(-16)), s.Align(s.Stretch)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Justify(s.SpaceBetween), s.MarginBottom(12)).Children(func() {
			var parts []part
			for _, c := range clients {
				parts = append(parts, part{id: c.id, name: c.name})
			}
			v.segmented("接到哪个 AI", func() []part { return parts }, which.Get, func(id string) { which.Set(id); copied.Set(false) }, nil).Style(s.Background(bgSelected))
			// 还没问到程序在哪时不变灰：一打开就从灰变黑，会闪一下
			v.buttonOf(ghost, copyIt, func() {
				ui.Text(func() string {
					if copied.Get() {
						return "已复制"
					}
					return "复制"
				}).Style(s.MinWidth(39), s.TextAlign(s.End))
			}).Style(s.MarginRight(-12))
		})
		// 三家的写法长短不一，按最长的 8 行留，换的时候下面不动
		ui.ScrollView().Scrollbars(false).Focusable().Label(func() string { return at().name + " 的配置" }).Style(
			s.Overflow(s.ScrollX), s.MinHeight(8*20+2*16), s.Shrink(0), s.Padding(16), s.Radius(radiusCanvas), s.Background(bgHover),
		).Children(func() { ui.Text(code).Style(code12, flow, s.NoWrap(true)).Selectable() })
		ui.Box().Style(s.Columns(func() s.TrackList { return s.Tracks(s.FitContent(), s.Fr(1).Min(0)) }), s.GapX(24), s.GapY(4), s.MarginTop(16), s.FontSize(textSM), flow, s.When(narrow, s.GapX(12))).Children(func() {
			row := func(what string, where func() string) {
				ui.Text(what).Style(muted)
				ui.Text(where).Style(code12, s.MinWidth(0)).Selectable()
			}
			row("全局，所有项目都能用", func() string { return at().user })
			row("项目，只有它自己能用", func() string { return "项目文件夹/" + at().project })
		})
		ui.Text(func() string {
			return "文件里原来的内容留着。已经有别的 MCP，就只加 " + name + " 这一段。加完重开 " + at().name + "。"
		}).Style(s.MarginTop(16), faint, s.FontSize(textSM), s.LineHeight(1.4))
	})
}
