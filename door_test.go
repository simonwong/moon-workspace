package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"moon-workspace/internal/edition"
	"moon-workspace/internal/outside"
)

func testDoor(t *testing.T, dir string, look func(context.Context, outside.Ask) (outside.Reply, bool)) *Door {
	t.Helper()
	return newDoor(edition.Edition{Database: filepath.Join(dir, "workbench.db")}, look)
}

// 刚打开、还没读到数据时来问，等到读到了再答；问的人不等了就说一声
func TestDoorWaitsForTheWorkbench(t *testing.T) {
	asked := 0
	d := testDoor(t, t.TempDir(), func(_ context.Context, q outside.Ask) (outside.Reply, bool) {
		asked++
		return outside.Reply{OK: true, Body: q.Tool}, asked > 1
	})
	if r := d.pass(t.Context(), outside.Ask{Tool: "list"}); !r.OK || r.Body != "list" || asked != 2 {
		t.Fatal(r, asked)
	}

	d.look = func(context.Context, outside.Ask) (outside.Reply, bool) { return outside.Reply{}, false }
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if r := d.pass(ctx, outside.Ask{}); r.OK || r.Body == "" {
		t.Fatalf("工作台没答，却得到 %+v", r)
	}
}

// 开着两个，先开的退出以后，后开的接着答
func TestDoorTakesOver(t *testing.T) {
	// socket 的路径不能太长，用不了 t.TempDir
	dir, err := os.MkdirTemp("", "moon")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	a, b := testDoor(t, dir, nil), testDoor(t, dir, nil)
	a.listen()
	done := make(chan bool)
	go func() { b.listen(); close(done) }()
	time.Sleep(100 * time.Millisecond)
	a.close()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("没有接上")
	}
	if _, err := os.Stat(b.path); err != nil {
		t.Fatal(err)
	}
	b.close()
	if _, err := os.Stat(b.path); !os.IsNotExist(err) {
		t.Fatal("退出以后还留着 socket")
	}
}
