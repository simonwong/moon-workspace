package session

import (
	"time"

	"moon-workspace/internal/domain"
	"moon-workspace/internal/workbench"
)

// IsStuck 是同步要人管的：两边都改过，或者一个小时了还没同步成。断一会儿网不算。
func IsStuck(s *workbench.Sync, now time.Time) bool {
	return s != nil && (s.State == "split" || s.State == "failed" && s.Since != "" && now.Sub(domain.At(s.Since)) > time.Hour)
}

// swap 在换数据前先存完，换完重新打开。
func (s *Session) swap(change func() (reopen bool, err error), done func(error)) {
	s.root.Still.Set(true)
	stop := func(err error) {
		s.root.Still.Set(false)
		done(err)
	}
	s.keep.settled(func(err error) {
		if err != nil {
			stop(err)
			return
		}
		type result struct {
			reopen bool
			err    error
		}
		away(s.w, func() result { ok, err := change(); return result{ok, err} }, func(r result) {
			if r.err != nil || !r.reopen {
				stop(r.err)
				return
			}
			s.gone = true
			done(nil)
			s.root.Start(false)
		})
	})
}

// swapSync 换成 keep 说的那份。
func (s *Session) swapSync(keep string, done func(workbench.Sync, error)) {
	var got workbench.Sync
	s.swap(func() (bool, error) {
		got = s.w.Data.Sync(keep)
		return got.State == "ok", nil
	}, func(err error) { done(got, err) })
}

// LookSync 和 iCloud 对一次。改完由 workbench 自己写出去，这里管收：
// 别的 Mac 更新了就等手上没事时换上；两边都改过不换，交给人选。
func (s *Session) LookSync() {
	if s.looking || s.gone {
		return
	}
	s.looking = true
	away(s.w, func() workbench.Sync { return s.w.Data.Sync("") }, func(got workbench.Sync) {
		s.looking = false
		// 顺带对了一次小月亮
		s.root.Pomo.refresh()
		if s.gone {
			return
		}
		busy := s.ai.Busy() || s.ai.Waiting() || s.ai.Squeezing != "" || s.Writing()
		if got.State != "newer" || busy {
			s.Sync.Set(&got)
			return
		}
		s.looking = true
		s.swapSync("newer", func(got workbench.Sync, err error) {
			s.looking = false
			// 有改动没存上，底下已经有提示；下一轮再看
			if err == nil {
				s.Sync.Set(&got)
			}
		})
	})
}

func (s *Session) syncing(work func() (workbench.Sync, error), done func(error)) {
	var got workbench.Sync
	away(s.w, func() (err error) { got, err = work(); return err }, func(err error) {
		if err == nil {
			s.Sync.Set(&got)
		}
		done(err)
	})
}

// SetSync 开关同步。
func (s *Session) SetSync(on bool, done func(error)) {
	s.syncing(func() (workbench.Sync, error) { return s.w.Data.SetSync(on) }, done)
}

// ForgetMac 不再等一台 Mac：它的文件读不出，一直挡着。
func (s *Session) ForgetMac(device string, done func(error)) {
	s.syncing(func() (workbench.Sync, error) { return s.w.Data.Forget(device) }, done)
}

// KeepSync 是两边都改过，留哪一份：mine 或 theirs。
func (s *Session) KeepSync(which string, done func(error)) {
	s.swapSync(which, func(got workbench.Sync, err error) {
		if err == nil {
			s.Sync.Set(&got)
		}
		done(err)
	})
}

// Restore 换回一份备份。tell 是换好以后说什么。
func (s *Session) Restore(name, tell string, done func(error)) {
	s.swap(func() (bool, error) {
		undo, err := s.w.Data.Restore(name)
		if err == nil {
			s.w.post(func() {
				// 撤销一次恢复，就不再接着说能撤销
				if s.place.Restored = nil; tell != "" {
					s.place.Restored = &Restored{Tell: tell, Undo: undo}
				}
			})
		}
		return err == nil, err
	}, done)
}

// Backups 列出备份，和今天为什么没有备份成。
func (s *Session) Backups(done func(all []workbench.Backup, trouble string, err error)) {
	type result struct {
		all []workbench.Backup
		why string
		err error
	}
	away(s.w, func() (r result) {
		r.all, r.err = s.w.Data.Backups()
		r.why = s.w.Data.BackupTrouble()
		return r
	}, func(r result) { done(r.all, r.why, r.err) })
}
