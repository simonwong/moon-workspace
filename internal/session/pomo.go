package session

import (
	"log"
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"
	"moon-workspace/internal/domain"
	"moon-workspace/internal/pomo"
)

// Pomo 是番茄钟在应用里的样子：什么时候核对、存在哪、什么时候叫人。规则在 internal/pomo。
type Pomo struct {
	w     *World
	clock pomo.Clock

	// Run 是正在走的那个，Moons 是完成的全部小月亮，Left 是还剩几分钟
	Run   *ui.Signal[pomo.Running]
	Moons *ui.Signal[[]pomo.Done]
	Left  *ui.Signal[int]
	// Rested 是刚歇好，还没说接不接着做
	Rested *ui.Signal[bool]
	// Asked 加一，焦点就到“歇不歇”那句的按钮上；Called 加一，就打开番茄钟的面板
	Asked, Called *ui.Signal[int]

	last Turn
	stop func()
	// known 说读过上次存下的了
	known, busy, dirty bool
	wasRest            bool
}

// Turn 是最近一次专注结束：水照它退下去。Rose 是升起来的那枚，中途停下的没有。
type Turn struct {
	At    time.Time
	Was   pomo.Running
	Level float64
	Rose  string
}

func newPomo(w *World) *Pomo {
	return &Pomo{
		w: w, Run: ui.NewSignal(pomo.Running{}), Moons: ui.NewSignalFunc[[]pomo.Done](nil, nil), Left: ui.NewSignal(0),
		Rested: ui.NewSignal(false), Asked: ui.NewSignal(0), Called: ui.NewSignal(0), stop: func() {},
	}
}

type kept struct {
	run   pomo.Running
	moons []pomo.Done
	err   error
}

func readPomo(d Data) (k kept) {
	k.run, k.moons, k.err = d.Pomo()
	return k
}

// open 接上存下来的。只有第一次接着走，之后换了数据也只补小月亮。
func (p *Pomo) open(k kept) {
	if k.err != nil {
		log.Printf("番茄钟没有读出来：%v", k.err)
		return
	}
	p.clock.Done = pomo.Merge(p.clock.Done, k.moons)
	if !p.known {
		p.known = true
		p.clock.Run = k.run
		if k.run.State == pomo.Focus || k.run.State == pomo.Rest {
			p.awake(true)
		}
	}
	p.check()
}

// refresh 补上另一台 Mac 的小月亮。
func (p *Pomo) refresh() {
	if p.known {
		away(p.w, func() kept { return readPomo(p.w.Data) }, p.open)
	}
}

func (p *Pomo) show() {
	p.Run.Set(p.clock.Run)
	if len(p.Moons.Peek()) != len(p.clock.Done) {
		p.Moons.Set(p.clock.Done)
	}
	p.Left.Set(p.clock.Run.Minutes(p.w.now()))
}

// check 核对一次。定时器、醒来、回到窗口，都走这里。
func (p *Pomo) check() {
	if !p.known {
		return
	}
	p.stop()
	p.stop = func() {}
	now, was := p.w.now(), p.clock.Run
	over, late, next := p.clock.Check(now)
	if over != pomo.Idle {
		p.over(over, was, now, late)
	}
	if next > 0 {
		p.stop = p.w.after(next, p.check)
	}
	p.show()
}

func (p *Pomo) over(what pomo.State, was pomo.Running, now time.Time, late time.Duration) {
	switch what {
	case pomo.Focus:
		p.turn(was, now, p.clock.Done[len(p.clock.Done)-1].ID)
		body := "多了一枚小月亮，歇 " + strconv.Itoa(p.Break()) + " 分钟吧。"
		if late >= time.Minute {
			// 睡着时到的点
			body = domain.Clock(domain.Stamp(was.Ends), now) + "就到了。" + body
		}
		p.ring("到点了", body)
	case pomo.Rest:
		p.Rested.Set(true)
		p.wasRest = true
		p.ring("歇好了", "想接着做，就再来一个。")
	}
	p.awake(false)
	p.save()
}

func (p *Pomo) turn(was pomo.Running, now time.Time, rose string) {
	p.last = Turn{At: now, Was: was, Level: was.Part(now), Rose: rose}
}

// Last 是最近一次专注怎么结束的。
func (p *Pomo) Last() Turn { return p.last }

func (p *Pomo) ring(title, body string) {
	if p.w.Ring != nil {
		p.w.Ring(title, body)
	}
}

func (p *Pomo) awake(on bool) {
	if p.w.Awake != nil {
		p.w.Awake(on)
	}
}

// Break 是这时去歇，歇几分钟。
func (p *Pomo) Break() int { return int(p.clock.Break(p.w.now()) / time.Minute) }

func (p *Pomo) start(space, task string) {
	if !p.known || !p.clock.Start(p.w.now(), space, task) {
		return
	}
	// 人在的时候先问让不让发通知，到点才叫得到
	if p.w.Allow != nil {
		p.w.Allow()
	}
	p.changed(true)
}

// Rest 去休息。
func (p *Pomo) Rest() {
	if p.clock.Rest(p.w.now()) {
		p.changed(true)
	}
}

// Hold 停一停，Go 接着走。
func (p *Pomo) Hold() {
	if p.clock.Hold(p.w.now()) {
		p.changed(false)
	}
}

func (p *Pomo) Go() {
	if p.clock.Go(p.w.now()) {
		p.changed(true)
	}
}

// Stop 停下：专注中的作废，到点和休息就是不歇了。
func (p *Pomo) Stop() {
	now, was := p.w.now(), p.clock.Run
	p.clock.Stop()
	if was.State == pomo.Focus || was.State == pomo.Held {
		p.turn(was, now, "")
	}
	p.changed(false)
}

func (p *Pomo) changed(on bool) {
	p.Rested.Set(false)
	p.wasRest = false
	p.awake(on)
	p.save()
	p.check()
}

// openPomo 是菜单栏里的“番茄钟”：打开那个小面板。
func (s *Session) openPomo() { s.Pomo().Called.Update(func(n int) int { return n + 1 }) }

// answerPomo 是点了到点的通知：回到问歇不歇、接不接着做的那句。
func (s *Session) answerPomo() {
	p := s.Pomo()
	if p.Run.Peek().State == pomo.Idle && p.wasRest {
		p.Rested.Set(true)
	}
	p.Asked.Update(func(n int) int { return n + 1 })
}

// Pomo 是番茄钟。
func (s *Session) Pomo() *Pomo { return s.root.Pomo }

// StartPomo 开始专注。记下做的是哪件：正看着的任务，不然就是这时建议先做的那件。
func (s *Session) StartPomo() {
	task := ""
	if t := ui.Untrack(s.PomoTask); t != nil {
		task = t.ID
	}
	s.Pomo().start(s.Space().ID, task)
}

// PomoTask 是这时开始，会记在哪件上。
func (s *Session) PomoTask() *domain.Task {
	if t := s.Task(); t != nil {
		return t
	}
	return s.Bench.Get().Front(s.Space().ID, s.Now.Get())
}

// Moons 是眼前这个空间今天的小月亮，照完成的先后。
func (s *Session) Moons() (out []pomo.Done) {
	space := s.Space().ID
	for _, d := range pomo.Today(s.Pomo().Moons.Get(), s.Now.Get()) {
		if d.Space == space {
			out = append(out, d)
		}
	}
	return out
}

// save 记下眼下的样子。一次只存一份，存的时候又变了，存完接着存最新的；存不上过一会儿再试。
func (p *Pomo) save() {
	p.dirty = true
	if p.busy {
		return
	}
	p.busy, p.dirty = true, false
	run, all := p.clock.Run, p.clock.Done
	away(p.w, func() error { return p.w.Data.KeepPomo(run, all) }, func(err error) {
		p.busy = false
		if err != nil {
			log.Printf("番茄钟没有存上：%v", err)
			p.w.after(again, p.save)
		} else if p.dirty {
			p.save()
		}
	})
}
