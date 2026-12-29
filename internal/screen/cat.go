package screen

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"moon-workspace/internal/session"
)

// 对话入口：一只点阵的小猫，说明 AI 在做什么。
// 平时闭着眼坐着不动；指针过来，远远地就睁眼看着；再近就笑，尾巴摇两下；摸到它就眯起眼。换姿势都藏在一次眨眼里。画面不变就不画。

const (
	catCols, catRows = 24, 16
	// 比月亮的点密一点，这么小才画得出表情
	catPitch, catDot = 3.0, 2.5
	catWide, catTall = catCols * catPitch, catRows * catPitch
	// 头和身子从哪一列开始，左边那块画它在忙什么
	catLeft = 6
	// 一次眨眼：合上、停一下、睁开，毫秒
	lidDown, lidHold, lidUp = 80.0, 40.0, 130.0
	// 忙着的样子，画面多久变一次
	thinkMS, writeMS, workMS, sortMS = 520.0, 140.0, 110.0, 520.0
	// 尾巴一下多久，靠近时摇几下就停
	tailMS, tailTurns = 220.0, 4
	// 指针进到多近才睁眼看，走多远才不看；再近到多少才笑，退到多少才收
	catSee, catLose  = 300.0, 340.0
	catNear, catAway = 110.0, 140.0
)

// 下面四种不是 AI 的状态：远远看见人；有人靠近或者旁边正说着一句；指针就在它身上；面板开着
const (
	seeMood   session.Mood = "see"
	alertMood session.Mood = "alert"
	petMood   session.Mood = "pet"
	openMood  session.Mood = "open"
)

// 一格一个字：# 是边，w 是毛，o 是花斑，e 是眼睛和嘴，l 是眼里的光，p 是腮红；
// c、h、b 画在旁边：深、浅、蓝。点是不画，减号是擦掉。
var catInks = map[byte]s.Color{
	'#': dotCore,
	'w': s.LightDark(s.Hex("#ffffff"), s.Hex("#c6c8d0")),
	'o': s.LightDark(s.Hex("#a3a5ae"), s.Hex("#868993")),
	'e': s.LightDark(s.Hex("#1c1d22"), s.Hex("#17181b")),
	'l': s.Hex("#ffffff"),
	'p': s.LightDark(s.Hex("#f0a3ad"), s.Hex("#d97f8c")),
	'c': dotCore,
	'h': dotHalo,
	'b': accent,
}

var (
	catHead = []string{
		".##............##.",
		"#ww#..........#oo#",
		"#www##########ooo#",
		"#wwwwwwwwwwwwooooo",
		"#wwwwwwwwwwwwwooo#",
		"#wwwwwwwwwwwwwwww#",
		"#wwwwwwwwwwwwwwww#",
		"#wwwwwwwwwwwwwwww#",
		"#wwwwwwwwwwwwwwww#",
		".#wwwwwwwwwwwwww#.",
		"..##wwwwwwwwww##..",
	}
	// 没答上，耳朵耷拉下来
	catEars = []string{
		"------------------",
		"--##----------##--",
		"##ww##########oo##",
	}
	catSit = []string{
		"...#wwwwwwwwww#...",
		"..#wwwwwwwwwwww#..",
		"..#wwwwwwwwwwww#..",
		"..#ww#wwwwww#ww#..",
		"..##############..",
	}
	// 趴着睡，下巴搁在前爪上
	catLie = []string{
		".#wwwwwwwwwwwwww#.",
		"#wwwwwwwwwwwwwwww#",
		".################.",
	}
	// 坐着拍键盘，爪子另画
	catDesk = []string{
		"....#wwwwwwww#....",
		"....#wwwwwwww#....",
		"....#wwwwwwww#....",
		"##################",
		"h.h.h.h.h.h.h.h.h.",
	}
	// 拍键盘的爪子，抬着、按下
	catPaws = [2][]string{{".##.", "#ww#", "#ww#"}, {"....", ".##.", "#ww#"}}
	// 举起来的那只，看得见肉垫
	catHand = []string{".##.....", "#pp#....", "#ww#....", ".#ww####", "..#wwwww", "...####w"}
	// 尾巴往上卷、往外甩
	catTails = [2][]string{
		{".oo..", "oo...", "oo...", ".oooo", "..ooo"},
		{".....", "oo...", ".oo..", "..ooo", "...oo"},
	}
	// 眼睛从睁开到合上，只画眼珠，底下是毛
	catLids = [3][]string{
		{".ee.", "elee", "eeee", "eeee", ".ee."},
		{"....", "....", "eeee", "eeee", ".ee."},
		{"....", "....", "....", "e..e", ".ee."},
	}
	catGlance = [2][]string{{".ee.", "elee", "eeee", ".ee."}, {"....", ".ee.", "elee", "eeee", ".ee."}}
	catHappy  = []string{"....", "....", ".ee.", "e..e"}
	catWince  = [2][]string{{"....", "ee..", "..ee", "ee.."}, {"....", "..ee", "ee..", "..ee"}}
	catWider  = []string{".ee.", "elee", "eeee", "eele", ".ee."}
	catSmile  = []string{"e..e", ".ee."}
	catSorts  = [][3]int{{2, 3, 5}, {2, 5, 3}, {5, 2, 3}, {5, 3, 2}, {5, 3, 2}, {5, 3, 2}}
	// 毛线球的一圈，从正上方起顺时针
	catYarn = [][2]int{{1, 0}, {2, 0}, {3, 0}, {4, 1}, {4, 2}, {4, 3}, {3, 4}, {2, 4}, {1, 4}, {0, 3}, {0, 2}, {0, 1}}
	// 正在写的那几行，0 是空格
	catLine = "1101111011101111"
)

type catPic [catRows][catCols]byte

func (g *catPic) put(x, y int, ink byte) {
	if x >= 0 && x < catCols && y >= 0 && y < catRows {
		g[y][x] = ink
	}
}

func (g *catPic) stamp(x, y int, rows []string) {
	for j, row := range rows {
		for i := range len(row) {
			switch c := row[i]; c {
			case '.':
			case '-':
				g.put(x+i, y+j, 0)
			default:
				g.put(x+i, y+j, c)
			}
		}
	}
}

func (g *catPic) fill(x, y, w, h int, ink byte) {
	for j := range h {
		for i := range w {
			g.put(x+i, y+j, ink)
		}
	}
}

// look 是往哪边看，横竖各是 -1、0、1
type look struct{ x, y int }

// catPose 是停在一个状态里的样子。t 是在这个状态里多少毫秒了；lid 是眼皮，0 睁着，1 一半，2 合上。
// next 是多少毫秒后画面才会变，无穷大就是不用再画。
func catPose(p session.Mood, at look, t float64, lid int) (g catPic, next float64) {
	next = math.Inf(1)
	// beat 是每 every 毫秒走一步，现在第几步
	beat := func(every float64) int {
		next = min(next, every-math.Mod(t, every))
		return int(t / every)
	}
	top := 0
	switch p {
	case session.MoodDream, session.MoodOff:
		top = 4
		g.stamp(1, 14, []string{"oo...", ".oooo"})
		g.stamp(catLeft, 13, catLie)
	case session.MoodWrite:
		g.stamp(catLeft, 11, catDesk)
	default:
		tail := 0
		switch {
		case p == alertMood || p == petMood:
			if t < tailMS*tailTurns {
				tail = beat(tailMS) % 2
			}
		case p == session.MoodThink:
			tail = beat(thinkMS) % 2
		}
		if p != session.MoodWork && p != session.MoodAsk {
			g.stamp(3, 11, catTails[tail])
		}
		g.stamp(catLeft, 11, catSit)
	}
	head := catHead
	if top > 0 {
		head = catHead[:9]
	}
	g.stamp(catLeft, top, head)

	// eyes 画一双眼睛，mouth 画嘴，都跟着视线挪一格
	eyes := func(l, r []string) {
		g.stamp(catLeft+3+at.x, top+4, l)
		g.stamp(catLeft+11+at.x, top+4, r)
	}
	// open 是睁着的。往上看、往下看是眼睛短一格，不挪出去：上面贴着头顶，下面贴着下巴
	open := func() {
		e := catLids[lid]
		if lid == 0 && at.y != 0 {
			e = catGlance[(at.y+1)/2]
		}
		eyes(e, e)
	}
	mouth := func(rows ...string) { g.stamp(catLeft+7+at.x, top+9+min(at.y, 0), rows) }
	blush := func() {
		g.stamp(catLeft+1, top+8, []string{"pp"})
		g.stamp(catLeft+15, top+8, []string{"pp"})
	}
	small := ".ee."

	switch p {
	case session.MoodRest, session.MoodOff:
		at = look{}
		eyes(catLids[2], catLids[2])
		mouth(small)
	case seeMood:
		open()
		mouth(small)
	case alertMood:
		open()
		mouth(catSmile...)
		blush()
	case petMood:
		at = look{}
		eyes(catHappy, catHappy)
		mouth(catSmile...)
		blush()
	case openMood:
		// 抬头看着面板，旁边是收起的箭头
		at = look{0, -1}
		open()
		mouth(small)
		g.stamp(0, 4, []string{"c...c", ".c.c.", "..c.."})
	case session.MoodThink:
		// 抬眼看着旁边轮流亮的三个点
		n := []int{0, 1, 2, 1}[beat(thinkMS)%4]
		at = look{-1, -1}
		open()
		mouth(small)
		for i := range 3 {
			if i == n {
				g.put(i*2, 2, 'c')
			} else {
				g.put(i*2, 3, 'h')
			}
		}
	case session.MoodWrite:
		// 垂眼看着键盘，两只爪子轮流拍，旁边一行行长出来
		n := beat(writeMS)
		at = look{0, 1}
		open()
		mouth(small)
		g.stamp(catLeft, 11, catPaws[n%2])
		g.stamp(catLeft+14, 11, catPaws[1-n%2])
		for j := range 3 {
			for x := range 5 {
				if catLine[((n/5+j)*5+x)%len(catLine)] != '1' {
					continue
				}
				if j < 2 {
					g.put(x, 1+j*2, 'h')
				} else if x <= n%5 {
					g.put(x, 1+j*2, 'c')
				}
			}
		}
	case session.MoodWork:
		// 盯着毛线球转，伸手拨它
		n := beat(workMS)
		at = look{-1, 1}
		open()
		mouth(small)
		for i, q := range catYarn {
			ink := byte('h')
			if (i-n%len(catYarn)+len(catYarn))%len(catYarn) < 7 {
				ink = 'c'
			}
			g.put(q[0], 11+q[1], ink)
		}
		g.put(2, 13, 'c')
		g.stamp(5, 12-n/3%2, []string{".###", "#www", ".###"})
	case session.MoodAsk:
		// 睁到最大看着你，举起一只爪子
		if lid == 0 {
			eyes(catWider, catWider)
		} else {
			open()
		}
		mouth(small)
		blush()
		g.fill(2, 0, 2, 4, 'b')
		g.fill(2, 5, 2, 2, 'b')
		g.stamp(2, 8, catHand)
	case session.MoodNews:
		at = look{}
		eyes(catHappy, catHappy)
		mouth(catSmile...)
		blush()
		g.fill(2, 1, 2, 2, 'b')
	case session.MoodFailed:
		at = look{}
		g.stamp(catLeft, 0, catEars)
		eyes(catWince[0], catWince[1])
		mouth(".ee.", "e..e")
	case session.MoodDream:
		// 睡着，旁边在排先后
		at = look{}
		eyes(catLids[2], catLids[2])
		mouth(small)
		for r, w := range catSorts[beat(sortMS)%len(catSorts)] {
			ink := byte('h')
			if w == 5 {
				ink = 'c'
			}
			g.fill(0, 1+r*2, w, 1, ink)
		}
	}
	return g, next
}

// catInk 是这一格用什么颜色：等你点头时边变蓝，没接 AI 时整只变淡
func catInk(p session.Mood, c byte) s.Color {
	switch {
	case p == session.MoodAsk && (c == '#' || c == 'o'):
		return accent
	case p == session.MoodOff && c == '#':
		return dotHalo
	case p == session.MoodOff && c == 'w':
		return bgRaised
	case p == session.MoodOff && c == 'e':
		return fgTertiary
	}
	return catInks[c]
}

// catBlink 是从 from 换到 to 已经过了 since 毫秒，was 是换的时候 from 播到哪了。
// 合上时还是原来的样子，睁开已经是新的。
func catBlink(from, to session.Mood, since, was float64, at look) (g catPic, now session.Mood, next float64) {
	of, t, lid, left := to, max(0, since-lidDown), 0, math.Inf(1)
	switch {
	case from == to || since >= lidDown+lidHold+lidUp:
	case since < lidDown/2:
		of, t, lid, left = from, was, 1, lidDown/2-since
	case since < lidDown:
		of, t, lid, left = from, was, 2, lidDown-since
	case since < lidDown+lidHold:
		lid, left = 2, lidDown+lidHold-since
	default:
		lid, left = 1, lidDown+lidHold+lidUp-since
	}
	g, next = catPose(of, at, t, lid)
	return g, of, min(next, left)
}

type cat struct {
	v    *view
	el   ui.Element
	base session.Mood
	// see 是远远看见指针，near 是靠近了，over 是就在它身上，tell 是左边正说着一句，focus 是键盘走到了按钮上
	see, near, over, tell, focus bool
	from, to                     session.Mood
	at                           time.Time
	was                          float64
	look                         look
}

// kitten 画在按钮里。指针和键盘焦点都从那个按钮上看。
func (v *view) kitten(button ui.Element, mood func() session.Mood, telling func() bool) *cat {
	e := &cat{v: v, base: session.MoodRest, from: session.MoodRest, to: session.MoodRest}
	e.el = ui.Box().Style(s.Size(catWide, catTall), s.Shrink(0)).AccessHidden(true).Draw(e.paint)
	type state struct {
		mood          session.Mood
		telling, keys bool
	}
	ui.Watch(func() state { return state{mood(), telling(), button.FocusVisible()} }, func(now, _ state) {
		e.base, e.tell, e.focus = now.mood, now.telling, now.keys
		if !e.see || !e.minds() {
			e.rest()
		}
		e.change()
	})
	v.onPointer(func(x, y float64, in bool) { e.point(button.Bounds(), x, y, in) })
	return e
}

// minds 是现在理不理指针：忙着的时候不理，平时和等你点头时才看过来
func (e *cat) minds() bool { return e.base == session.MoodRest || e.base == session.MoodAsk }

func (e *cat) change() {
	want := e.base
	if want == session.MoodRest {
		switch {
		case e.over:
			want = petMood
		case e.near || e.focus || e.tell:
			want = alertMood
		case e.see:
			want = seeMood
		}
	}
	if want == e.to {
		return
	}
	now := e.v.c.Now()
	gone := ms(now.Sub(e.at))
	// 正在合眼，睁开时直接是最新的
	if e.from != e.to && gone < lidDown && want != e.from {
		e.to = want
		e.el.Repaint()
		return
	}
	e.was, e.at = max(0, gone-lidDown), now
	e.from, e.to = e.to, want
	e.el.Repaint()
}

func ms(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }

func (e *cat) turn(to look) {
	if e.look != to {
		e.look = to
		e.el.Repaint()
	}
}

// rest 是没人靠近时看哪：说着一句就看着它，不然看正前方
func (e *cat) rest() {
	if e.tell && e.base == session.MoodRest {
		e.turn(look{-1, 0})
	} else {
		e.turn(look{})
	}
}

func (e *cat) point(b ui.Rect, x, y float64, in bool) {
	l, t, w, h := float64(b.X), float64(b.Y), float64(b.W), float64(b.H)
	gap := math.Inf(1)
	if in {
		gap = math.Hypot(max(l-x, 0, x-l-w), max(t-y, 0, y-t-h))
	}
	// 进来和离开隔开一段，停在边上不会来回变
	within := func(was bool, in, out float64) bool {
		if was {
			return gap < out
		}
		return gap < in
	}
	e.see, e.near, e.over = within(e.see, catSee, catLose), within(e.near, catNear, catAway), gap == 0
	if e.see && e.minds() {
		// 从脸的正中看出去，分八个方向，指针小幅移动时不用重画
		dx, dy := x-l-(catLeft+9)*catPitch, y-t-6*catPitch
		far := math.Hypot(dx, dy)
		toward := func(d float64) int {
			if far < 12 || math.Abs(d) < far*.38 {
				return 0
			}
			return int(math.Copysign(1, d))
		}
		e.turn(look{toward(dx), toward(dy)})
	} else {
		e.rest()
	}
	e.change()
}

func (e *cat) paint(p *ui.Painter, r ui.Rect) {
	var g catPic
	mood, next := e.to, math.Inf(1)
	if p.ReduceMotion() {
		e.from = e.to
		g, _ = catPose(e.to, look{}, 0, 0)
	} else {
		g, mood, next = catBlink(e.from, e.to, max(0, ms(p.Now().Sub(e.at))), e.was, e.look)
	}
	for y, row := range g {
		for x, c := range row {
			if c != 0 {
				square(p, float64(r.X)+float64(x)*catPitch, float64(r.Y)+float64(y)*catPitch, catDot, catInk(mood, c))
			}
		}
	}
	if !math.IsInf(next, 1) {
		p.RepaintAfter(time.Duration((next + 1) * float64(time.Millisecond)))
	}
}
