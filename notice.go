package main

import (
	"log"
	"sync"
	"sync/atomic"

	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
)

// notices 管系统通知。不允许的时候，系统把通知丢掉却不报错，所以每次发之前自己先问。
type notices struct {
	// asking 让询问一个一个来：上一个还没答复时再问，系统会直接说不允许
	asking sync.Mutex
	// talk 是 AI 的，ring 是番茄钟的：编号不同，互不顶掉，点开去的地方也不同
	// 各记着最新一条的序号，旧的就不用再发了
	talk, ring atomic.Int64
}

const (
	talkID = "talk"
	pomoID = "pomo"
)

// allowed 问系统让不让发，等到有答复才返回。只有第一次会弹出询问，以后马上就有结果。
func (n *notices) allowed() bool {
	n.asking.Lock()
	defer n.asking.Unlock()
	return permit()
}

func (n *notices) tell(title, body string) { n.send(&n.talk, talkID, title, body) }
func (n *notices) rang(title, body string) { n.send(&n.ring, pomoID, title, body) }

// send 等到允许了再发。等的时候又有了新的，或者人已经回来了，这条就不发了。
func (n *notices) send(of *atomic.Int64, id, title, body string) {
	mine := of.Add(1)
	go func() {
		if !n.allowed() {
			log.Print("通知没有发出：系统没有允许")
			return
		}
		if of.Load() != mine {
			return
		}
		if err := notify(mygo.NotificationOptions{ID: id, Title: title, Body: body}); err != nil {
			log.Printf("通知没有发出：%v", err)
		}
	}()
}

// seen 在人回来以后调用，还在等的那条不再发。
func (n *notices) seen() {
	n.talk.Add(1)
	n.ring.Add(1)
}

// askSystem 向 macOS 要发通知的权限。框架只在发通知时顺带问，也不告诉我们答复是什么。
func askSystem() bool {
	if !mygo.NotificationsSupported() {
		return false
	}
	const badge, sound, alert = 1 << 0, 1 << 1, 1 << 2
	answer := make(chan bool, 1)
	block := objc.NewBlock(func(_ objc.Block, granted bool, _ objc.ID) { answer <- granted })
	defer block.Release()
	center := objc.ID(objc.GetClass("UNUserNotificationCenter")).Send(objc.RegisterName("currentNotificationCenter"))
	center.Send(objc.RegisterName("requestAuthorizationWithOptions:completionHandler:"), uint(badge|sound|alert), block)
	return <-answer
}
