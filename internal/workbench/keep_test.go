package workbench

import (
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// 没留的那份只剩备份里有：之后来回自动换多少次，都不能把它挤掉
func TestLoserStaysInBackups(t *testing.T) {
	t.Parallel()
	a, b := pair(t)
	b.expect("theirs", "ok", "")
	b.load()
	a.expect("", "ok", "")
	for i := range 15 {
		a.write("x1", fmt.Sprint(100+i))
		a.expect("", "ok", "")
		b.expect("", "newer", "Mac A")
		b.expect("newer", "ok", "")
	}
	if !inBackups(t, b.Service, "2") {
		t.Fatal("没留的那份被挤掉了")
	}
	found, _ := b.named(passed)
	if len(found) != passed.n {
		t.Fatalf("自动换上的留了 %d 份", len(found))
	}
}

// 挨个试备份，或者钟往回走过，恢复前的那份都要在
func TestRestoreAlwaysKeepsCurrent(t *testing.T) {
	t.Parallel()
	s, _ := newService(t)
	day := time.Date(2026, 12, 1, 9, 0, 0, 0, time.Local)
	s.now = func() time.Time { return day }
	rev := mustSave(t, s, 0, []Row{{"tasks", "x1", "1"}}, nil)
	mustSave(t, s, rev, []Row{{"tasks", "x1", "2"}}, nil)
	first, err := s.Restore("2026-12-01.json")
	if err != nil {
		t.Fatal(err)
	}
	for range 14 {
		day = day.Add(time.Minute)
		if _, err := s.Restore(first); err != nil {
			t.Fatal(err)
		}
	}
	if !inBackups(t, s, "2") {
		t.Fatal("试到后来，最初的没了")
	}
	got, _ := s.Load()
	mustSave(t, s, got.Rev, []Row{{"tasks", "x1", "3"}}, nil)
	day = day.Add(-15 * time.Hour)
	kept, err := s.Restore(first)
	if err != nil {
		t.Fatal(err)
	}
	if p, err := readPaper(filepath.Join(s.backups(), kept)); err != nil || p.Rows[0].Body != "3" {
		t.Fatalf("钟往回走，刚留的那份没了：%v", err)
	}
	// 过了 30 天，多出来的才收拾
	day = day.AddDate(0, 0, 40)
	if _, err := s.Restore(kept); err != nil {
		t.Fatal(err)
	}
	if found, _ := s.named(before); len(found) != before.n {
		t.Fatalf("还有 %d 份", len(found))
	}
}

// 恢复到一半写不下去：坏库还在原处，腾出地方以后能再来，不会打开一份别的数据
func TestFailedRescueCanBeRetried(t *testing.T) {
	t.Parallel()
	s, path := newService(t)
	seasoned(t, s)
	ruins["不是数据库"](t, path)
	MoveFrom(s, filepath.Join(t.TempDir(), "没有这个.db"))
	all, _ := s.Rescue()
	// 新库的位置被占着，写不出来
	os.MkdirAll(filepath.Join(path+".new", "占着"), 0o700)
	if _, err := s.Restore(all[0].Name); err == nil {
		t.Fatal("应该恢复不了")
	}
	if _, err := s.Load(); !broken(err) {
		t.Fatalf("应该还是说坏了：%v", err)
	}
	os.RemoveAll(path + ".new")
	if _, err := s.Restore(all[0].Name); err != nil {
		t.Fatal(err)
	}
	if got := bodies(t, s); len(got) != 200 {
		t.Fatalf("%d", len(got))
	}
}

// 用过，可是库没了：说清楚，给备份，不当成第一次打开
func TestMissingDatabaseIsNotAFreshStart(t *testing.T) {
	t.Parallel()
	s, path := newService(t)
	seasoned(t, s)
	os.Remove(path)
	if _, err := s.Load(); !errors.Is(err, errMissing) {
		t.Fatalf("%v", err)
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("不该建一个空的")
	}
	all, err := s.Rescue()
	if err != nil || len(all) != 2 {
		t.Fatalf("%v %v", all, err)
	}
	if _, err := s.Restore(all[0].Name); err != nil {
		t.Fatal(err)
	}
	if got := bodies(t, s); len(got) != 200 {
		t.Fatalf("%d", len(got))
	}
}

// 关着同步、选了模型的，库坏了恢复以后还是那样
func TestRescueKeepsOwnSettings(t *testing.T) {
	t.Parallel()
	for name, ruin := range ruins {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			m := newMac(t, root, "A")
			day := time.Date(2026, 12, 1, 9, 0, 0, 0, time.Local)
			m.now = func() time.Time { return day }
			var put []Row
			for i := range 300 {
				put = append(put, Row{"tasks", fmt.Sprint("x", i), fmt.Sprintf(`"%s"`, strings.Repeat("字", 60))})
			}
			m.rev = mustSave(t, m.Service, 0, put, nil)
			if _, err := m.SetSync(false); err != nil {
				t.Fatal(err)
			}
			m.SetModel("gemini-x")
			day = day.AddDate(0, 0, 1)
			m.write("x1", "2")
			Shut(m.Service)
			m.shut = false
			ruin(t, m.path)
			all, _ := m.Rescue()
			if _, err := m.Restore(all[0].Name); err != nil {
				t.Fatal(err)
			}
			m.expect("", "off", "")
			if found, _ := os.ReadDir(root); len(found) > 0 {
				t.Fatal("关着同步，却往 iCloud 写了")
			}
		})
	}
}

// 新 Mac 上 iCloud 没下完：先说清楚。就算先用自带的开始了，下完也直接换上，不说两边都改过
func TestNewMacWaitsForCloud(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	a := newMac(t, root, "A")
	a.load()
	a.write("x1", "1")
	a.expect("", "ok", "")
	whole, _ := os.ReadFile(a.cloud.own())
	os.WriteFile(a.cloud.own(), whole[:len(whole)/2], 0o600)

	b := newMac(t, root, "B")
	got, err := b.Load()
	if err != nil || got.Rev != 0 || !strings.Contains(got.Waiting, "不完整") {
		t.Fatalf("%+v %v", got, err)
	}
	b.write("seed", "0")
	if err := b.Seeded(b.rev); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(a.cloud.own(), whole, 0o600)
	b.expect("", "newer", "Mac A")
	b.expect("newer", "ok", "")
	want(t, b.load(), "x1=1")
	a.expect("", "ok", "")

	// 自带的改过一处，就是自己的数据了，要问
	c := newMac(t, root, "C")
	os.WriteFile(a.cloud.own(), whole[:len(whole)/2], 0o600)
	os.Remove(b.cloud.own())
	c.Load()
	c.write("seed", "0")
	c.Seeded(c.rev)
	c.write("seed", "1")
	os.WriteFile(a.cloud.own(), whole, 0o600)
	c.expect("", "split", "Mac A")
}

// 自带的内容没人改过，不往 iCloud 里写
func TestSeedStaysHome(t *testing.T) {
	t.Parallel()
	a := newMac(t, t.TempDir(), "A")
	a.load()
	a.write("seed", "0")
	a.Seeded(a.rev)
	a.expect("", "ok", "")
	if _, err := os.Stat(a.cloud.own()); err == nil {
		t.Fatal("写出去了")
	}
	a.write("x1", "1")
	a.expect("", "ok", "")
	if _, err := os.Stat(a.cloud.own()); err != nil {
		t.Fatal(err)
	}
}

// 读不出的那台可以不再等；它的文件留在旁边。一直没同步成的时间，重开以后接着算
func TestForgetsAMacThatLeftATornFile(t *testing.T) {
	t.Parallel()
	a, b := pair(t)
	good, _ := os.ReadFile(a.cloud.own())
	os.WriteFile(a.cloud.own(), good[:len(good)/2], 0o600)
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	b.now = func() time.Time { return now }
	first := b.Sync("")
	if first.State != "failed" || first.Bad != "A" || first.Since == "" {
		t.Fatalf("%+v", first)
	}
	Shut(b.Service)
	b.shut = false
	now = now.Add(2 * time.Hour)
	if again := b.Sync(""); again.Since != first.Since {
		t.Fatalf("%+v", again)
	}
	got, err := b.Forget("A")
	if err != nil || got.State != "ok" || got.Since != "" {
		t.Fatalf("%+v %v", got, err)
	}
	if left, _ := filepath.Glob(filepath.Join(b.cloud.Folder, "不再同步", "*A.json")); len(left) != 1 {
		t.Fatalf("%v", left)
	}
	// 那台其实还在用，会自己写回来，照常问
	a.expect("", "split", "Mac B")
	a.expect("mine", "ok", "")
	b.expect("", "newer", "Mac A")
	for _, bad := range []string{"", "B", "../w"} {
		if _, err := b.Forget(bad); err == nil {
			t.Fatalf("%q", bad)
		}
	}
}

// iCloud 一直没回应，也不能拖着不让退出
func TestQuitDoesNotWaitForStuckCloud(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	a := newMac(t, root, "A")
	a.load()
	a.write("x1", "1")
	os.MkdirAll(a.cloud.devices(), 0o700)
	if err := syscall.Mkfifo(filepath.Join(a.cloud.devices(), "B.json"), 0o600); err != nil {
		t.Fatal(err)
	}
	go a.Sync("") // 卡在读上，占着
	time.Sleep(100 * time.Millisecond)
	a.write("x1", "2")
	began := time.Now()
	Shut(a.Service)
	if took := time.Since(began); took > 4*time.Second {
		t.Fatalf("等了 %v", took)
	}
	again := NewService(a.path)
	defer Shut(again)
	if got := bodies(t, again); got[0] != "tasks/x1=2" {
		t.Fatal(got)
	}
}

// 换上以后紧接着的那次打开不再等 iCloud
func TestReopensWithoutReadingCloudAgain(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	a, b := newMac(t, root, "A"), newMac(t, root, "B")
	a.load()
	a.write("x1", "1")
	a.expect("", "ok", "")
	b.load()
	a.write("x1", "2")
	a.expect("", "ok", "")
	b.expect("", "newer", "Mac A")
	stuck := filepath.Join(b.cloud.devices(), "C.json")
	if err := syscall.Mkfifo(stuck, 0o600); err != nil {
		t.Fatal(err)
	}
	began := time.Now()
	b.expect("newer", "ok", "")
	want(t, b.load(), "x1=2")
	if took := time.Since(began); took > time.Second {
		t.Fatalf("等了 %v", took)
	}
	os.Remove(stuck)
}

// 被占住时说中文，而且只等一次
func TestSaysWhyInPlainWords(t *testing.T) {
	t.Parallel()
	s, path := newService(t)
	rev := mustSave(t, s, 0, []Row{{"tasks", "x1", "1"}}, nil)
	db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Path: path}).String())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec("BEGIN IMMEDIATE"); err != nil {
		t.Fatal(err)
	}
	began := time.Now()
	_, err = s.Save(rev, []Row{{"tasks", "x1", "2"}}, nil)
	if err == nil || err.Error() != "数据正被别的程序占用" {
		t.Fatalf("%v", err)
	}
	if took := time.Since(began); took > 5*time.Second {
		t.Fatalf("等了 %v", took)
	}
	db.Exec("ROLLBACK")
	mustSave(t, s, rev, []Row{{"tasks", "x1", "2"}}, nil)
}

// 备份写不进去不耽误存数据，但说得出来；能写了自己补上
func TestSaysWhenDailyBackupFails(t *testing.T) {
	t.Parallel()
	s, _ := newService(t)
	rev := mustSave(t, s, 0, []Row{{"tasks", "x1", "1"}}, nil)
	os.WriteFile(s.backups(), nil, 0o600) // 该是文件夹的地方被一个文件占着
	rev = mustSave(t, s, rev, []Row{{"tasks", "x1", "2"}}, nil)
	if s.BackupTrouble() == "" {
		t.Fatal("没说")
	}
	os.Remove(s.backups())
	mustSave(t, s, rev, []Row{{"tasks", "x1", "3"}}, nil)
	if why := s.BackupTrouble(); why != "" {
		t.Fatal(why)
	}
}

// 备份文件夹读不了：说出来，不能一直试下去，那时还拿着锁
func TestKeepsakeGivesUp(t *testing.T) {
	t.Parallel()
	s, _ := newService(t)
	mustSave(t, s, 0, []Row{{"tasks", "x1", "1"}}, nil)
	os.RemoveAll(s.backups())
	if err := os.WriteFile(s.backups(), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { _, err := s.keepsake("", []Row{{"tasks", "x1", "1"}}); done <- err }()
	select {
	case err := <-done:
		if err == nil {
			t.Error("没留成，却没有说")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("还在试")
	}
}
