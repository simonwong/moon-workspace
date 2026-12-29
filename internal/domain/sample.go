package domain

import "time"

// Sample 是测试版第一次打开时的内容，都是编的。各种状态都有一件，改界面时一眼看得全。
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
	no, yes := false, true

	work := run(60, Op{Do: "space", Name: "工作"})
	run(12, Op{Do: "project", SpaceID: work, Name: "示例官网改版", Kind: Site, Text: "官网要改版，先把首页做出来", First: &Draft{Say: "写完首页的文案", Done: "三段，每段不超过两句"}})
	run(3, Op{Do: "task", SpaceID: work, Draft: &Draft{Say: "订下周二的会议室"}, Text: "下周二要开会，订个会议室"})

	home := run(60, Op{Do: "space", Name: "个人"})
	run(60, Op{Do: "set-background", ID: home, Background: "白天上班，晚上和周末才有时间。\n今年最想做成的是番茄钟上架，其余的不急。"})
	solo := run(58, Op{Do: "area", SpaceID: home, Name: "独立开发"})
	app := run(50, Op{Do: "project", SpaceID: home, AreaID: solo, Name: "番茄钟", Kind: App, Text: "想做一个番茄钟", First: &Draft{Say: "画出计时页", Done: "开始、暂停、结束都有"}})
	run(20, Op{Do: "finish", ID: next(app), Text: "计时页画好了"})
	run(9, Op{Do: "task", SpaceID: home, ProjectID: app, Draft: &Draft{Say: "写上架要用的介绍"}, Later: &no})
	run(9, Op{Do: "task", SpaceID: home, ProjectID: app, Draft: &Draft{Say: "加上结束时的提示音", Priority: High}, Later: &no})
	run(8, Op{Do: "task", SpaceID: home, ProjectID: app, Draft: &Draft{Say: "试试深色的图标", Priority: Low}, Later: &yes})
	blog := run(40, Op{Do: "project", SpaceID: home, AreaID: solo, Name: "读书笔记站", Kind: Site, Text: "把读书笔记放到网上", First: &Draft{Say: "整理前十篇笔记"}})
	run(6, Op{Do: "wait", ID: next(blog), On: "朋友帮忙校对", Days: 5, Text: "前十篇发给朋友校对了"})
	garden := run(45, Op{Do: "project", SpaceID: home, Name: "阳台种菜", Kind: Ongoing, Text: "阳台想种点菜", First: &Draft{Say: "买两袋营养土"}})
	run(10, Op{Do: "set-state", ID: garden, State: Paused, Text: "太冷了，开春再说"})
	run(2, Op{Do: "task", SpaceID: home, Draft: &Draft{Say: "给自行车打气"}, Text: "自行车没气了"})
	run(1, Op{Do: "lead", ID: app})
	return wb.Enter(home)
}
