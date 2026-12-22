package main

import (
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/netproxy"
	"my-workspace/internal/gemini"
	"my-workspace/internal/workbench"
)

// 试东西时换成假的，见 e2e.go
var (
	google             = gemini.Google
	keys   gemini.Keys = keychain{}
)

func main() {
	svc := workbench.NewService(database())
	mygo.Bind(svc)
	mygo.App.OnQuit(func() { workbench.Shut(svc) })

	ai := gemini.New(google, keys, transport())
	mygo.Bind(ai)
	// 要在开窗口之前登记，网页才能请求 ai://
	if err := mygo.Protocol.Handle("ai", gemini.Relay(ai)); err != nil {
		log.Fatal(err)
	}

	mygo.App.WhenReady(func() {
		mygo.App.SetMenu(menu())
		mygo.NewWindow(mygo.WindowOptions{
			Title:           "工作台",
			Width:           1280,
			Height:          860,
			MinWidth:        720,
			MinHeight:       520,
			BackgroundColor: "light-dark(#FAFAFB, #17181B)",
			StateKey:        "main",
			TitleBarStyle:   mygo.TitleBarHiddenInset,
			TitleBarHeight:  56, // 与 .bar 同高，红绿灯才居中
			URL:             "/",
		})
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// Command 是从菜单栏选的命令，前端照着打开对话或换页。
var Command = mygo.NewEvent[string]("command")

// menu 是菜单栏。界面上的命令这里都有一份，快捷键也从这里看得到。
func menu() *mygo.Menu {
	item := func(label, key, name string) *mygo.MenuItem {
		return &mygo.MenuItem{Label: label, Accelerator: key, Click: func(*mygo.MenuItem, *mygo.Window) {
			Command.Broadcast(name)
		}}
	}
	return mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu, Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleAbout},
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
		{Role: mygo.RoleEditMenu},
		{Role: mygo.RoleViewMenu},
		{Label: "前往", Submenu: []*mygo.MenuItem{
			item("首页", "", "home"),
			item("全部项目", "", "all"),
			item("已结束", "", "ended"),
			item("管理空间", "", "spaces"),
			mygo.Separator(),
			item("搜索", "CmdOrCtrl+F", "search"),
		}},
		{Role: mygo.RoleWindowMenu},
	})
}

// database 是数据库的位置。开发版和正式版用同一个文件；试东西时用 WORKBENCH_DB 换一个。
func database() string {
	if p := os.Getenv("WORKBENCH_DB"); p != "" {
		return p
	}
	dir, err := mygo.App.Path(mygo.PathAppData)
	if err != nil {
		log.Fatal(err)
	}
	return filepath.Join(dir, "my-workspace", "workbench.db")
}

// transport 跟系统的代理设置走，和浏览器一样。
func transport() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.Proxy = netproxy.Proxy
	t.ResponseHeaderTimeout = 2 * time.Minute
	return t
}

// keychain 把密钥存进系统的钥匙串。
type keychain struct{}

const geminiKey = "gemini-api-key"

func (keychain) Get() (string, error) {
	b, err := mygo.Secrets.Get(geminiKey)
	if errors.Is(err, mygo.ErrSecretNotFound) {
		return "", gemini.ErrNoKey
	}
	return string(b), err
}
func (keychain) Set(key string) error { return mygo.Secrets.Set(geminiKey, []byte(key)) }
func (keychain) Delete() error        { return mygo.Secrets.Delete(geminiKey) }
