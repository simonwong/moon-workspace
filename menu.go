package main

import "github.com/egoist/mygo"

// Command 是从菜单栏选的命令，前端照着打开对话或换页。
var Command = mygo.NewEvent[string]("command")

// menu 是菜单栏。界面上的命令这里都有一份，快捷键也从这里看得到。
// making 时多出重新载入和开发者工具；生产版没有，免得按错 ⌘R 丢了没发出去的字。
func menu(desk *Desk, making bool) *mygo.Menu {
	do := func(label, key string, click func()) *mygo.MenuItem {
		return &mygo.MenuItem{Label: label, Accelerator: key, Click: func(*mygo.MenuItem, *mygo.Window) { click() }}
	}
	item := func(label, key, name string) *mygo.MenuItem {
		return do(label, key, func() {
			desk.show()
			Command.Broadcast(name)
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
		view = append(view, mygo.Separator(), &mygo.MenuItem{Role: mygo.RoleReload}, &mygo.MenuItem{Role: mygo.RoleToggleDevTools})
	}
	return mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu, Submenu: []*mygo.MenuItem{
			do("关于 "+mygo.App.Name(), "", about),
			mygo.Separator(),
			item("设置…", "CmdOrCtrl+,", "settings"),
			mygo.Separator(),
			{Role: mygo.RoleServices},
			mygo.Separator(),
			{Role: mygo.RoleHide},
			{Role: mygo.RoleHideOthers},
			{Role: mygo.RoleUnhide},
			mygo.Separator(),
			{Role: mygo.RoleQuit},
		}},
		{Label: "文件", Submenu: []*mygo.MenuItem{
			item("对话", "CmdOrCtrl+N", "chat"),
			mygo.Separator(),
			{Role: mygo.RoleClose},
		}},
		{Role: mygo.RoleEditMenu, Submenu: []*mygo.MenuItem{
			// 在输入框里撤销打字，不在时撤销上一处改动，由页面看着办。窗口收着时看不见结果，就不动
			do("撤销", "CmdOrCtrl+Z", func() {
				if desk.win.IsVisible() {
					Command.Broadcast("undo")
				}
			}),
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
