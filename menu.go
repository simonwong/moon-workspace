package main

import (
	"github.com/egoist/mygo"
	"moon-workspace/internal/session"
)

// menu 是菜单栏。界面上的命令这里都有一份，快捷键也从这里看得到。
// making 时多出开发者工具，生产版没有。renewal 是 nil 就没有“检查更新…”。
func menu(desk *Desk, making bool, renewal *session.Renewal) *mygo.Menu {
	do := func(label, key string, click func()) *mygo.MenuItem {
		return &mygo.MenuItem{Label: label, Accelerator: key, Click: func(*mygo.MenuItem, *mygo.Window) { click() }}
	}
	item := func(label, key, name string) *mygo.MenuItem {
		return do(label, key, func() {
			desk.show()
			desk.command(name)
		})
	}
	view := []*mygo.MenuItem{
		{Role: mygo.RoleResetZoom},
		{Role: mygo.RoleZoomIn},
		{Role: mygo.RoleZoomOut},
		mygo.Separator(),
		{Role: mygo.RoleToggleFullScreen},
	}
	if making {
		view = append(view, mygo.Separator(), &mygo.MenuItem{Role: mygo.RoleToggleDevTools})
	}
	app := []*mygo.MenuItem{do("关于 "+mygo.App.Name(), "", about)}
	if renewal != nil {
		app = append(app, do("检查更新…", "", renewal.Look))
	}
	app = append(app,
		mygo.Separator(),
		item("设置…", "CmdOrCtrl+,", "settings"),
		mygo.Separator(),
		&mygo.MenuItem{Role: mygo.RoleServices},
		mygo.Separator(),
		&mygo.MenuItem{Role: mygo.RoleHide},
		&mygo.MenuItem{Role: mygo.RoleHideOthers},
		&mygo.MenuItem{Role: mygo.RoleUnhide},
		mygo.Separator(),
		&mygo.MenuItem{Role: mygo.RoleQuit},
	)
	return mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu, Submenu: app},
		{Label: "文件", Submenu: []*mygo.MenuItem{
			item("对话", "CmdOrCtrl+N", "chat"),
			item("番茄钟", "", "pomo"),
			mygo.Separator(),
			{Role: mygo.RoleClose},
		}},
		{Role: mygo.RoleEditMenu, Submenu: []*mygo.MenuItem{
			// 在输入框里撤销打字，不在时撤销上一处改动，见 internal/screen 里的 ⌘Z。窗口收着时系统不让按
			{Role: mygo.RoleUndo},
			{Role: mygo.RoleRedo},
			mygo.Separator(),
			{Role: mygo.RoleCut},
			{Role: mygo.RoleCopy},
			{Role: mygo.RolePaste},
			{Role: mygo.RoleDelete},
			{Role: mygo.RoleSelectAll},
		}},
		{Role: mygo.RoleViewMenu, Submenu: view},
		{Label: "前往", Submenu: []*mygo.MenuItem{
			item("首页", "", "home"),
			item("全部任务", "", "tasks"),
			item("全部项目", "", "all"),
			item("Mindset", "", "mindset"),
			item("已结束", "", "ended"),
			item("管理空间", "", "spaces"),
			mygo.Separator(),
			item("搜索", "CmdOrCtrl+F", "search"),
		}},
		{Role: mygo.RoleWindowMenu},
		{Role: mygo.RoleHelp, Submenu: []*mygo.MenuItem{
			do("显示日志", "", desk.logs),
		}},
	})
}

func about() {
	mygo.App.ShowAboutPanel(mygo.AboutPanelOptions{
		ApplicationName:    mygo.App.Name(),
		ApplicationVersion: mygo.App.Version(),
		Version:            build(),
	})
}
