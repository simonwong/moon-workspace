// Package workbench 把工作台的数据存进本机的 SQLite。规则都在 internal/domain，这里只管存取。
package workbench

import (
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"sync"
	"sync/atomic"
	"time"
)

// Snapshot 是打开时读到的全部数据。
type Snapshot struct {
	// Rev 是第几次保存，存的时候带回来
	Rev  int64 `json:"rev"`
	Rows []Row `json:"rows"`
	// Waiting 是还没有数据、又没读到 iCloud 的原因：那边可能有，不能就这么从头开始
	Waiting string `json:"waiting"`
}

// Saved 是一次保存的结果。
type Saved struct {
	Rev int64 `json:"rev"`
	// Conflict 表示别处已经改过数据，这次没有写入
	Conflict bool `json:"conflict"`
}

// Service 是 internal/session 用的那一套。
type Service struct {
	path string
	old  string
	mu   sync.Mutex
	open *store
	shut bool
	now  func() time.Time
	// kept 是今天那份备份，留过就不再看盘；unkept 是今天没留成的原因
	kept, unkept string
	// swapped 说明刚换过一份数据，接下来那次 Load 不用再等 iCloud
	swapped bool
	// seen 是上次读到的各台 Mac 的快照，紧接着要换上时直接用，不再读一遍
	seen   map[string]paper
	seenAt time.Time
	// saving 是正在写、还不知道成没成的次数
	saving atomic.Int32

	cloud Cloud
	timer *time.Timer
	// passing 让同步一次只跑一个。先拿它，再拿 mu
	passing sync.Mutex
	// moonless 是上次小月亮为什么没对成，同样的原因只记一次。拿着 passing 才动
	moonless string
}

// NewService 用 path 处的数据库，第一次读写时才打开。
func NewService(path string) *Service { return &Service{path: path, now: time.Now} }

// Connect 接上 iCloud，在第一次读写以前调用。
func Connect(s *Service, c Cloud) { s.cloud = c }

// Saving 说明有改动正在写，还不知道写没写成。
func Saving(s *Service) bool { return s.saving.Load() > 0 }

// MoveFrom 说明改名以前的库在哪，第一次打开时搬过来。
func MoveFrom(s *Service, old string) { s.old = old }

// move 把 from 处的旧库搬到 to。to 已经有了、或者没有旧的，就什么都不做；旧的留着不删。
func move(from, to string) error {
	if _, err := os.Stat(to); err == nil {
		return nil
	}
	if _, err := os.Stat(from); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Path: from, RawQuery: "_pragma=busy_timeout(3000)"}).String())
	if err != nil {
		return err
	}
	defer db.Close()
	return copyDB(db, to)
}

func (s *Service) store() (*store, error) {
	if s.shut {
		return nil, errors.New("正在退出")
	}
	if s.open == nil {
		if _, err := os.Stat(s.path); errors.Is(err, os.ErrNotExist) && s.used() {
			return nil, s.explain("打不开", errMissing)
		}
		if s.old != "" {
			if err := move(s.old, s.path); err != nil {
				return nil, fmt.Errorf("没有把 %s 搬过来：%w", s.old, err)
			}
		}
		db, err := openStore(s.path)
		if err != nil {
			return nil, s.explain("打不开", err)
		}
		s.open = db
	}
	return s.open, nil
}

// Load 读出全部数据。新数据库的 rev 是 0。
// 新 Mac 上先等 iCloud 里的那份，免得从空白开始；已有数据的不久等，之后再对。
func (s *Service) Load() (Snapshot, error) {
	got, err := s.load()
	if err != nil {
		return got, err
	}
	s.mu.Lock()
	swapped := s.swapped
	s.swapped = false
	s.mu.Unlock()
	if swapped {
		return got, nil
	}
	wait := 1500 * time.Millisecond
	if got.Rev == 0 {
		wait = cloudWait
	}
	state := s.sync("newer", wait)
	got, err = s.load()
	s.mu.Lock()
	s.swapped = false
	s.mu.Unlock()
	if err == nil && got.Rev == 0 && state.State == "failed" {
		got.Waiting = state.Why
	}
	return got, err
}

// Seeded 说明刚存进去的是自带的内容，还没人改过。iCloud 里要是有数据，直接换上，不算两边都改过。
func (s *Service) Seeded(rev int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	db, err := s.store()
	if err != nil {
		return err
	}
	return db.setLocal(seededKey, rev)
}

const seededKey = "seeded"

func (s *Service) load() (Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	db, err := s.store()
	if err != nil {
		return Snapshot{}, err
	}
	rev, rows, err := db.load()
	if err != nil {
		return Snapshot{}, s.explain("读不出", err)
	}
	s.today(rev, rows)
	return Snapshot{Rev: rev, Rows: rows}, nil
}

// Save 写入一次改动，要么全部写入，要么一行也不写。
func (s *Service) Save(rev int64, put []Row, del []Key) (Saved, error) {
	s.saving.Add(1)
	defer s.saving.Add(-1)
	s.mu.Lock()
	defer s.mu.Unlock()
	db, err := s.store()
	if err != nil {
		return Saved{}, err
	}
	// 开着过了夜，今天的第一次改动前也要留一份
	if s.kept != s.todays() {
		was, rows, err := db.load()
		if err != nil {
			return Saved{}, s.explain("存不了", err)
		}
		s.today(was, rows)
	}
	next, err := db.save(rev, put, del)
	if errors.Is(err, errConflict) {
		return Saved{Conflict: true}, nil
	}
	if err != nil {
		return Saved{}, s.explain("存不了", err)
	}
	s.later()
	return Saved{Rev: next}, nil
}

// Sync 和 iCloud 对一次。keep 是 ""（只看，别的 Mac 更新时不换）、"newer"（只有别的 Mac 改过就换成它的）、
// "theirs"（用另一边的）或 "mine"（留这台的）。换掉的那份都会先进备份。换过以后要重新 Load。
func (s *Service) Sync(keep string) Sync { return s.sync(keep, cloudWait) }

// SetSync 开关同步。关掉只是不再读写，iCloud 里的文件留着。
func (s *Service) SetSync(on bool) (Sync, error) {
	if err := func() error {
		s.mu.Lock()
		defer s.mu.Unlock()
		db, err := s.store()
		if err != nil {
			return err
		}
		var m memo
		if err := db.local(memoKey, &m); err != nil {
			return err
		}
		m.Off = !on
		s.mute(m.Off)
		return db.setLocal(memoKey, m)
	}(); err != nil {
		return Sync{}, err
	}
	return s.sync("", cloudWait), nil
}

const modelKey = "model"

// Model 是选了哪个模型，没选过是空的。
func (s *Service) Model() (id string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	db, err := s.store()
	if err != nil {
		return "", err
	}
	err = db.local(modelKey, &id)
	return id, err
}

// SetModel 记住选的模型。
func (s *Service) SetModel(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	db, err := s.store()
	if err != nil {
		return err
	}
	return db.setLocal(modelKey, id)
}

const nameKey = "name"

// Name 是你自己填的称呼，没填是空的。只记在这台 Mac。
func (s *Service) Name() (name string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	db, err := s.store()
	if err != nil {
		return "", err
	}
	err = db.local(nameKey, &name)
	return name, err
}

// SetName 记住怎么称呼你，空的是照旧用账户名。
func (s *Service) SetName(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	db, err := s.store()
	if err != nil {
		return err
	}
	return db.setLocal(nameKey, name)
}

const talkKey = "talk"

// Talk 是上次没答完的那句，内容由 internal/assistant 定，没有就是空的。
func (s *Service) Talk() (body string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	db, err := s.store()
	if err != nil {
		return "", err
	}
	err = db.local(talkKey, &body)
	return body, err
}

// KeepTalk 记下没答完的那句，答完了换成空的。只记在这台 Mac：不同步，不进备份，也不算一次改动。
func (s *Service) KeepTalk(body string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	db, err := s.store()
	if err != nil {
		return err
	}
	return db.setLocal(talkKey, body)
}

// Shut 退出前关掉数据库。界面用不到，所以不是 Service 的方法。
// 还没写进 iCloud 的先写完，最多等三秒；没写成也不丢，下次打开会补。
func Shut(s *Service) error {
	s.mu.Lock()
	waiting := s.timer != nil && s.timer.Stop()
	s.mu.Unlock()
	if waiting {
		// 前一次同步可能正卡着等 iCloud，连排队的时间一起算
		_, _ = within(3*time.Second, func() (Sync, error) { return s.sync("", 3*time.Second), nil })
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.shut = true
	if s.open == nil {
		return nil
	}
	db := s.open.db
	s.open = nil
	return db.Close()
}
