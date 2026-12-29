package session

import "moon-workspace/internal/domain"

// Page 是一页。
type Page string

const (
	Home     Page = "home"
	Tasks    Page = "tasks"
	All      Page = "all"
	Ended    Page = "ended"
	Mindset  Page = "mindset"
	Spaces   Page = "spaces"
	Settings Page = "settings"
	Project  Page = "project"
	Task     Page = "task"
)

// IsSpot 说这页是不是侧边栏里列着的，首页除外：首页没有侧边栏。
func (p Page) IsSpot() bool { return p != "" && p != Home && p != Project && p != Task }

// Route 是走到了哪。
type Route struct {
	Page Page
	ID   string
	// Kind 是 Mindset 先看哪一类
	Kind domain.Kind
	// Left 是离开时停在哪，返回时照原样
	Left *Left
}

// Left 是离开一页时的样子。
type Left struct {
	// Y 是滚到多高；Under 是搜索结果底下那页滚到多高
	Y, Under float32
	Space    string
	// Query 是正搜着什么
	Query string
}

func (r Route) same(o Route) bool { return r.Page == o.Page && r.ID == o.ID }

// Place 是换了一份数据以后还要记得的：人在哪页，写了一半的话。退出应用就不留了，下次从首页开始。
type Place struct {
	Stack []Route
	Chat  bool
	// Drafts 是没发出去的话，哪个空间写的归哪个空间
	Drafts map[string]string
	// Restored 是刚恢复过一份备份
	Restored *Restored
}

// Restored 是恢复了哪份。Undo 是换掉以前留的那份，空的就没有可退回的。
type Restored struct{ Tell, Undo string }
