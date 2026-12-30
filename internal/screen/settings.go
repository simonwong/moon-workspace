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
	"moon-workspace/internal/session"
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

// settings 是怎么称呼你、接哪个 AI、要不要同步、恢复到哪天、外面的 AI 怎么接。
// 和任务页一个排法：左边叫什么，右边是什么。上面两项说你和 AI，中间三项说数据，能更新的版本底下还有一项更新。
func (v *view) settings() {
	v.scene(func() {
		v.pageHead("设置", nil)
		ui.Column().Style(s.MaxWidth(520), s.Gap(28), s.Align(s.Stretch)).Children(func() {
			group := s.Of(s.Gap(12), s.Align(s.Stretch))
			ui.Column().Style(group).Children(func() {
				v.callPart()
				v.geminiPart()
			})
			ui.Column().Style(group).Children(func() {
				v.syncPart()
				v.backupPart()
				v.mcpPart()
			})
			if r := v.root.World.Renewal; r != nil {
				ui.Column().Style(group).Children(func() { v.renewPart(r) })
			}
		})
	})
}

// callPart 是首页怎么称呼你。空着就用这台 Mac 的账户名。回车或移开保存，Esc 放弃。
func (v *view) callPart() {
	act := newDoing()
	text := ui.NewSignal(ui.Untrack(v.s.Called))
	ui.OnCleanup(v.s.Watch(func() bool { return domain.Trim(text.Peek()) != ui.Untrack(v.s.Called) }))
	save := func() {
		name := domain.Trim(text.Peek())
		if text.Set(name); name != ui.Untrack(v.s.Called) {
			v.s.Call(name, act.start(nil))
		}
	}
	// 没存上会换回原来的
	ui.Watch(v.s.Called, func(now, _ string) { text.Set(now) })
	v.setPart("怎么称呼你", func() {
		v.form("怎么称呼你", nil, func() {
			in := ui.TextInputBase(text).Placeholder(v.s.Account()).MaxLength(14).Autocorrect(false).OnSubmit(save)
			in.OnChange(func() { act.why.Set("") })
			in.OnFocus(func(on bool) {
				if !on {
					save()
				}
			})
			in.OnTextKey(func(k ui.TextKey) bool {
				if k.Key != ui.KeyEscape || text.Peek() == ui.Untrack(v.s.Called) {
					return false
				}
				text.Set(ui.Untrack(v.s.Called))
				return true
			})
			in.Label("称呼").FocusRing(false).Style(fill, s.Height(control), s.PaddingX(8), caret)
		}).Style(partForm, s.Width(220), s.MaxWidth(s.Percent(100)))
		setNote(act.why.Get)
	})
}

// 设置里一行高 32，输入框也是。圆角 8，往里 2 是按钮的 6
const setTall = 32

var partForm = s.Of(s.Height(setTall), s.Gap(2), s.Padding(2), s.Radius(radiusControl))

// setPart 是设置里的一项。说明只在出错、要你选的时候才有。地方窄了就上下排。
func (v *view) setPart(name string, inside func()) {
	ui.Box().Role(ui.RoleRegion).Label(name).Style(
		s.Columns(func() s.TrackList {
			if v.room() <= 360 {
				return s.Repeat(1, s.Fr(1))
			}
			return s.Tracks(s.Fixed(88), s.Fr(1).Min(0))
		}),
		s.GapX(8), s.Align(s.Start),
	).Children(func() {
		ui.Text(name).Role(ui.RoleHeading).Style(muted, s.FixedLineHeight(setTall))
		ui.Column().Style(s.MinWidth(0), s.Align(s.Stretch)).Children(inside)
	})
}

// moreMenu 是“更多操作”那三个点。
func (v *view) moreMenu(label string, items func() []choice) {
	open := ui.NewSignal(false)
	v.menu(func(m *ui.MenuParts) { v.moreButton(m, func() string { return label }, open) }, open, menuLook{}, items)
}

// setLine 是一行：现在怎样，紧跟着能改的。
func setLine(inside func()) {
	ui.Row().Style(s.Wrap(true), s.MinHeight(setTall), s.Shrink(0), s.Align(s.Center), s.AlignContent(s.Center), s.GapX(12), s.GapY(4)).Children(inside)
}

// setState 是现在怎样
func setState(say func() string) { ui.Text(say).Role(ui.RoleStatus).Style(s.MinWidth(0), muted) }

// setSay 是一句说明，没有就不占地方。
func setSay(say func() string) {
	ui.Show(func() bool { return say() != "" }, func() { ui.Text(say).Style(sayLook) })
}

var sayLook = s.Of(s.MinWidth(0), s.MarginTop(4), faint, s.FontSize(textSM), s.LineHeight(1.4))

// setNote 是没做成的原因，没有就不占地方。
func setNote(why func() string) {
	ui.Show(func() bool { return why() != "" }, func() {
		ui.Text(why).Role(ui.RoleAlert).Style(s.MinWidth(0), s.MarginTop(4), s.FontSize(textSM), s.LineHeight(1.4), s.TextColor(risk))
	})
}

// setAnswers 是说明底下的一排按钮。quiet 是头一个没有底，字和上面的文字左对齐。
func setAnswers(quiet bool, inside func()) {
	ui.Row().Style(s.Wrap(true), s.Gap(8), s.MarginTop(8), s.When(quiet, s.MarginLeft(-12))).Children(inside)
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

	v.setPart("Gemini", func() {
		// 不管接没接都是一行高，换状态时下面不动
		ui.DynamicOn(func() [2]bool { return [2]bool{link() == assistant.Unsure, form()} }, func(at [2]bool) {
			switch {
			case at[0]:
				setLine(func() {})
			case at[1]:
				had := ui.Untrack(link) == assistant.On
				hint, do := "粘贴 API 密钥", "接入"
				if had {
					hint, do = "粘贴新的 API 密钥", "更换"
				}
				ui.Row().Style(s.MinWidth(0), s.Align(s.Center), s.Gap(4)).Children(func() {
					v.form("Gemini API 密钥", nil, func() {
						in := ui.TextInputBase(key).Password(true).Placeholder(hint).Autocorrect(false).OnSubmit(submit)
						in.OnChange(func() { connect.why.Set("") })
						in.Label("Gemini API 密钥").FocusRing(false).Style(fill, s.Height(control), s.PaddingX(8), caret)
						if had {
							in.AutoFocus(quietly)
						}
						v.button(primary, do, submit).Style(s.Radius(radiusControl - 2)).Disabled(func() bool { return connect.busy.Get() || strings.TrimSpace(key.Get()) == "" })
					}).Style(partForm, fill)
					if had {
						v.button(ghost, "取消", func() { changing.Set(false); key.Set(""); connect.why.Set("") })
					} else {
						v.button(ghost, "获取密钥", func() { v.c.OpenURL(keyPage) }).Role(ui.RoleLink)
					}
				})
			default:
				setLine(func() {
					setState(func() string { return "已接入" })
					pick(v, selectLook{label: "模型"}, func() []option[string] {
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
		})
		// 粘贴密钥以前说清楚发给谁
		setSay(func() string {
			switch {
			case connect.busy.Get():
				return "正在核对…"
			case link() == assistant.Off && connect.why.Get() == "":
				return "当前空间的内容会发给 Google，免费额度下会用来改进产品。"
			}
			return ""
		})
		ui.Show(func() bool { return !form() && removing.Get() }, func() {
			ui.Text(func() string {
				if v.s.AI().Shared {
					return "移除后，每台 Mac 都要重新粘贴密钥才能对话。"
				}
				return "移除后，要重新粘贴密钥才能对话。"
			}).Style(s.MarginTop(4), faint, s.FontSize(textSM), s.LineHeight(1.4))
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
	v.setPart("iCloud 同步", func() {
		setLine(func() {
			ui.Show(func() bool { return at().State != "" && at().State != "none" }, func() {
				v.slim("同步", func() []part { return []part{{id: "on", name: "开"}, {id: "off", name: "关"}} }, func() string {
					if at().State == "off" {
						return "off"
					}
					return "on"
				}, func(to string) {
					if on := to == "on"; on != (ui.Untrack(at).State != "off") {
						v.s.SetSync(on, act.start(nil))
					}
				}, nil)
			})
			setState(func() string {
				// 关着，切换上已经看得出来
				if at().State == "off" {
					return ""
				}
				return syncText(v.s.Sync.Get(), v.s.Now.Get())
			})
		})
		ui.Show(is("split"), func() {
			ui.Text(func() string {
				return at().From + " 那份是" + domain.Clock(at().At, v.s.Now.Get()) + " 改的。留哪一份？另一份会存进备份。"
			}).Style(s.MarginTop(4), faint, s.FontSize(textSM), s.LineHeight(1.4))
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
		setNote(why)
		setSay(func() string {
			switch n := at(); {
			case n.State == "none" && n.Why != "":
				return n.Why
			case n.State == "none":
				return "在“系统设置”里登录 iCloud 并打开云盘后，会自动开始。"
			}
			return ""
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
	unkept, act := ui.NewSignal(""), newDoing()
	v.c.Post(func() {
		done := act.start(nil)
		v.s.Backups(func(list []workbench.Backup, trouble string, err error) {
			if act.gone {
				return
			}
			if done(err); err == nil {
				all.Set(list)
			}
			unkept.Set(trouble)
		})
	})
	restore := func(name, tell string) { v.s.Restore(name, tell, act.start(nil)) }
	v.setPart("备份", func() {
		setLine(func() {
			setState(func() string {
				if was := v.s.Restored(); was != nil {
					return "已恢复到" + was.Tell
				}
				return "每天一份"
			})
			ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
				ui.Show(func() bool { return len(all.Get()) > 0 }, func() {
					open := ui.NewSignal(false)
					v.menu(func(m *ui.MenuParts) {
						m.Trigger.Label("恢复备份").Style(buttonBase, buttonTones[ghost], s.When(open.Get, s.Background(bgHover))).Children(func() { ui.Text("恢复…") })
					}, open, menuLook{fit: true}, func() []choice {
						var out []choice
						for _, b := range all.Peek() {
							now := v.s.Now.Peek()
							out = append(out, choice{label: backupName(b, now), do: func() { restore(b.Name, domain.Clock(b.At, now)) }})
						}
						return out
					})
				})
				v.moreMenu("备份的更多操作", func() []choice {
					return []choice{{label: "在访达中显示", icon: icFolder, do: func() {
						if show := v.root.World.ShowBackups; show != nil {
							act.start(nil)(show())
						}
					}}}
				})
			})
		})
		if was := v.s.Restored(); was != nil {
			setNote(act.why.Get)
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
		})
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

// mcpPart 让 Claude Code 这些看工作台、改工作台。配置复制了就能用。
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
	v.setPart("MCP", func() {
		setLine(func() {
			var parts []part
			for _, c := range clients {
				parts = append(parts, part{id: c.id, name: c.name})
			}
			v.slim("接到哪个 AI", func() []part { return parts }, which.Get, func(id string) { which.Set(id); copied.Set(false) }, nil)
			// 还没问到程序在哪时不变灰：一打开就从灰变黑，会闪一下
			v.buttonOf(ghost, copyIt, func() {
				ui.Text(func() string {
					if copied.Get() {
						return "已复制"
					}
					return "复制配置"
				}).Style(s.MinWidth(52), s.TextAlign(s.Center))
			}).Style(s.MarginLeft(-12))
		})
		setNote(act.why.Get)
		ui.Text(func() string {
			return "贴进 " + at().user + "。它改了什么，对话里都会写，能撤销。"
		}).Style(sayLook).
			Tooltip(func() string { return "只给一个项目用，就贴进它的 " + at().project })
	})
}

// renewPart 是现在哪一版、有没有新的。查和装在更新自己的窗口里。
func (v *view) renewPart(r *session.Renewal) {
	newer, auto := ui.NewSignal(r.Newer()), ui.NewSignal(r.Auto())
	ui.OnCleanup(r.Changed(func() { newer.Set(r.Newer()); auto.Set(r.Auto()) }))
	v.setPart("更新", func() {
		setLine(func() {
			setState(func() string {
				switch {
				case newer.Get() != "":
					return "有新版 " + newer.Get()
				case !auto.Get():
					return r.Version + "，不自动检查"
				}
				return r.Version
			})
			ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
				v.buttonOf(ghost, r.Look, func() {
					ui.Text(func() string {
						if newer.Get() != "" {
							return "安装…"
						}
						return "检查更新"
					})
				})
				v.moreMenu("更新的更多操作", func() []choice {
					on := auto.Peek()
					label := "每天自动检查"
					if on {
						label = "不再自动检查"
					}
					return []choice{{label: label, icon: icRenew, do: func() { r.SetAuto(!on) }}}
				})
			})
		})
	})
}
