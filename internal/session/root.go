package session

import (
	"errors"
	"log"
	"time"

	"github.com/egoist/mygo/ui"
	"moon-workspace/internal/workbench"
)

// Failure 是数据没有打开。Waiting 是在等 iCloud 里的那份。
type Failure struct {
	Why     string
	Waiting bool
}

// Root 管打开和换一份数据。数据读到了才有 Session；读不到就说明原因，绝不拿空白的顶上。
type Root struct {
	World *World
	// Session 是正开着的工作台，换了一份数据就换一个新的
	Session *ui.Signal[*Session]
	Failure *ui.Signal[*Failure]
	// Still 是正在换一份数据：这时说的话、按的键会落到旧的那份上，先都不收
	Still *ui.Signal[bool]
	// Pomo 是番茄钟。它不跟着数据换：换上另一台 Mac 的数据时照样走
	Pomo  *Pomo
	place *Place
	turn  int
	// name 是你填的称呼，account 是没填时用的账户名。known 是已经问到了
	name    *ui.Signal[string]
	account string
	known   bool
	// quick 让接下来的变化直接到位
	quick func()
	// before 是工作台还没打开时来的命令，打开了再做
	before []string
}

// NewRoot 准备好，等窗口出来再打开数据。
func NewRoot(w World) *Root {
	return &Root{
		Pomo: newPomo(&w), World: &w, Session: ui.NewSignal[*Session](nil), Failure: ui.NewSignal[*Failure](nil), Still: ui.NewSignal(false), name: ui.NewSignal(""),
		place: &Place{Stack: []Route{{Page: Home}}, Drafts: map[string]string{}},
	}
}

// Mount 在窗口的视图里调一次：接上它的时钟和主线，开始读数据。
func (r *Root) Mount() {
	c := ui.Current()
	hidden, active := c.WindowHidden(), c.WindowActive()
	w := r.World
	w.post, w.after, w.now = c.Post, c.After, c.Now
	w.hidden, w.active = hidden.Peek, active.Peek
	r.quick = c.DisableAnimations
	r.Start(false)
	ui.Watch(active.Get, func(on, was bool) {
		if on {
			r.Pomo.check()
		}
		if s := r.Session.Peek(); on && s != nil {
			s.returned()
		}
	})
}

// Wake 是电脑刚醒：睡着时到点的，马上说。
func (r *Root) Wake() {
	if r.World.post != nil {
		r.World.post(r.Pomo.check)
	}
}

// Start 打开数据。anyway 是不等 iCloud 里的那份，直接开始。
func (r *Root) Start(anyway bool) {
	r.turn++
	mine, now, known := r.turn, r.World.now(), r.known
	type result struct {
		s             *keeper
		name, account string
		err, unnamed  error
		pomo          kept
	}
	away(r.World, func() (v result) {
		wb, rev, err := open(r.World, anyway, now)
		if err == nil {
			v.pomo = readPomo(r.World.Data)
		}
		v.s, v.err = &keeper{w: r.World, rev: rev, saved: wb, want: wb}, err
		if err == nil && !known {
			v.name, v.unnamed = r.World.Data.Name()
			if r.World.Who != nil {
				v.account = r.World.Who()
			}
		}
		return v
	}, func(v result) {
		// 换掉的那份再说什么都不作数
		if mine != r.turn {
			return
		}
		r.Still.Set(false)
		if old := r.Session.Peek(); old != nil {
			old.leave()
		}
		if v.err != nil {
			var w waiting
			isWaiting := errors.As(v.err, &w)
			if !isWaiting {
				log.Printf("数据没有打开：%v", v.err)
			}
			r.Session.Set(nil)
			r.Failure.Set(&Failure{Why: v.err.Error(), Waiting: isWaiting})
			return
		}
		r.unsaved(false)
		if !known {
			r.name.Set(v.name)
			r.account, r.known = v.account, v.unnamed == nil
		}
		if v.unnamed != nil {
			log.Printf("称呼没有读出来：%v", v.unnamed)
		}
		s := newSession(r, v.s)
		r.Failure.Set(nil)
		r.Session.Set(s)
		r.Pomo.open(v.pomo)
		all := r.before
		r.before = nil
		for _, name := range all {
			s.Command(name)
		}
	})
}

func (r *Root) unsaved(on bool) {
	if r.World.Unsaved != nil {
		r.World.Unsaved(on)
	}
}

// Saving 说有改动还没写完。
func (r *Root) Saving() bool {
	s := r.Session.Peek()
	return s != nil && s.keep.busy || r.Pomo.busy
}

// Command 是菜单栏和通知来的命令。在主线上调。菜单的快捷键也走这里，所以直接到位，不等动画。
func (r *Root) Command(name string) {
	if s := r.Session.Peek(); s != nil {
		r.quick()
		s.Command(name)
	} else if name != "undo" && name != "unsaved" {
		r.before = append(r.before, name)
	}
}

// Synced 是后台和 iCloud 对过以后的结果。
func (r *Root) Synced(got workbench.Sync) {
	if s := r.Session.Peek(); s != nil && !s.gone {
		s.Sync.Set(&got)
	}
}

// Rescue 列出打不开时能恢复的备份。
func (r *Root) Rescue(done func([]workbench.Backup)) {
	away(r.World, func() []workbench.Backup { all, _ := r.World.Data.Rescue(); return all }, done)
}

// Recover 在打不开时换回一份备份，换好就重新打开。
func (r *Root) Recover(name string, done func(error)) {
	away(r.World, func() error { _, err := r.World.Data.Restore(name); return err }, func(err error) {
		done(err)
		if err == nil {
			r.Start(false)
		}
	})
}

// Now 是窗口的时间。
func (r *Root) Now() time.Time { return r.World.now() }
