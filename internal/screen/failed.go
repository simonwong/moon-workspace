package screen

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"moon-workspace/internal/domain"
	"moon-workspace/internal/session"
	"moon-workspace/internal/workbench"
)

// kept 说这份备份是什么时候留的，接在日期后面
var kept = map[string]string{"before": "，替换前留的", "synced": "，同步前留的"}

func backupName(b workbench.Backup, now time.Time) string {
	return domain.Clock(b.At, now) + kept[b.Kind]
}

// failed 是数据还没打开时的样子：还在读，或者读不出来。真的写出了什么，就叫一声 seen。
func failed(r *session.Root, c *ui.Context, seen func()) {
	v := &view{root: r, c: c, size: c.Size()}
	// 没有顶栏，空的地方都能拖窗口
	ui.Column().DragWindow().Style(s.Size(s.Fill), s.PaddingX(24), s.Align(s.Stretch)).Children(func() {
		ui.DynamicOn(r.Failure.Get, func(f *session.Failure) {
			switch {
			case f == nil:
				v.opening(seen)
			case f.Waiting:
				seen()
				v.broken("iCloud 里的数据还没读到", f)
			default:
				seen()
				v.broken("数据没有打开", f)
			}
		})
	})
}

// opening 平时一闪就开，不必说；慢了才说在等什么。新 Mac 会先等 iCloud 里的那份。
func (v *view) opening(seen func()) {
	slow := ui.NewSignal(0)
	for i, d := range []time.Duration{600 * time.Millisecond, 3 * time.Second} {
		ui.OnCleanup(v.c.After(d, func() { slow.Set(i + 1); seen() }))
	}
	// 黑洞晚到，那句话一开始就让出它的位置，不会被挤一下。两样合起来在窗口正中
	ui.Column().Role(ui.RoleStatus).Style(s.Size(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Box().Style(s.Size(holeCols*pitch, holeRows*pitch), s.Shrink(0)).Children(func() {
			ui.Show(func() bool { return slow.Get() > 1 }, func() {
				v.hole().Style(s.Enter(s.Opacity(0)), ui.Animate(&ui.Transition{Opacity: true, Animation: timing(settleFor, 0)}))
			})
		})
		ui.Text(func() string {
			switch slow.Get() {
			case 0:
				return " "
			case 1:
				return "正在打开…"
			}
			return "正在从 iCloud 读取…"
		}).Style(muted)
	})
}

// broken 说清打不开的原因，能重试，能换回以前的备份。
func (v *view) broken(title string, f *session.Failure) {
	all, busy, stuck := ui.NewSignalFunc[[]workbench.Backup](nil, same), ui.NewSignal(false), ui.NewSignal("")
	alive := true
	ui.OnCleanup(func() { alive = false })
	v.root.Rescue(func(got []workbench.Backup) {
		if alive {
			all.Set(got)
		}
	})
	restore := func(name string) {
		busy.Set(true)
		stuck.Set("")
		v.root.Recover(name, func(err error) {
			if !alive {
				return
			}
			busy.Set(false)
			if err != nil {
				stuck.Set(err.Error())
			}
		})
	}
	again := func() { v.root.Start(false) }
	ui.Column().Role(ui.RoleAlert).Style(s.Height(s.Fill), s.Width(s.Fill), s.MaxWidth(640), s.AlignSelf(s.Center), s.Align(s.Start), s.Justify(s.Center), s.Gap(16)).Children(func() {
		ui.Text(title).Role(ui.RoleHeading).Style(s.FontSize(textHead), s.FontWeight(600), s.LineHeight(1.28), s.LetterSpacing(-.017*textHead))
		ui.Text(func() string {
			if t := stuck.Get(); t != "" {
				return t
			}
			return f.Why
		}).Style(muted).Selectable()
		ui.DynamicOn(func() int { return len(all.Get()) }, func(n int) {
			got, now := all.Peek(), v.root.Now()
			ui.Row().Style(s.Wrap(true), s.Align(s.Center), s.Gap(8)).Children(func() {
				first, others, hint := primary, got, "从备份恢复"
				// 读不出来的，重试多半没用，先劝恢复
				if !f.Waiting && n > 0 {
					first, others, hint = secondary, got[1:], "选别的备份"
					v.button(primary, "恢复到"+backupName(got[0], now), func() { restore(got[0].Name) }).Disabled(busy.Get)
				}
				v.button(first, "重试", again).Disabled(busy.Get)
				if f.Waiting {
					v.button(secondary, "不等了，直接开始", func() { v.root.Start(true) }).Disabled(busy.Get)
				}
				if len(others) > 0 {
					pick(v, selectLook{label: "备份", empty: hint}, func() []option[string] {
						var out []option[string]
						for _, b := range others {
							out = append(out, option[string]{value: b.Name, name: backupName(b, now)})
						}
						return out
					}, func() string { return "" }, restore)
				}
				if n > 0 && v.root.World.ShowBackups != nil {
					v.button(ghost, "在访达中显示", func() { _ = v.root.World.ShowBackups() })
				}
			})
			if n > 0 {
				ui.Text("恢复时，现在的数据会留在备份旁边，不会删。").Style(muted)
			}
		})
	})
}
