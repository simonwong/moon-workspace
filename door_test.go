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

func testDoor(t *testing.T, dir string) *Door {
	t.Helper()
	return newDoor(edition.Edition{Database: filepath.Join(dir, "workbench.db")})
}

func TestDoorAnswersOnce(t *testing.T) {
	d := testDoor(t, t.TempDir())
	got := make(chan outside.Reply)
	go func() { got <- d.pass(t.Context(), outside.Ask{Tool: "list"}) }()
	for start := time.Now(); ; time.Sleep(time.Millisecond) {
		d.mu.Lock()
		n := len(d.waiting)
		d.mu.Unlock()
		if n == 1 {
			break
		}
		if time.Since(start) > 3*time.Second {
			t.Fatal("没有在等")
		}
	}
	d.Answer("99", true, "别的")
	d.Answer("1", true, "第一遍")
	d.Answer("1", true, "第二遍")
	if r := <-got; r.Body != "第一遍" {
		t.Fatal(r)
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if r := d.pass(ctx, outside.Ask{}); r.OK || r.Body == "" {
		t.Fatalf("页面没答，却得到 %+v", r)
	}
	if len(d.waiting) > 0 {
		t.Fatal("不等了还留着")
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
	a, b := testDoor(t, dir), testDoor(t, dir)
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
