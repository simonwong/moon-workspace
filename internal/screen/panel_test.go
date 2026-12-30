package screen

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"moon-workspace/internal/domain"
	"moon-workspace/internal/session"
	"moon-workspace/internal/workbench"

	"github.com/egoist/mygo/ui"
)

// planned 是 AI 排好的今天：每件和它的理由，fold 是先收起的
func (g *stage) planned(fold []string, picks ...[2]string) {
	g.t.Helper()
	var all, away []string
	for _, p := range picks {
		all = append(all, fmt.Sprintf(`{"id":%q,"why":%q}`, g.find(p[0]), p[1]))
	}
	for _, f := range fold {
		away = append(away, fmt.Sprintf("%q", g.find(f)))
	}
	g.mind.set(func() {
		g.mind.plan = `{"picks":[` + strings.Join(all, ",") + `],"fold":[` + strings.Join(away, ",") + `]}`
	})
}

// arrange 点“重新排”，等它排好、手也停了
func (g *stage) arrange() {
	g.t.Helper()
	g.tap("重新排")
	g.until("排好", func() bool { p := g.s().Planner(); return p.Failed != "" || p.Plan != nil })
	g.wait(3 * time.Second)
}

func TestArrange(t *testing.T) {
	g := open(t, setup{ai: true, fresh: many})
	g.until("先试过一次", func() bool { return g.s().Planner().Failed != "" })
	g.ok("自己排不成不出提示", g.s().Last.Peek() == nil)
	g.ok("用自己的规则排", g.first() != "")
	g.planned([]string{"修台灯"}, [2]string{"录第 11 期", "停了两个多月，先录一期接上"}, [2]string{"给自行车打气", "五分钟就能做完"}, [2]string{"订体检", "名额快没了"})
	g.tap("对话")
	g.tap("今天的安排")
	g.ok("写着没成的原因", strings.Contains(g.thread(), "没排成："))
	g.arrange()
	g.ok("排好就换："+g.first(), g.first() == "录第 11 期")
	for _, x := range []string{"停了两个多月，先录一期接上", "五分钟就能做完", "很久没动静，先收起了", "修台灯"} {
		g.ok("安排里写着："+x, g.has(x))
	}
	g.shot("操作-安排")
	g.tap(g.s().Placeholder())
	g.write("在吗")
	g.enter()
	g.until("答完", func() bool { return !g.s().AI().Busy() })
	g.rest()
	g.ok("在安排那边说话，就回到对话", !g.s().Back.Peek() && g.has("在吗"))
	g.tap("今天的安排")
	g.tap("订体检")
	g.ok("点一件就打开它，对话收起", g.page() == session.Task && !g.s().Chat.Peek())
	g.go_(session.Tasks)
	g.ok("只收它说的那件", g.has("已收起"))
	g.clean()
}

func TestTenThings(t *testing.T) {
	g := open(t, setup{ai: true, fresh: many, w: 1280, h: 860})
	g.until("先试过一次", func() bool { return g.s().Planner().Failed != "" })
	var ten [][2]string
	for i, x := range []string{"修好手机上地图拖不动的问题", "录第 11 期", "给 40 个观测点补照片，每张都写清楚拍摄的人和授权", "给自行车打气", "把旧照片导进相册，按年份分好", "续一年域名", "回小林的信", "整理书架最上面那一层", "订体检", "写一篇怎样看懂迁徙图的说明，配三张图"} {
		ten = append(ten, [2]string{x, fmt.Sprintf("第 %d 个理由", i+1)})
	}
	g.planned(nil, ten...)
	g.tap("对话")
	g.tap("今天的安排")
	g.arrange()
	g.esc()
	for _, at := range [][2]float32{{1280, 860}, {1280, 700}, {720, 520}, {720, 860}, {2560, 1300}} {
		g.tt.Resize(at[0], at[1])
		g.rest()
		n := 0
		for _, x := range ten {
			for _, a := range g.tt.AccessAll() {
				if strings.HasPrefix(a.Name, x[0]) && a.Bounds.H > 0 {
					n++
					g.ok(fmt.Sprintf("%v %s 没有压到底边", at, x[0]), a.Bounds.Y+a.Bounds.H <= at[1])
					break
				}
			}
		}
		g.ok(fmt.Sprintf("%v 说了 %d 件", at, n), n > 0 && (n == 10 || at[1] < 800))
		g.shot(fmt.Sprintf("操作-十件%v", at[0]*10+at[1]))
	}
	g.clean()
}

func TestContext(t *testing.T) {
	g := open(t, setup{ai: true})
	g.tap("对话")
	g.say("先做哪件")
	for _, a := range g.tt.AccessAll() {
		if strings.HasPrefix(a.Name, "上下文，已用") {
			g.tap(a.Name)
			break
		}
	}
	g.ok("看得到上下文", g.s().Sheet.Peek() && g.has("记忆"))
	n := len(g.s().Bench.Peek().MemoriesOf(g.s().Space().ID))
	g.tap("新的记忆")
	g.write("回信用英文")
	g.enter()
	g.write("周末不回信")
	g.enter()
	all := func() []*domain.Memory { return g.s().Bench.Peek().MemoriesOf(g.s().Space().ID) }
	g.ok("一条接一条地记", len(all()) == n+2 && g.has("周末不回信"))
	g.shot("操作-记忆")
	g.tap("记忆：周末不回信，点按修改")
	g.over("周末只回急的")
	g.enter()
	g.ok("改得了，焦点回到它："+g.focus(), g.has("周末只回急的") && strings.HasPrefix(g.focus(), "记忆："))
	_ = g.tt.Hover("周末只回急的")
	g.rest()
	g.tap("删除「周末只回急的」")
	g.ok("删得掉", len(all()) == n+1)
	g.tap("撤销")
	g.ok("撤得回来", len(all()) == n+2)
	g.esc()
	g.ok("Esc 先回到对话", !g.s().Sheet.Peek() && g.s().Chat.Peek())
	g.ok("光标在输入框："+g.focus(), g.writing())
	g.clean()
}

// 称呼没填时用账户名，填了首页马上换上，删空又回到账户名。
func TestCallName(t *testing.T) {
	g := open(t, setup{name: "Simon", w: 760, h: 560})
	g.go_(session.Settings)
	g.ok("一打开就看得见", g.box("称呼").H > 0 && g.box("称呼").Y+g.box("称呼").H < 300)
	g.tap("称呼")
	g.write("小满")
	g.enter()
	g.shot("操作-称呼")
	g.go_(session.Home)
	g.ok("首页换上", g.has("小满") && !g.has("Simon"))

	g.go_(session.Settings)
	g.tap("称呼")
	g.over("小雪")
	g.esc()
	g.ok("Esc 换回原来的", g.s().Called() == "小满")
	g.over("小雪")
	g.tap("Gemini API 密钥")
	g.ok("点到别处就存", g.s().Called() == "小雪")

	g.tap("称呼")
	g.over("")
	g.tt.Key(0, ui.KeyBackspace)
	g.enter()
	g.go_(session.Home)
	g.ok("删空用账户名", g.has("Simon"))
	g.clean()
}

func TestSettings(t *testing.T) {
	g := open(t, setup{h: 900, w: 1280})
	g.go_(session.Settings)
	g.ok("还没接，先说发给谁", g.has("获取密钥") && g.has("当前空间的内容会发给 Google，免费额度下会用来改进产品。"))
	g.tap("Gemini API 密钥")
	g.write("bad")
	g.enter()
	g.until("核对完", func() bool { return g.has("这个密钥用不了") })
	g.over("good")
	g.ok("一改就收起原因", !g.has("这个密钥用不了"))
	g.enter()
	g.until("接上", func() bool { return g.has("已接入") && g.has("Gemini Helium") })
	g.rest()
	g.ok("密钥不留在画面上", !strings.Contains(g.thread(), "good"))
	g.tt.SetScale(2)
	g.shot("操作-设置接上")
	g.tt.SetScale(1)
	for _, a := range g.tt.AccessAll() {
		if strings.HasPrefix(a.Name, "模型：") {
			g.tap(a.Name)
			break
		}
	}
	g.tap("Gemini 3.5 Flash-Lite")
	g.until("换了型号", func() bool { return g.s().AI().Picked == "gemini-3.5-flash-lite" && g.has("Gemini 3.5 Flash-Lite") })
	g.tap("Gemini 的更多操作")
	g.tap("从所有 Mac 移除密钥")
	g.ok("先问一句", g.has("移除后，每台 Mac 都要重新粘贴密钥才能对话。"))
	g.tap("移除")
	g.until("断开", func() bool { return g.has("获取密钥") })

	g.tap("关")
	g.until("同步能关", func() bool { return g.s().Sync.Peek().State == "off" })
	g.tap("开")
	g.until("同步能开", func() bool { return g.s().Sync.Peek().State == "ok" })
	g.ok("关着只看切换，不再写一遍", !g.has("没有开"))
	g.tap("恢复备份")
	g.ok(fmt.Sprint("能恢复到哪天：", g.menu()), len(g.menu()) > 0)
	g.esc()
	for _, c := range clients {
		g.tap(c.name)
		at := c.code("moon-workspace-test", "/Applications/Moon Workspace.app/Contents/MacOS/moon-workspace")
		g.ok(c.name+" 的配置放哪", strings.Contains(g.thread(), c.user))
		g.tap("复制配置")
		g.ok("复制的是这一家的", g.tt.Clipboard() == at && g.has("已复制"))
	}
	g.wait(2 * time.Second)
	g.ok("过一会儿又是复制", !g.has("已复制"))
	g.shot("操作-设置底下")

	// 两台都改过，留一份
	g.data.set(func() { g.data.at = workbench.Sync{State: "split", From: "MacBook", At: domain.Stamp(noon)} })
	g.s().LookSync()
	g.until("说两边都改过", func() bool { return g.has("这台和 MacBook 都改过") })
	g.ok("两份都能选", g.has("留这台的") && g.has("用 MacBook 的"))
	g.shot("操作-设置两份")
	g.go_(session.All)
	g.ok("别的页也说一声", g.has("同步停了：这台和 MacBook 都改过"))
	g.tap("选一份")
	g.ok("点了到设置", g.page() == session.Settings)
	g.clean()
}

func TestOpening(t *testing.T) {
	// 打不开：说原因，能换一份备份
	g := open(t, setup{shut: errors.New("数据库读不出来")})
	g.ok("说了原因", strings.Contains(g.thread(), "数据库读不出来"))
	g.data.set(func() { g.data.shut = nil })
	g.tap("重试")
	g.until("打开了", func() bool { return g.s() != nil })
	g.rest()
	g.ok("到了首页", g.page() == session.Home)
	g.clean()

	// 新 Mac：iCloud 里的没读到，不拿自带的内容顶上，点了才开始
	g = open(t, setup{late: "还在从 iCloud 下载"})
	g.ok("说清在等什么", g.has("iCloud 里的数据还没读到") && g.has("还在从 iCloud 下载"))
	g.shot("操作-等 iCloud")
	snap, err := g.data.Load()
	g.ok("没点以前什么也不写", err == nil && snap.Rev == 0 && len(snap.Rows) == 0)
	g.tap("不等了，直接开始")
	g.until("开始了", func() bool { return g.s() != nil })
	g.clean()
}

// 等得久了黑洞才出来，那句话不挪；要求减弱动态时停着不转
func TestHole(t *testing.T) {
	for _, still := range []bool{false, true} {
		root := session.NewRoot(session.World{Data: slow{}})
		tt := ui.NewTesterWith(View(root), 720, 520, ui.TesterOptions{Now: noon, ReduceMotion: still})
		g := &stage{t: t, tt: tt, root: root}
		if tt.Frame(); g.has("正在打开…") || g.has("正在从 iCloud 读取…") {
			t.Error("一闪就开的，不必说")
		}
		tt.Advance(time.Second)
		g.rest()
		was, _ := tt.Find("正在打开…")
		tt.Advance(3 * time.Second)
		g.rest()
		now, ok := tt.Find("正在从 iCloud 读取…")
		if !ok || now.Y != was.Y {
			t.Errorf("那句话挪了：%v → %v", was, now)
		}
		g.shot(fmt.Sprint("操作-黑洞", still))
		a := tt.Image()
		tt.Advance(500 * time.Millisecond)
		tt.Frame()
		if moved := !reflect.DeepEqual(a, tt.Image()); moved == still {
			t.Errorf("减弱动态 %v，转没转：%v", still, moved)
		}
		tt.Close()
	}
}

// slow 一直读不出来
type slow struct{ session.Data }

func (slow) Load() (workbench.Snapshot, error) { select {} }

// 别的 Mac 更新了：换上那边的，写了一半的话还在，人还在原来那页
func TestNewer(t *testing.T) {
	g := open(t, setup{})
	g.s().Open(session.Project, g.find("观星手册"))
	g.rest()
	g.cmd(ui.KeyN)
	g.write("写了一半的话")
	old := g.s()
	g.data.set(func() { g.data.at.State = "newer" })
	old.LookSync()
	g.until("换上了", func() bool { return g.s() != nil && g.s() != old })
	g.rest()
	g.ok("写了一半的话没丢："+g.draft(), g.draft() == "写了一半的话")
	g.ok("还在原来那页，对话还开着", g.page() == session.Project && g.s().Chat.Peek())
	g.esc()
	g.tap("返回")
	g.ok("换完又能点", g.page() != session.Project)
	g.clean()
}

func TestTyping(t *testing.T) {
	g := open(t, setup{})
	// 组字时回车、Esc 归输入法
	g.tap("对话，没接 AI")
	g.tt.Compose("mai niu nai", 11)
	g.enter()
	g.ok("组字时回车不发出去", g.s().Chat.Peek() && !strings.Contains(g.thread(), "已加独立任务"))
	g.esc()
	g.ok("组字时 Esc 不收起对话", g.s().Chat.Peek())
	g.tt.Compose("", 0)
	g.write("买牛奶")
	g.key(ui.Shift, ui.KeyEnter)
	g.write("和面包")
	g.ok("Shift+回车是换行："+g.draft(), g.draft() == "买牛奶\n和面包")
	g.over("")
	g.enter()
	g.ok("空着不发", g.draft() == "")
	g.esc()

	// 加粗、列表里接着写
	g.go_(session.Spaces)
	g.tap("修改个人的背景")
	g.over("晚上才有时间")
	g.tt.Key(ui.Super, ui.KeyA)
	g.cmd(ui.KeyB)
	g.key(0, ui.KeyEnd)
	g.enter()
	g.write("1. 先修地图")
	g.enter()
	g.write("再补照片")
	g.enter()
	g.enter()
	g.write("别的不急")
	g.key(ui.Super, ui.KeyEnter)
	was := g.s().Space().Background
	g.ok(fmt.Sprintf("排成：%q", was), was == "**晚上才有时间**\n1. 先修地图\n2. 再补照片\n别的不急")
	g.clean()
}
