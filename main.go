package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	_ "github.com/egoist/mygo/locales/zh-Hans"
	"github.com/egoist/mygo/netproxy"
	"moon-workspace/internal/edition"
	"moon-workspace/internal/gemini"
	"moon-workspace/internal/outside"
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
	// raise 把窗口带到眼前
	raise = func(w *mygo.Window) {
		if w.IsMinimized() {
			w.Restore()
		}
		w.Show()
		mygo.App.Focus()
	}
	// reveal 在访达里打开一个文件夹
	reveal = mygo.Shell.OpenPath
	// permit 问系统让不让发通知，等到有答复
	permit = askSystem
	// notify 发系统通知
	notify = func(o mygo.NotificationOptions) error { return mygo.NewNotification(o).Show() }
)

func main() {
	// 别的 AI 启动的：只在标准输入输出上说话，没有窗口，也不写日志
	if len(os.Args) == 2 && os.Args[1] == outside.Arg {
		if err := outside.Serve(context.Background(), outside.Socket(where().Database), mygo.App.Name(), mygo.App.Version()); err != nil {
			log.Fatal(err)
		}
		return
	}
	keepLog()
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

	door := newDoor(here)
	mygo.Bind(door)
	mygo.App.OnQuit(door.close)

	url := "/"
	if !here.Production {
		url = "/?edition=test"
	}
	desk := &Desk{data: filepath.Dir(here.Database), saving: func() bool { return workbench.Saving(svc) }}
	mygo.Bind(desk)
	// 点 Dock 图标，或者点通知。要在 Run 以前登记
	mygo.App.OnActivate(func(visible bool) {
		if !visible {
			desk.show()
		}
	})
	mygo.App.OnBeforeQuit(desk.quitting)
	mygo.App.OnNotificationClick(func(string) {
		desk.show()
		Command.Broadcast("chat")
	})
	mygo.App.OnDidBecomeActive(func() {
		// 人已经来了，通知中心里不用再留着，还没发的也不用发了
		desk.notices.seen()
		if mygo.NotificationsSupported() {
			mygo.ClearNotifications()
		}
	})

	// 菜单和系统给的按钮也用中文
	mygo.App.SetLanguages("zh-Hans")
	mygo.App.WhenReady(func() {
		go door.listen()
		mygo.App.SetMenu(menu(desk, !here.Production))
		desk.win = open(mygo.WindowOptions{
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
		// 关窗只是收起来：页面还在，AI 接着答完。退出应用时才真的关
		desk.win.OnClose(func(e *mygo.CloseEvent) {
			if !e.Quitting {
				e.PreventDefault()
				desk.hide()
			}
		})
		desk.win.Page().OnRenderProcessGone(desk.revive)
		desk.win.OnLeaveFullScreen(func() {
			if desk.leaving {
				desk.leaving = false
				desk.win.Hide()
			}
		})
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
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
