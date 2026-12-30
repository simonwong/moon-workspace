package screen

import (
	"slices"
	"testing"

	"moon-workspace/internal/session"
)

// 设置里说现在哪一版、有没有新的；更新不了的版本没有这一项
func TestSettingsShowsUpdates(t *testing.T) {
	newer, auto, looked := "", true, 0
	var tell []func()
	changed := func() {
		for _, f := range tell {
			f()
		}
	}
	r := &session.Renewal{
		Version: "0.1.0",
		Look:    func() { looked++ },
		Newer:   func() string { return newer },
		Auto:    func() bool { return auto },
		SetAuto: func(on bool) { auto = on; changed() },
		Changed: func(f func()) func() { tell = append(tell, f); return func() { tell = nil } },
	}
	g := open(t, setup{w: 1200, h: 900, real: true, renew: r})
	g.go_(session.Settings)
	g.ok("写着现在的版本", g.has("0.1.0") && g.has("检查更新"))
	g.shot("设置-更新")
	g.tap("检查更新")
	g.ok("点了就去查", looked == 1)

	g.tap("更新的更多操作")
	g.ok("能关掉自动检查", slices.Contains(g.menu(), "不再自动检查"))
	g.tap("不再自动检查")
	g.ok("关了会说", !auto && g.has("0.1.0，不自动检查"))
	g.tap("更新的更多操作")
	g.tap("每天自动检查")
	g.ok("再打开", auto && !g.has("0.1.0，不自动检查"))

	newer = "0.2.0"
	changed()
	g.rest()
	g.ok("有新的就写出来", g.has("有新版 0.2.0") && g.has("安装…"))
	g.shot("设置-有新版")
	g.clean()

	g.go_(session.Home)
	g.ok("离开设置就不再听", tell == nil)

	plain := open(t, setup{})
	plain.go_(session.Settings)
	plain.ok("更新不了的版本没有这一项", !plain.has("检查更新"))
}
