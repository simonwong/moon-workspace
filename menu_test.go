package main

import (
	"testing"

	"github.com/egoist/mygo"
)

func each(m []*mygo.MenuItem, f func(*mygo.MenuItem)) {
	for _, it := range m {
		f(it)
		each(it.Submenu, f)
	}
}

// 开发者工具不该露给平时用的版本，重新载入对画出来的界面没有意义
func TestProductionMenuHasNoDeveloperItems(t *testing.T) {
	developer := map[mygo.MenuRole]bool{mygo.RoleReload: true, mygo.RoleForceReload: true, mygo.RoleToggleDevTools: true}
	for making, want := range map[bool]int{false: 0, true: 1} {
		got := 0
		keys := map[string]string{}
		each(menu(&Desk{}, making).Items(), func(it *mygo.MenuItem) {
			if developer[it.Role] {
				got++
			}
			// 不写子菜单，MyGo 会补上自带的一整套，里面就有重新载入
			if it.Role == mygo.RoleViewMenu && len(it.Submenu) == 0 {
				t.Error("“显示”菜单要自己排")
			}
			if it.Accelerator == "" {
				return
			}
			if was, ok := keys[it.Accelerator]; ok {
				t.Errorf("%s 和 %s 都用 %s", was, it.Label, it.Accelerator)
			}
			keys[it.Accelerator] = it.Label
		})
		if got != want {
			t.Errorf("making=%v 时有 %d 个开发用的项，应该是 %d", making, got, want)
		}
	}
}
