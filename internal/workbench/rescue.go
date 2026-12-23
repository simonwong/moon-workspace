package workbench

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"

	"modernc.org/sqlite"
	lib "modernc.org/sqlite/lib"
)

// broken 说明是库文件本身坏了，重试也没用。被占用、没权限、版本太新都不算：那些时候库是好的，不能挪走。
func broken(err error) bool {
	var e *sqlite.Error
	if !errors.As(err, &e) {
		return false
	}
	// 低 8 位是大类，往上是细分
	code := e.Code() & 0xff
	return code == lib.SQLITE_CORRUPT || code == lib.SQLITE_NOTADB
}

// explain 说清为什么打不开。
func (s *Service) explain(doing string, err error) error {
	if broken(err) {
		return fmt.Errorf("数据文件坏了：%w", err)
	}
	return fmt.Errorf("%s %s：%w", doing, s.path, err)
}

// setAside 把坏了的库挪进备份文件夹，不删：里面也许还有救得回来的。调用时要拿着 s.mu。
func (s *Service) setAside() error {
	if s.open != nil {
		s.open.db.Close()
		s.open = nil
	}
	if err := os.MkdirAll(s.backups(), 0o700); err != nil {
		return err
	}
	to := filepath.Join(s.backups(), "打不开的 "+s.now().Format("2006-01-02 150405.000")+".db")
	// 先挪 WAL：要是只挪走了库就断了，留下的 WAL 会被写进新的库
	for _, part := range []string{"-wal", "-shm", ""} {
		if err := os.Rename(s.path+part, to+part); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("没有挪走坏了的数据：%w", err)
		}
	}
	log.Printf("库坏了，挪到了 %s", to)
	s.old = "" // 改名以前的那份早就旧了，不要再搬过来
	return nil
}

// Rescue 在数据打不开时列出能恢复的备份。恢复了也没用的情况（被占用、版本太新等）一份也不列。
func (s *Service) Rescue() ([]Backup, error) {
	s.mu.Lock()
	_, _, err := s.read()
	s.mu.Unlock()
	if err != nil && !broken(err) {
		return []Backup{}, nil
	}
	return s.Backups()
}

// read 读出现在的数据。调用时要拿着 s.mu。
func (s *Service) read() (rev int64, rows []Row, err error) {
	db, err := s.store()
	if err != nil {
		return 0, nil, err
	}
	return db.load()
}
