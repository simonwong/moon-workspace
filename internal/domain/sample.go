package domain

import (
	"slices"
	"strings"
	"time"
)

// Sample 是第一次打开时的内容，都是编的，日期跟着当天走。各种状态都有一件，一眼看得出每页是做什么的。
// README 里的图也是用它画的，见 internal/screen/showcase_test.go。
func Sample(now time.Time) *Bench {
	wb := Empty()
	run := func(days int, op Op) string {
		before := wb.Seq
		r := Apply(wb, op, Stamp(now.Add(-time.Duration(days)*24*time.Hour)))
		if r.Refused {
			panic("示例数据：" + r.Tell)
		}
		wb = r.Bench
		if len(wb.Changes) == 0 || wb.Seq == before {
			return ""
		}
		for _, b := range last(wb.Changes).Before {
			if b.Was == nil {
				return b.ID
			}
		}
		return ""
	}
	next := func(id string) string { return wb.Next(id, ToDay(now)).ID }
	in := func(days int) *When {
		d := AddDays(ToDay(now), days)
		return &When{Text: DayText(d, now), From: d, To: d}
	}
	no, yes := false, true
	// task 是 days 天以前记下的一件，later 是先放进候选
	task := func(days int, space, project string, later bool, d Draft) string {
		which := &no
		if later {
			which = &yes
		}
		return run(days, Op{Do: "task", SpaceID: space, ProjectID: project, Draft: &d, Later: which})
	}
	// did 是早先做完的
	did := func(space, project string, days int, says ...string) {
		for i, say := range says {
			id := task(days-i*4, space, project, false, Draft{Say: say})
			run(days-i*4-2, Op{Do: "finish", ID: id})
		}
	}

	work := run(90, Op{Do: "space", Name: "工作"})
	site := run(12, Op{Do: "project", SpaceID: work, Name: "官网改版", Kind: Site, Text: "官网要改版，先把首页做出来", First: &Draft{Say: "写完首页的文案", Done: "三段，每段不超过两句"}})
	task(4, work, site, true, Draft{Say: "请设计师看一遍手机上的样子"})
	run(6, Op{Do: "project", SpaceID: work, Name: "新人手册", Kind: Other, Text: "下个月来两位新同事", First: &Draft{Say: "列出第一周要做的事"}})
	task(3, work, "", false, Draft{Say: "订下周二的会议室"})
	task(2, work, "", false, Draft{Say: "交季度总结", When: in(3)})

	home := run(90, Op{Do: "space", Name: "个人"})
	run(90, Op{Do: "set-background", ID: home, Background: "白天上班，晚上和周末才有时间。\n今年最想做成的是观星手册上架，其余的不急。"})
	solo := run(88, Op{Do: "area", SpaceID: home, Name: "独立开发"})
	write := run(88, Op{Do: "area", SpaceID: home, Name: "写和录"})
	life := run(88, Op{Do: "area", SpaceID: home, Name: "生活"})

	// 手上的事最多的一个，资料也最全
	app := run(50, Op{Do: "project", SpaceID: home, AreaID: solo, Name: "观星手册", Kind: App, Text: "想做一个抬头就能认星星的 APP", First: &Draft{Say: "画出星图页", Done: "北斗七星找得到，转动手机星图跟着转"}})
	run(44, Op{Do: "finish", ID: next(app), Text: "星图页画好了"})
	did(home, app, 40, "接上每天的日落时间", "给十二星座配色", "写好二十颗亮星的介绍", "去郊外试用一晚")
	run(30, Op{Do: "edit-project", ID: app, Patch: &Patch{
		Goal:  new("让第一次看星星的人，抬头五分钟就认出三颗"),
		Links: &[]Link{{URL: "https://stars.example.com", Name: "介绍页"}, {URL: "https://data.example.org/meteors", Name: "流星雨时间表"}},
		Memo:  new("**上架前要看的**\n- 红光模式下，字还看得清\n- 没有网络时，星图照样能用\n\n流星雨的时间每年更新一次，来源写在“关于”里。"),
	}})
	task(9, home, app, false, Draft{Say: "写上架要用的介绍"})
	task(9, home, app, false, Draft{Say: "加上流星雨提醒", Done: "前一天傍晚提醒一次，能关掉", Priority: High, Then: "请三位朋友试用一周"})
	run(4, Op{Do: "wait", ID: task(6, home, app, false, Draft{Say: "画应用图标"}), On: "小林的三张草图", Days: 9})
	task(8, home, app, true, Draft{Say: "试试深色的图标", Priority: Low})
	task(5, home, app, true, Draft{Say: "加上行星的位置"})

	cards := run(66, Op{Do: "project", SpaceID: home, AreaID: solo, Name: "单词卡片", Kind: Tool, Text: "背单词用的小工具，先给自己用", First: &Draft{Say: "发布一个可用版本", Ships: true}})
	run(41, Op{Do: "finish", ID: next(cards), Text: "能用了"})
	run(20, Op{Do: "set-state", ID: cards, State: "care"})

	blog := run(70, Op{Do: "project", SpaceID: home, AreaID: write, Name: "读书笔记站", Kind: Site, Text: "把读书笔记放到网上", First: &Draft{Say: "搭好首页"}})
	run(62, Op{Do: "finish", ID: next(blog), Text: "首页搭好了"})
	run(60, Op{Do: "set-state", ID: blog, State: "iterate"})
	run(8, Op{Do: "wait", ID: task(10, home, blog, false, Draft{Say: "整理前十篇笔记"}), On: "朋友帮忙校对", Days: 7, Text: "前十篇发给朋友校对了"})

	show := run(80, Op{Do: "project", SpaceID: home, AreaID: write, Name: "周末播客", Kind: Ongoing, Text: "两周一期，先做起来", First: &Draft{Say: "录第一期"}})
	run(76, Op{Do: "finish", ID: next(show)})
	did(home, show, 34, "录第十期", "录第十一期")
	task(3, home, show, false, Draft{Say: "录第十二期", When: in(4)})

	photo := run(26, Op{Do: "project", SpaceID: home, AreaID: life, Name: "胶片相册", Kind: Tool, Text: "想把家里的老胶片都扫出来", First: &Draft{Say: "扫完第一盒胶片"}})
	run(15, Op{Do: "finish", ID: next(photo), Text: "第一盒扫完了"})
	task(7, home, photo, false, Draft{Say: "给照片写上年份和地点"})

	garden := run(60, Op{Do: "project", SpaceID: home, AreaID: life, Name: "阳台种菜", Kind: Ongoing, Text: "阳台想种点菜", First: &Draft{Say: "买两袋营养土"}})
	run(10, Op{Do: "set-state", ID: garden, State: Paused, Text: "太冷了，开春再说"})

	shelf := run(75, Op{Do: "project", SpaceID: home, AreaID: life, Name: "旧书架翻新", Kind: Other, Text: "把旧书架重新刷一遍", First: &Draft{Say: "打磨和上漆"}})
	run(48, Op{Do: "finish", ID: next(shelf)})
	run(47, Op{Do: "set-state", ID: shelf, State: Completed})
	run(20, Op{Do: "finish", ID: task(24, home, "", false, Draft{Say: "换好自行车的刹车线"})})

	task(2, home, "", false, Draft{Say: "给自行车打气"})
	task(2, home, "", false, Draft{Say: "订周末露营的营地", When: in(1)})
	task(1, home, "", false, Draft{Say: "给妈妈挑生日礼物", When: in(6)})
	run(3, Op{Do: "remember", SpaceID: home, Text: "晚上十点以后不排事"})
	run(1, Op{Do: "lead", ID: app})
	// 上面是一个项目一个项目写的，说过的话要按时间排
	slices.SortStableFunc(wb.Entries, func(a, b *Entry) int { return strings.Compare(a.At, b.At) })
	slices.SortStableFunc(wb.Changes, func(a, b *Change) int { return strings.Compare(a.At, b.At) })
	return wb.Enter(home)
}
