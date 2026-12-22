// Package workbench 把工作台的数据存进本机的 SQLite。规则都在前端的 src/domain，这里只管存取。
package workbench

import (
	"errors"
	"fmt"
	"sync"
)

// Snapshot 是打开时读到的全部数据。
type Snapshot struct {
	// Rev 是第几次保存，存的时候带回来
	Rev  int64 `json:"rev"`
	Rows []Row `json:"rows"`
}

// Saved 是一次保存的结果。
type Saved struct {
	Rev int64 `json:"rev"`
	// Conflict 表示别处已经改过数据，这次没有写入
	Conflict bool `json:"conflict"`
}

// Service 绑定给前端。
type Service struct {
	path string
	mu   sync.Mutex
	open *store
}

// NewService 用 path 处的数据库，第一次读写时才打开。
func NewService(path string) *Service { return &Service{path: path} }

func (s *Service) store() (*store, error) {
	if s.open == nil {
		db, err := openStore(s.path)
		if err != nil {
			return nil, fmt.Errorf("打不开 %s：%w", s.path, err)
		}
		s.open = db
	}
	return s.open, nil
}

// Load 读出全部数据。新数据库的 rev 是 0。
func (s *Service) Load() (Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	db, err := s.store()
	if err != nil {
		return Snapshot{}, err
	}
	rev, rows, err := db.load()
	if err != nil {
		return Snapshot{}, fmt.Errorf("读不出 %s：%w", s.path, err)
	}
	return Snapshot{Rev: rev, Rows: rows}, nil
}

// Save 写入一次改动，要么全部写入，要么一行也不写。
func (s *Service) Save(rev int64, put []Row, del []Key) (Saved, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	db, err := s.store()
	if err != nil {
		return Saved{}, err
	}
	next, err := db.save(rev, put, del)
	if errors.Is(err, errConflict) {
		return Saved{Conflict: true}, nil
	}
	return Saved{Rev: next}, err
}

// Shut 退出前关掉数据库。前端用不到，所以不是 Service 的方法。
func Shut(s *Service) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.open == nil {
		return nil
	}
	db := s.open.db
	s.open = nil
	return db.Close()
}
