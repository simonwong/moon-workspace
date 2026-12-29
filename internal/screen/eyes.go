package screen

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"moon-workspace/internal/session"
)

// 对话入口：一双点阵的眼睛，和点阵的圆同一种点。
// 平时半睁着不动；指针靠近就睁开看过来；左边说着一句时，睁开看着那句；换状态就是眨一次眼。画面不变就不画。

const (
	eyeCols, eyeRows = 16, 11
	eyesWide         = eyeCols * pitch
	eyesTall         = eyeRows * pitch
	// eyeLid 是眨眼时合在哪一行
	eyeLid = 7.0
	// 一次眨眼：合上、停一下、睁开，毫秒
	lidDown, lidHold, lidUp = 80.0, 40.0, 130.0
	// 平时和靠近之间只抬眼皮，不眨
	lidLift = 200.0
	// 忙着的状态，画面多久变一次
	thinkMS, writeMS, workMS, sortMS = 640.0, 120.0, 110.0, 520.0
	// 指针进到多近才看，走多远才不看
	eyeNear, eyeAway = 96.0, 128.0
)

// alert 不是状态，是平时有人靠近，或者旁边正说着一句
const alertMood session.Mood = "alert"

// openMood 是面板开着，眼睛成了收起的箭头
const openMood session.Mood = "open"

var (
	// 眼睛每行多宽，和两只各从哪一列开始
	eyeRowsOf = []float64{3, 5, 7, 7, 7, 5, 3}
	eyeWide   = []float64{3, 5, 7, 7, 7, 7, 7, 5, 3}
	eyeLeft   = []float64{0, 9}
	// 梦里三行长短不一的，一步步排成最长的在上面，停两拍再来
	eyeSorts = [][3]int{{4, 6, 10}, {4, 10, 6}, {10, 4, 6}, {10, 6, 4}, {10, 6, 4}, {10, 6, 4}}
	// 正在写的那行字，0 是空格
	eyeLine = "11110111111011110111011111011110"
	// 转圈的外圈，从正上方起顺时针
	eyeRing = [][2]float64{{3, 0}, {4, 0}, {5, 1}, {6, 2}, {6, 3}, {6, 4}, {5, 5}, {4, 6}, {3, 6}, {2, 6}, {1, 5}, {0, 4}, {0, 3}, {0, 2}, {1, 1}, {2, 0}}
	// 眼睛弯成记号的：从哪一行起，每行怎么画
	eyeGlyphs = map[session.Mood]struct {
		top  float64
		rows []string
		ink  s.Color
	}{
		session.MoodNews:   {5, []string{"..###..", ".##.##.", "##...##"}, dotCore},
		session.MoodFailed: {4, []string{"#...#", ".#.#.", "..#..", ".#.#.", "#...#"}, dotCore},
		session.MoodDream:  {8, []string{"#.....#", ".#####."}, dotCore},
		session.MoodOff:    {7, []string{"#.....#", ".#####."}, fgTertiary},
		openMood:           {5, []string{"#.....#", ".#...#.", "..#.#..", "...#..."}, dotCore},
	}
)

type eyeCell struct {
	x, y, size float64
	ink        s.Color
}

func easeLid(t float64) float64    { return 1 - math.Pow(1-clamp01(t), 3) }
func calmMood(p session.Mood) bool { return p == session.MoodRest || p == alertMood }

// eyePose 是停在一个状态里的样子。t 是在这个状态里多少毫秒了；look 是视线，单位是格；wake 是眼皮抬到哪，0 半睁，1 全睁。
// next 是多少毫秒后画面才会变，无穷大就是不用再画。
func eyePose(p session.Mood, look point, t, wake float64) (cells []eyeCell, next float64) {
	next = math.Inf(1)
	put := func(x, y, size float64, ink s.Color) {
		if size > .02 && y >= 0 && y < eyeRows {
			cells = append(cells, eyeCell{x, y, size, ink})
		}
	}
	// lid 是眼皮盖到哪一行，px、py 是瞳孔离正中多远
	eyes := func(rows []float64, top, lid, px, py float64, white s.Color) {
		mid := float64(len(rows)-1) / 2
		for _, left := range eyeLeft {
			for r, w := range rows {
				y := top + float64(r)
				open := clamp01(y + 1 - lid)
				for c := (7 - w) / 2; c < (7+w)/2; c++ {
					on := clamp01(2-math.Abs(c-3-px)) * clamp01(2-math.Abs(float64(r)-mid-py))
					if on < 1 {
						put(left+c, y, open, white)
					}
					put(left+c, y, open*on, dotCore)
				}
			}
		}
	}
	switch p {
	case session.MoodRest, alertMood:
		eyes(eyeRowsOf, 2, 5-3*wake, look.x*wake, 1-wake+look.y*wake, dotHalo)
	case session.MoodThink:
		// 抬眼看着头顶轮流亮的三个点
		at := []int{0, 1, 2, 1}[int(t/thinkMS)%4]
		next = thinkMS - math.Mod(t, thinkMS)
		for i := range 3 {
			ink := dotHalo
			if i == at {
				ink = dotCore
			}
			for _, q := range [][2]float64{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
				put(3+float64(i)*4+q[0], q[1], 1, ink)
			}
		}
		eyes(eyeRowsOf, 4, 0, float64(at-1), -2, dotHalo)
	case session.MoodWrite:
		// 垂眼看着正在写的那一行，写满了往上推
		n := int(t / writeMS)
		at, row := n%eyeCols, n/eyeCols
		next = writeMS - math.Mod(t, writeMS)
		ink := func(r, x int) bool { return eyeLine[(r*eyeCols+x)%len(eyeLine)] == '1' }
		for x := range eyeCols {
			if ink(row+1, x) {
				put(float64(x), 8, 1, dotHalo)
			}
			if x <= at && ink(row, x) {
				put(float64(x), 10, 1, dotCore)
			}
		}
		side := 0.0
		if at < 5 {
			side = -1
		} else if at > 10 {
			side = 1
		}
		eyes(eyeRowsOf, 0, 3, side, 1, dotHalo)
	case session.MoodWork:
		// 盯住不动，外圈在转
		n := int(t/workMS) % len(eyeRing)
		next = workMS - math.Mod(t, workMS)
		for _, left := range eyeLeft {
			for i, q := range eyeRing {
				ink := dotHalo
				if (i-n+len(eyeRing))%len(eyeRing) < 9 {
					ink = dotCore
				}
				put(left+q[0], 2+q[1], 1, ink)
			}
			for i := range 9 {
				put(left+2+float64(i%3), 4+float64(i/3), 1, dotCore)
			}
		}
	case session.MoodAsk:
		// 睁到最大，整只变蓝，看着你
		eyes(eyeWide, 1, 0, look.x/2, look.y/2, accent)
	default:
		g := eyeGlyphs[p]
		for _, left := range eyeLeft {
			for r, line := range g.rows {
				for i, c := range line {
					if c == '#' {
						put(left+float64(7-len(line))/2+float64(i), g.top+float64(r), 1, g.ink)
					}
				}
			}
		}
		if p == session.MoodDream {
			// 闭着眼，头顶上在排先后
			for r, w := range eyeSorts[int(t/sortMS)%len(eyeSorts)] {
				ink := dotHalo
				if w == 10 {
					ink = dotCore
				}
				for x := range w {
					put(float64(3+x), float64(r*2), 1, ink)
				}
			}
			next = sortMS - math.Mod(t, sortMS)
		}
		if p == session.MoodNews {
			for _, q := range [][2]float64{{14, 1}, {15, 1}, {14, 2}, {15, 2}} {
				put(q[0], q[1], 1, accent)
			}
		}
	}
	return cells, next
}

func fullWake(p session.Mood) float64 {
	if p == alertMood {
		return 1
	}
	return 0
}

// blinkTo 是从 from 换到 to 已经过了 since 毫秒。was 是换的时候 from 播到哪了
func blinkTo(from, to session.Mood, since, was float64, look point) ([]eyeCell, float64) {
	if calmMood(from) && calmMood(to) && since < lidLift {
		k := easeLid(since / lidLift)
		if to != alertMood {
			k = 1 - k
		}
		cells, _ := eyePose(to, look, 0, k)
		return cells, 0
	}
	if from == to || since >= lidDown+lidHold+lidUp {
		return eyePose(to, look, since, fullWake(to))
	}
	// 合上时还是原来的样子，睁开已经是新的
	shut, of, t := clamp01(1-easeLid((since-lidDown-lidHold)/lidUp)), to, 0.0
	if since < lidDown {
		shut, of, t = clamp01(since/lidDown), from, was
	}
	lid := eyeLid * shut
	all, _ := eyePose(of, look, t, fullWake(of))
	var cells []eyeCell
	for _, c := range all {
		if shut < 1 && c.y+1 > lid {
			c.size *= clamp01(c.y + 1 - lid)
			cells = append(cells, c)
		}
	}
	if shut > .6 {
		ink := dotCore
		if to == session.MoodAsk {
			ink = accent
		}
		for _, left := range eyeLeft {
			for i := range 7 {
				cells = append(cells, eyeCell{left + float64(i), math.Round(lid), 1, ink})
			}
		}
	}
	return cells, 0
}

type eyes struct {
	v    *view
	el   ui.Element
	base session.Mood
	// near 是指针靠近了，tell 是左边正说着一句，focus 是键盘走到了按钮上
	near, tell, focus bool
	from, to          session.Mood
	at, last          time.Time
	was               float64
	look, speed, aim  point
}

// eyes 画在按钮里。指针和键盘焦点都从那个按钮上看。
func (v *view) eyes(button ui.Element, mood func() session.Mood, telling func() bool) *eyes {
	e := &eyes{v: v, base: session.MoodRest, from: session.MoodRest, to: session.MoodRest}
	e.el = ui.Box().Style(s.Size(eyesWide, eyesTall), s.Shrink(0)).AccessHidden(true).Draw(e.paint)
	type state struct {
		mood          session.Mood
		telling, keys bool
	}
	ui.Watch(func() state { return state{mood(), telling(), button.FocusVisible()} }, func(now, _ state) {
		e.base, e.tell, e.focus = now.mood, now.telling, now.keys
		if !e.near || e.base != session.MoodRest && e.base != session.MoodAsk {
			e.rest()
		}
		e.change()
	})
	v.onPointer(func(x, y float64, in bool) { e.point(button.Bounds(), x, y, in) })
	return e
}

func (e *eyes) change() {
	want := e.base
	if want == session.MoodRest && (e.near || e.focus || e.tell) {
		want = alertMood
	}
	if want == e.to {
		return
	}
	now := e.v.c.Now()
	gone := ms(now.Sub(e.at))
	switch {
	case e.from != e.to && calmMood(e.from) && calmMood(e.to) && calmMood(want) && gone < lidLift:
		// 眼皮抬到一半又放下，从当时的位置接着走
		e.at = now.Add(-time.Duration(lidLift * (1 - math.Cbrt(easeLid(gone/lidLift))) * float64(time.Millisecond)))
	case e.from != e.to && gone < lidDown && want != e.from:
		// 正在合眼，睁开时直接是最新的
		e.to = want
		e.el.Repaint()
		return
	default:
		e.was, e.at = gone, now
	}
	e.from, e.to = e.to, want
	e.el.Repaint()
}

func ms(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }

func (e *eyes) turn(x, y float64) {
	if e.aim != (point{x, y}) {
		e.aim = point{x, y}
		e.el.Repaint()
	}
}

// rest 是没人靠近时看哪：说着一句就看着它，不然看正前方
func (e *eyes) rest() {
	if e.tell && e.base == session.MoodRest {
		e.turn(-2, 0)
	} else {
		e.turn(0, 0)
	}
}

func (e *eyes) point(b ui.Rect, x, y float64, in bool) {
	l, t, w, h := float64(b.X), float64(b.Y), float64(b.W), float64(b.H)
	gap := math.Inf(1)
	if in {
		gap = math.Hypot(max(l-x, 0, x-l-w), max(t-y, 0, y-t-h))
	}
	reach := eyeNear
	if e.near {
		reach = eyeAway
	}
	e.near = gap < reach
	// 忙着的时候不理指针；平时和等你点头时才看过来
	if e.near && (e.base == session.MoodRest || e.base == session.MoodAsk) {
		dx, dy := x-l-w/2, y-t-h/2
		// 视线停在整格上，指针小幅移动时不用重画；横竖合计两格，瞳孔不会被眼眶切掉
		far := 0.0
		if math.Hypot(dx, dy) >= 12 {
			far = 2 / (math.Abs(dx) + math.Abs(dy))
		}
		gx := math.Round(dx * far)
		e.turn(gx, math.Copysign(min(2-math.Abs(gx), math.Round(math.Abs(dy*far))), dy))
	} else {
		e.rest()
	}
	e.change()
}

func (e *eyes) paint(p *ui.Painter, r ui.Rect) {
	now := p.Now()
	var cells []eyeCell
	next, moving := math.Inf(1), false
	if p.ReduceMotion() {
		e.look, e.speed, e.from = point{}, point{}, e.to
		cells, _ = eyePose(e.to, point{}, 0, fullWake(e.to))
	} else {
		dt := 1.0 / 60
		if d := now.Sub(e.last).Seconds(); !e.last.IsZero() && d < .05 {
			dt = d
		}
		for _, a := range []struct{ at, v, to *float64 }{{&e.look.x, &e.speed.x, &e.aim.x}, {&e.look.y, &e.speed.y, &e.aim.y}} {
			if math.Abs(*a.to-*a.at) < .02 && math.Abs(*a.v) < .2 {
				*a.at, *a.v = *a.to, 0
				continue
			}
			spring(a.at, a.v, *a.to, 320, 34, dt)
			moving = true
		}
		cells, next = blinkTo(e.from, e.to, max(0, ms(now.Sub(e.at))), e.was, e.look)
	}
	e.last = now
	k := float64(p.Scale())
	for _, c := range cells {
		d := math.Round(dot*c.size*k) / k
		pad := (dot - d) / 2
		square(p, float64(r.X)+c.x*pitch+pad, float64(r.Y)+c.y*pitch+pad, d, c.ink)
	}
	switch {
	case moving || next == 0:
		p.AnimationFrame()
	case !math.IsInf(next, 1):
		p.RepaintAfter(time.Duration((next + 1) * float64(time.Millisecond)))
	}
}
