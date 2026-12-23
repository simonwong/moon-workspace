package workbench

import (
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// 三天的数据，每天一份备份，然后关掉
func seasoned(t *testing.T, s *Service) {
	t.Helper()
	day := time.Date(2026, 12, 1, 9, 0, 0, 0, time.Local)
	s.now = func() time.Time { return day }
	var rev int64
	for i := range 3 {
		day = day.AddDate(0, 0, 1)
		var put []Row
		for j := range 200 {
			put = append(put, Row{"tasks", fmt.Sprint("x", j), fmt.Sprintf(`"第 %d 天 %s"`, i, strings.Repeat("字", 40))})
		}
		rev = mustSave(t, s, rev, put, nil)
	}
	if err := Shut(s); err != nil {
		t.Fatal(err)
	}
	s.shut = false
}

// 坏法：整个不是数据库；中间几页花了
var ruins = map[string]func(t *testing.T, path string){
	"不是数据库": func(t *testing.T, path string) {
		if err := os.WriteFile(path, []byte(strings.Repeat("坏", 5000)), 0o600); err != nil {
			t.Fatal(err)
		}
	},
	"中间坏了": func(t *testing.T, path string) {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for i := 4096 * 2; i < len(b); i++ {
			b[i] = 0xAA
		}
		if err := os.WriteFile(path, b, 0o600); err != nil {
			t.Fatal(err)
		}
	},
}

func TestRescuesBrokenDatabase(t *testing.T) {
	t.Parallel()
	for name, ruin := range ruins {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, path := newService(t)
			seasoned(t, s)
			ruin(t, path)
			os.WriteFile(path+"-wal", []byte("没写完的"), 0o600)
			bad, _ := os.ReadFile(path)
			if _, err := s.Load(); err == nil {
				t.Fatal("应该打不开")
			}
			all, err := s.Rescue()
			if err != nil || len(all) != 2 {
				t.Fatalf("%v %v", all, err)
			}
			if _, err := s.Restore(all[0].Name); err != nil {
				t.Fatal(err)
			}
			got := bodies(t, s)
			if len(got) != 200 || !strings.Contains(got[0], "第 1 天") {
				t.Fatalf("%d %v", len(got), got[:1])
			}
			aside, _ := filepath.Glob(filepath.Join(s.backups(), "打不开的 *.db"))
			if len(aside) != 1 {
				t.Fatalf("坏了的没留着：%v", aside)
			}
			if kept, _ := os.ReadFile(aside[0]); string(kept) != string(bad) {
				t.Fatal("坏了的被改过")
			}
			// 接着用，关了再开也在
			mustSave(t, s, 1, []Row{{"tasks", "new", `"新的"`}}, nil)
			Shut(s)
			again := NewService(path)
			defer Shut(again)
			if got := bodies(t, again); len(got) != 201 {
				t.Fatalf("重开后 %d", len(got))
			}
		})
	}
}

func TestDoesNotMoveHealthyDatabase(t *testing.T) {
	t.Parallel()
	t.Run("被占用", func(t *testing.T) {
		t.Parallel() // 每次都要等满 3 秒才算被占用
		s, path := newService(t)
		seasoned(t, s)
		db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Path: path}).String())
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if _, err := db.Exec("PRAGMA locking_mode = EXCLUSIVE; BEGIN EXCLUSIVE; UPDATE revision SET n = n; COMMIT"); err != nil {
			t.Fatal(err)
		}
		refuse(t, s, path)
	})
	t.Run("版本太新", func(t *testing.T) {
		s, path := newService(t)
		seasoned(t, s)
		db, _ := sql.Open("sqlite", (&url.URL{Scheme: "file", Path: path}).String())
		if _, err := db.Exec("PRAGMA user_version = 99"); err != nil {
			t.Fatal(err)
		}
		db.Close()
		refuse(t, s, path)
	})
}

func refuse(t *testing.T, s *Service, path string) {
	t.Helper()
	if all, err := s.Rescue(); err != nil || len(all) != 0 {
		t.Fatalf("不该列出备份：%v %v", all, err)
	}
	if _, err := s.Restore("2026-12-03.json"); err == nil {
		t.Fatal("不该恢复")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal("好的库被挪走了")
	}
}

// 库读得出，只是页面看不懂里面的内容，也能恢复
func TestRescueListsForReadableDatabase(t *testing.T) {
	t.Parallel()
	s, _ := newService(t)
	seasoned(t, s)
	if all, err := s.Rescue(); err != nil || len(all) != 2 {
		t.Fatalf("%v %v", all, err)
	}
}

// 恢复的是旧的，iCloud 里那份可能更新：不能盖掉它，要问
func TestRescuedMacAsksAboutCloud(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	m := newMac(t, root, "A")
	day := time.Date(2026, 12, 1, 9, 0, 0, 0, time.Local)
	m.now = func() time.Time { return day }
	m.write("x1", "1")
	day = day.AddDate(0, 0, 1)
	m.write("x1", "2") // 今天的备份是改之前的 1
	m.expect("", "ok", "")
	Shut(m.Service)
	m.shut = false
	os.WriteFile(m.path, []byte(strings.Repeat("坏", 5000)), 0o600)
	all, _ := m.Rescue()
	if len(all) != 1 {
		t.Fatalf("%v", all)
	}
	if _, err := m.Restore(all[0].Name); err != nil {
		t.Fatal(err)
	}
	want(t, m.load(), "x1=1")
	m.expect("", "split", "iCloud")
	m.expect("theirs", "ok", "")
	want(t, m.load(), "x1=2")
}
