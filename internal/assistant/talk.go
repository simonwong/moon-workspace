package assistant

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"moon-workspace/internal/domain"
)

// State 是一句话说到哪了。
type State int

const (
	Running State = iota
	// Asking 在等用户点头
	Asking
	Finished
	Failed
)

// Talk 是一句话眼下的样子。
type Talk struct {
	State State
	Text  string
	// Changes 是等着点头的清单
	Changes []string
	// Why 是没答完的原因
	Why string
}

// Outcome 是照着改了以后告诉 AI 的。
type Outcome struct {
	OK   bool   `json:"ok"`
	Tell string `json:"tell,omitempty"`
	Why  string `json:"why,omitempty"`
}

// Paused 是停在等点头那一步时的样子，重开后从这里接着，不用再问一遍。
type Paused struct {
	Contents []content `json:"contents"`
	// Calls 是还没做的几次调用，头一个就是等着点头的；Results 是同一轮里做过的
	Calls   []call   `json:"calls"`
	Results []part   `json:"results,omitempty"`
	Said    []string `json:"said,omitempty"`
	Round   int      `json:"round"`
}

// Job 是要答的一句话。
type Job struct {
	Model   string
	System  string
	History []Said
	Text    string
	// Change 照着改。Preview 说做得成时给用户看的几句话
	Change  func([]Change) Outcome
	Preview func([]Change) Trial
	// IsBig：只有一处，也要先给用户看
	IsBig func(Change) bool
	// Counted：Google 说这句话带上的一共多少 token
	Counted func(int)
	// Paused 是上次停在这里：有清单等着点头
	Paused *Paused
	// Changed：这句话退出以前已经改过了，不能再直接改，只能列清单
	Changed bool
	// Said 是退出以前已经说出来的，接着往下说
	Said string
}

const (
	// rounds 是一句话最多来回几轮
	rounds = 6
	didOne = "这一轮已经改过一处。其余的一次放进 change_many"
)

// Conversation 问一句，直到答完。每一句单独开一轮，前面的话由 History 带上。
// 除了收发在后台，别的都在 post 那条线上做，不用加锁。
type Conversation struct {
	job    Job
	to     Model
	post   func(func())
	report func(Talk)

	contents []content
	calls    []call
	results  []part
	// segments 是已经说出来的几段，live 是正在说的这一轮
	segments []string
	live     *turn
	round    int
	cancel   context.CancelFunc

	now  Talk
	over bool
	// listOnly：改过一处，或者看过清单以后，再改什么都得先列清单
	listOnly string
	// stale：点了头，可是那时已经做不成了
	stale string
	// down：清单没被采纳时已经说了什么。之后没再说别的，就补一句没有改动
	down   string
	isDown bool
	asked  []Change
}

// Start 开始答。post 把一件事排到主线上去做，report 也在那条线上调。
func Start(job Job, to Model, post func(func()), report func(Talk)) *Conversation {
	c := &Conversation{job: job, to: to, post: post, report: report, now: Talk{Text: job.Said}, cancel: func() {}}
	if job.Changed {
		c.listOnly = didOne
	}
	if p := job.Paused; p != nil {
		c.contents, c.calls, c.results, c.segments, c.round = slices.Clone(p.Contents), slices.Clone(p.Calls), slices.Clone(p.Results), slices.Clone(p.Said), p.Round
		post(c.work)
		return c
	}
	for _, m := range job.History {
		who := "user"
		if m.Mine {
			who = "model"
		}
		c.contents = append(c.contents, said(who, m.Text))
	}
	c.contents = append(c.contents, said("user", job.Text))
	post(c.send)
	return c
}

// text：先给的字会一直留着，工具之后再说的另起一段
func (c *Conversation) text() string {
	var out []string
	all := append([]string{c.job.Said}, c.segments...)
	if c.live != nil {
		all = append(all, spoken(c.live.parts)...)
	}
	for _, s := range all {
		// 没话说时模型会回一个句号
		if s = domain.Trim(s); s != "" && s != "。" && s != "." {
			out = append(out, s)
		}
	}
	return strings.ReplaceAll(strings.Join(out, "\n"), "**", "")
}
func spoken(ps []part) (out []string) {
	for _, p := range ps {
		if p.Text != nil && !p.Thought {
			out = append(out, *p.Text)
		}
	}
	return out
}

func (c *Conversation) send() {
	if c.over {
		return
	}
	if c.round >= rounds {
		c.say(Talk{State: Finished, Text: c.text()})
		return
	}
	c.round++
	r := request{Contents: c.contents, System: said("user", c.job.System), Tools: json.RawMessage(tools)}
	r.Config.Thinking = &thinking{"MEDIUM"}
	body, err := json.Marshal(r)
	if err != nil {
		c.say(Talk{State: Failed, Text: c.text(), Why: errOdd.Error()})
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel, c.live = cancel, &turn{}
	t := c.live
	go func() {
		err := c.to.Talk(ctx, c.job.Model, body, func(data []byte) {
			data = slices.Clone(data)
			c.post(func() {
				if !c.over {
					t.take(data)
					c.say(Talk{Text: c.text()})
				}
			})
		})
		c.post(func() {
			cancel()
			if !c.over {
				c.turned(t, err)
			}
		})
	}()
}

// turned 是它说完了一轮
func (c *Conversation) turned(t *turn, err error) {
	if c.round == 1 && t.tokens > 0 && c.job.Counted != nil {
		c.job.Counted(t.tokens)
	}
	if err == nil {
		err = t.wrong()
	}
	if err != nil {
		c.say(Talk{State: Failed, Text: c.text(), Why: err.Error()})
		return
	}
	c.segments, c.live = append(c.segments, spoken(t.parts)...), nil
	c.calls, c.results = nil, nil
	for i, p := range t.parts {
		if p.Call == nil {
			continue
		}
		if p.Call.ID == "" {
			p.Call.ID = fmt.Sprintf("c%d-%d", c.round, i)
		}
		c.calls = append(c.calls, *p.Call)
	}
	if len(c.calls) == 0 {
		c.say(Talk{State: Finished, Text: c.text()})
		return
	}
	c.contents = append(c.contents, content{"model", t.parts})
	c.work()
}

// answer 把头一次调用的结果记下，好还给它
func (c *Conversation) answer(what any) {
	x := c.calls[0]
	c.calls = c.calls[1:]
	c.results = append(c.results, part{Response: &replied{x.ID, x.Name, map[string]string{"content": domain.Encode(what)}}})
}

// work 一次一次照着做，碰到要点头的就停下来等
func (c *Conversation) work() {
	for !c.over && len(c.calls) > 0 {
		x := c.calls[0]
		changes, err := parse(x.Name, x.Args)
		switch {
		case x.Name != "change" && x.Name != "change_many":
			c.answer(Outcome{Why: "没有 " + x.Name + " 这个工具"})
		case err != nil:
			c.answer(Outcome{Why: err.Error()})
		case x.Name == "change":
			// 一次只改一处是规矩，不靠模型自觉
			if c.listOnly != "" {
				c.answer(Outcome{Why: c.listOnly})
			} else if c.job.IsBig(changes[0]) {
				c.answer(Outcome{Why: "这会连带动到很多东西。放进 change_many，先给用户看"})
			} else {
				c.answer(c.change(changes))
			}
		case len(changes) == 1 && c.listOnly == "" && !c.job.IsBig(changes[0]):
			c.answer(Outcome{Why: "只有一处，用 change。都还没改，核对以后重新列一次"})
		default:
			// 做不成的清单不拿给用户看，直接退回去让它改
			if t := c.job.Preview(changes); !t.OK() {
				c.answer(Outcome{Why: t.Why + "。都还没改，核对以后重新列一次"})
			} else {
				c.asked = changes
				c.say(Talk{State: Asking, Text: c.text(), Changes: t.Says})
				return
			}
		}
	}
	if c.over {
		return
	}
	c.contents = append(c.contents, content{"user", c.results})
	c.results = nil
	c.send()
}
func (c *Conversation) change(changes []Change) Outcome {
	r := c.job.Change(changes)
	if r.OK {
		c.listOnly, c.stale, c.isDown = didOne, "", false
	}
	return r
}

func (c *Conversation) say(t Talk) {
	if c.over {
		return
	}
	if t.State == Finished {
		none := ""
		if c.stale != "" {
			none = "没有改动：" + c.stale
		} else if c.isDown && c.down == t.Text {
			none = "没有改动。"
		}
		t.Text = join("\n", t.Text, none)
	}
	if t.State == c.now.State && t.Text == c.now.Text && t.Why == c.now.Why && slices.Equal(t.Changes, c.now.Changes) {
		return
	}
	c.now = t
	c.over = t.State == Finished || t.State == Failed
	c.report(t)
}

// Decide 是用户看过清单以后怎么选。
func (c *Conversation) Decide(yes bool) {
	if c.over || c.now.State != Asking {
		return
	}
	if c.listOnly == "" {
		c.listOnly = "用户刚看过清单。再要改，放进 change_many，先给用户看"
	}
	c.now = Talk{Text: c.now.Text}
	c.report(c.now)
	if yes {
		r := c.change(c.asked)
		if !r.OK {
			c.stale = r.Why
		}
		c.answer(r)
	} else {
		c.down, c.isDown = c.now.Text, true
		c.answer(map[string]string{"error": "User declined tool execution"})
	}
	c.work()
}

// Pause 是正等着点头时，可以存下来的样子。没在等就是 nil。
func (c *Conversation) Pause() *Paused {
	if c.now.State != Asking || c.over {
		return nil
	}
	return &Paused{c.contents, c.calls, c.results, c.segments, c.round}
}

// Leave 放手，不算停止，存下的还在。
func (c *Conversation) Leave() {
	c.over = true
	c.cancel()
}

// Stop 停下：说到一半的留着，那边也断开。清单还没答复就停下，也算不用。
func (c *Conversation) Stop() {
	if c.over {
		return
	}
	if c.now.State == Asking {
		c.down, c.isDown = c.now.Text, true
	}
	c.cancel()
	c.say(Talk{State: Finished, Text: c.text()})
	c.over = true
}
