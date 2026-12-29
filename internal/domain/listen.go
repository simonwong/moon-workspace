package domain

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

// 听懂一句话，变成一个操作。只认几种固定说法，听不懂就原样记下来。

// Heard 是听懂了什么。
type Heard struct {
	Op Op
	// AsTask：只是记了一笔时，可以改成一个任务
	AsTask *Op
}

var spaceSaid = re(`^(?:新建(?:一?个(?!人))?\s*|(?:加|建)一?个(?!人)\s*|(?:加|建)\s*(?=[「“"]))[「“"]?(.{1,12}?)[」”"]?\s*空间[。！]?$`)

// Listen 听一句话。about 是说话时正看着的项目或任务，没有就是空的。
func Listen(wb *Bench, raw string, now time.Time, about string) Heard {
	text := Trim(raw)
	if about == "" {
		if name := spaceSaid.find(text).g(1); name != "" {
			return Heard{Op: Op{Do: "space", Name: name, Text: text}}
		}
	}
	// 点了名又说到进展的项目。说了两个就分不清先改哪个；只有一个，话里再提到别的也是说它
	moved := filter(wb.Projects.All(), func(p *Project) bool {
		return !IsEnded(p) && Len(squash(p.Name)) > 1 && mentions(text, names(p)...) && wb.heardNews(p, text) != nil
	})
	if len(moved) > 1 {
		return Heard{Op: note(cmp.Or(about, moved[0].ID), text, "一句里说了两个项目，分开说才会照着改")}
	}
	if len(moved) == 1 && moved[0].ID != about {
		return wb.onProject(moved[0], "", text, now, false)
	}
	id, word := about, ""
	if about == "" {
		id, word = wb.FindMention(text, 1)
	}
	p, t := wb.Projects.Get(id), wb.Tasks.Get(id)
	if p != nil && about != "" && !mentions(text, names(p)...) {
		// 在这一页说的，点的却是别的项目的名，又听得明白要做什么，就算那个项目的
		other, word := wb.FindMention(text, 2)
		if q := wb.Projects.Get(other); q != nil && q != p {
			if h := wb.onProject(q, word, text, now, false); h.Op.Do != "note" {
				return h
			}
		}
	}
	if p != nil {
		return wb.onProject(p, word, text, now, about != "")
	}
	if t != nil {
		return wb.onTask(t, word, text, now)
	}
	if id := finished(text, filter(wb.Tasks.All(), func(t *Task) bool { return t.SpaceID == wb.Active })); id != "" {
		return Heard{Op: Op{Do: "finish", ID: id, Text: text}}
	}
	return wb.capture(text, now)
}

func names(p *Project) []string { return append([]string{p.Name}, p.Aliases...) }
func squash(s string) string {
	return strings.Map(func(r rune) rune {
		if isSpace(r) {
			return -1
		}
		return r
	}, strings.ToLower(s))
}
func flat(s string) string { return strings.TrimRight(squash(s), "。！!~") }

func isLatin(r rune) bool { return (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') }

// mentions：话里提没提到这个名字。英文名要整词，单个字的名字只认开头，免得“去图书馆”算成项目「书」
func mentions(text string, words ...string) bool {
	hay := []rune(strings.ToLower(text))
	return slices.ContainsFunc(words, func(w string) bool {
		name := []rune(squash(w))
		if len(name) == 0 || (len(name) < 2 && (len(hay) == 0 || hay[0] != name[0])) {
			return false
		}
		for i := range hay {
			if end := matchAt(hay, i, name); end >= 0 &&
				(!isLatin(name[0]) || i == 0 || !isLatin(hay[i-1])) &&
				(!isLatin(last(name)) || end == len(hay) || !isLatin(hay[end])) {
				return true
			}
		}
		return false
	})
}

// matchAt 从 i 起能不能对上，中间有空白也算。返回到哪里为止
func matchAt(hay []rune, i int, name []rune) int {
	for n, r := range name {
		for n > 0 && i < len(hay) && isSpace(hay[i]) {
			i++
		}
		if i >= len(hay) || hay[i] != r {
			return -1
		}
		i++
	}
	return i
}

var storeLead = regexp.MustCompile(`^(?:商店|苹果|谷歌|app)+`)

// FindMention 找一句话里提到的项目或任务，和提到它时用的那个词。没有就是空的。
func (wb *Bench) FindMention(text string, least int) (id, word string) {
	here := false
	offer := func(to, spaceID string, words ...string) {
		for _, w := range words {
			n := Len(squash(w))
			if n < max(1, least) || !mentions(text, w) {
				continue
			}
			at, best := spaceID == wb.Active, Len(squash(word))
			if id == "" || n > best || (n == best && at && !here) {
				id, word, here = to, w, at
			}
		}
	}
	lead := storeLead.ReplaceAllString(squash(text), "")
	for _, p := range wb.Projects.All() {
		if IsEnded(p) {
			continue
		}
		all := names(p)
		// 在等审核的，光说“审核”也知道是它，但得是这句话开头说的
		if wb.inReview(p) && strings.HasPrefix(lead, "审核") {
			all = append(all, "审核")
		}
		offer(p.ID, p.SpaceID, all...)
	}
	for _, t := range wb.Tasks.All() {
		if IsLive(t) {
			offer(t.ID, t.SpaceID, append([]string{t.Say}, t.Aliases...)...)
		}
	}
	return id, word
}

const (
	verb  = `[做弄换写改填买订交寄办修画录剪发搞洗装拍读看学考还取拿送打理查测]`
	ended = `(?:搞定|完成|(?:处理|整理|准备|安排)(?:完|好)|` + verb + `(?:完|好|掉)|done|ok)`
	times = `今天|昨天|前天|刚刚|刚才|刚|早上|上午|中午|下午|晚上|昨晚|上周|这两天|最近`
)

var (
	asking    = re(`[？?]$|(?:吗|呢|嘛|么|了没|没有)$|什么|怎么|为什么|要不要|能不能|是不是|会不会|该不该|多少|谁来`)
	notYet    = re(`还没|没有|准备|打算|快要|想要?|如果|要是|希望|应该|可能|差不多`)
	doneSaid  = re(`^(?:已经?|都|终于|全部|也|今天|刚刚?|昨天)*` + ended + `了?$`)
	stopSaid  = re(`^(?:就|先|都)*(?:停|停了|停掉|停更|停更了|停一停|暂停|放下|放一放|放放|往后放放?|往后推推?|不(?:做|弄|搞|管)了?(?<=先不.{1,2}))(?:吧|了)?$`)
	endSaid   = re(`^(?:就|都)*(?:不做|不做了|不搞了|终止|放弃|取消|不用了|不要了|不需要了)(?:吧|了)?$`)
	waitSaid  = re(`^(?:先|在|还在)*等(?!级|一下|会|下|不及|等|我|到|着|于|有空)(.{1,16}?)(?:的?(?:回复|结果|反馈|确认|消息))?$`)
	coreLead  = re(`^(?:的|把|这个|这件事?|那个|项目|任务|` + times + `)+`)
	coreMarks = strings.NewReplacer("，", "", ",", "", "。", "", "！", "", "!", "", "、", "", "~", "")
	didIt     = re(`^(?:已经?|都|终于)*(` + verb + `)(?:完|好|掉)?了(.{2,})$`)
	itsDone   = re(`^(.+?)(?:已经?|都|终于|全部|也)*` + ended + `了?$`)
	verbLead  = re(`^(?:做|写|换|改|填)完?`)
)

// core 去掉提到的名字和虚词，剩下的正好是“做完了”“先停”才算数；“初始化完成了”只是进展
func core(text string, names ...string) string {
	left := coreMarks.Replace(squash(text))
	for _, n := range longest(names) {
		left = strings.Replace(left, n, "", 1)
	}
	return coreLead.cut(left)
}

// longest 去掉空的和空白，长的在前
func longest(names []string) []string {
	var out []string
	for _, n := range names {
		if n != "" {
			out = append(out, squash(n))
		}
	}
	return sorted(out, func(a, b string) int { return Len(b) - Len(a) })
}

// finished：“归档命令写完了”“交了房租”：说的是哪件手上的任务。恰好对上一件才算
func finished(text string, among []*Task, names ...string) string {
	if notYet.test(flat(text)) || asking.test(flat(text)) {
		return ""
	}
	left := core(text, names...)
	open := filter(among, func(t *Task) bool { return t.State == Open })
	if m := didIt.find(left); m != nil {
		v, thing := m.g(1), m.g(2)
		if hit := filter(open, func(t *Task) bool { s := squash(t.Say); return s == v+thing || s == thing }); len(hit) == 1 {
			return hit[0].ID
		}
	}
	what := itsDone.find(left).g(1)
	if Len(what) < 2 {
		return ""
	}
	what = verbLead.cut(what)
	if hit := filter(open, func(t *Task) bool { return strings.Contains(squash(t.Say), what) }); len(hit) == 1 {
		return hit[0].ID
	}
	return ""
}

var (
	filler = re(`^(?:已经?|都|终于|又|再次?|也|还是?|就|老是|总是|经常|偶尔|突然|成功|正式|` + times + `|一.{1,4}就|审核|商店|苹果|谷歌|搜索引擎|google|百度|appstore|流量|效果|这批|改动|这版|新版|版本|v?\d+(?:\.\d+)*版?|(?:用户|有人|客户)(?:都|反馈|说)*|挺|很|比较|非常|开始|先|做|的|被|给|[「」“”"：:])`)
	tail   = re(`(?:了|啦|咯|掉|回来|来|严重|频繁|好几次|一版|一轮|一下|的|[「」“”"])$`)
)

func strip(s string, by pattern) string {
	for {
		was := s
		if s = by.cut(s); s == was {
			return s
		}
	}
}

// saying 是各类型怎么说这几件事。out 是第一版出来了，sent 是又发了一次、要等结果
type saying struct{ out, sent, iterate, care, completed, dropped []string }

var (
	broken   = []string{"闪退", "崩溃", "打不开", "用不了", "挂了", "报错"}
	careSaid = []string{"转维护", "先维护", "转入维护"}
	sayings  = map[Kind]saying{
		App:     {out: []string{"上架了", "过审了"}, sent: []string{"提交了", "提审了", "送审了", "提交上架", "提交审核"}, iterate: []string{"迭代", "下一版"}, care: careSaid, completed: []string{"下架"}},
		Site:    {out: []string{"上线了"}, sent: []string{"上线了", "发布了", "推上去了"}, iterate: []string{"迭代", "继续改"}, care: careSaid, completed: []string{"关站", "关掉"}},
		Tool:    {out: []string{"能用了", "发布了"}, iterate: []string{"迭代", "改一版", "不稳定"}, care: []string{"转维护", "先维护", "转入维护", "稳定", "够用"}, dropped: []string{"没在用"}},
		Ongoing: {iterate: []string{"继续"}, care: careSaid},
		Other:   {care: careSaid},
	}
	// 等的结果怎么说
	results = map[string]struct{ yes, no, still, back []string }{
		"review": {
			yes:   []string{"过了", "通过", "上架了", "过审了"},
			no:    []string{"被拒", "拒了", "打回", "没过", "没通过", "没有通过", "不通过", "不予通过", "未通过", "驳回", "rejected"},
			still: []string{"还在等", "仍在等"}, back: []string{"撤回"},
		},
		"index":  {yes: []string{"收录了", "能搜到"}, no: []string{"没收录", "搜不到"}},
		"effect": {yes: []string{"有效果", "涨了"}, no: []string{"没效果", "没用"}},
	}
)

// resultsOf 是已经交出去、在等结果的
func (wb *Bench) resultsOf(p *Project) []*Task { return filter(wb.TasksOf(p.ID), IsAwaiting) }
func (wb *Bench) inReview(p *Project) bool {
	return slices.ContainsFunc(wb.resultsOf(p), func(t *Task) bool { return t.Awaits == "review" })
}

// news 是说到哪几个词，就做什么。chosen 是由你决定的
type news struct {
	words  []string
	op     Op
	chosen bool
}

// newsOf 是这个项目眼下听得懂的进展
func (wb *Bench) newsOf(p *Project) []news {
	said, waiting := sayings[p.Kind], wb.resultsOf(p)
	var out []news
	add := func(words []string, op Op, chosen bool) {
		if len(words) > 0 {
			out = append(out, news{words, op, chosen})
		}
	}
	for _, t := range waiting {
		r := results[t.Awaits]
		add(r.yes, Op{Do: "finish", ID: t.ID}, false)
		add(r.no, Op{Do: "arrived", ID: t.ID}, false)
		add(r.still, Op{Do: "wait", ID: t.ID, On: t.Wait.On, Days: Awaits[t.Awaits].Days}, false)
		add(r.back, Op{Do: "defer", ID: t.ID}, false)
	}
	building, using := p.State == Build, p.State == Iterate || p.State == Care
	if building {
		add(said.out, *setState(p, Iterate), false)
	}
	// 站点第一次上线不算“又上线了一批”
	if send := sent[p.Kind]; send != nil && (using || (building && p.Kind == App)) &&
		!slices.ContainsFunc(waiting, func(t *Task) bool { return t.Awaits == send.Awaits }) {
		w := Awaits[send.Awaits]
		op := Op{Do: "task", SpaceID: p.SpaceID, ProjectID: p.ID, Draft: send, Wait: &OpWait{w.On, w.Days}}
		if t := find(wb.TasksOf(p.ID), func(t *Task) bool { return IsLive(t) && t.Awaits == send.Awaits }); t != nil {
			op = *on1("finish", t.ID)
		}
		add(said.sent, op, false)
	}
	if fix := repair[p.Kind]; using && fix != nil {
		d, now := *fix, false
		d.Priority = Urgent
		add(broken, Op{Do: "task", SpaceID: p.SpaceID, ProjectID: p.ID, Draft: &d, Later: &now}, false)
	}
	if p.State != Iterate {
		add(said.iterate, *setState(p, Iterate), true)
	}
	if p.State != Care {
		add(said.care, *setState(p, Care), true)
	}
	if using {
		add(said.completed, *setState(p, Completed), false)
		add(said.dropped, *setState(p, Dropped), false)
	}
	return out
}

var clause = strings.NewReplacer("，", "\n", ",", "\n", "。", "\n", "！", "\n", "!", "\n", "；", "\n", ";", "\n", "、", "\n", "~", "\n", "但是", "\n", "不过", "\n")

// heardNews：说到了哪样进展。得是一小句里除了名字和虚词只剩那个词，“提交了截图”“竞品上架了”都不算
func (wb *Bench) heardNews(p *Project, text string, also ...string) *Op {
	if strings.Contains(text, "其实") || asking.test(strings.TrimSuffix(flat(text), "没有通过")) {
		return nil
	}
	known := append(names(p), also...)
	if wb.inReview(p) {
		known = append(known, "审核")
	}
	known = longest(known)
	all := wb.newsOf(p)
	var best *Op
	size := 0
	for part := range strings.SplitSeq(clause.Replace(squash(text)), "\n") {
		for _, n := range known {
			part = strings.Replace(part, n, "", 1)
		}
		for _, m := range all {
			for _, w := range m.words {
				at := strings.LastIndex(part, w)
				if at < 0 || (best != nil && size >= Len(w)) {
					continue
				}
				after := part[at+len(w):]
				// 由你决定的事，说“先维护着吧”也算；已经发生的事说“吧”是在猜
				if s, ok := strings.CutSuffix(after, "吧"); ok && m.chosen {
					after = strings.TrimSuffix(s, "着")
				}
				if strip(after, tail) == "" && strip(part[:at], filler) == "" {
					op := m.op
					op.Text = text
					best, size = &op, Len(w)
				}
			}
		}
	}
	return best
}

var (
	hello    = regexp.MustCompile(`(?i)^(?:你好|您好|hi|hello|嗨|在吗|谢谢.{0,2}|多谢|感谢|哈+|嗯+|哦+|好的?|好吧|行|可以|知道了|收到|早|早上好|晚上好|晚安|再见|辛苦了?|test|测试|\d+|[^\p{L}\p{N}]+)$`)
	later    = re(`不知道|没想好|没时间|没空|没心情|再说|不想|好累|好烦|累死`)
	waitABit = re(`^等(?:一下|会儿?|下)`)
)

// idle：不是一件要做的事：在问、在打招呼、在说状态。返回要补的那句说明
func idle(text string) (hint string, is bool) {
	s := flat(text)
	if hello.MatchString(s) {
		return "", true
	}
	if asking.test(s) {
		return "要回答问题，得先在设置里接上 AI", true
	}
	return "", later.test(s) || waitABit.test(s)
}
func note(on, text, hint string) Op { return Op{Do: "note", On: on, Text: text, Hint: hint} }

var (
	resume   = re(`^(?:重新|继续)?(?:恢复|开始|继续|捡起来)(?:做|了)*$`)
	moveSaid = re(`^(.*?)(?:移到|放到|归到|归入|挪到)\s*[「“]?(.+?)[」”]?(?:空间|领域)?(?:里|去)?[。！]?$`)
	stepSaid = re(`(?:接下来|下一步)(?:要|想|先|该|是)?(?:做|搞)?\s*(.+?)[。！]?$`)
	noStep   = re(`啥|还没|不动|不做|交给|^等`)
)

func (wb *Bench) onProject(p *Project, word, text string, now time.Time, direct bool) Heard {
	// 已经结束的，只把话记下
	if IsEnded(p) {
		return Heard{Op: note(p.ID, text, "")}
	}
	underway := wb.Underway(p.ID, ToDay(now))
	left := core(text, word, p.Name)
	state := func(s State) Heard { return Heard{Op: Op{Do: "set-state", ID: p.ID, State: s, Text: text}} }
	if IsPaused(p) && resume.test(left) {
		return state(backTo(p))
	}
	task := func(say string) *Op {
		d := timed(say, now)
		return &Op{Do: "task", SpaceID: p.SpaceID, ProjectID: p.ID, Draft: &d, Text: text}
	}
	if op := wb.heardNews(p, text, word); op != nil {
		return Heard{Op: *op}
	}
	// 手上不止一件时，只说“做完了”分不清是哪件，就只记录
	did, isDone := "", doneSaid.test(left)
	if !isDone {
		did = finished(text, underway, word, p.Name)
	} else if len(underway) == 1 {
		did = underway[0].ID
	}
	if did != "" {
		return Heard{Op: Op{Do: "finish", ID: did, Text: text}}
	}
	if isDone && len(underway) > 1 {
		return Heard{Op: note(p.ID, text, fmt.Sprintf("手上有 %d 件在做，说出是哪件才算完成", len(underway)))}
	}
	// 说的是项目，指它手上最前面那件
	if len(underway) > 0 {
		if op := heardLead(p.ID, left, text, now); op != nil {
			return Heard{Op: *op}
		}
	}
	if stopSaid.test(left) {
		return state(Paused)
	}
	if endSaid.test(left) {
		return state(Dropped)
	}
	// “雨声的广告放到工作里”挪的是广告，不是项目
	if m := moveSaid.find(text); m.g(2) != "" && core(m.g(1), word, p.Name) == "" {
		into := m.g(2)
		if a := find(wb.Areas.All(), func(a *Area) bool { return a.SpaceID == p.SpaceID && a.Name == into }); a != nil {
			return Heard{Op: Op{Do: "edit-project", ID: p.ID, Patch: &Patch{AreaID: &a.ID}, Text: text}}
		}
		if s := find(wb.Spaces.All(), func(s *Space) bool { return s.Name == into && s.ID != p.SpaceID }); s != nil {
			return Heard{Op: Op{Do: "move-space", ID: p.ID, SpaceID: s.ID, Text: text}}
		}
	}
	if step := stepSaid.find(text).g(1); step != "" && !noStep.test(step) {
		if _, is := idle(step); !is {
			op, now := task(step), false
			op.Later = &now
			return Heard{Op: *op}
		}
	}
	if hint, is := idle(text); is {
		return Heard{Op: note(p.ID, text, hint)}
	}
	// 正问着下一步，直接说的就是下一步
	if direct && len(underway) == 0 && (p.State == Build || p.State == Iterate) && len(wb.resultsOf(p)) == 0 {
		return Heard{Op: *task(text)}
	}
	return Heard{note(p.ID, text, ""), task(text)}
}

var levels = []struct {
	re pattern
	to Priority
}{
	{re(`^(?:现在|这个)?(?:很急|加急|(?:很|特别)?紧急|优先级?(?:调|改|设|提)?(?:到|为|成)?紧急)了?$`), Urgent},
	{re(`^(?:现在|这个)?优先级?(?:调|改|设|提)?(?:到|为|成)?高了?$`), High},
	{re(`^(?:不急|不着急|优先级?(?:调|改|设|降)?(?:到|为|成)?最?低)了?$`), Low},
	{re(`^优先级?(?:调|改|设)?(?:到|为|成|回)?(?:中|普通|正常)$`), Medium},
	{re(`^(?:去掉|不要|不设|取消|清掉|清空)优先级$`), ""},
}
var leadSaid = re(`^(?:现在|这个|就|要|得|还是|接下来)*(?:先(?:做|搞|弄)|(最急|最要紧|最重要|最优先|优先级?(?:调|改|设|提)?(?:到|为|成|是)?最高))(?:这件|这个|它)?(?:吧|了)?$`)

// heardLead：“先做它”“它优先级最高”，前面可以带一个日子：“明天先做它”
func heardLead(id, left, text string, now time.Time) *Op {
	op := &Op{Do: "lead", ID: id, Text: text}
	if w, rest := ParseWhen(left, now); w != nil && strings.HasPrefix(left, w.Text) {
		op.From, left = w.From, rest
	}
	m := leadSaid.find(left)
	if m == nil {
		return nil
	}
	op.High = m.g(1) != ""
	return op
}

var (
	offSaid = re(`^(?:不用|不|别)(.{0,2}?)了?$`)
	delay   = re(`^(?:(?:推迟|推|改|延后?|延期|提前|挪)到(.+)|(.+?)再(?:做|弄|说|处理|换|办))$`)
	notWait = re(`再|有空|就`)
)

func (wb *Bench) onTask(t *Task, word, text string, now time.Time) Heard {
	p := wb.projectOf(t)
	if !IsLive(t) {
		return Heard{Op: note(t.ID, text, "")}
	}
	project := ""
	if p != nil {
		project = p.Name
	}
	left := core(text, append([]string{word, t.Say, project}, t.Aliases...)...)
	if p != nil && !IsEnded(p) {
		if op := wb.heardNews(p, text, word, t.Say); op != nil {
			return Heard{Op: *op}
		}
	}
	do := func(do string) Heard { return Heard{Op: Op{Do: do, ID: t.ID, Text: text}} }
	edit := func(p Patch) Heard { return Heard{Op: Op{Do: "edit-task", ID: t.ID, Patch: &p, Text: text}} }
	if doneSaid.test(left) {
		return do("finish")
	}
	if off := offSaid.find(left); endSaid.test(left) || (off != nil &&
		((off.g(1) == "" && strings.HasSuffix(left, "了")) || (off.g(1) != "" && off.g(1) != "急" && strings.Contains(t.Say, off.g(1))))) {
		return do("drop-task")
	}
	if stopSaid.test(left) && t.State == Open {
		return do("defer")
	}
	if op := heardLead(t.ID, left, text, now); op != nil {
		return Heard{Op: *op}
	}
	for _, l := range levels {
		if l.re.test(left) {
			return edit(Patch{Priority: &l.to})
		}
	}
	if day := delay.find(left); day != nil {
		if w, rest := ParseWhen(cmp.Or(day.g(1), day.g(2)), now); w != nil && rest == "" {
			return edit(Patch{When: &w})
		}
	}
	if !notWait.test(left) {
		if on := waitSaid.find(left).g(1); on != "" {
			return Heard{Op: Op{Do: "wait", ID: t.ID, On: on, Days: 7, Text: text}}
		}
	}
	if hint, is := idle(text); is {
		return Heard{Op: note(t.ID, text, hint)}
	}
	h := Heard{Op: note(t.ID, text, "")}
	if p == nil || !IsEnded(p) {
		d := timed(text, now)
		h.AsTask = &Op{Do: "task", SpaceID: t.SpaceID, ProjectID: t.ProjectID, Draft: &d, Text: text}
	}
	return h
}

var (
	remind  = re(`^(?:提醒我|记得|别忘了?)\s*`)
	wanting = re(`^我?(?:需要|想要|想(?![法念好起到象])|要(?![求账是不紧点害闻领么])|得(?![到力出意分体了])|记得)\s*`)
)

func timed(text string, now time.Time) Draft {
	asked := remind.cut(text)
	w, rest := ParseWhen(asked, now)
	// “要求退款”“想法整理成文档”“得到反馈”的头一个字不是虚词
	say := wanting.cut(strings.TrimRight(cmp.Or(rest, asked), "。！"))
	return Draft{Say: cmp.Or(say, text), When: w}
}

var (
	longRun  = re(`^我?(?:想要?|要)?(?:持续|一直|坚持|长期)(?:地|做|去)?([做学练写跑读更运研经维养拍画发记背健锻减冥].+)$`)
	making   = re(`^(?:重新)?(?:做|开发|写|搭建?|建|上(?=一?个))(一?[款个])?(.+)$`)
	notMade  = re(`去|给|上传|问|票`)
	notName  = re(`^[完好了过到议]`)
	isApp    = regexp.MustCompile(`(?i)(?:app|应用|小程序)$`)
	isSite   = re(`(?:网站|站|博客)$`)
	noSite   = re(`(?:铁|车|油|电)站$`)
	isTool   = re(`(?:工具|脚本|插件|系统)$`)
	pastSaid = re(ended + `了$`)
	notPast  = re(`^(?:要|得|该|今晚|明)|把.*掉了$`)
	toDoSaid = re(`把|该|要|得|别忘`)
	ideaSaid = re(`^我?(?:突然|忽然|也|还)*想(?![法念好])`)
)

// Guess 从一句话里认出是哪类项目；认不出就是任务。
func Guess(body string) (kind Kind, name string) {
	if s := Trim(longRun.find(body).g(1)); s != "" {
		return Ongoing, s
	}
	m := making.find(body)
	if name = Trim(m.g(2)); name == "" || notMade.test(name) {
		return "", ""
	}
	// 没说“一个”的，得短，而且不是“写完……”“建议……”
	if m.g(1) == "" && (len([]rune(name)) > 8 || notName.test(name)) {
		return "", ""
	}
	switch {
	case isApp.MatchString(name):
		return App, name
	case isSite.test(name) && !noSite.test(name):
		return Site, name
	case isTool.test(name):
		return Tool, name
	}
	return "", ""
}

func (wb *Bench) capture(text string, now time.Time) Heard {
	body := strings.TrimRight(text, "。！")
	draft := timed(text, now)
	asTask := &Op{Do: "task", SpaceID: wb.Active, Draft: &draft, Text: text}
	if hint, is := idle(text); is {
		return Heard{note("", text, hint), asTask}
	}
	past := pastSaid.test(flat(text)) || strings.HasPrefix(text, "已经")
	if past && !notPast.test(text) {
		return Heard{note("", text, "没对上正在做的任务"), asTask}
	}
	// “今天的会取消了”是在说一件事变了，“把垃圾倒了”“该交房租了”才是要做的
	if strings.HasSuffix(flat(text), "了") && !toDoSaid.test(text) {
		return Heard{note("", text, ""), asTask}
	}
	if kind, name := Guess(body); kind != "" {
		if r := []rune(name); len(r) > 16 {
			name = string(r[:15]) + "…"
		}
		op := Op{Do: "project", SpaceID: wb.Active, Name: name, Kind: kind, Text: text}
		if kind != Ongoing {
			op.First = &Draft{Say: body}
		}
		return Heard{Op: op}
	}
	idea := draft.When == nil && ideaSaid.test(body)
	if idea {
		draft = Draft{Say: body}
	}
	return Heard{Op: Op{Do: "task", SpaceID: wb.Active, Draft: &draft, Text: text, Later: &idea}}
}
