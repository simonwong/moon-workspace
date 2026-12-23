package workbench

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"syscall"

	"modernc.org/sqlite"
	lib "modernc.org/sqlite/lib"
)

// errMissing：库文件没了，可是备份还在，说明用过。不能当成第一次打开，不然看着像数据全没了。
var errMissing = errors.New("数据文件不见了")

// broken 说明是库文件本身坏了，重试也没用。被占用、没权限、版本太新都不算：那些时候库是好的，不能挪走。
func broken(err error) bool {
	code := codeOf(err)
	return code == lib.SQLITE_CORRUPT || code == lib.SQLITE_NOTADB
}

// lost 说明要靠备份才回得来。
func lost(err error) bool { return broken(err) || errors.Is(err, errMissing) }

// codeOf 是 SQLite 的错误大类，不是它的错就是 -1。
func codeOf(err error) int {
	var e *sqlite.Error
	if !errors.As(err, &e) {
		return -1
	}
	// 低 8 位是大类，往上是细分
	return e.Code() & 0xff
}

// said 是给人看的说法，底下的原因还在，照样能用 errors.Is、errors.As 认。
type said struct {
	text string
	err  error
}

func (s said) Error() string { return s.text }
func (s said) Unwrap() error { return s.err }

// plain 把系统和 SQLite 的英文错误说成中文。认不出的原样给。
func plain(err error) string {
	switch codeOf(err) {
	case lib.SQLITE_BUSY, lib.SQLITE_LOCKED:
		return "数据正被别的程序占用"
	case lib.SQLITE_FULL:
		return "磁盘满了"
	case lib.SQLITE_READONLY:
		return "数据文件只能读，不能写"
	case lib.SQLITE_CANTOPEN, lib.SQLITE_PERM:
		return "没有权限打开数据文件"
	case lib.SQLITE_IOERR:
		return "磁盘读写出错"
	}
	switch {
	case errors.Is(err, syscall.ENOSPC), errors.Is(err, syscall.EDQUOT):
		return "磁盘满了"
	case errors.Is(err, fs.ErrPermission), errors.Is(err, syscall.EROFS):
		return "没有权限写进数据文件夹"
	}
	return err.Error()
}

// explain 说清为什么打不开。原文进日志。
func (s *Service) explain(doing string, err error) error {
	log.Printf("%s %s：%v", doing, s.path, err)
	switch {
	case errors.Is(err, errMissing):
		return err
	case broken(err):
		return said{"数据文件坏了", err}
	}
	return said{plain(err), err}
}

// rebuild 在库坏了或没了的时候，用备份重新建一个。先在旁边整个写好，再挪走坏的、换上新的：
// 中途磁盘满了，坏的还在原处，下次还能再来。调用时要拿着 s.mu。
func (s *Service) rebuild(rows []Row) error {
	// 同步开没开、选的模型，坏库里读得出就带过来
	own := map[string]string{}
	if s.open != nil {
		own = s.open.locals()
		s.open.db.Close()
		s.open = nil
	} else if _, err := os.Stat(s.path); err == nil {
		own = peek(s.path)
	}
	if _, ok := own[memoKey]; !ok && s.muted() {
		own[memoKey] = `{"off":true}`
	}

	fresh := s.path + ".new"
	sweep := func() {
		for _, part := range []string{"", "-wal", "-shm"} {
			_ = os.Remove(fresh + part)
		}
	}
	sweep()
	defer sweep()
	if err := build(fresh, rows, own); err != nil {
		return said{"没有恢复成：" + plain(err), err}
	}
	if err := s.setAside(); err != nil {
		return err
	}
	if err := os.Rename(fresh, s.path); err != nil {
		return said{"没有恢复成：" + plain(err), err}
	}
	s.old = "" // 改名以前的那份早就旧了，不要再搬过来
	s.swapped = true
	s.later()
	return nil
}

func build(path string, rows []Row, own map[string]string) error {
	db, err := openStore(path)
	if err != nil {
		return err
	}
	defer db.db.Close()
	var m memo
	if err := db.replace(0, rows, m); err != nil {
		return err
	}
	for k, v := range own {
		if _, err := db.db.Exec("INSERT INTO local (id, body) VALUES (?, ?) ON CONFLICT (id) DO UPDATE SET body = excluded.body", k, v); err != nil {
			return err
		}
	}
	return db.db.Close()
}

// setAside 把坏了的库挪进备份文件夹，不删：里面也许还有救得回来的。调用时要拿着 s.mu。
func (s *Service) setAside() error {
	if err := os.MkdirAll(s.backups(), 0o700); err != nil {
		return err
	}
	to := filepath.Join(s.backups(), "打不开的 "+s.now().Format(clockFormat)+".db")
	// 先挪 WAL：要是只挪走了库就断了，留下的 WAL 会被写进新的库
	for _, part := range []string{"-wal", "-shm", ""} {
		if err := os.Rename(s.path+part, to+part); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("没有挪走坏了的数据：%w", err)
		}
	}
	log.Printf("库坏了，挪到了 %s", to)
	return nil
}

// Rescue 在数据打不开时列出能恢复的备份。恢复了也没用的情况（被占用、版本太新等）一份也不列。
func (s *Service) Rescue() ([]Backup, error) {
	s.mu.Lock()
	_, _, err := s.read()
	s.mu.Unlock()
	if err != nil && !lost(err) {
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

// used 说明这里用过：有按规则起名的备份。
func (s *Service) used() bool {
	for _, k := range []kind{daily, before, passed} {
		if found, err := s.named(k); err == nil && len(found) > 0 {
			return true
		}
	}
	return false
}

// 关掉同步这件事在库外面也记一个，库坏了读不出时才不会自己又开起来。
func (s *Service) mutePath() string { return filepath.Join(filepath.Dir(s.path), "sync-off") }
func (s *Service) muted() bool      { _, err := os.Stat(s.mutePath()); return err == nil }
func (s *Service) mute(off bool) {
	if off == s.muted() {
		return
	}
	var err error
	if off {
		err = os.WriteFile(s.mutePath(), nil, 0o600)
	} else {
		err = os.Remove(s.mutePath())
	}
	if err != nil {
		log.Print(err)
	}
}
