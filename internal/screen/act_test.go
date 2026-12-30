package screen

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"moon-workspace/internal/assistant"
	"moon-workspace/internal/domain"
	"moon-workspace/internal/session"
)

// 真去点、去打字，看工作台变成什么样。都在内存里画，不弹窗。

func (g *stage) ok(what string, yes bool) {
	g.t.Helper()
	if !yes {
		g.t.Errorf("没做到：%s\n提示：%q\n画面：%q", what, g.told(), g.tt.Texts())
	}
}
func (g *stage) has(text string) bool { return g.tt.HasText(text) }
func (g *stage) told() string {
	if n := g.s().Last.Peek(); n != nil {
		return n.Tell
	}
	return ""
}
func (g *stage) key(mods ui.Modifiers, k ui.Key) { g.tt.Key(mods, k); g.rest() }
func (g *stage) esc()                            { g.key(0, ui.KeyEscape) }
func (g *stage) enter()                          { g.key(0, ui.KeyEnter) }
func (g *stage) cmd(k ui.Key)                    { g.key(ui.Super, k) }
func (g *stage) write(text string)               { g.tt.Type(text); g.rest() }

// over 把输入框里的都换掉
func (g *stage) over(text string) { g.tt.Key(ui.Super, ui.KeyA); g.write(text) }
func (g *stage) say(text string) {
	g.t.Helper()
	g.write(text)
	g.enter()
	g.until("答完", func() bool { return !g.s().AI().Busy() || g.s().AI().Waiting() })
	g.rest()
}
func (g *stage) focused(name string) bool {
	for _, a := range g.tt.AccessAll() {
		if a.Focused && strings.Contains(a.Name, name) {
			return true
		}
	}
	return false
}
func (g *stage) focus() string {
	for _, a := range g.tt.AccessAll() {
		if a.Focused {
			return a.Name
		}
	}
	return ""
}
func (g *stage) writing() bool      { return g.focused(g.s().Placeholder()) }
func (g *stage) page() session.Page { return g.s().Route().Page }
func (g *stage) go_(p session.Page) { g.s().Go(session.Route{Page: p}); g.rest() }
func (g *stage) draft() string      { return g.s().Draft(g.s().Space().ID) }
func (g *stage) y() float32         { return g.s().Y() }

// thread 是对话里写着的字
func (g *stage) thread() string                 { return strings.Join(g.tt.Texts(), "\n") }
func (g *stage) taskOf(say string) *domain.Task { return g.s().Bench.Peek().Tasks.Get(g.find(say)) }

// first 是首页最先说的那件
func (g *stage) first() string {
	s := g.s()
	d := s.Bench.Peek().DayIn(s.Space(), s.Now.Peek())
	if len(d.First) == 0 {
		return ""
	}
	return d.First[0].Say
}

// wait 过一段时间，不等真的钟
func (g *stage) wait(d time.Duration) { g.tt.Advance(d); g.rest() }

// menu 是开着的菜单里的几行
func (g *stage) menu() []string {
	var out []string
	for _, a := range g.tt.AccessAll() {
		if a.Role == ui.RoleMenuItem || a.Role == ui.RoleMenuItemRadio {
			out = append(out, a.Name)
		}
	}
	return out
}

func calls(changes string) string {
	return `{"candidates":[{"content":{"role":"model","parts":[{"functionCall":{"id":"k1","name":"change_many","args":{"changes":` + changes + `}}}]},"finishReason":"STOP"}]}`
}

const two = `[{"do":"add_task","say":"买牛奶"},{"do":"add_task","say":"买面包"}]`

// cat 是小猫现在叫什么
func (g *stage) cat() string { return says[g.s().Mood()] }

func TestTalk(t *testing.T) {
	g := open(t, setup{})
	g.tap("对话，没接 AI")
	g.ok("点小猫打开", g.s().Chat.Peek())
	g.ok("光标直接在输入框", g.writing())
	g.say("观星手册 要加一个雪天的场景")
	g.ok("回了话", g.has("撤销"))
	g.ok("页面上不重复提示", g.s().Last.Peek() == nil || g.s().Last.Peek().Spoken)
	g.tap("改为任务")
	g.ok("改为任务后只说一遍", strings.Count(g.thread(), "要加一个雪天的场景") == 1)
	g.say("读书笔记站 搜索写完了")
	g.tap("撤销")
	g.ok("撤销标出来", g.has("已撤销"))
	g.ok("点完按钮光标回到输入框", g.writing())

	g.write("没说完的话")
	g.tt.ClickAt(ui.Point{X: 300, Y: 700})
	g.rest()
	g.ok("点外面收起", !g.s().Chat.Peek())
	g.cmd(ui.KeyN)
	g.ok("⌘N 打开", g.s().Chat.Peek())
	g.ok("没发的字还在："+g.draft(), g.draft() == "没说完的话")
	was := g.s().Bench.Peek()
	g.cmd(ui.KeyZ)
	g.ok("正在打字时 ⌘Z 不碰工作台", g.s().Bench.Peek() == was)
	g.esc()
	g.ok("Esc 收起", !g.s().Chat.Peek())
	g.ok("焦点回到小猫："+g.focus(), g.focused("对话，没接 AI"))

	g.s().Open(session.Project, g.find("观星手册"))
	g.rest()
	g.cmd(ui.KeyN)
	g.ok("换页后提示跟着变："+g.s().Placeholder(), strings.Contains(g.s().Placeholder(), "观星手册") && g.writing())
	g.esc()
	g.ok("Esc 只收对话，不返回", g.page() == session.Project)

	g.tap("看原话")
	g.ok("看得到原话", g.has("收起原话") && g.has("观星手册 要加一个雪天的场景"))
	g.tap("工作")
	g.tap("对话，没接 AI")
	g.ok("看不到别的空间的对话", !strings.Contains(g.thread(), "雪天"))
	g.esc()
	g.tap("个人")
	g.tap("对话，没接 AI")
	g.over("")
	for i := range 9 {
		g.over(fmt.Sprintf("观星手册 第 %d 条进展，写得长一点看看会不会换行，再长一点点", i))
		g.enter()
	}
	panel := g.box("对话")
	g.ok(fmt.Sprint("高度有上限：", panel.H), panel.H <= 560)
	last := g.box("观星手册 第 8 条进展")
	g.ok("停在最后一句", last.H > 0 && last.Y+last.H <= panel.Y+panel.H)
	g.tt.Resize(720, 520)
	g.rest()
	panel = g.box("对话")
	g.ok(fmt.Sprint("最小窗口放得下：", panel), panel.Y >= 56 && panel.X >= 0)
	g.shot("操作-对话小窗")
	g.clean()
}

// box 是写着这个的那块在哪
func (g *stage) box(name string) ui.Rect {
	g.t.Helper()
	for _, a := range g.tt.AccessAll() {
		if a.Name == name {
			return a.Bounds
		}
	}
	r, ok := g.tt.Find(name)
	if !ok {
		for _, a := range g.tt.AccessAll() {
			if strings.HasPrefix(a.Name, name) {
				return a.Bounds
			}
		}
		g.t.Errorf("画面上没有：%s", name)
	}
	return r
}

func TestTalkAI(t *testing.T) {
	g := open(t, setup{ai: true})
	g.tap("对话")
	g.mind.set(func() { g.mind.turns = []string{calls(two), said("好了。")} })
	g.say("都排上")
	g.ok("列出清单", g.has("采纳") && g.has("不用"))
	g.shot("操作-等确认")
	n := g.s().Bench.Peek().Tasks.Len()
	g.tap("采纳")
	g.until("答完", func() bool { return !g.s().AI().Busy() })
	g.rest()
	g.ok("采纳后光标回到输入框", g.writing())
	g.ok("照着改了", g.s().Bench.Peek().Tasks.Len() == n+2 && g.has("好了。"))
	g.tap("撤销")
	g.ok("撤得掉", g.has("已撤销") && len(live(g)) == 0)

	g.mind.set(func() { g.mind.turns = []string{calls(two)} })
	g.say("再排一次")
	g.tap("不用")
	g.until("停下", func() bool { return !g.s().AI().Busy() })
	g.rest()
	g.ok("不用后光标也在输入框，什么也没改", g.writing() && len(live(g)) == 0)

	g.mind.set(func() { g.mind.wrong = errors.New("现在的型号用不了了，去设置换一个型号") })
	g.say("在吗")
	g.ok("答不上来说原因", g.has("现在的型号用不了了，去设置换一个型号") && g.has("重试") && g.has("直接记下"))
	g.shot("操作-答不上")
	g.mind.set(func() { g.mind.wrong, g.mind.say = nil, "现在说完了。" })
	g.tap("重试")
	g.until("答完", func() bool { return !g.s().AI().Busy() })
	g.rest()
	g.ok("重试说得完", g.has("现在说完了。") && g.writing())

	// 答得慢的时候换到别的空间
	hold := make(chan struct{})
	g.mind.set(func() { g.mind.hold, g.mind.say = hold, "那边说完了。" })
	g.write("慢慢说")
	g.enter()
	g.ok("正在答，发送换成停止", g.has("停止") && g.has("正在回答"))
	g.tap("工作")
	g.tap(g.cat())
	g.ok("那边还在答，这里说一声", g.has("「个人」还在回答"))
	g.write("这边的事")
	g.enter()
	g.ok("这时不能发", g.draft() == "这边的事")
	g.shot("操作-别的空间在答")
	close(hold)
	g.mind.set(func() { g.mind.hold = nil })
	g.until("那边答完", func() bool { return !g.s().AI().Busy() })
	g.rest()
	g.ok("那边答完就不提了", !g.has("「个人」还在回答"))
	g.enter()
	g.until("答完", func() bool { return !g.s().AI().Busy() })
	g.ok("这时发得出去", g.draft() == "")

	// 停下来，说出来的留着
	hold = make(chan struct{})
	g.mind.set(func() { g.mind.hold = hold })
	g.write("再慢慢说")
	g.enter()
	g.tap("停止")
	g.until("停下", func() bool { return !g.s().AI().Busy() })
	g.rest()
	g.ok("停了能重试", g.has("重试") && g.writing())
	close(hold)
	g.mind.set(func() { g.mind.hold = nil })

	// 清单在别的空间等着，打开对话就到那边去
	g.mind.set(func() { g.mind.turns = []string{calls(two)} })
	g.over("")
	g.say("排一下")
	g.esc()
	g.tap("个人")
	g.tap("对话，等你确认")
	g.ok("打开对话就到等你确认的那边", g.s().Space().Name == "工作" && g.s().Chat.Peek() && g.has("采纳"))
	g.clean()
}

// 外面的 AI 直接改东西，没接 Gemini 也一样；在对话里看得到，能撤销
func TestOutside(t *testing.T) {
	g := open(t, setup{})
	change := func(changes string) {
		t.Helper()
		if _, ok, err := g.s().Outside(assistant.Caller{ID: "c1", Name: "claude-code"}, "change", `{"changes":[`+changes+`]}`); !ok || err != nil {
			t.Fatal(ok, err)
		}
		g.rest()
	}
	n := g.s().Bench.Peek().Tasks.Len()
	change(`{"op":"add_task","title":"给三脚架上油"},{"op":"add_project","name":"流星日历","kind":"app"}`)
	g.ok("小猫说一声："+g.cat(), g.s().Mood() == session.MoodNews && g.s().Bench.Peek().Tasks.Len() > n)
	g.tap(g.cat())
	g.ok("说清是谁改了什么", g.has("claude-code 改了 2 处") && g.has("撤销") && !g.has("采纳"))
	g.shot("操作-外面的 AI 改了东西")
	g.tap("撤销")
	g.ok("一起撤销", g.has("已撤销") && g.s().Bench.Peek().Tasks.Len() == n && !g.has("重试") && !g.has("直接记下"))
	g.esc()

	// 记的进展，写明是谁记的
	id := g.find("观星手册")
	change(`{"op":"add_note","about_id":"` + id + `","text":"目录排好了"}`)
	g.s().Open(session.Project, id)
	g.rest()
	g.tap("看原话")
	g.ok("写明是谁记的", g.has("claude-code 记的：目录排好了"))

	// 正看着的项目被它删了，回到还在的那页
	change(`{"op":"delete_project","id":"` + id + `"}`)
	g.ok("回到首页", g.s().Bench.Peek().Projects.Get(id) == nil && g.page() == session.Home)
	g.cmd(ui.KeyZ)
	g.ok("撤得回来", g.s().Bench.Peek().Projects.Get(id) != nil)
	g.clean()
}

// 输入框开着、一个字没改时，外面的 AI 改了这一栏，点到别处不能盖回去
func TestOutsideWhileOpen(t *testing.T) {
	g := open(t, setup{})
	id := g.find("观星手册")
	p := func() *domain.Project { return g.s().Bench.Peek().Projects.Get(id) }
	who := assistant.Caller{ID: "c1", Name: "claude-code"}
	g.s().Open(session.Project, id)
	g.rest()
	g.tap("目标：" + p().Goal + "，点按修改")
	if _, _, err := g.s().Outside(who, "change", `{"changes":[{"op":"update_project","id":"`+id+`","goal":"外面写的"}]}`); err != nil {
		t.Fatal(err)
	}
	g.rest()
	g.enter()
	g.ok("目标没盖掉："+p().Goal, p().Goal == "外面写的")
	g.clean()
}

// 你那句没答上，外面的 AI 又改了东西，两句各有各的按钮
func TestOutsideAfterFailure(t *testing.T) {
	g := open(t, setup{ai: true})
	g.tap(g.cat())
	g.mind.set(func() { g.mind.wrong = errors.New("网络断了") })
	g.say("在吗")
	if _, _, err := g.s().Outside(assistant.Caller{ID: "c1", Name: "claude-code"}, "change", `{"changes":[{"op":"add_task","title":"给三脚架上油"}]}`); err != nil {
		t.Fatal(err)
	}
	g.rest()
	g.ok("都在", g.has("重试") && g.has("直接记下") && g.has("撤销"))
	g.shot("操作-没答上又被改了")
	g.tap("撤销")
	g.ok("撤的是外面改的", g.has("已撤销") && g.has("重试"))
	g.clean()
}

// 删掉眼前的任务、项目，回到还在的那页；能撤销
func TestDelete(t *testing.T) {
	g := open(t, setup{})
	project := g.find("观星手册")
	g.s().Open(session.Project, project)
	g.rest()
	task := g.s().Bench.Peek().TasksOf(project)[0].ID
	g.s().Open(session.Task, task)
	g.rest()
	g.tap("更多操作")
	g.shot("操作-删除任务")
	g.tap("删除")
	g.ok("任务没了，回到项目", g.s().Bench.Peek().Tasks.Get(task) == nil && g.page() == session.Project)
	g.tap("更多操作")
	g.shot("操作-删除项目")
	g.tap("删除")
	g.ok("项目没了，回到首页："+g.told(), g.s().Bench.Peek().Projects.Get(project) == nil && len(g.s().Bench.Peek().TasksOf(project)) == 0 && g.page() == session.Home)
	g.cmd(ui.KeyZ)
	g.cmd(ui.KeyZ)
	g.ok("撤得回来", g.s().Bench.Peek().Projects.Get(project) != nil && g.s().Bench.Peek().Tasks.Get(task) != nil)
	g.clean()
}

// live 是 two 里那两件还在的
func live(g *stage) (out []string) {
	for _, t := range g.s().Bench.Peek().Tasks.All() {
		if t.Say == "买牛奶" || t.Say == "买面包" {
			out = append(out, t.Say)
		}
	}
	return out
}

func TestDrafts(t *testing.T) {
	g := open(t, setup{})
	const cat = "对话，没接 AI"
	to := func(space string) { g.esc(); g.tap(space); g.tap(cat) }
	g.tap(cat)
	g.write("周末去看展")
	to("工作")
	g.ok("换到没写过的空间，框是空的", g.draft() == "" && !g.has("周末去看展"))
	g.ok("换过来光标在输入框", g.writing())
	g.cmd(ui.KeyZ)
	g.ok("撤销打字也不带出别的空间的", g.draft() == "")
	g.write("周五前把合同发出去")
	to("个人")
	g.ok("换回来还是这边写的："+g.draft(), g.draft() == "周末去看展")
	to("工作")
	g.enter()
	g.ok("发出去，记在写它的空间", strings.Contains(g.thread(), "合同") && g.draft() == "")
	to("个人")
	g.ok("另一边没多出这句，自己的草稿也没动", !strings.Contains(g.thread(), "合同") && g.draft() == "周末去看展")
	// 一句话就换了空间：清掉的是说它的那边，光标留着接着说
	g.over("新建一个副业空间")
	g.enter()
	g.ok("到了新空间，框是空的", g.s().Space().Name == "副业" && g.draft() == "")
	g.ok("光标还在输入框", g.writing())
	to("个人")
	g.ok("说过的不留在原来那边", g.draft() == "")
	g.clean()
}

func TestTrouble(t *testing.T) {
	g := open(t, setup{fresh: blanked})
	g.tap("说一件")
	g.ok("空的首页能直接说", g.s().Chat.Peek() && g.writing())
	g.say("买一盆薄荷")
	g.esc()
	g.ok("说完就有要做的", g.first() == "买一盆薄荷")

	g = open(t, setup{})
	g.data.set(func() { g.data.broken = errors.New("磁盘满了") })
	g.tap("对话，没接 AI")
	g.say("观星手册 存不上的那句")
	g.until("说没存上", func() bool { return g.has("没有保存：磁盘满了") })
	g.esc()
	g.s().Open(session.Task, g.find("加上流星雨提醒"))
	g.rest()
	g.tap("放回候选")
	g.ok("刚做的事也说", g.told() != "" && g.has("撤销"))
	n, bad := g.box("撤销"), g.box("重试")
	g.ok("两样叠着，都看得全", n.Y+n.H <= bad.Y)
	g.shot("操作-没存上又改了一处")
	g.s().Command("unsaved")
	g.until("退出时说清会丢", func() bool { return g.has("仍要退出") })
	g.data.set(func() { g.data.broken = nil })
	g.wait(4 * time.Second)
	g.until("自己又存了一次", func() bool { return g.s().Trouble.Peek() == nil })
	g.rest()
	g.ok("存上了就不说了", !g.has("没有保存"))
	g.clean()
}

func TestKeys(t *testing.T) {
	g := open(t, setup{fresh: days, name: "Simon"})
	g.go_(session.Tasks)
	g.tap("寄快递")
	state := func() domain.TaskState { return g.taskOf("寄快递").State }
	g.cmd(ui.KeyN)
	g.write("1")
	g.ok("对话开着时，数字不当回答", state() == domain.Open)
	g.over("")
	g.esc()
	g.key(0, ui.Key1)
	g.ok("数字 1 就是第一个按钮", state() == domain.Done && strings.Contains(g.told(), "已完成「"))
	g.s().Undo()
	g.rest()
	g.ok("撤销回来", state() == domain.Open && strings.Contains(g.told(), "撤销"))
	g.ok("做完就回到原来那页", g.page() == session.Tasks)
	g.tap("寄快递")

	g.key(0, ui.KeyS)
	g.ok(fmt.Sprint("按 S 打开状态：", g.menu()), strings.Join(g.menu(), ",") == "候选,进行中,等待中,已完成,已放弃")
	g.shot("操作-状态菜单")
	g.key(0, ui.Key3)
	g.ok("选了等待中，就能写等谁", state() == domain.Waiting && g.has("在等：对方，点按修改"))
	g.key(0, ui.KeyS)
	g.key(0, ui.Key2)
	g.ok("等到了，回到进行中", state() == domain.Open)
	g.key(0, ui.KeyP)
	g.ok(fmt.Sprint("按 P 打开优先级：", g.menu()), strings.Join(g.menu(), ",") == "没定,紧急,高,中,低")
	g.key(0, ui.Key2)
	g.ok("标了高", g.taskOf("寄快递").Priority == domain.High)

	g.go_(session.All)
	g.tap("新建项目")
	g.write("写到一半")
	g.esc()
	g.ok("Esc 只收起表单，焦点回到按钮："+g.focus(), g.page() == session.All && g.focused("新建项目"))
	g.tap("独立开发的更多操作")
	g.key(0, ui.KeyEnd)
	g.ok("End 到最后一项："+g.focus(), g.focused("解散领域"))
	g.key(0, ui.KeyHome)
	g.ok("Home 到第一项："+g.focus(), g.focused("改名"))
	g.key(0, ui.KeyTab)
	g.ok("Tab 收起菜单", len(g.menu()) == 0)

	g.go_(session.Spaces)
	g.tap("个人的更多操作")
	g.key(0, ui.KeyDown)
	g.enter()
	g.ok("回车就在改名："+g.focus(), g.focused("空间名称"))
	g.write("工作")
	g.enter()
	g.ok("重名说得出原因", strings.Contains(g.told(), "已经有同名的空间"))
	g.ok("改完焦点回到菜单按钮："+g.focus(), g.focused("个人的更多操作"))
	g.tap("新建空间")
	g.write("副业")
	g.esc()
	g.ok("写着字按 Esc，只收起表单："+g.focus(), g.page() == session.Spaces && len(g.s().Bench.Peek().SpaceList()) == 2 && g.focused("新建空间"))
	g.tap("新建空间")
	g.write("工作")
	g.enter()
	g.ok("重名建不成，写的留着："+g.value("空间名称"), len(g.s().Bench.Peek().SpaceList()) == 2 && g.value("空间名称") == "工作")
	g.over("副业")
	g.enter()
	g.ok("建好后表单收起", len(g.s().Bench.Peek().SpaceList()) == 3 && g.has("新建空间"))
	g.clean()
}

func (g *stage) value(name string) string {
	for _, a := range g.tt.AccessAll() {
		if a.Name == name && a.Value != "" {
			return a.Value
		}
	}
	return ""
}

func TestBack(t *testing.T) {
	g := open(t, setup{fresh: days})
	g.go_(session.All)
	g.tt.Scroll(ui.Point{X: 700, Y: 400}, 0, 700)
	g.rest()
	y := g.y()
	g.ok(fmt.Sprint("滚得动：", y), y > 200)
	g.tt.ClickAt(ui.Point{X: 500, Y: 420})
	g.rest()
	g.ok("打开后从顶上看起", g.page() == session.Project && g.y() == 0)
	g.tap("返回")
	g.ok(fmt.Sprint("返回时还在原来的高度：", g.y(), "/", y), g.page() == session.All && g.y() == y)

	g.cmd(ui.KeyF)
	g.write("季度")
	g.ok("搜索时从顶上看起", g.s().Searching() && g.y() == 0 && g.has("季度汇报"))
	g.shot("操作-搜索")
	g.tap("季度汇报")
	g.ok("打开别的空间的项目，就在那个空间", g.page() == session.Project && g.s().Space().Name == "工作")
	g.tap("返回")
	g.ok("返回到搜索结果", g.s().Searching() && g.s().Query.Peek() == "季度" && g.s().Space().Name == "个人")
	g.tap("返回")
	g.ok(fmt.Sprint("再返回只收起搜索，底下那页没动：", g.y()), !g.s().Searching() && g.page() == session.All && g.y() == y)
	g.cmd(ui.KeyF)
	g.write("记账")
	g.esc()
	g.ok("Esc 也只收起搜索", !g.s().Searching() && g.page() == session.All)
	g.ok("焦点还给放大镜："+g.focus(), g.focused("搜索"))

	// 提示：说完自己收，指着就不收，收了照样能撤销
	g.s().Open(session.Task, g.find("买牛奶"))
	g.rest()
	g.key(0, ui.Key1)
	g.ok("有提示", g.has("撤销"))
	g.shot("操作-提示")
	n, cat := g.box("撤销"), g.box("对话，没接 AI")
	g.ok("提示在小猫旁边，同一排", cat.X-n.X-n.W < 24 && abs(n.Y+n.H/2-cat.Y-cat.H/2) < 2)
	_ = g.tt.Hover("撤销")
	g.wait(7 * time.Second)
	g.ok("指着提示，它不收", g.has("撤销"))
	g.tt.MoveTo(ui.Point{X: 400, Y: 300})
	g.wait(3 * time.Second)
	g.ok("移开以后自己收回去", !g.has("撤销"))
	g.s().Undo()
	g.rest()
	g.ok("收回以后照样能撤销："+g.told(), strings.HasPrefix(g.told(), "已撤销："))
	g.clean()
}

func abs(x float32) float32 { return max(x, -x) }

func TestEdits(t *testing.T) {
	g := open(t, setup{fresh: days})
	g.go_(session.Tasks)
	g.ok("收起的任务单列", g.has("已收起"))
	g.tap("修台灯")
	g.ok("说得出收起多久", g.has("·  已收起，70 天没动静"))
	g.tap("继续")
	g.ok("继续以后不再收起", !g.has("已收起"))
	g.tap("日期：没有写，点按修改")
	g.write("随便写的")
	g.enter()
	g.ok("看不懂的日子留在原处说原因", g.has("没看懂这个日子，"+dayHint) && g.focused("日期"))
	g.over("3 天后")
	g.enter()
	g.ok("改了日期："+g.told(), strings.HasPrefix(g.told(), "日期已改为"))
	g.ok("焦点回到那一行："+g.focus(), strings.HasPrefix(g.focus(), "日期："))
	g.tap("更多操作")
	menu := strings.Join(g.menu(), ",")
	g.ok("同名的项目分得清："+menu, strings.Contains(menu, "归入 记账（独立开发）") && strings.Contains(menu, "归入 记账（站点）") && strings.Contains(menu, "归入 相册"))
	g.shot("操作-长菜单")
	top, low := g.box("归入 记账（独立开发）"), g.box("归入 小工具 30")
	g.ok("菜单放不下就滚，不漏出去", top.H > 20 && low.H == 0)
	g.key(0, ui.KeyEnd)
	g.ok("用键盘走到底，最后一项看得见："+g.focus(), g.box(g.focus()).H > 20)
	g.esc()
	g.ok("Esc 只收起菜单", g.page() == session.Task && len(g.menu()) == 0)
	// 移开就存，Esc 放弃
	g.tap("完成标准：没有写，点按修改")
	g.write("亮了就行")
	g.tt.ClickAt(ui.Point{X: 900, Y: 700})
	g.rest()
	g.ok("点到别处就存", g.taskOf("修台灯").Done == "亮了就行")
	g.tap("完成标准：亮了就行，点按修改")
	g.over("不要这个")
	g.esc()
	g.ok("Esc 放弃，也没离开", g.page() == session.Task && g.taskOf("修台灯").Done == "亮了就行")
	g.tap("AI")
	g.ok("换执行者", g.taskOf("修台灯").Owner == "ai")

	g.s().Open(session.Project, g.find("相册"))
	g.rest()
	g.tap("更多操作")
	menu = strings.Join(g.menu(), ",")
	g.ok("换状态不在菜单里："+menu, strings.Contains(menu, "设定停止条件") && !strings.Contains(menu, "暂停"))
	g.tap("设定停止条件")
	g.ok("直接写停止条件："+g.focus(), g.focused("停止条件"))
	g.write("没人用就停")
	g.enter()
	g.ok("存下了", g.s().Bench.Peek().Projects.Get(g.find("相册")).Stop == "没人用就停")
	id := g.find("相册")
	g.tap("项目名称：相册，点按修改")
	g.over("旧照片")
	g.enter()
	g.ok("项目改名", g.s().Bench.Peek().Projects.Get(id).Name == "旧照片" && g.has("旧照片"))
	g.clean()
}

func TestLate(t *testing.T) {
	g := open(t, setup{fresh: late})
	g.ok("正在问的不占最前面："+g.first(), g.first() == "写介绍")
	g.ok("问过得最久的那件，说清还有几件", g.has("续签证：做完了吗？") && !g.has("写介绍：做完了吗？"))
	g.shot("操作-过期")
	g.tap("改日子")
	g.ok(fmt.Sprint("改日子的选择：", g.menu()), len(g.menu()) >= 4)
	for _, r := range g.menu() {
		b := g.box(r)
		g.ok(r+" 看得到", b.Y >= 0 && b.Y+b.H <= 800 && b.H > 20)
	}
	g.tap("下周一")
	g.ok("改好了说得出哪天："+g.told(), strings.HasPrefix(g.told(), "日期已改为"))
	g.ok("接着问下一件", g.has("写介绍：做完了吗？") && g.first() == "定好分类")
	g.tap("还在做")
	g.ok("还在做，说几天后再问："+g.told(), strings.Contains(g.told(), "3 天后再问") && !g.has("写介绍：做完了吗？"))
	g.s().Undo()
	g.rest()
	g.ok("撤销以后又问", g.has("写介绍：做完了吗？"))
	g.s().Open(session.Task, g.find("寄快递"))
	g.rest()
	g.tap("更多操作")
	g.tap("先做这件")
	g.ok("说了先做："+g.told(), strings.Contains(g.told(), "接下来先做「寄快递」"))
	g.tap("返回")
	g.ok("首页就是它", g.first() == "寄快递" && strings.Contains(g.thread(), "你说过先做它"))
	g.clean()

	g = open(t, setup{fresh: lone})
	g.ok("没有别的可换，就叫跳过", g.has("跳过") && !g.has("换一件"))
	g.tap("跳过")
	g.tap("说下一步")
	g.ok("先到那个项目，再打开对话", g.page() == session.Project && g.s().Chat.Peek() && g.writing())
	g.say("画三张草图")
	g.ok("说的就是它的下一步", g.has("先画三张草图。"))
	g.clean()
}

func TestProject(t *testing.T) {
	g := open(t, setup{fresh: rich, h: 900, w: 1280})
	id := g.find("候鸟地图")
	p := func() *domain.Project { return g.s().Bench.Peek().Projects.Get(id) }
	g.s().Open(session.Project, id)
	g.rest()
	g.shot("操作-项目")
	for _, x := range []string{"做完了 36 件", "现在", "在等", "接下来"} {
		g.ok("四栏："+x, g.has(x))
	}
	g.tap("线上地址")
	g.ok(fmt.Sprint("链接在浏览器里开：", g.tt.OpenedURLs()), len(g.tt.OpenedURLs()) == 1)
	g.tap("改链接")
	g.say("example.org/new 新的地方")
	g.ok("加了一个链接", len(p().Links) == 5 && g.has("新的地方"))
	g.say("不是网址")
	g.ok("认不出网址要说", g.has("没认出网址，写成 github.com/… 这样"))
	g.tap("删掉搜索后台")
	g.ok("删得掉", len(p().Links) == 4 && !g.has("删掉搜索后台"))
	g.shot("操作-改链接")
	g.esc()
	g.ok("收起以后还在这页，焦点在改链接："+g.focus(), g.page() == session.Project && g.focused("改链接"))

	g.tap("加一件")
	g.say("画一张海报")
	g.say("印二十份")
	n := 0
	for _, x := range g.s().Bench.Peek().Tasks.All() {
		if x.Say == "画一张海报" || x.Say == "印二十份" {
			n++
		}
	}
	g.ok("一件接一件地加", n == 2)
	g.esc()
	g.ok("焦点回到加一件："+g.focus(), g.focused("加一件"))
	g.tap("还有 5 件")
	g.ok("展开以后都看得到，焦点接着往下", g.has("画一张海报") && g.has("印二十份") && g.focus() != "")

	g.key(0, ui.KeyP)
	g.ok(fmt.Sprint("按 P 改项目优先级：", g.menu()), len(g.menu()) == 5)
	g.key(0, ui.Key4)
	g.ok("说清名下没定的跟着走："+g.told(), strings.Contains(g.told(), "没定优先级的任务跟着它"))
	g.s().Undo()
	g.rest()

	g.tap("修改说明")
	g.over("- 第一条")
	g.enter()
	g.write("第二条")
	g.shot("操作-改说明")
	g.key(ui.Super, ui.KeyEnter)
	g.ok("说明改好了，排成列表："+p().Memo, p().Memo == "- 第一条\n- 第二条" && g.has("第二条"))
	g.ok("焦点回到修改："+g.focus(), g.focused("修改说明"))

	g.key(0, ui.KeyS)
	g.ok(fmt.Sprint("按 S 换状态：", g.menu()), len(g.menu()) >= 5)
	g.tap("完结")
	g.ok("状态里能完结", g.has("项目已完结。"))
	g.s().Undo()
	g.rest()
	g.tap("Mindset：各状态是什么样子")
	g.ok("点状态旁边的图标，就到这个类型", g.page() == session.Mindset && g.s().Route().Kind == domain.Site)
	g.clean()
}

func TestMindset(t *testing.T) {
	g := open(t, setup{fresh: rich})
	g.go_(session.Mindset)
	for _, k := range []string{"APP", "工具", "长期", "站点"} {
		g.tap(k)
		g.ok(k+"从开发开始", g.has("开发"))
	}
	name := func() string {
		for _, a := range g.tt.AccessAll() {
			if strings.HasPrefix(a.Name, "迭代的说明：") {
				return a.Name
			}
		}
		return ""
	}
	was := name()
	g.ok("写着有哪些项目在这个状态", g.has("候鸟地图"))
	g.tap(was)
	g.over("一次只改一页，改完就停")
	g.enter()
	g.ok("说明能改写："+name(), strings.Contains(name(), "一次只改一页，改完就停"))
	g.shot("操作-Mindset")
	g.tap("换回原来的")
	g.ok("换得回来："+name(), name() == was)
	g.s().Undo()
	g.rest()
	g.ok("也能撤销", strings.Contains(name(), "一次只改一页"))
	g.clean()
}

func TestCreate(t *testing.T) {
	g := open(t, setup{})
	g.go_(session.All)
	g.tap("新建领域")
	g.ok("建领域时只填名称", !g.has("类型") && g.focused("领域名称"))
	g.write("试验田")
	g.enter()
	g.ok("建好以后表单收起，焦点回到按钮："+g.focus(), g.has("试验田") && g.focused("新建领域"))
	g.tap("新建项目")
	g.write("装书架")
	g.tap("类型：APP")
	g.ok(fmt.Sprint("类型：", g.menu()), strings.Join(g.menu(), ",") == "APP,站点,工具,长期,其他")
	g.shot("操作-新建项目")
	head, form := g.box("全部项目"), g.box("项目名称")
	g.ok(fmt.Sprint("表单和页名同一行：", head, form), form.Y < head.Y+head.H)
	g.tap("其他")
	g.tap("领域：无")
	g.tap("试验田")
	g.tap("新建")
	p := g.s().Bench.Peek().Projects.Get(g.find("装书架"))
	g.ok("项目建在选的领域里", p.Kind == domain.Other && p.AreaID != "")
	g.tap("试验田的更多操作")
	g.tap("改名")
	g.write("菜地")
	g.enter()
	g.ok("领域改名，焦点回到按钮："+g.focus(), g.has("菜地") && g.focused("更多操作"))
	g.clean()
}

func TestMoon(t *testing.T) {
	g := open(t, setup{fresh: heavy})
	g.ok("首页没有侧边栏", g.s().Spot() == "" && !g.has("Mindset"))
	moon := func() ui.Rect {
		for _, a := range g.tt.AccessAll() {
			if strings.HasPrefix(a.Name, "全部任务。") || strings.HasPrefix(a.Name, "回首页。") {
				return a.Bounds
			}
		}
		g.t.Fatalf("没有月亮：%q", g.tt.Texts())
		return ui.Rect{}
	}
	mid := func(r ui.Rect) ui.Point { return ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2} }
	from := mid(moon())
	g.tt.ClickAt(from)
	g.rest()
	g.ok("点月亮到全部任务，侧边栏出现", g.page() == session.Tasks && g.has("Mindset"))
	g.ok("月亮原地不动", abs(mid(moon()).X-from.X) < 1 && abs(mid(moon()).Y-from.Y) < 1)
	g.tt.ClickAt(from)
	g.rest()
	g.ok("鼠标不挪再点，回首页", g.page() == session.Home && !g.has("Mindset"))
	g.tt.ClickAt(from)
	g.rest()
	g.tt.Scroll(ui.Point{X: 700, Y: 500}, 0, 900)
	g.rest()
	g.wait(time.Second)
	dock := mid(moon())
	g.ok(fmt.Sprint("往下滚，月亮停在顶栏中线上：", dock), abs(dock.Y-28) < 1)
	g.shot("操作-月亮停进顶栏")
	g.tt.ClickAt(dock)
	g.rest()
	g.ok("停在顶栏也点得到", g.page() == session.Home && g.y() == 0)
	g.tt.ClickAt(from)
	g.rest()
	g.ok(fmt.Sprint("再进来停在原处：", g.y()), g.page() == session.Tasks && g.y() == 900)
	g.tt.ClickAt(ui.Point{X: 600, Y: 400})
	g.rest()
	g.ok("从清单里打开一件，侧边栏留着，标着从哪来", g.page() == session.Task && g.s().Spot() == session.Tasks && g.has("Mindset"))
	g.tap("返回")
	g.ok("返回还在那一行", g.page() == session.Tasks && g.y() == 900)
	g.tap("全部项目")
	g.ok("侧边栏里换页", g.page() == session.All)
	g.esc()
	g.ok("Esc 回首页", g.page() == session.Home)
	for range 7 {
		g.tt.ClickAt(from)
	}
	g.rest()
	g.ok("连点七下，页面和侧边栏对得上", (g.page() == session.Home) == !g.has("Mindset"))
	g.go_(session.Tasks)
	g.tap("进行中")
	g.ok("点组名收起这一组", !g.has("零碎的事 1"))
	g.go_(session.Home)
	g.go_(session.Tasks)
	g.ok("来回切还记得收起了", !g.has("零碎的事 1"))
	g.tap("进行中")
	g.ok("再点又打开", g.has("零碎的事 1"))
	g.tap("工作")
	g.ok("换空间，还在全部任务", g.page() == session.Tasks && g.s().Space().Name == "工作")
	g.clean()
}
