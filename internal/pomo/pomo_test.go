package pomo

import (
	"encoding/json"
	"testing"
	"time"
)

var nine = time.Date(2026, 12, 29, 9, 0, 0, 0, time.Local)

// machine 是假电脑：墙上时间一直走，单调时钟在睡眠时停，定时器跟着单调时钟。
type machine struct {
	wall  time.Time
	mono  time.Duration
	timer time.Duration
	fire  func()
}

func (m *machine) after(d time.Duration, f func()) { m.timer, m.fire = m.mono+d, f }

// run 醒着走 d
func (m *machine) run(d time.Duration) {
	for d > 0 {
		step := min(d, 100*time.Millisecond)
		m.wall, m.mono, d = m.wall.Add(step), m.mono+step, d-step
		if m.fire != nil && m.mono >= m.timer {
			f := m.fire
			m.fire = nil
			f()
		}
	}
}

func (m *machine) sleep(d time.Duration) { m.wall = m.wall.Add(d) }

// TestSleepAndQuit：睡着、退出，都照墙上的时间到点，只响一次，只加一枚。
func TestSleepAndQuit(t *testing.T) {
	end := nine.Add(FocusFor)
	for _, x := range []struct {
		name string
		do   func(m *machine, wake, quit, open func())
		// most 是最多晚多久
		most time.Duration
	}{
		{"一直醒着", func(m *machine, _, _, _ func()) { m.run(26 * time.Minute) }, 100 * time.Millisecond},
		{"睡 10 分钟，没跨过结束", func(m *machine, wake, _, _ func()) {
			m.run(5 * time.Minute)
			m.sleep(10 * time.Minute)
			wake()
			m.run(20 * time.Minute)
		}, 100 * time.Millisecond},
		{"睡过了头，醒来有人说", func(m *machine, wake, _, _ func()) {
			m.run(20 * time.Minute)
			m.sleep(30 * time.Minute)
			wake()
			m.run(time.Minute)
		}, 25 * time.Minute},
		{"睡过了头，醒来没人说", func(m *machine, _, _, _ func()) {
			m.run(20 * time.Minute)
			m.sleep(30 * time.Minute)
			m.run(time.Minute)
		}, 25*time.Minute + Look},
		{"退出 3 分钟再打开", func(m *machine, _, quit, open func()) {
			m.run(10 * time.Minute)
			quit()
			m.sleep(3 * time.Minute)
			open()
			m.run(15 * time.Minute)
		}, 100 * time.Millisecond},
		{"退出，过了结束才打开", func(m *machine, _, quit, open func()) {
			m.run(10 * time.Minute)
			quit()
			m.sleep(time.Hour)
			open()
			m.run(time.Minute)
		}, 45 * time.Minute},
	} {
		t.Run(x.name, func(t *testing.T) {
			m, c := &machine{wall: nine}, &Clock{}
			rings, late := 0, time.Duration(0)
			var check func()
			check = func() {
				over, l, next := c.Check(m.wall)
				if over == Focus {
					rings, late = rings+1, l
				}
				if next > 0 {
					m.after(next, check)
				}
			}
			c.Start(m.wall, "work", "t1")
			check()
			x.do(m, check, func() { m.fire = nil }, func() {
				b, err := json.Marshal(c)
				if err != nil {
					t.Fatal(err)
				}
				c = &Clock{}
				if err := json.Unmarshal(b, c); err != nil {
					t.Fatal(err)
				}
				check()
			})
			check()
			check()
			if rings != 1 || len(c.Done) != 1 {
				t.Fatalf("响了 %d 次，%d 枚", rings, len(c.Done))
			}
			if d := c.Done[0]; !d.At.Equal(end) || d.Space != "work" || d.Task != "t1" {
				t.Errorf("记下的不对：%+v", d)
			}
			if late > x.most {
				t.Errorf("晚了 %v", late)
			}
		})
	}
}

// TestStopLeavesNothing：中途停下就作废，不留小月亮。
func TestStopLeavesNothing(t *testing.T) {
	c := &Clock{}
	c.Start(nine, "work", "")
	if c.Start(nine.Add(time.Minute), "home", "") || c.Run.Space != "work" {
		t.Error("专注中又开始了一个")
	}
	c.Stop()
	if over, _, next := c.Check(nine.Add(time.Hour)); over != Idle || next != 0 || len(c.Done) != 0 || c.Run != (Running{}) {
		t.Errorf("留下了东西：%+v", c)
	}
}

// TestLongRest：每四个以后长休息，第二天重新数。
func TestLongRest(t *testing.T) {
	c, at := &Clock{}, nine
	one := func(want time.Duration) {
		t.Helper()
		c.Start(at, "work", "")
		at = at.Add(FocusFor)
		c.Check(at)
		if !c.Rest(at) || c.Run.Ends.Sub(c.Run.Began) != want {
			t.Errorf("第 %d 个以后歇 %v，该歇 %v", len(c.Done), c.Run.Ends.Sub(c.Run.Began), want)
		}
		at = at.Add(want)
		if over, _, next := c.Check(at); over != Rest || next != 0 || c.Run.State != Idle {
			t.Error("歇完没有回到没开始")
		}
	}
	for n := 1; n <= 9; n++ {
		if n%Every == 0 {
			one(LongFor)
		} else {
			one(RestFor)
		}
	}
	at = nine.AddDate(0, 0, 1)
	one(RestFor)
	if n := len(Today(c.Done, at)); n != 1 {
		t.Errorf("今天有 %d 枚", n)
	}
}

// TestNobodyAnswers：到点一小时没人理，自己收起来，小月亮还在。
func TestNobodyAnswers(t *testing.T) {
	c := &Clock{}
	c.Start(nine, "work", "")
	c.Check(nine.Add(FocusFor))
	if over, _, _ := c.Check(nine.Add(FocusFor + AskFor)); over != Rang || c.Run.State != Idle || len(c.Done) != 1 {
		t.Errorf("%+v", c)
	}
}

func TestMinutes(t *testing.T) {
	c := &Clock{}
	c.Start(nine, "", "")
	for gone, want := range map[time.Duration]int{0: 25, time.Second: 25, time.Minute: 24, 24*time.Minute + 59*time.Second: 1, 25 * time.Minute: 0} {
		if got := c.Run.Minutes(nine.Add(gone)); got != want {
			t.Errorf("过了 %v，还剩 %d，要的是 %d", gone, got, want)
		}
	}
}

// TestMergeKeepsOrder：另一台的接在后面，原来的一枚都不挪。
func TestMergeKeepsOrder(t *testing.T) {
	mine := []Done{{ID: "b"}, {ID: "d"}}
	got := Merge(mine, []Done{{ID: "a"}, {ID: "b"}, {ID: "c"}, {}})
	if len(got) != 4 || got[0].ID != "b" || got[1].ID != "d" || got[2].ID != "a" || got[3].ID != "c" {
		t.Errorf("%+v", got)
	}
}

// TestHold：停一停再接着走，停多久结束就往后挪多久；停着时不走，当天都留着，过了零点收起来。
func TestHold(t *testing.T) {
	c := &Clock{}
	c.Start(nine, "work", "")
	at := nine.Add(10 * time.Minute)
	if !c.Hold(at) || c.Hold(at) {
		t.Fatal("停不下来")
	}
	at = at.Add(3 * time.Hour)
	if over, _, next := c.Check(at); over != Idle || next == 0 || c.Run.Minutes(at) != 15 || c.Run.Part(at) != .4 || c.Start(at, "", "") {
		t.Fatalf("停着时变了：%+v", c.Run)
	}
	kept := *c
	if !c.Go(at) || c.Run.Minutes(at) != 15 {
		t.Fatalf("没有接着走：%+v", c.Run)
	}
	if over, _, _ := c.Check(at.Add(15 * time.Minute)); over != Focus || len(c.Done) != 1 {
		t.Error("接着走以后没有到点")
	}
	if over, _, _ := kept.Check(nine.AddDate(0, 0, 1)); over != Held || kept.Run != (Running{}) || len(kept.Done) != 0 {
		t.Errorf("过了一夜还停着：%+v", kept.Run)
	}
}
