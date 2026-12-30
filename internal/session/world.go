// Package session 是开着的工作台：数据存在哪、和 iCloud 对没对过、人走到了哪页、刚做了什么。不画，画在 internal/screen。
//
// 状态都放在 signal 里，只在主线上改。会等的事在后台做，做完经 Post 排回主线，所以不用加锁。
package session

import (
	"time"

	"moon-workspace/internal/assistant"
	"moon-workspace/internal/domain"
	"moon-workspace/internal/gemini"
	"moon-workspace/internal/pomo"
	"moon-workspace/internal/workbench"
)

// Data 是存数据的地方，见 workbench.Service。都会等，在后台调。
type Data interface {
	assistant.Notes
	Load() (workbench.Snapshot, error)
	Save(rev int64, put []workbench.Row, del []workbench.Key) (workbench.Saved, error)
	Seeded(rev int64) error
	Sync(keep string) workbench.Sync
	SetSync(on bool) (workbench.Sync, error)
	Forget(device string) (workbench.Sync, error)
	Restore(name string) (string, error)
	Backups() ([]workbench.Backup, error)
	BackupTrouble() string
	Rescue() ([]workbench.Backup, error)
	Pomo() (pomo.Running, []pomo.Done, error)
	KeepPomo(run pomo.Running, more []pomo.Done) error
	Name() (string, error)
	SetName(name string) error
}

// Keys 是接 AI 的那头，见 gemini.Gemini。
type Keys interface {
	assistant.Keys
	Models() ([]gemini.Model, error)
}

// World 是窗口外面的事。没填的就是没有。
type World struct {
	Data Data
	Keys Keys
	// Fresh 是数据库还空着时用的内容
	Fresh func(now time.Time) *domain.Bench
	// Test 说明是测试版
	Test bool
	// Who 问这台 Mac 的账户名，没填称呼时用它，在后台调
	Who func() string
	// Plans 是记今天安排的文件，空的就不记
	Plans string
	// Command 是别的 AI 要启动的程序
	Command func() (string, error)

	// Tell 发系统通知，Allow 先问让不让发，Badge 在 Dock 上标出有事等着
	Tell  func(title, body string)
	Allow func()
	Badge func(on bool)
	// Ring 是番茄钟到点，和 Tell 各发各的，互不顶掉；Awake 是有番茄在走，系统别让应用打盹（不拦着电脑睡眠）
	Ring  func(title, body string)
	Awake func(on bool)
	// Unsaved 说明有没有改动没存上，Leave 是仍要退出
	Unsaved func(on bool)
	Leave   func()
	// ShowBackups 在访达里打开备份
	ShowBackups func() error
	// Renewal 是更新应用自己，更新不了的版本是 nil
	Renewal *Renewal

	// 下面几样由窗口给，见 Root.Mount
	post   func(func())
	after  func(time.Duration, func()) (cancel func())
	now    func() time.Time
	hidden func() bool
	active func() bool
}

// Renewal 是更新应用自己。问和装都在它自己的窗口里，这里只有设置要用的。
type Renewal struct {
	// Version 是现在的版本
	Version string
	// Look 去查一次，开一个窗口说结果；有新的就在那里装
	Look func()
	// Newer 是查到的新版本，没有是空的
	Newer func() string
	// Auto 是不是每天在后台查一次
	Auto    func() bool
	SetAuto func(on bool)
	// Changed 在上面两样变了以后，在主线上调 f；返回的函数用来停
	Changed func(f func()) (off func())
}

// away 在后台做 work，回到主线上做 then。
func away[T any](w *World, work func() T, then func(T)) {
	go func() {
		v := work()
		w.post(func() { then(v) })
	}()
}

// Models 列出这个密钥能用的型号。
func (w *World) Models(done func([]gemini.Model, error)) {
	type result struct {
		all []gemini.Model
		err error
	}
	away(w, func() (r result) { r.all, r.err = w.Keys.Models(); return r }, func(r result) { done(r.all, r.err) })
}

// Program 问别的 AI 要启动哪个程序。
func (w *World) Program(done func(string, error)) {
	if w.Command == nil {
		return
	}
	type result struct {
		at  string
		err error
	}
	away(w, func() (r result) { r.at, r.err = w.Command(); return r }, func(r result) { done(r.at, r.err) })
}
