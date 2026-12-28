package main

import (
	"context"
	"errors"
	"io"
	"log"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"moon-workspace/internal/edition"
	"moon-workspace/internal/outside"
)

// Question 是外面的 AI 问的一句，等页面回答。
type Question struct {
	ID string `json:"id"`
	// Tool 是 list 或 get，Args 是参数的 JSON
	Tool string `json:"tool"`
	Args string `json:"args"`
}

// Asked 在外面的 AI 问了一句时发出，页面用 Door.Answer 回答。
var Asked = mygo.NewEvent[Question]("asked")

// Door 让外面的 AI 经 MCP 看工作台，由页面回答。
type Door struct {
	path string
	mu   sync.Mutex
	// waiting 是还没答的
	waiting map[string]chan outside.Reply
	last    int
	open    io.Closer
	// shut 说明应用要退出了
	shut bool
}

func newDoor(e edition.Edition) *Door {
	return &Door{path: outside.Socket(e.Database), waiting: map[string]chan outside.Reply{}}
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

// pass 把问题交给页面，等它回答。应用刚打开、或者正在换数据时，页面还没在听，所以隔一秒再问一遍；
// 答两遍也只算第一遍。现在只有看的，问几遍都一样，以后能改了，页面要认编号，不能改两遍。
func (d *Door) pass(ctx context.Context, q outside.Ask) outside.Reply {
	got := make(chan outside.Reply, 1)
	d.mu.Lock()
	d.last++
	id := strconv.Itoa(d.last)
	d.waiting[id] = got
	d.mu.Unlock()
	defer func() {
		d.mu.Lock()
		delete(d.waiting, id)
		d.mu.Unlock()
	}()
	again := time.NewTicker(time.Second)
	defer again.Stop()
	for {
		_ = Asked.Broadcast(Question{ID: id, Tool: q.Tool, Args: q.Args})
		select {
		case r := <-got:
			return r
		case <-again.C:
		case <-ctx.Done():
			return outside.Reply{Body: "工作台没有回答，请用户看一眼它是不是正常开着"}
		}
	}
}

// Answer 由页面回答一个问题。
func (d *Door) Answer(id string, ok bool, body string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if got := d.waiting[id]; got != nil {
		delete(d.waiting, id)
		got <- outside.Reply{OK: ok, Body: body}
	}
}

// Command 是别的 AI 要启动的程序，后面带参数 mcp。
func (d *Door) Command() (string, error) { return os.Executable() }

// Copy 把一段字放进剪贴板。
func (d *Door) Copy(text string) { mygo.Clipboard.WriteText(text) }
