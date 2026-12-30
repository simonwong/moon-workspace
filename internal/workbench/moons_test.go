package workbench

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"moon-workspace/internal/pomo"
)

func (m *mac) moon(ids ...string) {
	m.t.Helper()
	var more []pomo.Done
	for _, id := range ids {
		more = append(more, pomo.Done{ID: id, At: time.Date(2026, 12, 29, 9, 0, 0, 0, time.Local)})
	}
	run, _, _ := m.Pomo()
	if err := m.KeepPomo(run, more); err != nil {
		m.t.Fatal(err)
	}
}

func (m *mac) moonsAre(ids string) {
	m.t.Helper()
	_, all, err := m.Pomo()
	var got []string
	for _, d := range all {
		got = append(got, d.ID)
	}
	if err != nil || strings.Join(got, " ") != ids {
		m.t.Fatalf("%s：小月亮是 %v，该是 %s（%v）", m.cloud.Device, got, ids, err)
	}
}

// TestMoonsMeet：两台 Mac 各做各的，合起来一枚不少，自己的次序不动；正在走的只属于这台。
func TestMoonsMeet(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	a, b := newMac(t, root, "A"), newMac(t, root, "B")
	a.load()
	b.load()
	a.moon("a1", "a2")
	b.moon("b1")
	run := pomo.Running{State: pomo.Focus, Began: time.Now(), Ends: time.Now().Add(time.Hour)}
	if err := a.KeepPomo(run, nil); err != nil {
		t.Fatal(err)
	}
	a.Sync("")
	b.Sync("")
	b.moonsAre("b1 a1 a2")
	a.Sync("")
	a.moonsAre("a1 a2 b1")
	a.moon("a3")
	a.Sync("")
	b.Sync("")
	b.moonsAre("b1 a1 a2 a3")
	if got, _, _ := b.Pomo(); got.State != pomo.Idle {
		t.Error("另一台正在走的跑到这台来了")
	}
	if got, _, _ := a.Pomo(); got.State != pomo.Focus {
		t.Error("自己正在走的没了")
	}
	// 另一台的文件坏了，不耽误自己
	if err := os.WriteFile(filepath.Join(a.cloud.skies(), "A.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	b.Sync("")
	b.moonsAre("b1 a1 a2 a3")
	a.Sync("")
	a.moonsAre("a1 a2 b1 a3")
}

// TestMoonsStay：换上 iCloud 里另一台的数据、恢复备份，小月亮都还在。
func TestMoonsStay(t *testing.T) {
	t.Parallel()
	a, b := pair(t)
	a.moon("a1")
	b.moon("b1")
	b.expect("theirs", "ok", "")
	b.moonsAre("b1")
	all, err := b.Backups()
	if err != nil || len(all) == 0 {
		t.Fatal("没有备份可恢复", err)
	}
	if _, err := b.Restore(all[0].Name); err != nil {
		t.Fatal(err)
	}
	b.moonsAre("b1")
	a.Sync("")
	b.Sync("")
	b.moonsAre("b1 a1")
	a.moonsAre("a1 b1")
}

// TestMoonsStayHome：关掉同步就不往 iCloud 写。
func TestMoonsStayHome(t *testing.T) {
	t.Parallel()
	a := newMac(t, t.TempDir(), "A")
	a.load()
	if _, err := a.SetSync(false); err != nil {
		t.Fatal(err)
	}
	a.moon("a1")
	a.Sync("")
	if _, err := os.Stat(a.cloud.skies()); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("关着还写了")
	}
	a.moonsAre("a1")
}
