package session

import (
	_ "embed"
	"encoding/json"
	"errors"
	"time"

	"moon-workspace/internal/domain"
	"moon-workspace/internal/workbench"
)

// Trouble 是没存上。Stale 是别处改过数据，不会再写，只能重新载入。
type Trouble struct {
	Why   string
	Stale bool
}

// waiting 是还没有数据，iCloud 里那份又没读到：那边可能有，要等，或者由人决定不等。
type waiting struct{ why string }

func (w waiting) Error() string { return w.why }

//go:embed seed.json
var seed []byte

// Seed 是正式版第一次打开时的内容。
func Seed(time.Time) *domain.Bench {
	var rows []struct{ Table, ID, Body string }
	if err := json.Unmarshal(seed, &rows); err != nil {
		panic(err)
	}
	all := make([]domain.Stored, len(rows))
	for i, r := range rows {
		all[i] = domain.Stored(r)
	}
	wb, err := domain.FromRows(all)
	if err != nil {
		panic(err)
	}
	return wb
}

func write(d Data, rev int64, diff domain.Diff) (workbench.Saved, error) {
	put, del := make([]workbench.Row, len(diff.Put)), make([]workbench.Key, len(diff.Del))
	for i, r := range diff.Put {
		put[i] = workbench.Row(r)
	}
	for i, r := range diff.Del {
		del[i] = workbench.Key{Table: r.Table, ID: r.ID}
	}
	return d.Save(rev, put, del)
}

// open 读出工作台，在后台调。空的就放进自带的内容。anyway 是不等 iCloud 里的那份，直接开始。
func open(w *World, anyway bool, now time.Time) (*domain.Bench, int64, error) {
	// 读完到写回之间，另一个窗口可能抢先改了，那就用它的，重新来
	for range 5 {
		s, err := w.Data.Load()
		if err != nil {
			return nil, 0, err
		}
		if s.Rev == 0 {
			if s.Waiting != "" && !anyway {
				return nil, 0, waiting{s.Waiting}
			}
			wb := w.Fresh(now)
			r, err := write(w.Data, 0, domain.DiffOf(nil, wb))
			if err != nil {
				return nil, 0, err
			}
			if r.Conflict {
				continue
			}
			return wb, r.Rev, w.Data.Seeded(r.Rev)
		}
		rows := make([]domain.Stored, len(s.Rows))
		for i, r := range s.Rows {
			rows[i] = domain.Stored(r)
		}
		wb, err := domain.FromRows(rows)
		if err != nil {
			return nil, 0, err
		}
		if !domain.IsOld(rows) {
			return wb, s.Rev, nil
		}
		// 换过写法的马上存回去。整个库在换之前由 workbench 另存了一份
		r, err := write(w.Data, s.Rev, domain.CatchUp(rows, wb))
		if err != nil {
			return nil, 0, err
		}
		if !r.Conflict {
			return wb, r.Rev, nil
		}
	}
	return nil, 0, errors.New("数据一直在别处改，没有打开")
}

// again 是没存上时，隔多久自己再试一次。
const again = 5 * time.Second

var errUnsaved = errors.New("有改动还没存上")

// keeper 把改动一份一份存下去。存的时候又改了，存完接着存最新的。
type keeper struct {
	w           *World
	rev         int64
	saved, want *domain.Bench
	busy, stale bool
	retry       func() // 取消下一次重试
	waiting     []func(error)
	report      func(*Trouble)
}

func (k *keeper) save(wb *domain.Bench) {
	k.want = wb
	k.push()
}

func (k *keeper) push() {
	if k.busy || k.stale {
		return
	}
	if k.retry != nil {
		k.retry()
		k.retry = nil
	}
	if k.want == k.saved {
		k.done(nil)
		return
	}
	type result struct {
		workbench.Saved
		none bool
		err  error
	}
	from, to, rev := k.saved, k.want, k.rev
	k.busy = true
	away(k.w, func() (r result) {
		d := domain.DiffOf(from, to)
		// 只换了今天的安排，那个不进数据库
		if r.none = len(d.Put)+len(d.Del) == 0; !r.none {
			r.Saved, r.err = write(k.w.Data, rev, d)
		}
		return r
	}, func(r result) {
		k.busy = false
		switch {
		case r.err != nil:
			k.report(&Trouble{Why: r.err.Error()})
			k.retry = k.w.after(again, k.push)
			k.done(errUnsaved)
		case r.Conflict:
			k.stale = true
			k.report(&Trouble{Stale: true})
			k.done(errUnsaved)
		default:
			if !r.none {
				k.rev = r.Rev
			}
			k.saved = to
			k.report(nil)
			k.push()
		}
	})
}

func (k *keeper) done(err error) {
	all := k.waiting
	k.waiting = nil
	for _, f := range all {
		f(err)
	}
}

// settled 等改动都存完。存不上就给出原因。换数据以前先等它，免得丢掉刚改的。
func (k *keeper) settled(done func(error)) {
	if k.stale {
		if k.want == k.saved {
			done(nil)
		} else {
			done(errUnsaved)
		}
		return
	}
	k.waiting = append(k.waiting, done)
	k.push()
}
