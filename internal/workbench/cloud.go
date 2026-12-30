package workbench

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// 数据库一直在本机，iCloud 里放的是整份快照：每台 Mac 只写自己那一个文件，只读别人的。
// 所以不会有两台同时写一个文件，SQLite 也不会在写到一半时被同步走。
// 谁新谁旧看 clock，不看时间；两边都改过就停下来问，不替人决定。

// Cloud 说明快照放在哪、这台 Mac 是谁。
type Cloud struct {
	// Root 是 iCloud 云盘。不存在说明没有开；空的表示不同步
	Root string
	// Folder 是云盘里放快照的文件夹
	Folder string
	// Device 是这台 Mac 固定不变的编号，Name 是给人看的名字
	Device, Name string
	// Wait 是改完以后等多久再写进 iCloud
	Wait time.Duration
	// Notify 在后台同步完以后调用
	Notify func(Sync)
}

// Sync 是同步的情况。
type Sync struct {
	// State 是 none（没有 iCloud 云盘，或者测试版）、off、ok、newer（别的 Mac 更新）、split（两边都改过）或 failed
	State string `json:"state"`
	// From 是另一边的名字，newer 和 split 时有
	From string `json:"from"`
	// At 是另一边的时间；ok 时是上次写进 iCloud 的时间
	At string `json:"at"`
	// Why 是没同步成的原因
	Why string `json:"why"`
	// Since 是从什么时候起一直没同步成
	Since string `json:"since"`
	// Bad 是哪台 Mac 的文件读不出，可以不再等它（见 Forget）
	Bad string `json:"bad"`
}

// clock 记着每台 Mac 改到了第几次。
type clock map[string]int64

// covers 说明 o 里的改动 c 都有。
func (c clock) covers(o clock) bool {
	for k, n := range o {
		if c[k] < n {
			return false
		}
	}
	return true
}

func join(all ...clock) clock {
	out := clock{}
	for _, c := range all {
		for k, n := range c {
			out[k] = max(out[k], n)
		}
	}
	return out
}

// paper 是写到文件里的一整份数据，快照和备份都用它。
type paper struct {
	Format int       `json:"format"`
	Schema int       `json:"schema"`
	Device string    `json:"device,omitempty"`
	Name   string    `json:"name,omitempty"`
	At     time.Time `json:"at"`
	Clock  clock     `json:"clock,omitempty"`
	Sum    string    `json:"sum"`
	Rows   []Row     `json:"rows"`
}

const paperFormat = 1

// sum 认的是内容。停在哪个空间不算改动，不然两台 Mac 各自切一下空间就要问人了。
func sum(rows []Row) string {
	h := sha256.New()
	enc := json.NewEncoder(h)
	for _, r := range rows {
		if r.Table == "meta" && r.ID == "activeSpaceId" {
			continue
		}
		_ = enc.Encode(r)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func readPaper(path string) (paper, error) {
	var p paper
	b, err := os.ReadFile(path)
	if err != nil {
		return p, err
	}
	if err := json.Unmarshal(b, &p); err != nil {
		return p, tornError{file: filepath.Base(path)}
	}
	if p.Format > paperFormat || p.Schema > schemaVersion {
		return p, errors.New("数据来自更新的版本，请先更新 Moon Workspace")
	}
	if p.Sum != sum(p.Rows) || len(p.Rows) == 0 {
		return p, tornError{file: filepath.Base(path)}
	}
	return p, nil
}

// tornError：文件只有半份。device 有值时说明是哪台 Mac 的快照。
type tornError struct {
	file, device string
	at           time.Time
}

func (e tornError) Error() string {
	if e.device == "" {
		return e.file + " 不完整"
	}
	return fmt.Sprintf("另一台 Mac 的同步文件（%s）不完整，停在 %d 月 %d 日。那台还在用，就在它上面打开 Moon Workspace；不用了，可以不再等它", e.file, int(e.at.Month()), e.at.Day())
}

func writePaper(path string, p paper) error { return writeJSON(path, p) }

// writeJSON 先写旁边再改名，看到的不是旧的就是新的，没有半份。
func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".writing-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(b); err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func (c Cloud) devices() string { return filepath.Join(c.Folder, "devices") }
func (c Cloud) own() string     { return filepath.Join(c.devices(), c.Device+".json") }

// read 读出每台 Mac 的快照。自己的坏了就当没有，会重写；别人的读不出就停下，免得漏看它的改动。
func (c Cloud) read() (map[string]paper, error) {
	out := map[string]paper{}
	found, err := os.ReadDir(c.devices())
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	for _, f := range found {
		name := f.Name()
		if c.fetch(c.devices(), name) {
			return nil, errors.New("iCloud 还在下载，稍后再试")
		}
		if strings.HasPrefix(name, ".") || filepath.Ext(name) != ".json" {
			continue
		}
		p, err := readPaper(filepath.Join(c.devices(), name))
		if err != nil {
			if name == c.Device+".json" && !errors.Is(err, fs.ErrPermission) {
				continue
			}
			if torn, ok := errors.AsType[tornError](err); ok {
				torn.device = strings.TrimSuffix(name, ".json")
				if info, err := f.Info(); err == nil {
					torn.at = info.ModTime()
				}
				return nil, torn
			}
			return nil, err
		}
		out[strings.TrimSuffix(name, ".json")] = p
	}
	return out, nil
}

// fetch：旧系统把没下载的文件换成 .名字.icloud。是这种就叫它去下载，这次先读不到。
func (c Cloud) fetch(dir, name string) bool {
	real, ok := strings.CutSuffix(name, ".icloud")
	if !ok || !strings.HasPrefix(real, ".") {
		return false
	}
	_ = exec.Command("/usr/bin/brctl", "download", filepath.Join(dir, real[1:])).Start()
	return true
}

// within 限定时间：文件没下载完或系统在等人点允许时，读写会一直停着。
func within[T any](d time.Duration, do func() (T, error)) (T, error) {
	type result struct {
		v   T
		err error
	}
	done := make(chan result, 1)
	go func() {
		v, err := do()
		done <- result{v, err}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	select {
	case r := <-done:
		return r.v, r.err
	case <-ctx.Done():
		var none T
		return none, errors.New("iCloud 没有回应，稍后再试")
	}
}

func failed(err error) Sync {
	if errors.Is(err, fs.ErrPermission) {
		return Sync{State: "failed", Why: "没有权限。到“系统设置 → 隐私与安全性 → 文件与文件夹”里允许 iCloud 云盘"}
	}
	out := Sync{State: "failed", Why: plain(err)}
	if torn, ok := errors.AsType[tornError](err); ok {
		out.Bad = torn.device
	}
	return out
}

// memo 是这台 Mac 自己记的同步进度，存在库里，不进快照。
type memo struct {
	Off   bool      `json:"off,omitempty"`
	Clock clock     `json:"clock,omitempty"`
	Sum   string    `json:"sum,omitempty"`
	At    time.Time `json:"at,omitzero"`
	// Failed 是从什么时候起一直没同步成
	Failed time.Time `json:"failed,omitzero"`
}

const memoKey = "sync"

// sync 对一次。keep 是 ""（只看）、"theirs"（换成另一边的）或 "mine"（留这台的）。
func (s *Service) sync(keep string, wait time.Duration) Sync {
	if s.cloud.Root == "" {
		return Sync{State: "none", Why: "测试版不同步，免得动到真的数据。"}
	}
	s.passing.Lock()
	defer s.passing.Unlock()
	out := s.pass(keep, wait)
	s.since(&out)
	if out.State == "ok" || out.State == "newer" || out.State == "split" {
		s.moons(wait)
	}
	return out
}

// since 记下从什么时候起没同步成，重开以后接着算；好了就清掉。
func (s *Service) since(out *Sync) {
	s.mu.Lock()
	defer s.mu.Unlock()
	db, err := s.store()
	if err != nil {
		return
	}
	var m memo
	if db.local(memoKey, &m) != nil {
		return
	}
	bad := out.State == "failed"
	if bad == m.Failed.IsZero() {
		m.Failed = time.Time{}
		if bad {
			m.Failed = s.now().UTC()
		}
		_ = db.setLocal(memoKey, m)
	}
	if bad {
		out.Since = m.Failed.Format(time.RFC3339)
	}
}

// Forget 不再等一台 Mac：把它那份读不出的快照挪到旁边的“不再同步”，不删。它要是还在用，会自己重写一份。
func (s *Service) Forget(device string) (Sync, error) {
	c := s.cloud
	if c.Root == "" || device == "" || device == c.Device || device != filepath.Base(device) {
		return Sync{}, errors.New("没有这台 Mac")
	}
	from := filepath.Join(c.devices(), device+".json")
	var torn tornError
	if _, err := within(cloudWait, func() (paper, error) { return readPaper(from) }); !errors.As(err, &torn) {
		// 这会儿又读得出了，就照常同步
		return s.sync("", cloudWait), nil
	}
	aside := filepath.Join(c.Folder, "不再同步")
	if err := os.MkdirAll(aside, 0o700); err != nil {
		return Sync{}, said{plain(err), err}
	}
	if err := os.Rename(from, filepath.Join(aside, s.now().Format(clockFormat)+" "+device+".json")); err != nil {
		return Sync{}, said{plain(err), err}
	}
	return s.sync("", cloudWait), nil
}

func (s *Service) pass(keep string, wait time.Duration) Sync {
	c := s.cloud

	m, err := s.memo()
	if err != nil {
		return failed(err)
	}
	if m.Off {
		s.mute(true)
		return Sync{State: "off"}
	}
	if _, err := os.Stat(c.Root); errors.Is(err, fs.ErrNotExist) {
		return Sync{State: "none"}
	}
	// 刚看过就要换上：界面这时不能动，越快越好，用刚读到的，自己那份等会儿再写
	quick := keep == "newer" && s.seen != nil && time.Since(s.seenAt) < 5*time.Second
	all := s.seen
	s.seen = nil
	if !quick {
		if all, err = within(wait, c.read); err != nil {
			return failed(err)
		}
	}
	own, out, err := s.settle(all, keep)
	if err != nil {
		return failed(err)
	}
	if out.State == "newer" {
		s.seen, s.seenAt = all, time.Now()
	}
	if own != nil && quick {
		s.mu.Lock()
		s.later()
		s.mu.Unlock()
	} else if own != nil {
		if _, err := within(wait, func() (int, error) { return 0, writePaper(c.own(), *own) }); err != nil {
			return failed(err)
		}
	}
	return out
}

// settle 比较本机和各份快照，照 judge 说的做：先备份，再换数据、记进度。own 不为空就要重写自己那份，由外面写。
func (s *Service) settle(all map[string]paper, keep string) (own *paper, out Sync, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	db, err := s.store()
	if err != nil {
		return nil, out, err
	}
	rev, rows, err := db.load()
	if err != nil {
		return nil, out, err
	}
	var m memo
	if err := db.local(memoKey, &m); err != nil {
		return nil, out, err
	}
	var seeded int64
	if err := db.local(seededKey, &seeded); err != nil {
		return nil, out, err
	}
	me := s.cloud.Device
	mine := local{device: me, rows: rows, sum: sum(rows), empty: rev == 0, pristine: rev != 0 && seeded == rev, memo: m}
	v := judge(mine, all, keep, s.now().UTC())
	if v.idle {
		return nil, v.out, nil
	}
	for _, old := range v.spare {
		if _, err := s.keepsake(v.prefix, old); err != nil {
			return nil, out, err
		}
	}
	if v.take != nil {
		if err := db.replace(rev, v.take.Rows, v.memo); err != nil {
			return nil, out, err
		}
		s.swapped = true
		mine.rows, mine.sum = v.take.Rows, v.take.Sum
	}
	// 先记进度再写文件：写到一半断了，下次看自己那份旧了会补写
	if err := db.setLocal(memoKey, v.memo); err != nil {
		return nil, out, err
	}
	if v.asks {
		return nil, v.out, nil
	}
	if p, ok := all[me]; !ok || !p.Clock.covers(v.memo.Clock) || p.Sum != mine.sum {
		own = &paper{Format: paperFormat, Schema: schemaVersion, Device: me, Name: s.cloud.Name, At: v.memo.At, Clock: v.memo.Clock, Sum: mine.sum, Rows: mine.rows}
	}
	return own, v.out, nil
}

// local 是本机眼下的样子。
type local struct {
	device string
	rows   []Row
	sum    string
	// empty 是还没有数据；pristine 是只有自带的内容，没人改过：不算这台的改动，也不用写出去
	empty, pristine bool
	memo            memo
}

// verdict 是比过以后该怎么办。
type verdict struct {
	out Sync
	// memo 是新的进度
	memo memo
	// spare 是动手以前先留进备份的，名字前面加上 prefix
	spare  [][]Row
	prefix string
	// take 是换成这份，nil 就是留着本机的
	take *paper
	// asks 是要先问人，没定下来以前只记进度：自己的改动还在本机，另一边的也没动
	asks bool
	// idle 是什么都不用做，进度也不用记
	idle bool
}

// judge 只看不动：比较本机和各份快照，说该怎么办。
func judge(mine local, all map[string]paper, keep string, now time.Time) verdict {
	me, m := mine.device, mine.memo
	if m.Clock = maps.Clone(m.Clock); m.Clock == nil {
		m.Clock = clock{}
	}
	// 内容一样就只是进度没对上，合起来就行
	var news []paper
	for _, p := range all {
		if m.Clock.covers(p.Clock) {
			continue
		}
		if !mine.empty && p.Sum == mine.sum {
			m.Clock, m.Sum = join(m.Clock, p.Clock), mine.sum
			continue
		}
		news = append(news, p)
	}
	news = drop(news, m.Clock)
	dirty := !mine.empty && !mine.pristine && mine.sum != m.Sum
	ok := func(v verdict) verdict {
		v.memo, v.out = m, Sync{State: "ok", At: m.At.Format(time.RFC3339)}
		return v
	}

	if len(news) == 0 {
		if mine.empty || mine.pristine && len(m.Clock) == 0 {
			return verdict{idle: true, out: Sync{State: "ok"}}
		}
		if dirty {
			m.Clock[me]++
			m.Sum, m.At = mine.sum, now
		}
		return ok(verdict{})
	}

	theirs, joined := latest(news), m.Clock
	for _, p := range news {
		joined = join(joined, p.Clock)
	}
	fresh := !dirty && theirs.Clock.covers(joined)
	switch {
	case keep == "theirs" || keep == "newer" && fresh:
		v := verdict{take: &theirs}
		// 自动换上的，内容另一台都有；人选的，没留的那份只剩备份里有
		if fresh {
			v.prefix = "同步前 "
		}
		if !mine.empty && !mine.pristine {
			v.spare = append(v.spare, mine.rows)
		}
		for _, p := range news {
			if p.Sum != theirs.Sum {
				v.spare = append(v.spare, p.Rows)
			}
		}
		m.Clock = joined
		if !fresh {
			m.Clock[me]++
		}
		m.Sum, m.At = theirs.Sum, now
		return ok(v)
	case keep == "mine" && !mine.empty:
		var v verdict
		for _, p := range news {
			v.spare = append(v.spare, p.Rows)
		}
		m.Clock = joined
		m.Clock[me]++
		m.Sum, m.At = mine.sum, now
		return ok(v)
	}
	out := Sync{State: "split", From: theirs.Name, At: theirs.At.Format(time.RFC3339)}
	if theirs.Device == me {
		out.From = "iCloud"
	}
	if fresh {
		out.State = "newer"
	}
	return verdict{memo: m, out: out, asks: true}
}

// drop 去掉已经有了的。
func drop(news []paper, c clock) []paper {
	out := news[:0]
	for _, p := range news {
		if !c.covers(p.Clock) {
			out = append(out, p)
		}
	}
	return out
}

// latest 挑包含其他几份的那一份；互相都不包含时挑时间最晚的。
func latest(news []paper) paper {
	best := news[0]
	for _, p := range news[1:] {
		if p.Clock.covers(best.Clock) || !best.Clock.covers(p.Clock) && p.At.After(best.At) {
			best = p
		}
	}
	return best
}

func (s *Service) memo() (m memo, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	db, err := s.store()
	if err != nil {
		return m, err
	}
	err = db.local(memoKey, &m)
	return m, err
}

// later 等一会儿再写进 iCloud，连着改只写一次。调用时要拿着 s.mu。
func (s *Service) later() {
	if s.cloud.Root == "" {
		return
	}
	if s.timer != nil {
		s.timer.Stop()
	}
	s.timer = time.AfterFunc(s.cloud.Wait, func() {
		got := s.sync("", cloudWait)
		if s.cloud.Notify != nil {
			s.cloud.Notify(got)
		}
	})
}

const cloudWait = 20 * time.Second
