package main

import (
	"testing"

	"github.com/egoist/mygo"
)

func TestCallName(t *testing.T) {
	for full, want := range map[string]string{"simon": "Simon", " Ada Lovelace ": "Ada", "王小明": "王小明", "": "", "élan vital": "Élan"} {
		if got := callName(full); got != want {
			t.Errorf("%q：%q，要的是 %q", full, got, want)
		}
	}
}

// 正在写的时候退出要等一等，但只拦一次：再退一次就退得掉。关机时不拦
func TestQuitWaitsForSaving(t *testing.T) {
	saving, told := false, []string{}
	d := &Desk{win: &mygo.Window{}, saving: func() bool { return saving }, command: func(name string) { told = append(told, name) }}
	quit := func(ending bool) bool {
		e := &mygo.QuitEvent{SessionEnding: ending}
		before := len(told)
		d.quitting(e)
		return len(told) == before
	}
	if !quit(false) {
		t.Error("都存好了还拦")
	}
	saving = true
	if !quit(true) {
		t.Error("关机时拦了")
	}
	if quit(false) {
		t.Error("正在写，没有拦")
	}
	if !quit(false) {
		t.Error("拦了第二次")
	}
	// 写成了就重新算
	d.failed(false)
	if quit(false) {
		t.Error("又在写，没有拦")
	}
}
