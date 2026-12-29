package workbench

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"
)

// 备份在数据库旁边的 backups 里。每天动手前留一份，换掉数据前也留一份。

// kind 是一种备份：怎么认、留几份。
type kind struct {
	name *regexp.Regexp
	n    int
	// days 以内的，超过 n 份也不删
	days int
}

const clockFormat = "2006-01-02 150405.000"

var (
	daily = kind{regexp.MustCompile(`^\d{4}-\d{2}-\d{2}\.json$`), 30, 0}
	// 人换掉的：恢复备份，或者两边都改过、选了一份。这是没留的那份唯一的去处
	before = kind{regexp.MustCompile(`^\d{4}-\d{2}-\d{2} \d{6}\.\d{3}\.json$`), 10, 30}
	// 自动换上另一台的更新时留的。内容那边都有，另算份数，不挤掉上面的
	passed = kind{regexp.MustCompile(`^同步前 \d{4}-\d{2}-\d{2} \d{6}\.\d{3}\.json$`), 5, 0}
)

// Backup 是一份备份。
type Backup struct {
	Name string `json:"name"`
	At   string `json:"at"`
	// Kind 是 daily（每天自动留的）、before（恢复或选了另一份以前留的）或 synced（自动换上另一台的更新以前留的）
	Kind string `json:"kind"`
}

func (s *Service) backups() string { return filepath.Join(filepath.Dir(s.path), "backups") }

func (s *Service) todays() string {
	return filepath.Join(s.backups(), s.now().Format(time.DateOnly)+".json")
}

// today 留下今天的第一份，已经有了就不动。调用时要拿着 s.mu。
// 留不成不耽误存数据，原因记下来，设置里看得到。
func (s *Service) today(rev int64, rows []Row) {
	path := s.todays()
	if rev == 0 || path == s.kept {
		return
	}
	_, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		err = s.keep(path, rows)
	}
	if err != nil {
		if s.unkept == "" {
			log.Print(err)
		}
		s.unkept = err.Error()
		return
	}
	s.kept, s.unkept = path, ""
}

// keepsake 在换掉一份数据之前先留下它，返回那份的名字。没有内容就不留。
func (s *Service) keepsake(prefix string, rows []Row) (string, error) {
	if len(rows) == 0 {
		return "", nil
	}
	at := s.now()
	for {
		name := prefix + at.Format(clockFormat) + ".json"
		path := filepath.Join(s.backups(), name)
		_, err := os.Stat(path)
		if errors.Is(err, fs.ErrNotExist) {
			return name, s.keep(path, rows)
		}
		if err != nil {
			return "", said{"没有备份成：" + plain(err), err}
		}
		at = at.Add(time.Millisecond) // 这个名字有了，往后让一让
	}
}

func (s *Service) keep(path string, rows []Row) error {
	p := paper{Format: paperFormat, Schema: schemaVersion, At: s.now().UTC(), Sum: sum(rows), Rows: rows}
	if err := writePaper(path, p); err != nil {
		return said{"没有备份成：" + plain(err), err}
	}
	for _, k := range []kind{daily, before, passed} {
		s.trim(k, filepath.Base(path))
	}
	return nil
}

// trim 只删自己按规则起名的，别的文件不碰。刚写的那份不删：钟往回走过，它的名字可能是最旧的。
func (s *Service) trim(k kind, fresh string) {
	found, _ := s.named(k)
	young := s.now().AddDate(0, 0, -k.days).Format(clockFormat)
	for _, f := range found[min(k.n, len(found)):] {
		if f != fresh && (k.days == 0 || f < young) {
			_ = os.Remove(filepath.Join(s.backups(), f))
		}
	}
}

// named 按新到旧列出。
func (s *Service) named(k kind) ([]string, error) {
	found, err := os.ReadDir(s.backups())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, f := range found {
		if k.name.MatchString(f.Name()) {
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
	for _, k := range []struct {
		kind
		id string
	}{{daily, "daily"}, {before, "before"}, {passed, "synced"}} {
		found, err := s.named(k.kind)
		if err != nil {
			return nil, err
		}
		for _, f := range found {
			info, err := os.Stat(filepath.Join(s.backups(), f))
			if err != nil {
				continue
			}
			out = append(out, Backup{Name: f, At: info.ModTime().UTC().Format(time.RFC3339), Kind: k.id})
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

// BackupTrouble 说明今天为什么没有备份成；备份成了是空的。
func (s *Service) BackupTrouble() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.unkept
}

// Restore 换成某一份备份，返回换掉以前留的那份叫什么。库坏了读不出来，就整个挪到备份旁边，没有可退回的，返回空的。
func (s *Service) Restore(name string) (string, error) {
	if !daily.name.MatchString(name) && !before.name.MatchString(name) && !passed.name.MatchString(name) {
		return "", fmt.Errorf("没有 %q 这份备份", name)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := readPaper(filepath.Join(s.backups(), name))
	if err != nil {
		return "", err
	}
	rev, rows, err := s.read()
	if lost(err) {
		return "", s.rebuild(p.Rows)
	}
	if err != nil {
		return "", err
	}
	db := s.open
	kept, err := s.keepsake("", rows)
	if err != nil {
		return "", err
	}
	var m memo
	if err := db.local(memoKey, &m); err != nil {
		return "", said{plain(err), err}
	}
	if err := db.replace(rev, p.Rows, m); err != nil {
		return "", said{"没有恢复成：" + plain(err), err}
	}
	s.swapped = true
	s.later()
	return kept, nil
}
