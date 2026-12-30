//go:build e2e

package main

import (
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/egoist/mygo"
	_ "github.com/egoist/mygo/plugins/automation"
	"github.com/egoist/mygo/plugins/updater"
	"moon-workspace/internal/edition"
	"moon-workspace/internal/gemini"
)

// 试的时候不碰钥匙串，也不连 Google
func init() {
	mem := &inMemory{}
	keys = func(edition.Edition) gemini.Keys { return mem }
	google = os.Getenv("WORKBENCH_GEMINI")
	// 演练更新：还没转正的版本也算，装好就退出，见 scripts/rehearse.sh
	if os.Getenv("WORKBENCH_RENEW") != "" {
		renews = true
		mygo.Updater.SetPrereleases(true)
		mygo.App.WhenReady(func() { updater.OnInstalled(func() { go mygo.App.Quit() }) })
	}
	if os.Getenv("WORKBENCH_SHOW") == "" {
		mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
		open = quietly
		raise = (*mygo.Window).ShowInactive
		reveal = func(path string) error { log.Printf("访达：%s", path); return nil }
		permit = func() bool { log.Print("问了能不能发通知"); return true }
		notify = func(o mygo.NotificationOptions) error { log.Printf("通知：%s %q", o.Title, o.Body); return nil }
	}
}

// quietly 开一个看不见的窗口：不进 Dock，不抢焦点，不挡鼠标，页面照常跑、照常能截图。
// 要亲眼看就设 WORKBENCH_SHOW=1。
func quietly(o mygo.WindowOptions) *mygo.Window {
	o.Hidden = true
	o.StateKey = ""
	o.Page.BackgroundThrottling = mygo.ThrottlingOff
	w := mygo.NewWindow(o)
	if os.Getenv("WORKBENCH_FAR") == "" {
		w.SetOpacity(0)
	}
	w.SetIgnoreMouseEvents(true)
	w.ShowInactive()
	// 模糊和阴影由系统合成，页面自己的截图里看不出对错。放到屏幕外面，再用 screencapture -l 截这个窗口
	if os.Getenv("WORKBENCH_FAR") != "" {
		w.SetPosition(-6000, 6000)
	}
	// 看不见的窗口不是当前窗口，菜单里的“关闭”管不到它，用信号代替点红灯
	off := make(chan os.Signal, 1)
	signal.Notify(off, syscall.SIGUSR1)
	go func() {
		for range off {
			w.Close()
		}
	}()
	return w
}

type inMemory struct{ key string }

func (m *inMemory) Get() (string, error) {
	if m.key == "" {
		return "", gemini.ErrNoKey
	}
	return m.key, nil
}
func (m *inMemory) Set(key string) error { m.key = key; return nil }
func (m *inMemory) Delete() error        { m.key = ""; return nil }
