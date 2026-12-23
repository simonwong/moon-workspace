//go:build e2e

package main

import (
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/egoist/mygo"
	_ "github.com/egoist/mygo/plugins/automation"
	"moon-workspace/internal/edition"
	"moon-workspace/internal/gemini"
)

// 试的时候不碰钥匙串，也不连 Google
func init() {
	mem := &inMemory{}
	keys = func(edition.Edition) gemini.Keys { return mem }
	google = os.Getenv("WORKBENCH_GEMINI")
	if os.Getenv("WORKBENCH_SHOW") == "" {
		mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
		open = quietly
		raise = (*mygo.Window).ShowInactive
		reveal = func(path string) error { log.Printf("访达：%s", path); return nil }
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
	w.SetOpacity(0)
	w.SetIgnoreMouseEvents(true)
	w.ShowInactive()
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
