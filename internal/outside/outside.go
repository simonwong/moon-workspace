// Package outside 让别的 AI（Claude Code、agy、Codex）经 MCP 看工作台、改工作台。
//
// 它们各自启动一个本应用的进程（带参数 mcp，见 Serve），那个进程不碰数据库，
// 只把问题经本机的 socket 转给开着的应用（见 Listen）。能做什么、怎么答，都由 internal/assistant 定，和界面同一套规则。
package outside

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// Arg 是启动参数：带着它打开的，就是 MCP 服务，没有窗口。
const Arg = "mcp"

// maxAsk 是一个问题最长多少。看的只有几十个字，一次改几十处、写几篇说明的会长一些。
const maxAsk = 512 << 10

// wait 是等应用回答的时间。
const wait = 15 * time.Second

// Ask 是外面问的一句。
type Ask struct {
	// Tool 是哪个工具，见 assistant.Tools
	Tool string `json:"tool"`
	// Args 是参数，JSON
	Args string `json:"args"`
	// From 是哪个 AI 在问，每次启动各不相同；Name 是它报的名字
	From string `json:"from,omitempty"`
	Name string `json:"name,omitempty"`
}

// Reply 是应用的回答。
type Reply struct {
	OK bool `json:"ok"`
	// Body 是 JSON；没答成时是一句原因
	Body string `json:"body"`
}

// Socket 是 socket 的位置，和数据库放在一起，所以生产版和测试版各有各的。
func Socket(database string) string { return filepath.Join(filepath.Dir(database), "mcp.sock") }

// ErrTaken 表示已经有一个开着的应用在等着。
var ErrTaken = errors.New("已经有一个应用在等着")

// Listen 在 path 上等着，每个问题交给 answer。文件夹只有本人进得去，socket 也只有本人能连。
func Listen(path string, answer func(context.Context, Ask) Reply) (io.Closer, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	// 同时开着两个应用时，谁拿到锁谁等着。锁跟着进程走，崩溃了系统也会放开，
	// 所以拿到锁以后，留在那里的 socket 一定是没人要的，可以删
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lock.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			err = ErrTaken
		}
		return nil, err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		lock.Close()
		return nil, err
	}
	l, err := net.Listen("unix", path)
	if err != nil {
		lock.Close()
		return nil, err
	}
	o := &opened{l, lock}
	if err := os.Chmod(path, 0o600); err != nil {
		o.Close()
		return nil, err
	}
	go func() {
		for {
			c, err := l.Accept()
			if errors.Is(err, net.ErrClosed) {
				return
			}
			if err != nil {
				// 比如一时打开的文件太多，过一会儿就好
				time.Sleep(time.Second)
				continue
			}
			go serve(c, answer)
		}
	}()
	return o, nil
}

type opened struct {
	net.Listener
	lock *os.File
}

// Close 先删 socket 再放开锁，不会删到下一个应用的。
func (o *opened) Close() error {
	err := o.Listener.Close()
	return errors.Join(err, o.lock.Close())
}

func serve(c net.Conn, answer func(context.Context, Ask) Reply) {
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(wait))
	var q Ask
	if json.NewDecoder(io.LimitReader(c, maxAsk)).Decode(&q) != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), wait-time.Second)
	defer cancel()
	// 问的那头走了，就不用再等回答
	go func() {
		_, _ = io.Copy(io.Discard, c)
		cancel()
	}()
	_ = json.NewEncoder(c).Encode(answer(ctx, q))
}

// errClosed 表示应用没开着。
var errClosed = errors.New("没有打开")

// ask 问开着的应用一句。
func ask(ctx context.Context, path string, q Ask) (r Reply, err error) {
	b, err := json.Marshal(q)
	if err != nil {
		return r, err
	}
	if len(b) > maxAsk {
		return Reply{Body: "参数太长"}, nil
	}
	c, err := (&net.Dialer{}).DialContext(ctx, "unix", path)
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ECONNREFUSED) {
		return r, errClosed
	}
	if err != nil {
		return r, err
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(wait))
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	if _, err := c.Write(b); err != nil {
		return r, err
	}
	err = json.NewDecoder(c).Decode(&r)
	return r, err
}
