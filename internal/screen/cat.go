package screen

import (
	"maps"
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"moon-workspace/internal/session"
)

// 对话入口：一只点阵的小猫，说明 AI 在做什么。
// 平时闭着眼坐着不动；指针过来，远远地就睁眼看着；再近就笑，尾巴摇两下；摸到它就眯起眼。换姿势都藏在一次眨眼里。画面不变就不画。

const (
	catCols, catRows = 36, 24
	catWide, catTall = catCols * finePitch, catRows * finePitch
	// 头和身子从哪一列开始，左边那块画它在忙什么
	catLeft = 9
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

// 一格一个字：# 是边，w 是毛，s 是毛上淡淡的影子；o 是花斑，d 是花斑背光的一边，~ 是半格花斑；
// e 是眼睛和嘴，l 是眼里的光，p 是腮红；c、h、b 画在旁边：深、浅、蓝。点是不画，空格是擦掉。
var catInks = moonInks{
	'#': dotCore,
	'w': s.LightDark(s.Hex("#ffffff"), s.Hex("#c6c8d0")),
	's': s.LightDark(s.Hex("#e6e7ec"), s.Hex("#aeb0ba")),
	'o': s.LightDark(s.Hex("#a3a5ae"), s.Hex("#868993")),
	'd': s.LightDark(s.Hex("#8c8e98"), s.Hex("#70737d")),
	'~': s.LightDark(s.Hex("#a3a5ae"), s.Hex("#868993")).Alpha(.45),
	'e': s.LightDark(s.Hex("#1c1d22"), s.Hex("#17181b")),
	'l': s.Hex("#ffffff"),
	'p': s.LightDark(s.Hex("#f0a3ad"), s.Hex("#d97f8c")),
	'c': dotCore,
	'h': dotHalo,
	'b': accent,
}

// recolor 是换掉几种颜色的另一套
func recolor(change moonInks) moonInks {
	out := maps.Clone(catInks)
	maps.Copy(out, change)
	return out
}

var (
	// 等你点头时边变蓝，没接 AI 时整只变淡
	catBlue = recolor(moonInks{'#': accent, 'o': accent, 'd': accent, '~': accent.Alpha(.45)})
	catPale = recolor(moonInks{'#': dotHalo, 'w': bgRaised, 's': bgRaised, 'e': fgTertiary})

	// 左耳和右耳在头上一样大，花斑只在右边
	catHead = []string{
		"..##...................##..",
		".#ww#.................#oo#.",
		".#www#...............#ood#.",
		"#wwwww###############ooood#",
		"#wwwwwwwwwwwwwwwwwwooooood#",
		"#wwwwwwwwwwwwwwwwwwwoooood#",
		"#wwwwwwwwwwwwwwwwwwwwooood#",
		"#wwwwwwwwwwwwwwwwwwwwwwooo#",
		"#wwwwwwwwwwwwwwwwwwwwwwwww#",
		"#wwwwwwwwwwwwwwwwwwwwwwwww#",
		"#wwwwwwwwwwwwwwwwwwwwwwwww#",
		"#wwwwwwwwwwwwwwwwwwwwwwwww#",
		"#wwwwwwwwwwwwwwwwwwwwwwwww#",
		"#wwwwwwwwwwwwwwwwwwwwwwwws#",
		".#wwwwwwwwwwwwwwwwwwwwwws#.",
		"..##wwwwwwwwwwwwwwwwwss##..",
	}
	// 没答上，耳朵压平了，往两边斜下去
	catEars = []string{
		"                           ",
		"                           ",
		"                           ",
		"   ####             ####   ",
		" ##wwww#############oood## ",
		"#wwwwwwwwwwwwwwwwwwwoooood#",
	}
	catSit = []string{
		"....#sssssssssssssssss#....",
		"....#wwwwwwwwwwwwwwwww#....",
		"....#wwwwwwwwwwwwwwwww#....",
		"...#wwwwwwwwwwwwwwwwwws#...",
		"...#wwwwwwwwwwwwwwwwwws#...",
		"...#wwwwwwwwwwwwwwwwwws#...",
		"...#wwww#wwwwwwwww#wwws#...",
		"....###################....",
	}
	// 趴着睡，下巴搁在前爪上
	catLie = []string{
		".#wwwwwwwwwwwwwwwwwwwwwww#.",
		"#wwwwssssssssssssssssswwww#",
		"#wwwwww#wwwwwwwwwww#wwwwws#",
		".#########################.",
	}
	// 坐着拍键盘，爪子另画
	catDesk = []string{
		"......#sssssssssssss#......",
		"......#wwwwwwwwwwwww#......",
		"......#wwwwwwwwwwwww#......",
		"......#wwwwwwwwwwwww#......",
		"......#wwwwwwwwwwwww#......",
		"###########################",
		".hh.hh.hh.hhhhhhh.hh.hh.hh.",
	}
	// 拍键盘的爪子，抬着、按下
	catPaws = [2][]string{
		{"......", ".####.", "#wwww#", "#wwww#", "#wsws#"},
		{"......", "......", "......", ".####.", "#wsws#"},
	}
	// 举起来的那只，看得见肉垫
	catHand = []string{
		".#####......",
		"#pwpwp#.....",
		"#wwwww#.....",
		"#wpppw#.....",
		".#wpww######",
		".#wwwwwwwwww",
		"..#wwwwwwwww",
		"...##wwwwwww",
		".....######w",
	}
	// 去拨毛线球的那只，抬着、放下
	catPoke = [2][]string{
		{".#####", "#wwwww", "#wwwww", ".#####"},
		{".####.", "#wwwww", "#wwwww", ".####."},
	}
	// 尾巴往上卷、往外甩
	catTails = [2][]string{
		{"...ooo~.", "..ooooo.", ".ooo~...", ".oo~....", ".ooo....", ".~ooo~..", "..~ooooo", "....ddddd"},
		{".oo~....", "oooo....", "~ooo~...", ".~ooo...", "..ooo~..", "..~ooo~.", "...~oooo", ".....dddd"},
	}
	// 趴着时尾巴搁在地上
	catTailLow = []string{"~oo~.....", "oooooooo~", ".~ddddddd"}
	// 眼睛从睁开到合上，只画眼珠，底下是毛
	catLids = [3][]string{
		{"..ee..", ".eeee.", "elleee", "elleee", "eeeeee", "eeeele", ".eeee.", "..ee.."},
		{"......", "......", "......", "......", ".eeee.", "elleee", "eeeeee", ".eeee."},
		{"......", "......", "......", "......", "......", "......", "e....e", ".eeee."},
	}
	catGlance = [2][]string{
		{"..ee..", ".eeee.", "elleee", "elleee", "eeeele", ".eeee.", "..ee.."},
		{"......", "..ee..", ".eeee.", "elleee", "elleee", "eeeele", ".eeee.", "..ee.."},
	}
	catHappy = []string{"......", "......", "......", "......", ".eeee.", "ee..ee", "e....e"}
	catWince = [2][]string{
		{"......", "......", "ee....", "..ee..", "....ee", "..ee..", "ee...."},
		{"......", "......", "....ee", "..ee..", "ee....", "..ee..", "....ee"},
	}
	// 等你点头时眼里光多一点，水汪汪的
	catWider = []string{"..ee..", ".eeee.", "elleee", "elleee", "eeelle", "eeelle", ".eeee.", "..ee.."}
	catQuiet = []string{"eee"}
	catSmile = []string{"e...e", "ee.ee", ".eee."}
	catFrown = []string{".eee.", "e...e"}
	// 整理时三条的长短，换几次就排好了
	catSorts = [][3]int{{3, 5, 8}, {3, 8, 5}, {8, 3, 5}, {8, 5, 3}, {8, 5, 3}, {8, 5, 3}}
	// 毛线球。外圈转着亮，另算
	catBall = []string{"........", "...h..h.", "..h..h..", ".h..h..h", "...h..h.", "..h..h..", ".h..h...", "........"}
	// 毛线球的一圈，从正上方起顺时针
	catYarn = [][2]int{{3, 0}, {4, 0}, {5, 0}, {6, 1}, {7, 2}, {7, 3}, {7, 4}, {7, 5}, {6, 6}, {5, 7}, {4, 7}, {3, 7}, {2, 7}, {1, 6}, {0, 5}, {0, 4}, {0, 3}, {0, 2}, {1, 1}, {2, 0}}
	// 正在写的那几行，0 是空格
	catLine = "11101111011011101111101"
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
			case ' ':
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

// draw 把整张画出来，左上角在 x、y
func (g *catPic) draw(p *ui.Painter, x, y float64, ink moonInks) {
	x, y = snap(p, x), snap(p, y)
	rows := make([][]byte, catRows)
	for j := range g {
		rows[j] = g[j][:]
	}
	paintSeams(p, x, y, rows, ink)
	for j, row := range rows {
		for i, c := range row {
			if c != 0 {
				square(p, x+float64(i)*finePitch, y+float64(j)*finePitch, fineDot, ink[c])
			}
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
		top = 6
		g.stamp(1, 21, catTailLow)
		g.stamp(catLeft, 20, catLie)
	case session.MoodWrite:
		g.stamp(catLeft, 16, catDesk)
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
			g.stamp(4, 16, catTails[tail])
		}
		g.stamp(catLeft, 16, catSit)
	}
	head := catHead
	if top > 0 {
		head = catHead[:14]
	}
	g.stamp(catLeft, top, head)

	// eyes 画一双眼睛，mouth 画嘴，都跟着视线挪：眼睛挪两格，嘴挪一格，像是头也转过去一点
	eyes := func(l, r []string) {
		g.stamp(catLeft+4+at.x*2, top+5, l)
		g.stamp(catLeft+17+at.x*2, top+5, r)
	}
	// open 是睁着的。往上看、往下看是眼睛短一格，不挪出去：上面贴着头顶，下面贴着下巴
	open := func() {
		e := catLids[lid]
		if lid == 0 && at.y != 0 {
			e = catGlance[(at.y+1)/2]
		}
		eyes(e, e)
	}
	mouth := func(rows []string) { g.stamp(catLeft+13-len(rows[0])/2+at.x, top+13+min(at.y, 0), rows) }
	blush := func() {
		g.fill(catLeft+1, top+12, 3, 2, 'p')
		g.fill(catLeft+23, top+12, 3, 2, 'p')
	}

	switch p {
	case session.MoodRest, session.MoodOff:
		at = look{}
		eyes(catLids[2], catLids[2])
		mouth(catQuiet)
	case seeMood:
		open()
		mouth(catQuiet)
	case alertMood:
		open()
		mouth(catSmile)
		blush()
	case petMood:
		at = look{}
		eyes(catHappy, catHappy)
		mouth(catSmile)
		blush()
	case openMood:
		// 抬头看着面板，旁边是收起的箭头
		at = look{0, -1}
		open()
		mouth(catQuiet)
		g.stamp(0, 6, []string{"cc...cc", ".cc.cc.", "..ccc..", "...c..."})
	case session.MoodThink:
		// 抬眼看着旁边轮流亮的三个点
		n := []int{0, 1, 2, 1}[beat(thinkMS)%4]
		at = look{-1, -1}
		open()
		mouth(catQuiet)
		for i := range 3 {
			if i == n {
				g.fill(i*3, 2, 2, 2, 'c')
			} else {
				g.fill(i*3, 4, 2, 2, 'h')
			}
		}
	case session.MoodWrite:
		// 垂眼看着键盘，两只爪子轮流拍，旁边一行行长出来
		n := beat(writeMS)
		at = look{0, 1}
		open()
		mouth(catQuiet)
		g.stamp(catLeft+1, 16, catPaws[n%2])
		g.stamp(catLeft+20, 16, catPaws[1-n%2])
		// 一行分五下写完，最底下那行是正在写的
		for j := range 4 {
			for x := range 8 {
				if catLine[((n/5+j)*8+x)%len(catLine)] != '1' {
					continue
				}
				if j < 3 {
					g.put(x, 1+j*2, 'h')
				} else if x*5 <= n%5*8+4 {
					g.put(x, 1+j*2, 'c')
				}
			}
		}
	case session.MoodWork:
		// 盯着毛线球转，伸手拨它
		n := beat(workMS)
		at = look{-1, 1}
		open()
		mouth(catQuiet)
		// 一圈还是十二步，格子多了，一步走一两格
		g.stamp(0, 16, catBall)
		for i, q := range catYarn {
			ink := byte('h')
			if (i*12/len(catYarn)-n%12+12)%12 < 7 {
				ink = 'c'
			}
			g.put(q[0], 16+q[1], ink)
		}
		up := n / 3 % 2
		g.stamp(8, 19-up*2, catPoke[1-up])
	case session.MoodAsk:
		// 睁到最大看着你，举起一只爪子
		if lid == 0 {
			eyes(catWider, catWider)
		} else {
			open()
		}
		mouth(catQuiet)
		blush()
		g.fill(3, 0, 3, 6, 'b')
		g.fill(3, 8, 3, 2, 'b')
		g.stamp(2, 12, catHand)
	case session.MoodNews:
		at = look{}
		eyes(catHappy, catHappy)
		mouth(catSmile)
		blush()
		g.fill(3, 2, 3, 3, 'b')
	case session.MoodFailed:
		at = look{}
		g.stamp(catLeft, 0, catEars)
		eyes(catWince[0], catWince[1])
		mouth(catFrown)
	case session.MoodDream:
		// 睡着，旁边在排先后
		at = look{}
		eyes(catLids[2], catLids[2])
		mouth(catQuiet)
		for r, w := range catSorts[beat(sortMS)%len(catSorts)] {
			ink := byte('h')
			if w == 8 {
				ink = 'c'
			}
			g.fill(0, 1+r*3, w, 2, ink)
		}
	}
	return g, next
}

// catInk 是这个状态用哪套颜色
func catInk(p session.Mood) moonInks {
	switch p {
	case session.MoodAsk:
		return catBlue
	case session.MoodOff:
		return catPale
	}
	return catInks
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
		dx, dy := x-l-(catLeft+13.5)*finePitch, y-t-9*finePitch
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
	g.draw(p, float64(r.X), float64(r.Y), catInk(mood))
	if !math.IsInf(next, 1) {
		p.RepaintAfter(time.Duration((next + 1) * float64(time.Millisecond)))
	}
}
