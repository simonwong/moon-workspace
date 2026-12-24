package main

import (
	"log"
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo"
)

// Desk 管窗口外面的事：窗口收着时用通知和 Dock 图标叫你，页面出了事把它找回来。
type Desk struct {
	win *mygo.Window
	// leaving 说明正在退出全屏，退完就收起来
	leaving bool
	// data 是数据库所在的文件夹
	data string
	// revived 是最近几次页面没了、重新载入的时间
	revived []time.Time
	notices notices
	// unsaved 说明有改动没存上；told 说明为这个拦过一次退出
	unsaved, told atomic.Bool
	// saving 说明有改动正在写，还不知道成没成
	saving func() bool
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
	// 页面没了好几次、停着没再试的，人来了就再试一次
	if len(d.revived) > maxRevive && d.win.Page().ProcessID() == 0 {
		d.revived = nil
		d.win.Page().Reload()
	}
	raise(d.win)
}

const maxRevive = 3

// revive 在页面的进程没了以后重新载入，不然窗口一直是白的。数据每次改动都已存进库里，不会丢。
// 一分钟里没了三次就先停下，免得一直转；下次叫出窗口时再试。
func (d *Desk) revive(why string) {
	log.Printf("页面的进程没了：%s", why)
	now := time.Now()
	recent := d.revived[:0]
	for _, t := range d.revived {
		if now.Sub(t) < time.Minute {
			recent = append(recent, t)
		}
	}
	d.revived = append(recent, now)
	if len(d.revived) > maxRevive {
		log.Print("一分钟里没了好几次，不再重新载入")
		return
	}
	d.win.Page().Reload()
}

// Unsaved 由页面说明有没有改动没存上。
func (d *Desk) Unsaved(on bool) {
	d.unsaved.Store(on)
	if !on {
		d.told.Store(false)
	} else if d.told.Load() {
		// 正在写的时候要退出，等到的是没写成
		d.show()
	}
}

// Leave 是人看过说明以后，仍要退出。
func (d *Desk) Leave() {
	d.told.Store(true)
	go mygo.App.Quit()
}

// quitting 在还有改动没存上时拦下退出，让页面说清楚；正在写的，等写完再走。只拦一次：页面卡住了，再退一次也得退得掉。
// 系统关机时拦不住，页面没了也不拦。
func (d *Desk) quitting(e *mygo.QuitEvent) {
	failed := d.unsaved.Load()
	if e.SessionEnding || !failed && !d.saving() || d.win == nil || d.win.Page().ProcessID() == 0 || d.told.Swap(true) {
		return
	}
	e.PreventDefault()
	if failed {
		d.show()
	}
	Command.Broadcast("unsaved")
}

// Ask 趁人在窗口前，先问系统让不让发通知。等窗口收起来才问，询问容易错过，那条通知也就看不到了。
func (d *Desk) Ask() { go d.notices.allowed() }

// Who 是怎么称呼你：这台 Mac 的账户全名里的名字。问不到是空的。
func (d *Desk) Who() string {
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

// Tell 发一条系统通知，新的换掉旧的。不允许就只剩 Dock 角标。
func (d *Desk) Tell(title, body string) { d.notices.tell(title, body) }

// Wait 在 Dock 图标上标出有清单等着点头。
func (d *Desk) Wait(on bool) {
	if on {
		mygo.App.Dock.SetBadge("1")
	} else {
		mygo.App.Dock.SetBadge("")
	}
}

// Report 把页面里的错误写进日志。
func (d *Desk) Report(what string) {
	if r := []rune(what); len(r) > 4000 {
		what = string(r[:4000]) + "…"
	}
	log.Printf("页面出错：%s", what)
}

// ShowBackups 在访达里打开备份所在的文件夹。
func (d *Desk) ShowBackups() error {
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
