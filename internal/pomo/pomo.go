// Package pomo 是番茄钟的规则：有哪几种状态，什么时候换。没有界面，也不自己看钟，时间都从外面给。
//
//	没开始 → 专注 → 到点 → 休息 → 没开始
//
// 专注中途停下就作废，像没开始过；到点以后不歇、没人理，也回到没开始。
package pomo

import "time"

type State string

const (
	Idle  State = ""
	Focus State = "focus"
	// Held 是专注到一半停着，回来接着走
	Held State = "held"
	// Rang 是到点了，等人说歇不歇
	Rang State = "rang"
	Rest State = "rest"
)

const (
	FocusFor = 25 * time.Minute
	RestFor  = 5 * time.Minute
	LongFor  = 15 * time.Minute
	// Every 是每做完几个长休息一次
	Every = 4
	// AskFor 是到点以后等人多久，没人理就算了
	AskFor = time.Hour
	// Look 是最多隔多久核对一次。睡眠时定时器不走，醒来最多晚这么久
	Look = 20 * time.Second
)

// Running 是正在走的那一个。Ends 是墙上的时间，睡着、退出都不影响它。
type Running struct {
	State State     `json:"state,omitempty"`
	Began time.Time `json:"began,omitzero"`
	Ends  time.Time `json:"ends,omitzero"`
	// At 是什么时候暂停的，没停就是空的
	At time.Time `json:"at,omitzero"`
	// Space 是在哪个空间开始的，小月亮就归哪个空间；Task 是当时该做的那件，不知道是空的
	Space string `json:"space,omitempty"`
	Task  string `json:"task,omitempty"`
}

// Part 是走了几成。
func (r Running) Part(now time.Time) float64 {
	all := r.Ends.Sub(r.Began)
	if r.State == Idle || all <= 0 {
		return 0
	}
	return max(0, min(1, float64(r.clock(now).Sub(r.Began))/float64(all)))
}

// clock 是它眼里的现在：停着的时候，一直是停下的那一刻。
func (r Running) clock(now time.Time) time.Time {
	if r.State == Held {
		return r.At
	}
	return now
}

// Gone 是走了多久，停着的不算。
func (r Running) Gone(now time.Time) time.Duration { return r.clock(now).Sub(r.Began) }

// Left 是还剩多久。
func (r Running) Left(now time.Time) time.Duration { return max(0, r.Ends.Sub(r.clock(now))) }

// Minutes 是还剩几分钟，不到一分钟算一分钟。
func (r Running) Minutes(now time.Time) int {
	if r.State != Focus && r.State != Held && r.State != Rest {
		return 0
	}
	return int((r.Left(now) + time.Minute - 1) / time.Minute)
}

// Done 是一个完成的番茄，也就是一枚小月亮。At 是该结束的时刻，不是发现的时刻。
type Done struct {
	ID    string    `json:"id"`
	At    time.Time `json:"at"`
	Space string    `json:"space,omitempty"`
	Task  string    `json:"task,omitempty"`
}

func day(t time.Time) string { return t.Local().Format(time.DateOnly) }

// Today 挑出今天的。
func Today(all []Done, now time.Time) (out []Done) {
	for _, d := range all {
		if day(d.At) == day(now) {
			out = append(out, d)
		}
	}
	return out
}

// Merge 把 more 里没有的接在后面。原来的先后不动，画面上的小月亮才不会挪地方。
func Merge(all, more []Done) []Done {
	had := make(map[string]bool, len(all))
	for _, d := range all {
		had[d.ID] = true
	}
	out := all[:len(all):len(all)]
	for _, d := range more {
		if d.ID != "" && !had[d.ID] {
			had[d.ID] = true
			out = append(out, d)
		}
	}
	return out
}

// Clock 是番茄钟。同一时刻只有一个在走。
type Clock struct {
	Run  Running
	Done []Done
}

// Start 开始专注。已经在专注就不动：一个番茄不可分割。
func (c *Clock) Start(now time.Time, space, task string) bool {
	if c.Run.State == Focus || c.Run.State == Held {
		return false
	}
	now = now.Round(0) // 去掉单调时钟：它在睡眠时不走
	c.Run = Running{State: Focus, Began: now, Ends: now.Add(FocusFor), Space: space, Task: task}
	return true
}

// Hold 是停一停，Go 是接着走：停了多久，结束就往后挪多久。
func (c *Clock) Hold(now time.Time) bool {
	if c.Run.State != Focus || !now.Before(c.Run.Ends) {
		return false
	}
	c.Run.State, c.Run.At = Held, now.Round(0)
	return true
}

func (c *Clock) Go(now time.Time) bool {
	if c.Run.State != Held {
		return false
	}
	away := now.Round(0).Sub(c.Run.At)
	c.Run.Began, c.Run.Ends = c.Run.Began.Add(away), c.Run.Ends.Add(away)
	c.Run.State, c.Run.At = Focus, time.Time{}
	return true
}

// Stop 回到没开始。专注中的作废，什么都不留；到点和休息就是不歇了。
func (c *Clock) Stop() { c.Run = Running{} }

// Break 是这时去歇，该歇多久。
func (c *Clock) Break(now time.Time) time.Duration {
	if n := len(Today(c.Done, now)); n > 0 && n%Every == 0 {
		return LongFor
	}
	return RestFor
}

// Rest 从到点去休息。
func (c *Clock) Rest(now time.Time) bool {
	if c.Run.State != Rang {
		return false
	}
	now = now.Round(0)
	c.Run = Running{State: Rest, Began: now, Ends: now.Add(c.Break(now)), Space: c.Run.Space}
	return true
}

// Check 拿现在的时间核对一次。over 是刚结束的那一段（没有就是空的），late 是晚了多久，next 是过多久再来，0 是不用来了。
// 定时器、系统醒来、窗口回到眼前、重新打开应用，都叫它；多叫几次也只算一次、只加一枚。
func (c *Clock) Check(now time.Time) (over State, late, next time.Duration) {
	if c.Run.State == Idle {
		return Idle, 0, 0
	}
	now = now.Round(0)
	if c.Run.State == Held {
		// 当天都留着，过了零点就收，不提
		if day(now) != day(c.Run.At) {
			c.Run = Running{}
			return Held, 0, 0
		}
		return Idle, 0, time.Minute
	}
	if left := c.Run.Ends.Sub(now); left > 0 {
		// 赶在分钟数要变的时候来，写着的“还剩几分钟”才准
		if m := left % time.Minute; m > 0 {
			return Idle, 0, min(m, Look)
		}
		return Idle, 0, min(left, Look)
	}
	was := c.Run
	late = now.Sub(was.Ends)
	switch was.State {
	case Focus:
		c.Done = Merge(c.Done, []Done{{ID: was.Began.UTC().Format(time.RFC3339Nano), At: was.Ends, Space: was.Space, Task: was.Task}})
		c.Run = Running{State: Rang, Began: now, Ends: now.Add(AskFor), Space: was.Space}
		return Focus, late, Look
	case Rang:
		// 没人理，不再提
		c.Run = Running{}
		return Rang, late, 0
	}
	c.Run = Running{}
	return Rest, late, 0
}
