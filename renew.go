package main

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"moon-workspace/internal/session"
)

// 从 GitHub 上发布的版本更新自己，怎么发布见 docs/release.md。
// 每天在后台查一次，有新的才开窗口问。装好后等人重新打开才换上，不会自己重启。

// renew 接上更新，返回设置里要用的。只有生产版更新，测试版永远是自己打的包，返回 nil。
func renew(on bool) *session.Renewal {
	if !on {
		return nil
	}
	mygo.Use(updater.New(updater.Options{
		Language: "zh-Hans",
		// 窗口里已经说了出错、稍后再试。原因是英文的，记进日志
		ErrorDetail: func(err error) string { log.Print("更新：", err); return "" },
	}))
	return &session.Renewal{
		Version: mygo.App.Version(),
		Look:    updater.CheckForUpdates,
		Newer:   updater.AvailableVersion,
		Auto:    updater.AutomaticChecks,
		SetAuto: updater.SetAutomaticChecks,
		Changed: updater.OnChange,
	}
}
