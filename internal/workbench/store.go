package workbench

import (
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

// 每张表的一行存一个对象，内容是前端写的 JSON：以后对象加字段，这里不用改表。
// n 是写入的先后，原话和改动记录靠它排序。
var tables = []string{"meta", "spaces", "areas", "projects", "tasks", "memories", "entries", "changes"}

// schemaVersion 只在表本身变化时加一：2 加了 memories。
const schemaVersion = 2

// Row 是一行。Body 是 JSON。
type Row struct {
	Table string `json:"table"`
	ID    string `json:"id"`
	Body  string `json:"body"`
}

// Key 指一行。
type Key struct {
	Table string `json:"table"`
	ID    string `json:"id"`
}

type store struct{ db *sql.DB }

func openStore(path string) (*store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	// 写得很少，宁可慢一点也要写完就在盘上（synchronous=FULL）
	q := url.Values{"_txlock": {"immediate"}, "_pragma": {"busy_timeout(3000)", "journal_mode(WAL)", "synchronous(FULL)"}}
	db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Path: path, RawQuery: q.Encode()}).String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &store{db}
	if err := s.prepare(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *store) prepare() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var v int
	if err := tx.QueryRow("PRAGMA user_version").Scan(&v); err != nil {
		return err
	}
	if v == schemaVersion {
		return nil
	}
	if v > schemaVersion {
		return fmt.Errorf("数据来自更新的版本（%d），请先更新工作台", v)
	}
	// 旧的库只补没有的表，已有的不动
	for _, t := range tables {
		if _, err := tx.Exec("CREATE TABLE IF NOT EXISTS " + t + ` (
			n    INTEGER PRIMARY KEY,
			id   TEXT NOT NULL UNIQUE,
			body TEXT NOT NULL CHECK (json_valid(body))
		) STRICT`); err != nil {
			return err
		}
	}
	if v == 0 {
		if _, err := tx.Exec("CREATE TABLE revision (n INTEGER NOT NULL) STRICT; INSERT INTO revision VALUES (0)"); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", schemaVersion)); err != nil {
		return err
	}
	return tx.Commit()
}

// load 返回第几次保存和全部行，每张表按写入先后。
func (s *store) load() (rev int64, rows []Row, err error) {
	tx, err := s.db.Begin()
	if err != nil {
		return 0, nil, err
	}
	defer tx.Rollback()
	if err := tx.QueryRow("SELECT n FROM revision").Scan(&rev); err != nil {
		return 0, nil, err
	}
	rows = []Row{}
	for _, t := range tables {
		if err := func() error {
			found, err := tx.Query("SELECT id, body FROM " + t + " ORDER BY n")
			if err != nil {
				return err
			}
			defer found.Close()
			for found.Next() {
				r := Row{Table: t}
				if err := found.Scan(&r.ID, &r.Body); err != nil {
					return err
				}
				rows = append(rows, r)
			}
			return found.Err()
		}(); err != nil {
			return 0, nil, err
		}
	}
	return rev, rows, nil
}

var errConflict = errors.New("别处已经改过数据")

// save 把一次改动整个写进去，写不全就一行也不写。rev 对不上说明别处改过，不覆盖。
func (s *store) save(rev int64, put []Row, del []Key) (int64, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	done, err := tx.Exec("UPDATE revision SET n = n + 1 WHERE n = ?", rev)
	if err != nil {
		return 0, err
	}
	if n, err := done.RowsAffected(); err != nil {
		return 0, err
	} else if n == 0 {
		return 0, errConflict
	}
	for _, k := range del {
		if err := known(k.Table); err != nil {
			return 0, err
		}
		if _, err := tx.Exec("DELETE FROM "+k.Table+" WHERE id = ?", k.ID); err != nil {
			return 0, err
		}
	}
	for _, r := range put {
		if err := known(r.Table); err != nil {
			return 0, err
		}
		if _, err := tx.Exec("INSERT INTO "+r.Table+" (id, body) VALUES (?, ?) ON CONFLICT (id) DO UPDATE SET body = excluded.body", r.ID, r.Body); err != nil {
			return 0, fmt.Errorf("%s %s: %w", r.Table, r.ID, err)
		}
	}
	return rev + 1, tx.Commit()
}

// 表名会拼进 SQL，只认上面列出的。
func known(table string) error {
	for _, t := range tables {
		if t == table {
			return nil
		}
	}
	return fmt.Errorf("没有 %q 这张表", table)
}
