package workbench

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

type mac struct {
	*Service
	t   *testing.T
	rev int64
}

// newMac 是接在同一个 iCloud 上的一台 Mac。
func newMac(t *testing.T, root, id string) *mac {
	t.Helper()
	s := NewService(filepath.Join(t.TempDir(), "w.db"))
	Connect(s, Cloud{Root: root, Folder: filepath.Join(root, "Moon Workspace"), Device: id, Name: "Mac " + id, Wait: time.Hour})
	t.Cleanup(func() { Shut(s) })
	return &mac{Service: s, t: t}
}

func (m *mac) load() []string {
	m.t.Helper()
	got, err := m.Load()
	if err != nil {
		m.t.Fatal(err)
	}
	m.rev = got.Rev
	out := []string{}
	for _, r := range got.Rows {
		out = append(out, r.ID+"="+r.Body)
	}
	return out
}

func (m *mac) write(id, body string) {
	m.t.Helper()
	m.rev = mustSave(m.t, m.Service, m.rev, []Row{{"tasks", id, body}}, nil)
}

func (m *mac) expect(keep, state, from string) {
	m.t.Helper()
	if got := m.Sync(keep); got.State != state || got.From != from {
		m.t.Fatalf("%s: got %+v want %s %s", m.cloud.Device, got, state, from)
	}
}

func TestNewMacStartsFromCloud(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	a := newMac(t, root, "A")
	want(t, a.load())
	a.write("x1", "1")
	a.expect("", "ok", "")
	b := newMac(t, root, "B")
	want(t, b.load(), "x1=1")
	// 收下的不算自己的改动，两边都安静
	b.expect("", "ok", "")
	a.expect("", "ok", "")
	// 来回改，谁都不用问
	b.write("x2", "2")
	b.expect("", "ok", "")
	a.expect("", "newer", "Mac B")
	want(t, a.raw(), "x1=1")
	a.expect("newer", "ok", "")
	want(t, a.load(), "x1=1", "x2=2")
	a.write("x1", "3")
	a.expect("", "ok", "")
	want(t, b.load(), "x1=3", "x2=2")
}

// raw 只看库里有什么，不同步。
func (m *mac) raw() []string {
	got, err := m.Service.load()
	if err != nil {
		m.t.Fatal(err)
	}
	out := []string{}
	for _, r := range got.Rows {
		out = append(out, r.ID+"="+r.Body)
	}
	return out
}

func pair(t *testing.T) (a, b *mac) {
	root := t.TempDir()
	a, b = newMac(t, root, "A"), newMac(t, root, "B")
	a.load()
	a.write("x1", "0")
	a.expect("", "ok", "")
	b.load()
	// 各改各的
	a.write("x1", "1")
	b.write("x1", "2")
	a.expect("", "ok", "")
	return a, b
}

func TestBothChangedAsks(t *testing.T) {
	t.Parallel()
	for _, keep := range []string{"mine", "theirs"} {
		t.Run(keep, func(t *testing.T) {
			a, b := pair(t)
			// 问之前两边都不动，"newer" 也不能替人决定
			b.expect("", "split", "Mac A")
			b.expect("newer", "split", "Mac A")
			want(t, b.load(), "x1=2")
			b.expect(keep, "ok", "")
			kept, lost := "x1=2", "1"
			if keep == "theirs" {
				kept, lost = "x1=1", "2"
			}
			want(t, b.load(), kept)
			// 另一台跟上，不再问
			want(t, a.load(), kept)
			a.expect("", "ok", "")
			b.expect("", "ok", "")
			// 没留的那份在备份里
			if !inBackups(t, b.Service, lost) {
				t.Fatal("没留的那份找不到了")
			}
		})
	}
}

func inBackups(t *testing.T, s *Service, body string) bool {
	t.Helper()
	all, err := s.Backups()
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range all {
		p, err := readPaper(filepath.Join(s.backups(), b.Name))
		if err != nil {
			t.Fatal(err)
		}
		if slices.ContainsFunc(p.Rows, func(r Row) bool { return r.Body == body }) {
			return true
		}
	}
	return false
}

func TestThreeMacsLoseNothing(t *testing.T) {
	t.Parallel()
	a, b := pair(t)
	c := newMac(t, a.cloud.Root, "C")
	c.load()
	c.write("x1", "3")
	c.expect("", "ok", "")
	b.expect("", "split", "Mac C")
	b.expect("mine", "ok", "")
	want(t, a.load(), "x1=2")
	want(t, c.load(), "x1=2")
}

func TestSwitchingSpaceIsNotAChange(t *testing.T) {
	t.Parallel()
	a, b := pair(t)
	b.expect("theirs", "ok", "")
	a.load()
	b.load()
	a.rev = mustSave(t, a.Service, a.rev, []Row{{"meta", "activeSpaceId", `"work"`}}, nil)
	b.rev = mustSave(t, b.Service, b.rev, []Row{{"meta", "activeSpaceId", `"mine"`}}, nil)
	a.expect("", "ok", "")
	b.expect("", "ok", "")
	a.write("x1", "9")
	a.expect("", "ok", "")
	b.expect("newer", "ok", "")
	want(t, b.load(), `activeSpaceId="work"`, "x1=9")
}

func TestReinstallGetsOwnDataBack(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	a := newMac(t, root, "A")
	a.load()
	a.write("x1", "1")
	a.expect("", "ok", "")
	again := newMac(t, root, "A")
	want(t, again.load(), "x1=1")
}

func TestOldDatabaseDoesNotOverwriteNewerSnapshot(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	a := newMac(t, root, "A")
	a.load()
	a.write("x1", `"新"`)
	a.expect("", "ok", "")
	old := newMac(t, root, "A")
	c := old.cloud
	Connect(old.Service, Cloud{})
	old.load()
	old.write("x1", `"旧"`)
	Connect(old.Service, c)
	old.expect("", "split", "iCloud")
	p, err := readPaper(c.own())
	if err != nil || p.Rows[0].Body != `"新"` {
		t.Fatalf("%+v %v", p, err)
	}
}

func TestInterruptedWriteHeals(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	a := newMac(t, root, "A")
	a.load()
	a.write("x1", "1")
	os.WriteFile(filepath.Join(root, "Moon Workspace"), nil, 0o600) // 写不进去
	if got := a.Sync(""); got.State != "failed" || got.Why == "" {
		t.Fatalf("%+v", got)
	}
	os.Remove(filepath.Join(root, "Moon Workspace"))
	a.expect("", "ok", "")
	if _, err := readPaper(a.cloud.own()); err != nil {
		t.Fatal(err)
	}
}

func TestBrokenSnapshots(t *testing.T) {
	t.Parallel()
	a, b := pair(t)
	good, _ := os.ReadFile(a.cloud.own())
	// 别人的读不出：停下说明，不当作没有
	os.WriteFile(a.cloud.own(), good[:len(good)/2], 0o600)
	if got := b.Sync(""); got.State != "failed" || !strings.Contains(got.Why, "不完整") {
		t.Fatalf("%+v", got)
	}
	// 自己的坏了：重写
	a.expect("", "ok", "")
	if _, err := readPaper(a.cloud.own()); err != nil {
		t.Fatal(err)
	}
	// 更新的版本写的
	var p paper
	json.Unmarshal(good, &p)
	p.Schema = 99
	writePaper(a.cloud.own(), p)
	if got := b.Sync(""); got.State != "failed" || !strings.Contains(got.Why, "先更新") {
		t.Fatalf("%+v", got)
	}
	// 还没下载
	os.Rename(a.cloud.own(), filepath.Join(a.cloud.devices(), ".A.json.icloud"))
	if got := b.Sync(""); got.State != "failed" || !strings.Contains(got.Why, "下载") {
		t.Fatalf("%+v", got)
	}
}

func TestOffAndMissing(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	a := newMac(t, root, "A")
	a.load()
	a.write("x1", "1")
	if got, err := a.SetSync(false); err != nil || got.State != "off" {
		t.Fatalf("%+v %v", got, err)
	}
	if found, _ := os.ReadDir(root); len(found) > 0 {
		t.Fatal("关着还写了")
	}
	if got, err := a.SetSync(true); err != nil || got.State != "ok" {
		t.Fatalf("%+v %v", got, err)
	}
	none := newMac(t, filepath.Join(root, "没有"), "B")
	none.load()
	none.expect("", "none", "")
	if _, err := os.Stat(none.cloud.Root); err == nil {
		t.Fatal("不该自己建 iCloud 云盘")
	}
}

func TestSavesReachCloudByThemselves(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	a := newMac(t, root, "A")
	told := make(chan Sync, 4)
	a.cloud.Wait, a.cloud.Notify = 20*time.Millisecond, func(s Sync) { told <- s }
	a.load()
	a.write("x1", "1")
	select {
	case got := <-told:
		if got.State != "ok" {
			t.Fatalf("%+v", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("没有自己写")
	}
	// 退出时还没到点的也要写完
	a.cloud.Wait = time.Hour
	a.write("x1", "2")
	Shut(a.Service)
	if p, err := readPaper(a.cloud.own()); err != nil || p.Rows[0].Body != "2" {
		t.Fatalf("%+v %v", p, err)
	}
}

func TestDailyBackupsAndRestore(t *testing.T) {
	t.Parallel()
	s, _ := newService(t)
	day := time.Date(2026, 12, 1, 9, 0, 0, 0, time.Local)
	s.now = func() time.Time { return day }
	rev := mustSave(t, s, 0, []Row{{"tasks", "x1", "0"}}, nil)
	stray := filepath.Join(s.backups(), "我自己放的.json")
	os.MkdirAll(s.backups(), 0o700)
	os.WriteFile(stray, []byte("{}"), 0o600)
	for i := 1; i <= 40; i++ {
		day = day.AddDate(0, 0, 1)
		rev = mustSave(t, s, rev, []Row{{"tasks", "x1", string(rune('0' + i%10))}}, nil)
		rev = mustSave(t, s, rev, []Row{{"tasks", "x1", "777"}}, nil)
	}
	all, err := s.Backups()
	if err != nil || len(all) != daily.n {
		t.Fatalf("%d %v", len(all), err)
	}
	if _, err := os.Stat(stray); err != nil {
		t.Fatal("动了别人的文件")
	}
	// 每天留的是那天动手前的样子
	p, err := readPaper(filepath.Join(s.backups(), "2027-01-10.json"))
	if err != nil || p.Rows[0].Body != "777" {
		t.Fatalf("%+v %v", p, err)
	}
	mustSave(t, s, rev, []Row{{"tasks", "x1", "888"}}, nil)
	if _, err := s.Restore("2027-01-10.json"); err != nil {
		t.Fatal(err)
	}
	want(t, bodies(t, s), "tasks/x1=777")
	if !inBackups(t, s, "888") {
		t.Fatal("恢复前的没有留")
	}
	for _, bad := range []string{"../w.db", "我自己放的.json", ""} {
		if _, err := s.Restore(bad); err == nil {
			t.Fatalf("%q 不该能恢复", bad)
		}
	}
}

func TestRestoreIsAChange(t *testing.T) {
	t.Parallel()
	a, b := pair(t)
	b.expect("theirs", "ok", "")
	all, _ := b.Backups()
	for _, x := range all {
		if x.Kind != "daily" {
			if _, err := b.Restore(x.Name); err != nil {
				t.Fatal(err)
			}
		}
	}
	b.expect("", "ok", "")
	want(t, a.load(), "x1=2")
}

func TestMovesOldDatabaseOnce(t *testing.T) {
	t.Parallel()
	old, path := newService(t)
	mustSave(t, old, 0, []Row{{"tasks", "x1", "1"}}, nil)
	// 故意不关：没合并的 WAL 也要带走
	to := filepath.Join(t.TempDir(), "新", "w.db")
	s := NewService(to)
	MoveFrom(s, path)
	want(t, bodies(t, s), "tasks/x1=1")
	got, _ := s.Load()
	mustSave(t, s, got.Rev, []Row{{"tasks", "x1", "2"}}, nil)
	Shut(s)
	again := NewService(to)
	defer Shut(again)
	MoveFrom(again, path)
	want(t, bodies(t, again), "tasks/x1=2")
	want(t, bodies(t, old), "tasks/x1=1")
}

func TestNameStaysOnThisMac(t *testing.T) {
	t.Parallel()
	a, b := pair(t)
	if err := a.SetName("小满"); err != nil {
		t.Fatal(err)
	}
	a.expect("", "ok", "")
	b.expect("theirs", "ok", "")
	if name, _ := a.Name(); name != "小满" {
		t.Fatal(name)
	}
	if name, _ := b.Name(); name != "" {
		t.Fatal("称呼跟着同步了：" + name)
	}
}

func TestModelStaysOnThisMac(t *testing.T) {
	t.Parallel()
	a, b := pair(t)
	if err := a.SetModel("gemini-x"); err != nil {
		t.Fatal(err)
	}
	a.expect("", "ok", "")
	b.expect("theirs", "ok", "")
	if id, _ := a.Model(); id != "gemini-x" {
		t.Fatal(id)
	}
	if id, _ := b.Model(); id != "" {
		t.Fatal(id)
	}
}

// 两台各在什么进度、这台改没改过、人选了什么，合起来该怎么办。只看不动，所以能一条条列出来
func TestJudge(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 7, 1, 9, 0, 0, 0, time.UTC)
	rows := func(s string) []Row { return []Row{{"tasks", s, s}} }
	from := func(device, body string, c clock) paper {
		return paper{Device: device, Name: device, At: now, Clock: c, Sum: sum(rows(body)), Rows: rows(body)}
	}
	at := func(body, synced string, c clock) local {
		return local{device: "a", rows: rows(body), sum: sum(rows(body)), memo: memo{Clock: c, Sum: sum(rows(synced))}}
	}
	for name, c := range map[string]struct {
		mine  local
		news  paper
		keep  string
		state string
		take  bool
		spare int
		clock clock
	}{
		"那边新，只看":   {at("x", "x", clock{"a": 1}), from("b", "y", clock{"a": 1, "b": 1}), "", "newer", false, 0, clock{"a": 1}},
		"那边新，换上":   {at("x", "x", clock{"a": 1}), from("b", "y", clock{"a": 1, "b": 1}), "newer", "ok", true, 1, clock{"a": 1, "b": 1}},
		"都改过，不替人定": {at("z", "x", clock{"a": 1}), from("b", "y", clock{"a": 1, "b": 1}), "newer", "split", false, 0, clock{"a": 1}},
		"都改过，用那边的": {at("z", "x", clock{"a": 1}), from("b", "y", clock{"a": 1, "b": 1}), "theirs", "ok", true, 1, clock{"a": 2, "b": 1}},
		"都改过，留这台的": {at("z", "x", clock{"a": 1}), from("b", "y", clock{"a": 1, "b": 1}), "mine", "ok", false, 1, clock{"a": 2, "b": 1}},
		"内容一样":     {at("y", "x", clock{"a": 1}), from("b", "y", clock{"b": 3}), "", "ok", false, 0, clock{"a": 1, "b": 3}},
		"只有这台改过":   {at("z", "x", clock{"a": 1, "b": 1}), from("b", "y", clock{"b": 1}), "", "ok", false, 0, clock{"a": 2, "b": 1}},
	} {
		was := maps.Clone(c.mine.memo.Clock)
		v := judge(c.mine, map[string]paper{"b": c.news}, c.keep, now)
		if v.out.State != c.state || (v.take != nil) != c.take || len(v.spare) != c.spare || !maps.Equal(v.memo.Clock, c.clock) || v.asks != (c.state != "ok") {
			t.Errorf("%s：%+v", name, v)
		}
		if !maps.Equal(c.mine.memo.Clock, was) {
			t.Errorf("%s：动了给它看的进度", name)
		}
	}
}
