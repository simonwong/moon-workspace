package workbench

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"moon-workspace/internal/pomo"
)

// 番茄钟的两样东西都记在 local 里，不进快照和备份：撤销、恢复备份、换上另一台 Mac 的数据，都碰不到它们。
// 正在走的只属于这台 Mac。完成的小月亮每台另写一个文件到 iCloud 的 moons 文件夹，读到别人的就接在自己后面，只增不减。

const (
	pomoKey  = "pomo"
	moonsKey = "moons"
)

// Pomo 读出正在走的那个，和完成的全部小月亮。
func (s *Service) Pomo() (run pomo.Running, all []pomo.Done, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	db, err := s.store()
	if err != nil {
		return run, nil, err
	}
	if err := db.local(pomoKey, &run); err != nil {
		return run, nil, err
	}
	err = db.local(moonsKey, &all)
	return run, all, err
}

// KeepPomo 记下正在走的那个，把还没记过的小月亮接上。要么都记下，要么都没记。
func (s *Service) KeepPomo(run pomo.Running, more []pomo.Done) error {
	s.saving.Add(1)
	defer s.saving.Add(-1)
	s.mu.Lock()
	defer s.mu.Unlock()
	db, err := s.store()
	if err != nil {
		return err
	}
	tx, err := db.db.Begin()
	if err != nil {
		return s.explain("存不了", err)
	}
	defer tx.Rollback()
	if err := putLocal(tx, pomoKey, run); err != nil {
		return s.explain("存不了", err)
	}
	var was []pomo.Done
	var body string
	if tx.QueryRow("SELECT body FROM local WHERE id = ?", moonsKey).Scan(&body) == nil {
		if err := json.Unmarshal([]byte(body), &was); err != nil {
			return err
		}
	}
	all := pomo.Merge(was, more)
	if len(all) > len(was) {
		if err := putLocal(tx, moonsKey, all); err != nil {
			return s.explain("存不了", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return s.explain("存不了", err)
	}
	if len(all) > len(was) {
		s.later()
	}
	return nil
}

// sky 是 iCloud 里一台 Mac 的小月亮。
type sky struct {
	Format int         `json:"format"`
	Moons  []pomo.Done `json:"moons"`
}

func (c Cloud) skies() string { return filepath.Join(c.Folder, "moons") }

// moons 和 iCloud 里别的 Mac 对一次小月亮。对不成不要紧，下次再对，也不算数据没同步成。
func (s *Service) moons(wait time.Duration) {
	_, mine, err := s.Pomo()
	if err != nil {
		return
	}
	c := s.cloud
	own := filepath.Join(c.skies(), c.Device+".json")
	found, err := within(wait, func() (map[string][]pomo.Done, error) { return c.readMoons() })
	if err == nil {
		all := mine
		for _, id := range slices.Sorted(maps.Keys(found)) {
			all = pomo.Merge(all, found[id])
		}
		if len(all) > len(mine) {
			// 读文件的时候可能又做完了一个，所以要重新接一遍
			err = s.addMoons(all)
		}
		// 自己那份只写自己知道的，写过就不再写
		if err == nil && len(all) > 0 && len(found[c.Device]) < len(all) {
			_, err = within(wait, func() (int, error) { return 0, writeJSON(own, sky{Format: 1, Moons: all}) })
		}
	}
	why := ""
	if err != nil {
		why = err.Error()
	}
	if why != "" && why != s.moonless {
		log.Printf("小月亮没有同步成：%v", err)
	}
	s.moonless = why
}

func (s *Service) addMoons(more []pomo.Done) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	db, err := s.store()
	if err != nil {
		return err
	}
	var was []pomo.Done
	if err := db.local(moonsKey, &was); err != nil {
		return err
	}
	return db.setLocal(moonsKey, pomo.Merge(was, more))
}

// readMoons 读出每台 Mac 的小月亮。读不出的那台先跳过。
func (c Cloud) readMoons() (map[string][]pomo.Done, error) {
	out := map[string][]pomo.Done{}
	found, err := os.ReadDir(c.skies())
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	for _, f := range found {
		if c.fetch(c.skies(), f.Name()) || strings.HasPrefix(f.Name(), ".") || filepath.Ext(f.Name()) != ".json" {
			continue
		}
		b, err := os.ReadFile(filepath.Join(c.skies(), f.Name()))
		var got sky
		if err != nil || json.Unmarshal(b, &got) != nil || got.Format > 1 {
			continue
		}
		out[strings.TrimSuffix(f.Name(), ".json")] = got.Moons
	}
	return out, nil
}
