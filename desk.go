package main

import (
	"log"
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo"
)

// Desk 管窗口外面的事：窗口收着时用通知和 Dock 图标叫你，没存好时拦下退出。
type Desk struct {
	win *mygo.Window
	// leaving 说明正在退出全屏，退完就收起来
	leaving bool
	// data 是数据库所在的文件夹
	data    string
	notices notices
	// unsaved 说明有改动没存上；told 说明为这个拦过一次退出。都在主线上改
	unsaved, told bool
	// saving 说明有改动正在写，还不知道成没成
	saving func() bool
	// command 把一个命令交给界面
	command func(name string)
	// doze 放手让系统照常让应用打盹
	doze func()
}

// awake 是有番茄在走：窗口收着时系统会拖慢定时器，先别拖。不拦着电脑睡眠。
func (d *Desk) awake(on bool) {
	if d.doze != nil {
		d.doze()
		d.doze = nil
	}
	if on {
		d.doze = running("番茄钟")
	}
}

// hide 收起窗口。全屏时直接藏会留下一块黑屏，要先退出全屏。
func (d *Desk) hide() {
	if d.win.IsFullScreen() {
		d.leaving = true
		d.win.SetFullScreen(false)
		return
	}
	d.win.Hide()
}

func (d *Desk) show() {
	if d.win == nil {
		return // 还没开窗口，开了自然看得见
	}
	d.leaving = false
	raise(d.win)
}

// failed 由界面说明有没有改动没存上。
func (d *Desk) failed(on bool) {
	d.unsaved = on
	if !on {
		d.told = false
	} else if d.told {
		// 正在写的时候要退出，等到的是没写成
		d.show()
	}
}

// leave 是人看过说明以后，仍要退出。
func (d *Desk) leave() {
	d.told = true
	go mygo.App.Quit()
}

// quitting 在还有改动没存上时拦下退出，让界面说清楚；正在写的，等写完再走。只拦一次，再退一次就退得掉。
// 系统关机时拦不住。
func (d *Desk) quitting(e *mygo.QuitEvent) {
	if e.SessionEnding || d.win == nil || d.told || !d.unsaved && !d.saving() {
		return
	}
	d.told = true
	e.PreventDefault()
	if d.unsaved {
		d.show()
	}
	d.command("unsaved")
}

// who 是怎么称呼你：这台 Mac 的账户全名里的名字。问不到是空的。
func who() string {
	u, err := user.Current()
	if err != nil {
		return ""
	}
	return callName(u.Name)
}

// callName 从全名里取出称呼：“simon wang”是 Simon，中文名照原样。
func callName(full string) string {
	first, _, _ := strings.Cut(strings.TrimSpace(full), " ")
	r, n := utf8.DecodeRuneInString(first)
	if n == 0 {
		return ""
	}
	return string(unicode.ToUpper(r)) + first[n:]
}

// badge 在 Dock 图标上标出有事等着点头。
func badge(on bool) {
	if on {
		mygo.App.Dock.SetBadge("1")
	} else {
		mygo.App.Dock.SetBadge("")
	}
}

// showBackups 在访达里打开备份所在的文件夹。
func (d *Desk) showBackups() error {
	dir := filepath.Join(d.data, "backups")
	if _, err := os.Stat(dir); err != nil {
		dir = d.data
	}
	return reveal(dir)
}

func (d *Desk) logs() {
	dir, err := mygo.App.Path(mygo.PathLogs)
	if err == nil {
		err = reveal(dir)
	}
	if err != nil {
		log.Print(err)
	}
}
