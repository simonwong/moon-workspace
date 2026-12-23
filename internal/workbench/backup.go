package workbench

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"
)

// 备份在数据库旁边的 backups 里。每天动手前留一份，换掉数据前也留一份。

const (
	keepDaily  = 30
	keepBefore = 10
)

var (
	daily  = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}\.json$`)
	before = regexp.MustCompile(`^\d{4}-\d{2}-\d{2} \d{6}\.\d{3}\.json$`)
)

// Backup 是一份备份。
type Backup struct {
	Name string `json:"name"`
	At   string `json:"at"`
	// Daily 表示是每天自动留的；否则是换掉数据前留的
	Daily bool `json:"daily"`
}

func (s *Service) backups() string { return filepath.Join(filepath.Dir(s.path), "backups") }

// today 留下今天的第一份，已经有了就不动。调用时要拿着 s.mu。
func (s *Service) today(rev int64, rows []Row) error {
	path := filepath.Join(s.backups(), s.now().Format(time.DateOnly)+".json")
	if rev == 0 || path == s.kept {
		return nil
	}
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		if err := s.keep(path, rows); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	s.kept = path
	return nil
}

// keepsake 在换掉一份数据之前先留下它。
func (s *Service) keepsake(rows []Row) error {
	if len(rows) == 0 {
		return nil
	}
	at := s.now()
	for {
		path := filepath.Join(s.backups(), at.Format("2006-01-02 150405.000")+".json")
		if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
			return s.keep(path, rows)
		}
		at = at.Add(time.Millisecond)
	}
}

func (s *Service) keep(path string, rows []Row) error {
	p := paper{Format: paperFormat, Schema: schemaVersion, At: s.now().UTC(), Sum: sum(rows), Rows: rows}
	if err := writePaper(path, p); err != nil {
		return fmt.Errorf("没有备份成：%w", err)
	}
	s.trim(daily, keepDaily)
	s.trim(before, keepBefore)
	return nil
}

// trim 只删自己按规则起名的，别的文件不碰。
func (s *Service) trim(name *regexp.Regexp, n int) {
	found, _ := s.named(name)
	for _, f := range found[min(n, len(found)):] {
		_ = os.Remove(filepath.Join(s.backups(), f))
	}
}

// named 按新到旧列出。
func (s *Service) named(name *regexp.Regexp) ([]string, error) {
	found, err := os.ReadDir(s.backups())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, f := range found {
		if name.MatchString(f.Name()) {
			out = append(out, f.Name())
		}
	}
	slices.Sort(out)
	slices.Reverse(out)
	return out, nil
}

// Backups 列出现有的备份，新的在前。
func (s *Service) Backups() ([]Backup, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []Backup{}
	for _, k := range []*regexp.Regexp{daily, before} {
		found, err := s.named(k)
		if err != nil {
			return nil, err
		}
		for _, f := range found {
			info, err := os.Stat(filepath.Join(s.backups(), f))
			if err != nil {
				continue
			}
			out = append(out, Backup{Name: f, At: info.ModTime().UTC().Format(time.RFC3339), Daily: k == daily})
		}
	}
	slices.SortStableFunc(out, func(a, b Backup) int { return -compare(a.At, b.At) })
	return out, nil
}

func compare(a, b string) int {
	if a < b {
		return -1
	} else if a > b {
		return 1
	}
	return 0
}

// Restore 换成某一份备份。现在的数据先留一份；库坏了读不出来，就整个挪到备份旁边。
func (s *Service) Restore(name string) error {
	if !daily.MatchString(name) && !before.MatchString(name) {
		return fmt.Errorf("没有 %q 这份备份", name)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := readPaper(filepath.Join(s.backups(), name))
	if err != nil {
		return err
	}
	rev, rows, err := s.read()
	if broken(err) {
		if err := s.setAside(); err != nil {
			return err
		}
		rev, rows, err = s.read()
	}
	if err != nil {
		return err
	}
	db := s.open
	if err := s.keepsake(rows); err != nil {
		return err
	}
	var m memo
	if err := db.local(memoKey, &m); err != nil {
		return err
	}
	if err := db.replace(rev, p.Rows, m); err != nil {
		return err
	}
	s.later()
	return nil
}
