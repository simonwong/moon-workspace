package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo"
)

// ask 换掉系统的询问和通知：answers 里放答复，sent 里收到真发出去的标题。
func ask(t *testing.T) (answers chan bool, sent chan string) {
	t.Helper()
	oldPermit, oldNotify := permit, notify
	t.Cleanup(func() { permit, notify = oldPermit, oldNotify })
	answers, sent = make(chan bool), make(chan string, 8)
	permit = func() bool { return <-answers }
	notify = func(o mygo.NotificationOptions) error { sent <- o.Title; return nil }
	return answers, sent
}

func quiet(t *testing.T, sent chan string) {
	t.Helper()
	select {
	case got := <-sent:
		t.Fatalf("不该发出 %q", got)
	case <-time.After(50 * time.Millisecond):
	}
}

func TestNoticeWaitsForAnswer(t *testing.T) {
	answers, sent := ask(t)
	var n notices
	n.tell("答完了", "")
	quiet(t, sent)
	answers <- true
	if got := <-sent; got != "答完了" {
		t.Fatalf("发出的是 %q", got)
	}
}

func TestNoticeRefused(t *testing.T) {
	answers, sent := ask(t)
	var n notices
	n.tell("答完了", "")
	answers <- false
	quiet(t, sent)
}

func TestNoticeOnlyLatest(t *testing.T) {
	answers, sent := ask(t)
	var n notices
	n.tell("旧的", "")
	n.tell("新的", "")
	answers <- true
	answers <- true
	if got := <-sent; got != "新的" {
		t.Fatalf("发出的是 %q", got)
	}
	quiet(t, sent)
}

// 番茄钟到点和 AI 的回答各发各的，点开去的地方也不同
func TestNoticeKinds(t *testing.T) {
	answers, sent := ask(t)
	var n notices
	n.rang("到点了", "")
	n.tell("答完了", "")
	answers <- true
	answers <- true
	if got := map[string]bool{<-sent: true, <-sent: true}; !got["到点了"] || !got["答完了"] {
		t.Fatalf("发出的是 %v", got)
	}
	if clicked(pomoID) != "rang" || clicked(talkID) != "chat" {
		t.Error("点开去错了地方")
	}
}

func TestNoticeSeen(t *testing.T) {
	answers, sent := ask(t)
	var n notices
	n.tell("答完了", "")
	n.seen()
	answers <- true
	quiet(t, sent)
}
