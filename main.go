package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/netproxy"
	"moon-workspace/internal/edition"
	"moon-workspace/internal/gemini"
	"moon-workspace/internal/workbench"
	"moon-workspace/modules/cloudkey"
)

// 试东西时换成假的，见 e2e.go
var (
	google = gemini.Google
	keys   = func(e edition.Edition) gemini.Keys {
		return &gemini.Synced{Cloud: cloudKeychain{e.Service}, Local: keychain{}}
	}
	open = mygo.NewWindow
)

func main() {
	here := where()
	svc := workbench.NewService(here.Database)
	workbench.MoveFrom(svc, here.Old)
	workbench.Connect(svc, cloud(here))
	mygo.Bind(svc)
	mygo.App.OnQuit(func() { workbench.Shut(svc) })

	ai := gemini.New(google, keys(here), transport())
	mygo.Bind(ai)
	// 要在开窗口之前登记，网页才能请求 ai://
	if err := mygo.Protocol.Handle("ai", gemini.Relay(ai)); err != nil {
		log.Fatal(err)
	}

	url := "/"
	if !here.Production {
		url = "/?edition=test"
	}
	mygo.App.WhenReady(func() {
		mygo.App.SetMenu(menu())
		open(mygo.WindowOptions{
			Title:           "Moon Workspace",
			Width:           1280,
			Height:          860,
			MinWidth:        720,
			MinHeight:       520,
			BackgroundColor: "light-dark(#FAFAFB, #17181B)",
			StateKey:        "main",
			TitleBarStyle:   mygo.TitleBarHiddenInset,
			TitleBarHeight:  56, // 与 .bar 同高，红绿灯才居中
			URL:             url,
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

// where 定下这个版本的数据、iCloud 和密钥放在哪，见 internal/edition。
func where() edition.Edition {
	data, err := mygo.App.Path(mygo.PathAppData)
	if err != nil {
		log.Fatal(err)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		log.Fatal(err)
	}
	// mygo generate 只是跑一遍看绑定了什么，不该碰真的数据
	real := production && os.Getenv("MYGO_GENERATE") == ""
	e, err := edition.Of(real, edition.Machine{Dev: mygo.IsDev(), AppData: data, Home: home, Getenv: os.Getenv})
	if err != nil {
		log.Fatal(err)
	}
	return e
}

// Synced 在后台和 iCloud 对过以后发出。
var Synced = mygo.NewEvent[workbench.Sync]("synced")

// cloud 是 iCloud 云盘里的 Moon Workspace 文件夹。测试版默认不同步；WORKBENCH_DEVICE 让它假装是另一台 Mac。
func cloud(e edition.Edition) workbench.Cloud {
	c := workbench.Cloud{Root: e.CloudRoot, Folder: e.CloudFolder, Wait: 3 * time.Second, Notify: func(s workbench.Sync) { _ = Synced.Broadcast(s) }}
	c.Device, c.Name = device()
	if d := os.Getenv("WORKBENCH_DEVICE"); d != "" && !e.Production {
		c.Device, c.Name = d, d
	}
	if c.Device == "" {
		c.Root = ""
	}
	return c
}

var hardware = regexp.MustCompile(`"IOPlatformUUID" = "([^"]+)"`)

// device 认出这台 Mac：编号由硬件编号算出来，重装也不变，也看不出原来的编号；名字是“共享”里的电脑名称。
func device() (id, name string) {
	out, _ := exec.Command("/usr/sbin/ioreg", "-rd1", "-c", "IOPlatformExpertDevice").Output()
	if m := hardware.FindSubmatch(out); m != nil {
		h := sha256.Sum256(append([]byte("app.moonunder.workspace/"), m[1]...))
		id = hex.EncodeToString(h[:8])
	}
	got, _ := exec.Command("/usr/sbin/scutil", "--get", "ComputerName").Output()
	if name = strings.TrimSpace(string(got)); name == "" {
		name = "另一台 Mac"
	}
	return id, name
}

// transport 跟系统的代理设置走，和浏览器一样。
func transport() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.Proxy = netproxy.Proxy
	t.ResponseHeaderTimeout = 2 * time.Minute
	return t
}

// cloudKeychain 把密钥存进 iCloud 钥匙串。要带描述文件打包才有权限，见 scripts/profile.sh。
type cloudKeychain struct{ service string }

var openCloud = sync.OnceValues(cloudkey.NewKeychain)

func (cloudKeychain) do(f func(cloudkey.Keychain) error) error {
	k, err := openCloud()
	if err == nil {
		err = f(k)
	}
	switch {
	case errors.Is(err, cloudkey.ErrNotFound):
		return gemini.ErrNoKey
	case errors.Is(err, cloudkey.ErrNotAllowed), errors.Is(err, errors.ErrUnsupported):
		return gemini.ErrNoCloud
	}
	return err
}
func (c cloudKeychain) Get() (key string, err error) {
	err = c.do(func(k cloudkey.Keychain) (err error) { key, err = k.Get(c.service, geminiKey); return })
	return key, err
}
func (c cloudKeychain) Set(key string) error {
	return c.do(func(k cloudkey.Keychain) error { return k.Set(c.service, geminiKey, key) })
}
func (c cloudKeychain) Delete() error {
	return c.do(func(k cloudkey.Keychain) error { return k.Delete(c.service, geminiKey) })
}

// keychain 把密钥存进这台 Mac 的钥匙串，不同步。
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
