package screen

import (
	"math"
	"regexp"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"moon-workspace/internal/domain"
)

// typing 登记一个输入框：里面有字，就先别换数据，换了就没了。
func (v *view) typing(text *ui.Signal[string]) {
	ui.OnCleanup(v.s.Watch(func() bool { return text.Peek() != "" }))
}

// caret 是输入框共用的颜色
var caret = s.Of(s.PlaceholderColor(fgTertiary), s.CaretColor(accent))

// quietly 是给焦点时不滚动，也不画圈
var quietly = ui.FocusOptions{PreventScroll: true, NoRing: true}

// blank 是点一下就能改的一句话。
type blank struct {
	label, hint string
	value       func() string
	// shown 是平时显示的和改的时候不一样，写在这里
	shown func() string
	max   int
	// start 是一出现就在改
	start bool
	// check 不行就返回原因，留在这里接着改
	check func(string) string
	save  func(string)
}

var folds = regexp.MustCompile(`\s*\n\s*`)

// editable 改的时候字的大小、换行和占的地方都不变。回车或移开保存，Esc 放弃。
func (v *view) editable(o blank) ui.Element {
	if o.shown == nil {
		o.shown = o.value
	}
	editing := ui.NewSignal(o.start)
	// 用键盘改完的，焦点还给这句话；点到别处的，焦点已经在别处了
	back := false
	// 比字宽出两边的内边距，字正好在原来的位置
	return ui.Column().Style(s.MinWidth(0), s.MarginX(-8), s.Align(s.Start)).Children(func() {
		ui.DynamicOn(editing.Get, func(on bool) {
			if !on {
				b := v.link(func() { editing.Set(true) }, func() {
					ui.Text(func() string {
						if t := o.shown(); t != "" {
							return t
						}
						return o.hint
					}).Style(s.MinWidth(0), s.When(func() bool { return o.shown() == "" }, faint))
				}).Label(func() string {
					t := o.shown()
					if t == "" {
						t = "没有写"
					}
					return o.label + "：" + t + "，点按修改"
				}).Style(s.MarginX(0), s.MaxWidth(s.Percent(100)))
				if back {
					b.AutoFocus(quietly)
				}
				back = false
				return
			}
			was := ui.Untrack(o.value)
			text, why := ui.NewSignal(was), ui.NewSignal("")
			v.typing(text)
			live := true
			end := func() { live = false; editing.Set(false) }
			save := func() {
				t := folds.ReplaceAllString(domain.Trim(text.Peek()), " ")
				// 一个字没改就不存：开着的时候，外面的 AI 可能已经改了这一栏
				if t == was || t == ui.Untrack(o.value) {
					end()
					return
				}
				if o.check != nil {
					if no := o.check(t); no != "" {
						back = false
						why.Set(no)
						v.c.Announce(no)
						return
					}
				}
				// 先收起再存：存的时候这一块可能整个换掉
				end()
				o.save(t)
			}
			in := ui.TextAreaBase(text).Lines(1, 0).MaxLength(o.max).Placeholder(o.hint)
			in.OnChange(func() { why.Set("") })
			in.OnTextKey(func(k ui.TextKey) bool {
				switch k.Key {
				case ui.KeyEnter:
					back = true
					save()
				case ui.KeyEscape:
					back = true
					end()
				default:
					return false
				}
				return true
			})
			in.OnFocus(func(on bool) {
				if !on && live {
					save()
				}
			})
			in.SetTextSelection(math.MaxInt32, math.MaxInt32)
			in.Label(o.label).FocusRing(false).AutoFocus(quietly).Style(
				s.MinHeight(0), s.AlignSelf(s.Stretch), s.PaddingX(8), s.Radius(radiusControl), s.Background(bgHover), caret,
			)
			ui.Show(func() bool { return why.Get() != "" }, func() {
				ui.Text(why.Get).Style(s.MarginTop(4), s.MarginX(8), s.TextColor(risk), s.FontSize(textSM), s.FontWeight(400), s.LineHeight(1.4), s.LetterSpacing(0))
			})
		})
	})
}

// rename 是就地改名。回车或移开保存，Esc 放弃；空着、没改都不算。done 说是不是用键盘改完的，焦点好还回去。
func (v *view) rename(name, label string, limit int, save func(string), done func(keys bool)) ui.Element {
	text := ui.NewSignal(name)
	v.typing(text)
	live := true
	end := func(keep, keys bool) {
		if !live {
			return
		}
		live = false
		t := domain.Trim(text.Peek())
		done(keys)
		if keep && t != "" && t != name {
			save(t)
		}
	}
	in := ui.TextInputBase(text).MaxLength(limit).Autocorrect(false)
	in.OnTextKey(func(k ui.TextKey) bool {
		if k.Key != ui.KeyEnter && k.Key != ui.KeyEscape {
			return false
		}
		end(k.Key == ui.KeyEnter, true)
		return true
	})
	in.OnFocus(func(on bool) {
		if !on {
			end(true, false)
		}
	})
	in.SetTextSelection(0, math.MaxInt32)
	return in.Label(label).AutoFocus(quietly).FocusRingOffset(2).Style(caret, s.Radius(radiusChip), s.MinWidth(0))
}

// form 是一行写字、一行按钮的小表单，里面有输入框时圈是蓝的。
func (v *view) form(label string, cancel func(), inside func()) ui.Element {
	return ui.Row().Role(ui.RoleGroup).Label(label).Style(
		s.Align(s.Center), s.Height(controlXL), s.Gap(8), s.Padding(8), s.Radius(radiusCard), s.Background(bgRaised), s.Shadow(outline(lineStrong)),
		s.FocusWithin(s.Shadow(outline(accent))),
	).Children(inside).OnKey(func(k ui.KeyEvent) bool {
		if cancel != nil && k.Key == ui.KeyEscape && k.Mods == 0 {
			cancel()
			return true
		}
		return false
	})
}

// formInput 是表单里的那格。回车就是交上去，Esc 是不要了。
func (v *view) formInput(text *ui.Signal[string], label, hint string, limit int, do, cancel func()) *ui.TextInputElement {
	v.typing(text)
	in := ui.TextInputBase(text).Placeholder(hint).MaxLength(limit)
	in.OnTextKey(func(k ui.TextKey) bool {
		switch k.Key {
		case ui.KeyEnter:
			do()
		case ui.KeyEscape:
			if cancel == nil {
				return false
			}
			cancel()
		default:
			return false
		}
		return true
	})
	in.Label(label).FocusRing(false).Style(fill, s.MinWidth(120), s.Height(control), s.PaddingX(8), caret)
	return in
}

// readLink 认“网址 名字”或“名字 网址”，哪边是网址就认哪边。
func readLink(text string) (domain.Link, bool) {
	words := strings.Fields(text)
	for i, w := range words {
		if url := domain.WebURL(w); url != "" {
			rest := append(append([]string{}, words[:i]...), words[i+1:]...)
			return domain.Link{URL: url, Name: strings.Join(rest, " ")}, true
		}
	}
	return domain.Link{}, false
}

// links 是仓库、网站这些地址，点了在浏览器里打开。加和删在同一处。
func (v *view) links(all func() []domain.Link, save func([]domain.Link) string) {
	editing := ui.NewSignal(false)
	was := false
	row := ui.Row().Style(s.Wrap(true), s.Align(s.Center), s.GapX(16), s.GapY(4), s.MarginTop(12))
	one := s.Of(s.Align(s.Center), s.Gap(4), s.Height(control), s.MaxWidth(s.Percent(100)), s.MinWidth(0))
	id := func(l domain.Link) string { return l.URL }
	row.Children(func() {
		ui.DynamicOn(editing.Get, func(on bool) {
			if !on {
				back := was
				was = false
				ui.For(all, id, func(l domain.Link) {
					ui.ButtonBase().Role(ui.RoleLink).Tooltip(l.URL).OnClick(func() { v.c.OpenURL(l.URL) }).Style(one, s.Radius(radiusChip), pressable, sink).Children(func() {
						ui.Text(l.Label()).Style(s.SingleLine(true), s.MinWidth(0), s.GroupHover(s.Underline(true), s.UnderlineOffset(3)))
						pic(icOut, 14).Style(faint)
					}).Group()
				})
				ui.Show(func() bool { return len(all()) > 0 }, func() {
					b := v.iconButton("改链接", icPencil, func() { editing.Set(true) })
					if back {
						b.AutoFocus(quietly)
					}
				}, func() {
					b := ui.ButtonBase().OnClick(func() { editing.Set(true) }).Style(one, s.Radius(radiusChip), faint, pressable, sink, s.Hover(s.TextColor(fgPrimary))).Children(func() {
						pic(icPlus, 14)
						ui.Text("加链接")
					})
					if back {
						b.AutoFocus(quietly)
					}
				})
				return
			}
			was = true
			text, why := ui.NewSignal(""), ui.NewSignal("")
			var in *ui.TextInputElement
			no := func(t string) bool {
				why.Set(t)
				if t != "" {
					v.c.Announce(t)
				}
				return t == ""
			}
			add := func() bool {
				t := domain.Trim(text.Peek())
				if t == "" {
					return true
				}
				l, ok := readLink(t)
				if !ok {
					return no("没认出网址，写成 github.com/… 这样")
				}
				if !no(save(append(append([]domain.Link{}, ui.Untrack(all)...), l))) {
					return false
				}
				text.Set("")
				return true
			}
			end := func() { editing.Set(false) }
			do := func() {
				if domain.Trim(text.Peek()) == "" {
					end()
				} else {
					add()
				}
			}
			ui.For(all, id, func(l domain.Link) {
				ui.Row().Tooltip(l.URL).Style(one).Children(func() {
					ui.Text(l.Label()).Style(s.SingleLine(true), s.MinWidth(0))
					v.iconButton("删掉"+l.Label(), icClose, func() {
						why.Set("")
						var left []domain.Link
						for _, x := range all() {
							if x.URL != l.URL {
								left = append(left, x)
							}
						}
						save(left)
						in.Focus(quietly)
					})
				})
			})
			v.form("加链接", end, func() {
				in = v.formInput(text, "网址和名字", "贴网址，后面空一格可以写名字", 0, do, end)
				in.OnChange(func() { why.Set("") })
				in.AutoFocus(quietly)
				v.button(secondary, "加上", do)
				v.button(ghost, "好了", func() {
					if add() {
						end()
					}
				})
			}).Style(s.Width(560), s.MaxWidth(s.Percent(100)))
			ui.Show(func() bool { return why.Get() != "" }, func() {
				ui.Text(why.Get).Style(s.Basis(s.Percent(100)), s.MarginTop(4), s.TextColor(risk), s.FontSize(textSM))
			})
		})
	})
}

var listLine = regexp.MustCompile(`^(\s*)(?:([-*•])|(\d{1,3})([.、]))\s+(.*)$`)

// memo 是一段说明：平时按样子排好，点一下就改。离开就保存，Esc 放弃。
func (v *view) memo(label func() string, hint string, limit int, value func() string, save func(string) string) {
	editing := ui.NewSignal(false)
	back := false
	// 60 个字母宽，一行再长就不好读了
	body := s.Of(s.MaxWidth(v.c.ShapeText("0", s.Of(big), 0).Width*60), big, s.FixedLineHeight(24))
	ui.DynamicOn(editing.Get, func(on bool) {
		if on {
			v.memoEdit(label, hint, limit, value, save, body, func(keys bool) { back = keys; editing.Set(false) })
			return
		}
		focus := func(b ui.Element) {
			if back {
				b.AutoFocus(quietly)
			}
			back = false
		}
		ui.DynamicOn(value, func(text string) {
			if text == "" {
				focus(v.link(func() { editing.Set(true) }, func() { ui.Text(hint).Style(body, faint, s.MinWidth(0)) }).
					Label(func() string { return label() + "：没有写，点按修改" }).Style(s.AlignSelf(s.Start), s.MaxWidth(s.Percent(100))))
				return
			}
			var col ui.Element
			col = ui.Column().Selectable().Style(body, s.Gap(8), s.Align(s.Stretch)).Children(func() {
				for _, b := range domain.ParseMemo(text) {
					for i, line := range b.Items {
						if b.List == "" {
							v.spans(line)
							continue
						}
						mark := "•"
						if b.List != "•" {
							mark = strconv.Itoa(i+1) + "."
						}
						row := ui.Row().Style(s.Align(s.Start)).Children(func() {
							ui.Text(mark).Unselectable().Style(s.Width(21), s.Shrink(0), s.PaddingRight(6), s.TextAlign(s.End), nums)
							v.spans(line).Style(fill)
						})
						if i > 0 {
							row.Style(s.MarginTop(-8))
						}
					}
				}
				// 点字就能改。这支笔在字的右边外面，指着或键盘走到才出现
				focus(ui.ButtonBase().Label(func() string { return "修改" + label() }).OnClick(func() { editing.Set(true) }).Style(
					iconStyle, s.Size(24), s.Position(s.Absolute), s.Top(0), s.Right(-28), s.Opacity(0), s.GroupHover(s.Opacity(1)), s.GroupFocusWithin(s.Opacity(1)),
				).Children(func() { pic(icPencil, 14) }))
			}).Group().OnPointer(func(e ui.PointerEvent) {
				if e.Kind != ui.PointerRelease || e.Button != 0 {
					return
				}
				// 点链接、选字的，不是要改
				v.c.Post(func() {
					if len(ui.Untrack(col.SelectedTexts)) == 0 {
						editing.Set(true)
					}
				})
			})
		})
	})
}

// spans 是一行里的几小段字：粗的，和能点开的网址。
func (v *view) spans(all []domain.Span) ui.Element {
	return ui.RichText(func() {
		for _, sp := range all {
			t := ui.Text(sp.Text)
			if sp.URL != "" {
				t.Role(ui.RoleLink).OnClick(func() { v.c.OpenURL(sp.URL) }).Style(s.TextColor(accent), s.Hover(s.Underline(true)))
			} else if sp.Bold {
				t.Style(s.FontWeight(600))
			}
		}
	})
}

func (v *view) memoEdit(label func() string, hint string, limit int, value func() string, keep func(string) string, body s.Attr, done func(keys bool)) {
	was := ui.Untrack(value)
	text := ui.NewSignal(was)
	v.typing(text)
	live := true
	end := func(keys bool) { live = false; done(keys) }
	save := func(keys bool) {
		t := domain.Trim(text.Peek())
		// 太长没存上的，写的留着
		// 一个字没改就不存，见 editable
		if t != domain.Trim(was) && t != ui.Untrack(value) && keep(t) != "" {
			return
		}
		end(keys)
	}
	ui.Column().Style(body).Children(func() {
		in := ui.TextAreaBase(text).Lines(4, 0).MaxLength(limit).Placeholder(hint)
		in.OnTextKey(func(k ui.TextKey) bool {
			from, to := in.TextSelection()
			all := []rune(k.Text())
			cmd := k.Mods&(ui.Super|ui.Ctrl) != 0
			switch {
			case k.Key == ui.KeyEscape:
				end(true)
			case k.Key == ui.KeyEnter && cmd:
				save(true)
			case k.Key == ui.KeyB && cmd:
				chosen := string(all[from:to])
				in.ReplaceText(from, to, "**"+chosen+"**")
				if chosen == "" {
					in.SetTextSelection(from+2, from+2)
				}
			case k.Key == ui.KeyEnter && from == to:
				// 列表里回车，下一行接着是列表；空的那行再回车，列表就完了
				head := from
				for head > 0 && all[head-1] != '\n' {
					head--
				}
				m := listLine.FindStringSubmatch(string(all[head:from]))
				if m == nil {
					return false
				}
				if m[5] == "" {
					in.ReplaceText(head, from, "")
					return true
				}
				mark := m[2]
				if mark == "" {
					n, _ := strconv.Atoi(m[3])
					mark = strconv.Itoa(n+1) + m[4]
				}
				in.ReplaceText(from, from, "\n"+m[1]+mark+" ")
			default:
				return false
			}
			return true
		})
		in.OnFocus(func(on bool) {
			if !on && live {
				save(false)
			}
		})
		in.SetTextSelection(math.MaxInt32, math.MaxInt32)
		in.Label(label).FocusRingOffset(2).AutoFocus(quietly).Style(s.MinHeight(0), s.MarginX(-8), s.PaddingX(8), s.Radius(radiusControl), caret)
		ui.Text("行首写“- ”是列表，⌘B 加粗，网址自己变成链接").Style(s.MarginTop(8), faint, s.FontSize(textSM), s.LineHeight(1.4))
	})
}
