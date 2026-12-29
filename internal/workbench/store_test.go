package workbench

import (
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func newService(t *testing.T) (*Service, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "有 空格#和?符号", "w.db")
	s := NewService(path)
	t.Cleanup(func() { Shut(s) })
	return s, path
}

func mustSave(t *testing.T, s *Service, rev int64, put []Row, del []Key) int64 {
	t.Helper()
	r, err := s.Save(rev, put, del)
	if err != nil || r.Conflict {
		t.Fatalf("save: %+v %v", r, err)
	}
	return r.Rev
}

func bodies(t *testing.T, s *Service) []string {
	t.Helper()
	got, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, r := range got.Rows {
		out = append(out, r.Table+"/"+r.ID+"="+r.Body)
	}
	return out
}

func want(t *testing.T, got []string, w ...string) {
	t.Helper()
	if !reflect.DeepEqual(got, append([]string{}, w...)) {
		t.Fatalf("got %v want %v", got, w)
	}
}

func TestKeepsRowsAndOrderAcrossReopen(t *testing.T) {
	t.Parallel()
	s, path := newService(t)
	want(t, bodies(t, s))
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	rev := mustSave(t, s, 0, []Row{{"entries", "x9", `"先"`}, {"entries", "x1", `"后"`}, {"tasks", "x2", `{"say":"写 '引号'"}`}}, nil)
	rev = mustSave(t, s, rev, []Row{{"entries", "x9", `"先，改过"`}}, []Key{{"tasks", "x2"}})
	if err := Shut(s); err != nil {
		t.Fatal(err)
	}
	// 压缩会重排没有整数主键的表，次序不能靠运气
	db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Path: path}).String())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("VACUUM"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	again := NewService(path)
	defer Shut(again)
	want(t, bodies(t, again), `entries/x9="先，改过"`, `entries/x1="后"`)
	if got, _ := again.Load(); got.Rev != rev || rev != 2 {
		t.Fatalf("rev %d %d", got.Rev, rev)
	}
}

func TestTalkSurvivesReopenAndIsNotAChange(t *testing.T) {
	t.Parallel()
	s, path := newService(t)
	if got, err := s.Talk(); err != nil || got != "" {
		t.Fatalf("刚开始应该是空的：%q %v", got, err)
	}
	rev := mustSave(t, s, 0, []Row{{"entries", "x1", `{}`}}, nil)
	if err := s.KeepTalk(`{"id":"x1"}`); err != nil {
		t.Fatal(err)
	}
	Shut(s)
	again := NewService(path)
	t.Cleanup(func() { Shut(again) })
	if got, err := again.Talk(); err != nil || got != `{"id":"x1"}` {
		t.Fatalf("得到 %q %v", got, err)
	}
	got, err := again.Load()
	if err != nil || got.Rev != rev || len(got.Rows) != 1 {
		t.Fatalf("记下对话不该算改动，也不该进快照：%+v %v", got, err)
	}
}

func TestSecondWriterDoesNotOverwrite(t *testing.T) {
	t.Parallel()
	a, path := newService(t)
	b := NewService(path)
	defer Shut(b)
	if _, err := b.Load(); err != nil {
		t.Fatal(err)
	}
	mustSave(t, a, 0, []Row{{"meta", "seq", "1"}}, nil)
	r, err := b.Save(0, []Row{{"meta", "seq", "2"}}, nil)
	if err != nil || !r.Conflict {
		t.Fatalf("%+v %v", r, err)
	}
	want(t, bodies(t, b), "meta/seq=1")
}

func TestBadRowWritesNothing(t *testing.T) {
	t.Parallel()
	s, _ := newService(t)
	rev := mustSave(t, s, 0, []Row{{"tasks", "x1", "1"}}, nil)
	for _, bad := range []Row{{"tasks", "x3", "{坏的"}, {"sqlite_master", "x", "1"}, {"tasks; DROP TABLE tasks", "x", "1"}} {
		if _, err := s.Save(rev, []Row{{"tasks", "x2", "2"}, bad}, []Key{{"tasks", "x1"}}); err == nil {
			t.Fatalf("%v 应该失败", bad)
		}
	}
	want(t, bodies(t, s), "tasks/x1=1")
	mustSave(t, s, rev, nil, []Key{{"tasks", "x1"}})
}

func TestLeavesUnreadableFilesAlone(t *testing.T) {
	t.Parallel()
	s, path := newService(t)
	os.MkdirAll(filepath.Dir(path), 0o700)
	junk := strings.Repeat("这不是数据库", 100)
	os.WriteFile(path, []byte(junk), 0o600)
	if _, err := s.Load(); err == nil {
		t.Fatal("应该报错")
	}
	if got, _ := os.ReadFile(path); string(got) != junk {
		t.Fatal("文件被改了")
	}
	// 挪开以后不用重启就能继续
	os.Remove(path)
	want(t, bodies(t, s))
}

func TestRefusesNewerSchema(t *testing.T) {
	t.Parallel()
	s, path := newService(t)
	want(t, bodies(t, s))
	s.open.db.Exec("PRAGMA user_version = 99")
	Shut(s)
	again := NewService(path)
	defer Shut(again)
	if _, err := again.Load(); err == nil || !strings.Contains(err.Error(), "更新的版本") {
		t.Fatal(err)
	}
}

func TestUpgradesOldFilesInPlace(t *testing.T) {
	t.Parallel()
	s, path := newService(t)
	rev := mustSave(t, s, 0, []Row{{"tasks", "x1", `{"say":"旧的"}`}, {"meta", "seq", "1"}}, nil)
	// 退回第 1 版的样子：那时没有 memories
	if _, err := s.open.db.Exec("DROP TABLE memories; PRAGMA user_version = 1"); err != nil {
		t.Fatal(err)
	}
	Shut(s)
	again := NewService(path)
	defer Shut(again)
	want(t, bodies(t, again), "meta/seq=1", `tasks/x1={"say":"旧的"}`)
	mustSave(t, again, rev, []Row{{"memories", "x2", `{"text":"新的"}`}}, nil)
	want(t, bodies(t, again), "meta/seq=1", `tasks/x1={"say":"旧的"}`, `memories/x2={"text":"新的"}`)
	// 升级前的整个文件另存了一份
	kept, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Path: filepath.Join(filepath.Dir(path), "backups", "升级前 v1.db")}).String())
	if err != nil {
		t.Fatal(err)
	}
	defer kept.Close()
	var v, n int
	if err := kept.QueryRow("PRAGMA user_version").Scan(&v); err != nil || v != 1 {
		t.Fatal(v, err)
	}
	if err := kept.QueryRow("SELECT count(*) FROM tasks").Scan(&n); err != nil || n != 1 {
		t.Fatal(n, err)
	}
}
