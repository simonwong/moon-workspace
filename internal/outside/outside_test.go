package outside

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// socket 的路径最长 104 个字节，t.TempDir 带着测试名，太长
func short(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "moon")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return Socket(filepath.Join(dir, "workbench.db"))
}

func client(t *testing.T, path string) *mcp.ClientSession {
	t.Helper()
	here, there := mcp.NewInMemoryTransports()
	if _, err := Server(path, "工作台", "1").Connect(t.Context(), there, nil); err != nil {
		t.Fatal(err)
	}
	c, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(t.Context(), here, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func call(t *testing.T, c *mcp.ClientSession, tool string, args map[string]any) (string, bool) {
	t.Helper()
	r, err := c.CallTool(t.Context(), &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	return r.Content[0].(*mcp.TextContent).Text, r.IsError
}

// 哪个会改东西，要说清楚：那头的 AI 靠它决定要不要先问人
func TestToolsSayWhetherTheyWrite(t *testing.T) {
	got, err := client(t, short(t)).ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, x := range got.Tools {
		names = append(names, x.Name)
		if x.Annotations == nil || x.Annotations.ReadOnlyHint != (x.Name != "change") {
			t.Errorf("%s 会不会改东西，标错了", x.Name)
		}
	}
	if strings.Join(names, " ") != "change get list" {
		t.Fatalf("工具是 %v", names)
	}
}

func TestAsksTheOpenApp(t *testing.T) {
	path := short(t)
	c := client(t, path)
	if text, bad := call(t, c, "list", map[string]any{"type": "task"}); !bad || !strings.Contains(text, "没有打开") {
		t.Fatalf("应用没开时答的是 %q", text)
	}
	who := map[string]bool{}
	l, err := Listen(path, func(_ context.Context, q Ask) Reply {
		if who[q.From] = true; q.From == "" || q.Name != "test" {
			t.Errorf("没说是谁在问：%+v", q)
		}
		return Reply{OK: q.Tool == "list", Body: q.Tool + q.Args}
	})
	if err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Errorf("别人也能连：%v", info.Mode())
	}
	if text, bad := call(t, c, "list", map[string]any{"type": "task"}); bad || text != `list{"type":"task"}` {
		t.Fatalf("答的是 %q", text)
	}
	if text, bad := call(t, c, "get", map[string]any{"ids": []string{"x1"}}); !bad || text != `get{"ids":["x1"]}` {
		t.Fatalf("答的是 %q", text)
	}
	if len(who) != 1 {
		t.Errorf("同一个 AI 认成了 %d 个", len(who))
	}
	if _, err := Listen(path, nil); err == nil {
		t.Fatal("抢了开着的那个")
	}
	// 关了再开，还是同一个客户端
	l.Close()
	if text, bad := call(t, c, "list", map[string]any{"type": "task"}); !bad || !strings.Contains(text, "没有打开") {
		t.Fatalf("关了以后答的是 %q", text)
	}
}

// 崩溃的应用留下 socket，但锁已经由系统放开
func TestLeftoverSocket(t *testing.T) {
	path := short(t)
	dead, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	dead.(*net.UnixListener).SetUnlinkOnClose(false)
	dead.Close()
	c := client(t, path)
	if text, _ := call(t, c, "list", nil); !strings.Contains(text, "没有打开") {
		t.Fatalf("应用崩溃以后答的是 %q", text)
	}
	l, err := Listen(path, func(context.Context, Ask) Reply { return Reply{OK: true, Body: "在"} })
	if err != nil {
		t.Fatal(err)
	}
	if text, _ := call(t, c, "list", nil); text != "在" {
		t.Fatalf("答的是 %q", text)
	}
	l.Close()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("正常退出还留着 socket")
	}
}

// 几个应用抢着开，只能有一个在等；没抢到的退出时，不能带走别人的 socket
func TestOnlyOneListens(t *testing.T) {
	path := short(t)
	got := make(chan io.Closer, 8)
	for range cap(got) {
		go func() {
			l, err := Listen(path, func(context.Context, Ask) Reply { return Reply{OK: true, Body: "在"} })
			if err != nil && !errors.Is(err, ErrTaken) {
				t.Error(err)
			}
			got <- l
		}()
	}
	var open []io.Closer
	for range cap(got) {
		if l := <-got; l != nil {
			open = append(open, l)
		}
	}
	if len(open) != 1 {
		t.Fatalf("有 %d 个在等", len(open))
	}
	if text, _ := call(t, client(t, path), "list", nil); text != "在" {
		t.Fatalf("答的是 %q", text)
	}
	open[0].Close()
	next, err := Listen(path, nil)
	if err != nil {
		t.Fatalf("前一个退出以后接不上：%v", err)
	}
	next.Close()
}

func TestStopsWhenTheAskerLeaves(t *testing.T) {
	path := short(t)
	asked, left := make(chan bool), make(chan bool)
	l, err := Listen(path, func(ctx context.Context, _ Ask) Reply {
		close(asked)
		<-ctx.Done()
		close(left)
		return Reply{}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	ctx, cancel := context.WithCancel(t.Context())
	go func() { <-asked; cancel() }()
	if _, err := ask(ctx, path, Ask{Tool: "list"}); err == nil {
		t.Fatal("不等了，却说答成了")
	}
	select {
	case <-left:
	case <-time.After(3 * time.Second):
		t.Fatal("问的走了，还在等页面")
	}
}

func TestTooLong(t *testing.T) {
	path := short(t)
	l, err := Listen(path, func(context.Context, Ask) Reply { return Reply{OK: true} })
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if text, bad := call(t, client(t, path), "list", map[string]any{"query": strings.Repeat("字", maxAsk)}); !bad || text != "参数太长" {
		t.Fatalf("答的是 %q", text)
	}
}
