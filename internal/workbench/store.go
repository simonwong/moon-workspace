package workbench

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"time"

	_ "modernc.org/sqlite"
)

// 每张表的一行存一个对象，内容是 internal/domain 写的 JSON：以后对象加字段，这里不用改表。
// n 是写入的先后，原话和改动记录靠它排序。
var tables = []string{"meta", "spaces", "areas", "projects", "tasks", "memories", "entries", "changes"}

// schemaVersion 在表变了，或者行里的写法变了、旧程序会看错时加一：2 加了 memories，3 加了 local，
// 4 的项目只剩一栏 state（行由 internal/domain/upgrade.go 换写；这里负责换以前整个另存一份，和让旧程序不打开）。
const schemaVersion = 4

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

// local 只记这台 Mac 自己的事：同步到哪了、用哪个模型、怎么称呼你。不进快照和备份。
const localTable = "CREATE TABLE IF NOT EXISTS local (id TEXT PRIMARY KEY, body TEXT NOT NULL CHECK (json_valid(body))) STRICT"

func openStore(path string) (*store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	// 写得很少，宁可慢一点也要写完就在盘上（synchronous=FULL；macOS 上还要 fullfsync 才真的等硬盘写完）
	q := url.Values{"_txlock": {"immediate"}, "_pragma": {"busy_timeout(3000)", "journal_mode(WAL)", "synchronous(FULL)", "fullfsync(1)"}}
	db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Path: path, RawQuery: q.Encode()}).String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &store{db}
	if err := s.keepOld(path); err != nil {
		db.Close()
		return nil, err
	}
	if err := s.prepare(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// keepOld 在升级库以前把整个文件另存一份。存不下来就不升级。
func (s *store) keepOld(path string) error {
	var v int
	if err := s.db.QueryRow("PRAGMA user_version").Scan(&v); err != nil {
		return err
	}
	if v == 0 || v >= schemaVersion {
		return nil
	}
	to := filepath.Join(filepath.Dir(path), "backups", fmt.Sprintf("升级前 v%d.db", v))
	// 以前升级过又退回旧程序用了一阵，这时的样子和上次不一样，另存一份
	if _, err := os.Stat(to); err == nil {
		to = filepath.Join(filepath.Dir(path), "backups", fmt.Sprintf("升级前 v%d %s.db", v, time.Now().Format(clockFormat)))
	}
	if err := copyDB(s.db, to); err != nil {
		return fmt.Errorf("升级前没有备份成：%w", err)
	}
	return nil
}

// copyDB 把整个库存成 to，连没合并的 WAL 一起。先写别的名字，写完整了才改名。
func copyDB(db *sql.DB, to string) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
		return err
	}
	half := to + ".half"
	if err := os.Remove(half); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if _, err := db.Exec("VACUUM INTO ?", half); err != nil {
		return err
	}
	return os.Rename(half, to)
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
	if _, err := tx.Exec(localTable); err != nil {
		return err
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

// replace 把数据整份换掉，同步进度在同一个事务里记下。
func (s *store) replace(rev int64, rows []Row, m memo) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	done, err := tx.Exec("UPDATE revision SET n = n + 1 WHERE n = ?", rev)
	if err != nil {
		return err
	}
	if n, err := done.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return errConflict
	}
	for _, t := range tables {
		if _, err := tx.Exec("DELETE FROM " + t); err != nil {
			return err
		}
	}
	for _, r := range rows {
		if err := known(r.Table); err != nil {
			return err
		}
		if _, err := tx.Exec("INSERT INTO "+r.Table+" (id, body) VALUES (?, ?)", r.ID, r.Body); err != nil {
			return fmt.Errorf("%s %s: %w", r.Table, r.ID, err)
		}
	}
	if err := putLocal(tx, memoKey, m); err != nil {
		return err
	}
	return tx.Commit()
}

// local 读出 key 记的东西。没记过就不动 into。
func (s *store) local(key string, into any) error {
	var body string
	err := s.db.QueryRow("SELECT body FROM local WHERE id = ?", key).Scan(&body)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(body), into)
}

func (s *store) setLocal(key string, v any) error { return putLocal(s.db, key, v) }

// locals 读出这台 Mac 自己记的全部，库坏了能读几条是几条。没答完的那句不要：它说的是坏掉的那份数据。
func (s *store) locals() map[string]string {
	out := map[string]string{}
	found, err := s.db.Query("SELECT id, body FROM local WHERE id <> ?", talkKey)
	if err != nil {
		return out
	}
	defer found.Close()
	for found.Next() {
		var k, v string
		if found.Scan(&k, &v) == nil && json.Valid([]byte(v)) {
			out[k] = v
		}
	}
	return out
}

// peek 只读地打开一个可能坏了的库，读出 locals。
func peek(path string) map[string]string {
	db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Path: path, RawQuery: "mode=ro&_pragma=busy_timeout(1000)"}).String())
	if err != nil {
		return map[string]string{}
	}
	defer db.Close()
	return (&store{db}).locals()
}

func putLocal(to interface {
	Exec(string, ...any) (sql.Result, error)
}, key string, v any) error {
	body, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = to.Exec("INSERT INTO local (id, body) VALUES (?, ?) ON CONFLICT (id) DO UPDATE SET body = excluded.body", key, string(body))
	return err
}

// 表名会拼进 SQL，只认上面列出的。
func known(table string) error {
	if slices.Contains(tables, table) {
		return nil
	}
	return fmt.Errorf("没有 %q 这张表", table)
}
