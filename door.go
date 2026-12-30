package main

import (
	"context"
	"errors"
	"io"
	"log"
	"runtime/debug"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"moon-workspace/internal/assistant"
	"moon-workspace/internal/edition"
	"moon-workspace/internal/outside"
	"moon-workspace/internal/session"
)

// Door 让外面的 AI 经 MCP 看工作台、改工作台。
type Door struct {
	path string
	// look 答一句。ok 为 false 是还没打开，或者正在换数据，过会儿再问
	look func(context.Context, outside.Ask) (r outside.Reply, ok bool)
	mu   sync.Mutex
	open io.Closer
	// shut 说明应用要退出了
	shut bool
}

func newDoor(e edition.Edition, look func(context.Context, outside.Ask) (outside.Reply, bool)) *Door {
	return &Door{path: outside.Socket(e.Database), look: look}
}

// look 在主线上答一句。要改的直接改，存进磁盘了才说改好。
func look(root *session.Root) func(context.Context, outside.Ask) (outside.Reply, bool) {
	return func(ctx context.Context, q outside.Ask) (r outside.Reply, ok bool) {
		var kept chan error
		mygo.RunOnMain(func() {
			now := root.Session.Peek()
			// 排队的时候那头可能已经走了，就别再改
			if now == nil || root.Still.Peek() || ctx.Err() != nil {
				return
			}
			// 做不成不能连累整个应用。原因写进日志，不告诉外面：里面可能有这台 Mac 上的位置
			defer func() {
				if e := recover(); e != nil {
					log.Printf("MCP 出错：%v\n%s", e, debug.Stack())
					ok, r = true, outside.Reply{Body: "工作台出错了，这次没有做成"}
				}
			}()
			var body string
			var err error
			if body, ok, err = now.Outside(assistant.Caller{ID: q.From, Name: q.Name}, q.Tool, q.Args); err != nil {
				r = outside.Reply{Body: err.Error()}
				return
			}
			r = outside.Reply{OK: true, Body: body}
			if q.Tool == "change" {
				kept = make(chan error, 1)
				now.Kept(func(err error) { kept <- err })
			}
		})
		if kept == nil {
			return r, ok
		}
		select {
		case err := <-kept:
			if err != nil {
				r = outside.Reply{Body: err.Error()}
			}
		case <-ctx.Done():
			r = outside.Reply{Body: "改了，但还不知道存上没有。不要再改一遍，请用户看一眼应用"}
		}
		return r, ok
	}
}

// listen 开始等外面来问。开不成只是外面看不了，别的照常。
// 已经有另一个应用在等着，就过几秒再试：它退出以后由这个接着答。
func (d *Door) listen() {
	for told := false; ; time.Sleep(5 * time.Second) {
		l, err := outside.Listen(d.path, d.pass)
		if err != nil && !told {
			told = true
			log.Printf("MCP 没有开成：%v", err)
		}
		if err != nil && !errors.Is(err, outside.ErrTaken) {
			return
		}
		d.mu.Lock()
		shut := d.shut
		if err == nil && !shut {
			d.open = l
		}
		d.mu.Unlock()
		if err == nil && shut {
			_ = l.Close()
		}
		if err == nil || shut {
			return
		}
	}
}

func (d *Door) close() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.shut = true
	if d.open != nil {
		_ = d.open.Close()
	}
}

// pass 回答一个问题。应用刚打开、或者正在换数据时，隔一秒再看。
func (d *Door) pass(ctx context.Context, q outside.Ask) outside.Reply {
	again := time.NewTicker(time.Second)
	defer again.Stop()
	for ctx.Err() == nil {
		if r, ok := d.look(ctx, q); ok {
			return r
		}
		select {
		case <-again.C:
		case <-ctx.Done():
		}
	}
	return outside.Reply{Body: "工作台没有回答，请用户看一眼它是不是正常开着"}
}
