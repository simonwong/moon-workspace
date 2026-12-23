//go:build e2e

package main

import (
	"os"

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
