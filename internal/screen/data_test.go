package screen

import (
	"fmt"
	"strings"
	"time"

	"moon-workspace/internal/domain"
)

// hand 从空的开始一步步做出来，和真用出来的一样。内容都是编的。
type hand struct {
	wb *domain.Bench
	at time.Time
}

func by(at time.Time) *hand { return &hand{domain.Empty(), at} }

func idsOf(wb *domain.Bench) map[string]bool {
	out := map[string]bool{}
	for _, x := range wb.Spaces.All() {
		out[x.ID] = true
	}
	for _, x := range wb.Areas.All() {
		out[x.ID] = true
	}
	for _, x := range wb.Projects.All() {
		out[x.ID] = true
	}
	for _, x := range wb.Tasks.All() {
		out[x.ID] = true
	}
	return out
}

// run 是 days 天以前做的一处改动，交回新建出来的那个。
func (b *hand) run(days int, op domain.Op) string {
	r := domain.Apply(b.wb, op, domain.Stamp(b.at.AddDate(0, 0, -days)))
	if r.Refused {
		panic(r.Tell)
	}
	had := idsOf(b.wb)
	b.wb = r.Bench
	for id := range idsOf(b.wb) {
		if !had[id] {
			// 建项目时会顺手带出第一步，要的是项目
			if t := b.wb.Tasks.Get(id); t != nil && op.Do != "task" {
				continue
			}
			return id
		}
	}
	return ""
}

func (b *hand) in(space string) *domain.Bench {
	next := *b.wb
	next.Active = space
	return &next
}

// next 是这个项目正在做的那件
func (b *hand) next(project string) string {
	for _, t := range b.wb.Tasks.All() {
		if t.ProjectID == project && domain.IsLive(t) && t.State != domain.Candidate {
			return t.ID
		}
	}
	panic("没有下一步")
}

func ptr[T any](v T) *T { return &v }

func (b *hand) space(days int, name string) string {
	return b.run(days, domain.Op{Do: "space", Name: name})
}
func (b *hand) area(days int, space, name string) string {
	return b.run(days, domain.Op{Do: "area", SpaceID: space, Name: name})
}
func (b *hand) project(days int, space, area, name string, kind domain.Kind, first string) string {
	op := domain.Op{Do: "project", SpaceID: space, AreaID: area, Name: name, Kind: kind}
	if first != "" {
		op.First = &domain.Draft{Say: first}
	}
	return b.run(days, op)
}
func (b *hand) task(days int, space, project string, later bool, d domain.Draft) string {
	return b.run(days, domain.Op{Do: "task", SpaceID: space, ProjectID: project, Draft: &d, Later: &later})
}
func (b *hand) day(n int) *domain.When {
	d := domain.AddDays(domain.ToDay(b.at), n)
	return &domain.When{Text: domain.DayText(d, b.at), From: d, To: d}
}

// blanked 是刚建好，什么都没有
func blanked(at time.Time) *domain.Bench {
	b := by(at)
	return b.in(b.space(0, "个人"))
}

// days 是每天都会碰到的
func days(at time.Time) *domain.Bench {
	b := by(at)
	home, work := b.space(90, "个人"), b.space(90, "工作")
	solo := b.area(80, home, "独立开发")
	b.area(80, home, "写作")
	b.project(20, home, solo, "记账", domain.Tool, "定好分类")
	b.project(20, home, "", "记账", domain.Site, "写介绍")
	album := b.project(5, home, "", "相册", domain.App, "")
	b.run(5, domain.Op{Do: "task", SpaceID: home, ProjectID: album, Draft: &domain.Draft{Say: "提交相册到商店审核", Awaits: "review", Ships: true}, Wait: &domain.OpWait{On: "商店审核", Days: 2}})
	b.task(70, home, "", false, domain.Draft{Say: "修台灯"})
	b.task(2, home, "", false, domain.Draft{Say: "买牛奶"})
	b.task(1, home, "", false, domain.Draft{Say: "寄快递"})
	for i := range 30 {
		b.project(10, home, solo, fmt.Sprint("小工具 ", i+1), domain.Other, "先想一想")
	}
	b.project(3, work, "", "季度汇报", domain.Other, "收集数字")
	return b.in(home)
}

// late 是过了日子的：独立任务过了 5 天，项目里的过了 2 天，手上还有别的
func late(at time.Time) *domain.Bench {
	b := by(at)
	home := b.space(90, "个人")
	p := b.project(20, home, "", "记账", domain.Tool, "定好分类")
	b.task(19, home, p, false, domain.Draft{Say: "写介绍", When: b.day(-2)})
	b.task(9, home, "", false, domain.Draft{Say: "续签证", When: b.day(-5)})
	b.task(1, home, "", false, domain.Draft{Say: "寄快递"})
	return b.in(home)
}

// lone 只有一条提议，没有别的可换
func lone(at time.Time) *domain.Bench {
	b := by(at)
	home := b.space(9, "个人")
	b.project(8, home, "", "小店", domain.App, "")
	return b.in(home)
}

// heavy 是用了几年：很多项目、很多任务、很多原话
func heavy(at time.Time) *domain.Bench {
	b := by(at)
	space := b.space(900, "个人")
	b.space(900, "工作")
	var areas []string
	for i := range 8 {
		areas = append(areas, b.area(890, space, fmt.Sprint("领域 ", i+1)))
	}
	for i := range 120 {
		p := b.run(880-i*7, domain.Op{Do: "project", SpaceID: space, AreaID: areas[i%8], Name: fmt.Sprint("项目 ", i+1), Kind: []domain.Kind{domain.App, domain.Site, domain.Ongoing}[i%3], Text: fmt.Sprintf("想做第 %d 个项目", i+1), First: &domain.Draft{Say: fmt.Sprintf("项目 %d 的第一步", i+1)}})
		for k := range 12 {
			b.task(max(0, 870-i*7-k), space, p, true, domain.Draft{Say: fmt.Sprint("候选 ", k+1)})
		}
		for k := range 15 {
			b.run(max(0, 860-i*7-k*2), domain.Op{Do: "note", On: p, Text: fmt.Sprintf("第 %d 次进展：做完了一部分，剩下的明天接着做", k+1)})
		}
		if i%4 == 0 {
			b.run(max(0, 800-i*6), domain.Op{Do: "set-state", ID: p, State: "completed"})
		}
	}
	for i := range 80 {
		b.task(i%20, space, "", false, domain.Draft{Say: fmt.Sprint("零碎的事 ", i+1)})
	}
	return b.in(space)
}

// long 是又长又没有空格的字，看会不会撑破
func long(at time.Time) *domain.Bench {
	b := by(at)
	word := strings.Repeat("Pneumonoultramicroscopicsilicovolcanoconiosis", 3)
	const text = "这是一个特别长的名字，长到一行放不下，会换行，也可能把旁边的按钮挤走，所以要看看它到底怎么办"
	space := b.space(30, "一个名字很长很长的空间")
	b.space(30, "Another Very Long Space")
	area := b.area(30, space, domain.Clip(text, 24))
	p := b.run(20, domain.Op{Do: "project", SpaceID: space, AreaID: area, Name: text, Kind: domain.App, Text: text, First: &domain.Draft{Say: text + "，" + text, Done: word + " " + text}})
	b.task(10, space, p, true, domain.Draft{Say: word})
	b.run(10, domain.Op{Do: "project", SpaceID: space, Name: word, Kind: domain.Site, Text: word, First: &domain.Draft{Say: word}})
	b.task(5, space, "", false, domain.Draft{Say: text})
	b.run(1, domain.Op{Do: "note", On: p, Text: word + " " + text})
	return b.in(space)
}

// worst 都是真会出现的内容，凑在一起最难摆：很长的、很短的、断不开的、带表情的、从右往左写的、隔了几年的、好几件同时要定的
func worst(at time.Time) *domain.Bench {
	b := by(at)
	space := b.space(1200, "自媒体与内容运营实验室")
	for _, name := range []string{"J", "🦊 副业", "Benachrichtigungen", "نور الهدى", "工作", "Đặng Thị Ngọc Hân", "家里"} {
		b.space(1100, name)
	}
	const url = "https://example.com/workspaces/acme/projects/q3-launch/docs/9f8e7d6c5b4a?tab=comments&filter=unresolved"
	b.run(1190, domain.Op{Do: "set-background", ID: space, Background: "白天上班，晚上九点以后和周末才有时间，每周大约 10 小时。\n**今年只求做成一件**：作品集官网。\n- 站点能放就放，除非 " + url + " 又打不开了\n- Benachrichtigungseinstellungen" + strings.Repeat("Pneumonoultramicroscopicsilicovolcanoconiosis", 2) + "\n" + strings.Repeat("客户的事情优先，自己的东西可以晚一点，但是不能一直拖着不做。", 12)})
	// 跳过了提议，下一步空着：候选任务直接做成按钮
	quiet := b.space(1100, "跳过提议")
	open := b.project(600, quiet, "", "周刊", domain.Ongoing, "")
	for _, t := range b.wb.Tasks.All() {
		if t.ProjectID == open && t.State == domain.Proposed {
			b.run(599, domain.Op{Do: "decline", ID: t.ID})
		}
	}
	for _, say := range []string{"给三十位老读者各写一封信，问他们为什么留下来，以及最近一次转发给朋友是哪一期，再把回信里提到最多的三件事整理成下一期的选题，写完先放两天再看", "Benachrichtigungseinstellungen", "整理选题"} {
		b.task(500, quiet, open, true, domain.Draft{Say: say})
	}
	var areas []string
	for _, name := range []string{"独立开发与海外产品出海增长", "一", "customer-feedback-from-enterprise"} {
		areas = append(areas, b.area(1000, space, name))
	}
	// 每种状态都有一个
	app := b.run(800, domain.Op{Do: "project", SpaceID: space, AreaID: areas[0], Name: "Aleksandra Wiśniewska-Kowalczyk 的作品集官网第二次改版", Kind: domain.App, Text: "先看 " + url + "\n再决定要不要重做\n第三行：<b>别丢</b> &amp; **原样**", First: &domain.Draft{Say: "回复 bartholomew.fitzgerald@northwind-industries-holdings.example.com 关于授权的问题", Done: "对方书面确认，并把 Q3 Board Deck — FINAL (revised) v12 [approved by legal].pdf 存进资料夹"}})
	b.run(799, domain.Op{Do: "edit-project", ID: app, Patch: &domain.Patch{Goal: ptr("让第一次来的人十秒内看懂我做过什么、能帮上什么忙，并且愿意留下邮箱 first.last+billing-notifications@example.com"), Stop: ptr("连续三个月每月新访客不到 100 个，或者每周要花超过 5 个小时维护")}})
	b.run(400, domain.Op{Do: "note", On: app, Text: "一年多以前说的话"})
	for i := range 26 {
		text := fmt.Sprintf("第 %d 次进展", i+1)
		if i%3 == 0 {
			text += "：把首页的动效去掉了，换成静态图，加载从 4.2 秒降到 0.8 秒，手机上也顺了，接下来看看转化有没有变化"
		}
		b.run(300-i*11, domain.Op{Do: "note", On: app, Text: text})
	}
	for _, say := range []string{"试", "IMG_20250914_183022_HDR_portrait_edited_edited.HEIC 换成压缩过的", "把所有页面的标题、描述和分享图都重新写一遍，中文、英文、日文、德文各一份，写完请朋友帮忙校对", "&lt;title&gt; 去重"} {
		b.task(200, space, app, true, domain.Draft{Say: say})
	}
	// 同一周做完好几件
	for i := range 9 {
		b.run(40, domain.Op{Do: "finish", ID: b.task(41, space, app, true, domain.Draft{Say: fmt.Sprintf("补上第 %d 篇案例的截图和说明", i+1)})})
	}
	b.project(700, space, areas[1], "J", domain.Tool, "试")
	// 下一步空着，候选的名字全都很长
	pick := b.project(600, space, areas[2], "🦊 Fox 周刊", domain.Ongoing, "")
	for _, say := range []string{"给三十位老读者各写一封信，问他们为什么留下来，以及最近一次转发给朋友是哪一期", "Benachrichtigungseinstellungen", "整理选题"} {
		b.task(500, space, pick, true, domain.Draft{Say: say})
	}
	// 等人等到日子了
	wait := b.project(90, space, areas[0], "同名项目", domain.Site, "等域名过户完成以后再切换 DNS，并确认旧站的跳转都还在")
	b.run(60, domain.Op{Do: "wait", ID: b.next(wait), On: "Northwind Industries Holdings 的 Bartholomew Fitzgerald", Days: 30})
	b.project(80, space, areas[0], "同名项目", domain.App, "重新提交审核")
	b.project(1100, space, "", "نور الهدى عبد الرحمن (قصص)", domain.App, "把前三章翻译成中文")
	paused := b.project(1000, space, "", "停了三年的那个播客，名字也一直没有想好所以先这么叫着", domain.Ongoing, "买话筒")
	b.run(990, domain.Op{Do: "set-state", ID: paused, State: "paused"})
	for _, n := range []int{1000, 700, 380, 200, 9} {
		name, state := fmt.Sprint("已经结束的项目 ", n), domain.State("completed")
		if n == 200 {
			name = "Paramètres de confidentialité et de sécurité — migration vers la nouvelle plateforme"
		}
		if n%2 == 1 {
			state = "dropped"
		}
		b.run(n-5, domain.Op{Do: "set-state", ID: b.project(n, space, "", name, domain.Other, "收尾"), State: state})
	}
	b.task(3, space, "", false, domain.Draft{Say: "买"})
	b.task(3, space, "", false, domain.Draft{Say: "把 9f8e7d6c-5b4a-4c3d-8e2f-1a0b9c8d7e6f 这笔订单的退款进度问清楚，顺便确认 $12,345,678.90 有没有写错"})
	b.task(2, space, "", true, domain.Draft{Say: "想一想要不要继续做播客"})
	b.run(1, domain.Op{Do: "lead", ID: app})
	// 一个项目同时做好几件，优先级各不一样
	b.run(1, domain.Op{Do: "edit-task", ID: b.next(app), Patch: &domain.Patch{Priority: ptr(domain.High)}})
	b.task(1, space, app, false, domain.Draft{Say: "改"})
	b.task(1, space, app, false, domain.Draft{Say: "给每一篇案例补上开始和结束的年月、合作方的全名、我具体负责的部分，以及上线三个月以后的数据", Priority: domain.Low})
	b.task(1, space, app, true, domain.Draft{Say: "把首页第一屏的字数减到三十个以内，再问三个没看过的人看懂了什么", Priority: domain.High})
	// 有事到期要问，手上又有一件优先级高的：两样都要露出来
	b.task(1, space, wait, false, domain.Draft{Say: "旧站的证书后天过期，先续一年", Priority: domain.High})
	for i := range 40 {
		text := fmt.Sprintf("第 %d 条：不用 Redux", i+1)
		if i%5 == 0 {
			text = fmt.Sprintf("第 %d 条：回信用英文，署名写 Christopher Alexander Montgomery III，抄送 ops@sub.department.region.example.test，周末不回", i+1)
		}
		b.run(100-i, domain.Op{Do: "remember", SpaceID: space, Text: text})
	}
	weeks := map[string]int{}
	for i := range 53 {
		n := i * 37 % 160
		if i%6 == 0 {
			n = 0
		} else if i == 3 {
			n = 1284
		}
		weeks[domain.AddDays(domain.MondayOf(domain.ToDay(at)), -7*i)] = n
	}
	// 建库时才这样改；平时取到的一行不能动
	b.wb.Projects.Get(app).Commits = &domain.Commits{Until: domain.ToDay(at), Weeks: weeks}
	return b.in(space)
}

// one 每样都只有一个
func one(at time.Time) *domain.Bench {
	b := by(at)
	space := b.space(1, "个")
	b.project(1, space, b.area(1, space, "一"), "J", domain.Other, "买")
	return b.in(space)
}

// rich 是一个资料齐全、手上事多的项目，和一个刚建的、一个平常的
func rich(at time.Time) *domain.Bench {
	b := by(at)
	space := b.space(400, "个人")
	area := b.area(390, space, "独立开发")
	p := b.project(300, space, area, "候鸟地图", domain.Site, "搭好首页")
	b.run(290, domain.Op{Do: "finish", ID: b.next(p)})
	for i := range 34 {
		t := b.task(280-i*7, space, p, false, domain.Draft{Say: fmt.Sprintf("%s 第 %d 批", []string{"补全观测点", "修正迁徙路线", "压缩地图图片", "回复读者来信"}[i%4], i+1)})
		b.run(279-i*7, domain.Op{Do: "finish", ID: t})
	}
	b.run(200, domain.Op{Do: "set-state", ID: p, State: "iterate"})
	add := func(n int, later bool, d domain.Draft) string { return b.task(n, space, p, later, d) }
	add(20, false, domain.Draft{Say: "修好手机上地图拖不动的问题", Priority: domain.High, Then: "再压缩一批地图图片"})
	add(15, false, domain.Draft{Say: "给 40 个观测点补照片"})
	add(12, false, domain.Draft{Say: "把路线数据换成新版格式，旧的留一份备查", When: b.day(6)})
	add(9, false, domain.Draft{Say: "写一篇怎样看懂迁徙图的说明", Priority: domain.Low})
	for _, w := range []struct {
		say, who string
		days     int
	}{{"观测点照片的授权", "鸟类协会回信", 9}, {"英文版的校对", "小林", 7}, {"地图服务的报价", "服务商", 12}} {
		b.run(3, domain.Op{Do: "wait", ID: add(5, false, domain.Draft{Say: w.say}), On: w.who, Days: w.days})
	}
	for _, say := range []string{"做深色的地图", "按季节筛选路线", "加上潮汐时间", "导出成图片", "做一个观鸟日历", "支持离线查看", "整理常见问题", "试试语音播报"} {
		add(4, true, domain.Draft{Say: say})
	}
	edit := func(id string, p domain.Patch) { b.run(3, domain.Op{Do: "edit-project", ID: id, Patch: &p}) }
	edit(p, domain.Patch{Goal: ptr("让第一次看鸟的人，出门前五分钟就知道附近今天能看到什么、该去哪"), Stop: ptr("连续两个迁徙季都没有人用")})
	edit(p, domain.Patch{Links: &[]domain.Link{{URL: "https://github.com/moonunder/bird-atlas"}, {URL: "https://birds.example.com", Name: "线上地址"}, {URL: "https://search.example.com/console", Name: "搜索后台"}, {URL: "https://data.example.org/routes", Name: "路线数据来源"}}})
	edit(p, domain.Patch{Memo: ptr("**发布前要做的**\n1. 跑一遍路线数据的校验\n2. 在旧手机上打开一次地图\n3. 看一眼搜索后台有没有报错\n\n**别忘了**\n- 地图服务每月 5 万次以内免费，超了会停\n- 协会的联系人只在周二、周四回信\n- 旧版数据说明在 https://data.example.org/routes/v1\n\n照片一律先问授权再放上去，来源写在图下面。")})
	edit(p, domain.Patch{Priority: ptr(domain.High)})
	pod := b.run(70, domain.Op{Do: "project", SpaceID: space, Name: "周末播客", Kind: domain.Ongoing, First: &domain.Draft{Say: "录第 11 期"}, Text: "两周一期，先做起来"})
	edit(pod, domain.Patch{Goal: ptr("两周一期，先做满二十期")})
	b.project(1, space, area, "旧书架", domain.Tool, "")
	b.task(2, space, "", false, domain.Draft{Say: "给自行车打气"})
	return b.in(space)
}

// many 是十件都能做，名字有长有短，另有两件很久没动
func many(at time.Time) *domain.Bench {
	b := by(at)
	space := b.space(90, "个人")
	p := b.project(9, space, "", "候鸟地图", domain.Site, "修好手机上地图拖不动的问题")
	b.task(8, space, p, false, domain.Draft{Say: "给 40 个观测点补照片，每张都写清楚拍摄的人和授权"})
	for _, say := range []string{"录第 11 期", "给自行车打气", "把旧照片导进相册，按年份分好", "续一年域名", "回小林的信", "整理书架最上面那一层", "订体检", "写一篇怎样看懂迁徙图的说明，配三张图"} {
		b.task(7, space, "", false, domain.Draft{Say: say})
	}
	for _, say := range []string{"修台灯", "学吉他"} {
		b.task(30, space, "", false, domain.Draft{Say: say})
	}
	return b.in(space)
}

// moods 是同一个空间，从没事（0）到很忙（4）
func moods(level int) func(time.Time) *domain.Bench {
	return func(at time.Time) *domain.Bench {
		b := by(at)
		space := b.space(90, "个人")
		first := ""
		if level > 0 {
			first = "修好手机上地图拖不动的问题"
		}
		p := b.project(80, space, "", "候鸟地图", domain.App, first)
		if level == 0 {
			b.run(70, domain.Op{Do: "set-state", ID: p, State: "paused"})
		}
		add := func(project string, d domain.Draft) { b.task(2, space, project, false, d) }
		if level > 0 {
			add("", domain.Draft{Say: "给自行车打气"})
			add("", domain.Draft{Say: "把旧照片导进相册"})
		}
		if level > 1 {
			add("", domain.Draft{Say: "回复审稿的邮件", When: b.day(0)})
		}
		if level > 2 {
			add("", domain.Draft{Say: "交季度账单", When: b.day(0)})
			add(p, domain.Draft{Say: "续一年域名", Priority: domain.Urgent})
		}
		if level > 3 {
			add("", domain.Draft{Say: "给快递补地址", When: b.day(0)})
			add("", domain.Draft{Say: "订周五的车票", When: b.day(0)})
			add("", domain.Draft{Say: "把合同寄出去", Priority: domain.Urgent})
		}
		return b.in(space)
	}
}
