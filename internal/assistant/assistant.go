package assistant

import (
	"context"
	"encoding/json"
	"math"
	"strings"
	"time"

	"moon-workspace/internal/domain"
)

const (
	// 实际数是估计的几倍。再低就是估计本身错了
	minScale, maxScale = 0.4, 2.5
	// actFor：改动一瞬间就完成，留够时间让人看见
	actFor = 900 * time.Millisecond
	// freshFor：问了这么久还没答完的，重开后不自己接着问，等人点重试
	freshFor = 30 * time.Minute
	// keepEvery：边说边存，隔多久存一次
	keepEvery = 2 * time.Second
	// version：存下的清单是哪一版写的。AI 改东西的写法变了就换一个，旧写法的接不上
	version = "go 1"
	goOnAsk = "（刚才断了。上面说「已改」的都已经生效，不要再做一遍。把没说完的说完；没有要说的就回一个句号。）"
	none    = "没有改动。"
)

// Link 是接上 AI 没有。
type Link int

const (
	// Unsure 是还不知道
	Unsure Link = iota
	Off
	On
)

// Live 是正在答的一句。
type Live struct {
	ID, SpaceID string
	Talk        Talk
}

// kept 是没答完的那句，存在本机，重开后接着
type kept struct {
	ID      string `json:"id"`
	SpaceID string `json:"spaceId"`
	About   string `json:"about,omitempty"`
	At      int64  `json:"at"`
	// Asked 是那句话什么时候说的。换过数据以后，同一个编号可能是另一句
	Asked string `json:"asked"`
	// Tell 是存的时候这句话已经改了什么。和工作台里的对不上，就是存过以后又改了：改动做没做，只看工作台
	Tell   string  `json:"tell,omitempty"`
	Reply  string  `json:"reply,omitempty"`
	Said   string  `json:"said"`
	Paused *Paused `json:"paused,omitempty"`
	// Seen 是列清单时 AI 看到的背景和说明。重开后点头，还照这个比
	Seen *Seen  `json:"seen,omitempty"`
	By   string `json:"by,omitempty"`
}

// Keys 是接 AI 的那头，见 gemini.Gemini。
type Keys interface {
	Model
	Connected() (bool, error)
	Shared() bool
	Connect(key string) error
	Disconnect() error
}

// Notes 是本机存东西的地方，见 workbench.Service。
type Notes interface {
	Model() (string, error)
	SetModel(id string) error
	Talk() (string, error)
	KeepTalk(body string) error
}

// Host 是用它的那头。都在主线上调。
type Host struct {
	Bench  func() *domain.Bench
	Commit func(*domain.Bench)
	// Settled 在答完、没答完、要点头时调
	Settled func(Live)
	// Saved 等改动都存进去了再回来，在后台调
	Saved func()
	// Changed 说该重画了
	Changed func()
	// Post 把一件事排到主线上
	Post func(func())
	Now  func() time.Time
}

// Assistant 是对话里的 AI：接上没有、正在答哪一句。答案和改动都写回工作台，这里只留正在进行的。
// 除了收发，都在主线上。
type Assistant struct {
	Link   Link
	Shared bool // 密钥会同步到其他 Mac
	Live   *Live
	// Acting 是刚动手改了工作台
	Acting bool
	// Squeezing 是正在压哪个空间的对话；Stuck 是各空间上一次为什么没压成
	Squeezing string
	Stuck     map[string]string
	// Picked 是选了哪个型号，空的就用默认的
	Picked string

	host    Host
	keys    Keys
	notes   Notes
	scale   float64
	acted   int
	talking *Conversation
	kept    *kept
	queue   chan func()
	resumed bool
	left    bool
}

// New 问一声接上没有，接上了就把上次没答完的接着答。
func New(host Host, keys Keys, notes Notes) *Assistant {
	a := &Assistant{host: host, keys: keys, notes: notes, scale: 1, Stuck: map[string]string{}, queue: make(chan func(), 64)}
	go func() {
		// 一次一次存，先后不乱
		for f := range a.queue {
			f()
		}
	}()
	go func() {
		model, _ := notes.Model()
		on, err := keys.Connected()
		shared := keys.Shared()
		host.Post(func() {
			a.Picked, a.Shared = model, shared
			a.link(on && err == nil)
		})
	}()
	return a
}

func (a *Assistant) link(on bool) {
	if a.left {
		return
	}
	a.Link = Off
	if on {
		a.Link = On
		a.resume()
	}
	a.host.Changed()
}

// Look 再问一声接上没有：密钥可能是别的 Mac 刚填的，或者刚移除的。
func (a *Assistant) Look() {
	if !a.Shared {
		return
	}
	go func() {
		if on, err := a.keys.Connected(); err == nil {
			a.host.Post(func() {
				if (a.Link == On) != on {
					a.link(on)
				}
			})
		}
	}()
}

func (a *Assistant) model() string {
	if a.Picked == "" {
		return Default
	}
	return a.Picked
}

// Busy 是正在答；Waiting 是有清单等着点头。
func (a *Assistant) Busy() bool    { return a.Live != nil && a.Live.Talk.State == Running }
func (a *Assistant) Waiting() bool { return a.Live != nil && a.Live.Talk.State == Asking }

// keep：答完要等改动和答案都存进去了才清掉
func (a *Assistant) keep(k *kept) {
	a.kept = k
	if a.left {
		return
	}
	body := ""
	if k != nil {
		body = domain.Encode(k)
	}
	a.queue <- func() {
		if k == nil {
			a.host.Saved()
		}
		_ = a.notes.KeepTalk(body)
	}
}

// resume 重开以后接着上次没答完的
func (a *Assistant) resume() {
	if a.resumed {
		return
	}
	a.resumed = true
	go func() {
		body, err := a.notes.Talk()
		if err != nil || body == "" {
			return
		}
		a.host.Post(func() { a.pickUp(body) })
	}()
}
func (a *Assistant) pickUp(body string) {
	var k kept
	if a.talking != nil || a.left {
		return
	}
	if json.Unmarshal([]byte(body), &k) != nil {
		// 清单是另一种写法的，别的还认得
		var old struct {
			ID, SpaceID, About, Asked, Tell, Reply, Said string
			At                                           int64
		}
		if json.Unmarshal([]byte(body), &old) != nil {
			a.keep(nil)
			return
		}
		k = kept{ID: old.ID, SpaceID: old.SpaceID, About: old.About, At: old.At, Asked: old.Asked, Tell: old.Tell, Reply: old.Reply, Said: old.Said}
	}
	if k.By != version {
		k.Paused = nil
	}
	wb := a.host.Bench()
	e := wb.Entry(k.ID)
	// 那句话没了、撤销了、已经答完了，就没有可接的
	if e == nil || e.At != k.Asked || e.Undone || e.Reply != k.Reply || wb.Spaces.Get(k.SpaceID) == nil {
		a.keep(nil)
		return
	}
	if (k.Paused == nil || e.Tell != k.Tell) && a.host.Now().UnixMilli()-k.At > freshFor.Milliseconds() {
		if k.Said != "" {
			a.host.Commit(domain.Answered(wb, k.ID, k.Said, "应用退出时还没答完"))
		}
		a.keep(nil)
		return
	}
	a.start(k.ID, k.SpaceID, k.About, &k)
}

// Leave 在换了一份数据、或者要退出时放手，由新的来接。
func (a *Assistant) Leave() {
	a.left = true
	if a.talking != nil {
		a.talking.Leave()
	}
}

// Start 回答已经记下的一句原话。没答完的再来一次也走这里：改过的不重做，只把话说完。
func (a *Assistant) Start(id, spaceID, about string) { a.start(id, spaceID, about, nil) }

func (a *Assistant) start(id, spaceID, about string, from *kept) {
	at, now := a.host.Bench(), a.host.Now()
	space, asked := at.Spaces.Get(spaceID), at.Entry(id)
	if space == nil || asked == nil {
		return
	}
	if a.talking != nil {
		a.talking.Stop()
	}
	changed := asked.Tell != "" && !asked.Undone
	// goOn：断开以前改动已经做了，只差把话说完
	goOn := changed && (from == nil || asked.Tell != from.Tell)
	before := ""
	if from != nil {
		before = from.Said
	} else if goOn {
		before = asked.Reply
	}
	var paused *Paused
	if from == nil {
		a.keep(&kept{ID: id, SpaceID: spaceID, About: about, At: now.UnixMilli(), Asked: asked.At, Reply: asked.Reply, Said: before})
	} else {
		a.kept = from
		if !goOn {
			paused = from.Paused
		}
	}
	first := ""
	text := SaidOn(asked, now) + asked.Text
	history := History(at, spaceID, now, id)
	if goOn {
		first = before
		history = append(history, Said{false, text}, Said{true, join("\n", before, "（已改："+asked.Tell+"）")})
		text = goOnAsk
	}
	a.Live = &Live{id, spaceID, Talk{Text: first}}
	a.host.Changed()

	system := Brief(at, space, about, now)
	wrote := now
	seen := SeenOf(at, spaceID, about)
	if paused != nil && from.Seen != nil {
		seen = *from.Seen
	}
	try := func(cs []Change) Trial { return Try(a.host.Bench(), spaceID, id, cs, a.host.Now(), &seen) }
	entry := func() *domain.Entry { return a.host.Bench().Entry(id) }

	job := Job{
		Model: a.model(), System: system, History: history, Text: text, Paused: paused, Changed: changed, Said: first,
		Change: func(cs []Change) Outcome {
			r := try(cs)
			if !r.OK() {
				return Outcome{Why: r.Why}
			}
			seen = r.Seen
			next := r.Bench
			// 说过不用，后来又改成了
			if e := next.Entry(id); e != nil && strings.HasSuffix(e.Reply, none) {
				next = domain.Answered(next, id, domain.Trim(strings.TrimSuffix(e.Reply, none)), "")
			}
			a.host.Commit(next)
			a.act()
			return Outcome{OK: true, Tell: r.Tell}
		},
		Preview: try,
		IsBig:   func(c Change) bool { return IsBig(a.host.Bench(), spaceID, c) },
		Counted: func(n int) {
			guess := Tokens(tools) + Tokens(system) + Tokens(text)
			for _, m := range history {
				guess += Tokens(m.Text)
			}
			a.scale = math.Min(maxScale, math.Max(minScale, float64(n)/guess))
		},
	}
	var conv *Conversation
	conv = Start(job, a.keys, a.host.Post, func(t Talk) {
		if a.talking != conv && t.State != Finished {
			return
		}
		e := entry()
		tell := ""
		if e != nil {
			tell = e.Tell
		}
		mine := a.kept
		if mine != nil && mine.ID != id {
			mine = nil
		}
		if mine != nil {
			// 点了头但还没改成的，清单先留着
			k := *mine
			moved := tell != k.Tell
			if t.State == Asking {
				k.Tell, k.Said, k.Paused, k.Seen, k.By = tell, t.Text, conv.Pause(), &seen, version
				a.keep(&k)
			} else if t.State == Running && (k.Paused == nil || moved) && a.host.Now().Sub(wrote) > keepEvery {
				wrote = a.host.Now()
				k.Said = t.Text
				a.keep(&k)
			}
		}
		if e != nil {
			reply := t.Text
			if reply == "" {
				reply = e.Reply
			}
			if t.State == Failed {
				a.host.Commit(domain.Answered(a.host.Bench(), id, reply, t.Why))
			} else if t.State == Finished && (t.Text != "" || tell != asked.Tell) {
				a.host.Commit(domain.Answered(a.host.Bench(), id, reply, ""))
			}
		}
		// 说话的空间被删了、并走了，话已经跟到别处
		next := Live{id, spaceID, t}
		if a.host.Bench().Spaces.Get(spaceID) == nil && e != nil {
			next.SpaceID = e.SpaceID
		}
		if a.Live == nil || a.Live.ID == id {
			a.Live = &next
			if t.State == Finished {
				a.Live = nil
			}
		}
		if t.State != Running {
			a.host.Settled(next)
		}
		if mine != nil && (t.State == Finished || t.State == Failed) {
			a.keep(nil)
		}
		if t.State == Finished {
			// 满了就在答完以后压，不让你等
			wb := a.host.Bench()
			if s := wb.Spaces.Get(spaceID); s != nil && IsFull(wb, s, a.host.Now(), a.scale) {
				a.Squeeze(spaceID, nil)
			}
		}
		a.host.Changed()
	})
	a.talking = conv
}

func (a *Assistant) act() {
	a.Acting = true
	a.acted++
	mine := a.acted
	time.AfterFunc(actFor, func() {
		a.host.Post(func() {
			if a.acted == mine {
				a.Acting = false
				a.host.Changed()
			}
		})
	})
}

// Decide 是看过清单以后怎么选。不用的清单不留，重开后不会再问一遍。
func (a *Assistant) Decide(yes bool) {
	if !a.Waiting() {
		return
	}
	l := *a.Live
	if !yes {
		a.host.Commit(domain.Answered(a.host.Bench(), l.ID, join("\n", l.Talk.Text, none), ""))
		a.keep(nil)
	}
	a.talking.Decide(yes)
}

// Stop 停下正在答的。
func (a *Assistant) Stop() {
	if a.talking != nil {
		a.talking.Stop()
	}
}

// Forget 放下没答上的那句。
func (a *Assistant) Forget() { a.Live = nil; a.host.Changed() }

// Squeeze 把更早的对话压成摘要。没压成就告诉 done 原因，对话原样留着。
func (a *Assistant) Squeeze(spaceID string, done func(why string)) {
	if a.Squeezing != "" {
		return
	}
	a.Squeezing = spaceID
	delete(a.Stuck, spaceID)
	a.host.Changed()
	wb, now, model := a.host.Bench(), a.host.Now(), a.model()
	go func() {
		d, err := Compress(context.Background(), wb, spaceID, now, a.keys, model)
		a.host.Post(func() {
			if a.left {
				return
			}
			a.Squeezing = ""
			why := ""
			if err != nil {
				why = err.Error()
				a.Stuck[spaceID] = why
			} else if d != nil && a.host.Bench().Spaces.Get(spaceID) != nil {
				a.host.Commit(domain.Condense(a.host.Bench(), spaceID, d))
			}
			if done != nil {
				done(why)
			}
			a.host.Changed()
		})
	}()
}

// Arrange 排今天的先后，排好了告诉 done。没排成时 why 能给人看。
func (a *Assistant) Arrange(spaceID string, fresh bool, done func(p *domain.Plan, why string)) {
	wb, now, model := a.host.Bench(), a.host.Now(), a.model()
	space := wb.Spaces.Get(spaceID)
	if space == nil {
		done(nil, "")
		return
	}
	go func() {
		p, err := Arrange(context.Background(), wb, space, now, a.keys, model, fresh)
		a.host.Post(func() {
			if a.left {
				return
			}
			why := ""
			if err != nil {
				why = err.Error()
			}
			done(p, why)
		})
	}()
}

// Meter 是说下一句会带上多少，和现在能压几句。
type Meter struct {
	Load     Load
	Limit    float64
	Foldable int
}

// Meter 照 Google 报过的实际数校准。没接 AI 是 nil。
func (a *Assistant) Meter(wb *domain.Bench, space *domain.Space, about string, now time.Time) *Meter {
	if a.Link != On {
		return nil
	}
	return &Meter{Weigh(wb, space, about, now).times(a.scale), Limit, len(Foldable(wb, space.ID))}
}

// later 在后台做一件会等的事，做完回到主线
func (a *Assistant) later(do func() error, done func(error)) {
	go func() {
		err := do()
		a.host.Post(func() { done(err); a.host.Changed() })
	}()
}

// Pick 换型号，空的是用默认的。
func (a *Assistant) Pick(id string, done func(error)) {
	a.later(func() error { return a.notes.SetModel(id) }, func(err error) {
		if err == nil {
			a.Picked = id
		}
		done(err)
	})
}

// Connect 填上密钥，先问一次 Google，能用才算接上。
func (a *Assistant) Connect(key string, done func(error)) {
	shared := false
	a.later(func() error {
		err := a.keys.Connect(key)
		shared = a.keys.Shared()
		return err
	}, func(err error) {
		if err == nil {
			a.Shared = shared
			a.link(true)
		}
		done(err)
	})
}

// Disconnect 移除密钥，正在答的也停下。
func (a *Assistant) Disconnect(done func(error)) {
	a.Stop()
	a.later(a.keys.Disconnect, func(err error) {
		if err == nil {
			a.link(false)
		}
		done(err)
	})
}
