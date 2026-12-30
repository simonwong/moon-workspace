package assistant

import (
	_ "embed"
	"fmt"
	"slices"
	"strings"
	"time"

	"moon-workspace/internal/domain"
)

// 发给模型的全部内容都在这个文件里拼。只有当前空间的，别的空间一个字也不带。

const (
	// Limit 是一句话最多带上多少 token。模型装得下一百万，这是自己定的：够用，也省额度，满了就把更早的对话压成摘要
	Limit = 32_000
	// most 是一直压不成时（断网、没额度）最多带多少对话。要明显高过 Limit，不然先被截短，就永远到不了该压的时候
	most = Limit * 3
	// keep 是压缩时留着原样的最近几句
	keep = 4
	// 前面聊过的，一段最多带这么长；刚说的那段放宽，多半正要接着问它。不设限，贴进来的一篇长文会把别的全挤掉
	long    = 4000
	longest = 20_000
)

//go:embed prompts/role.txt
var role string

//go:embed prompts/tools.json
var tools string

func clip(s string) string {
	if domain.Len(s) > 200 {
		return slice(s, 200) + "…"
	}
	return s
}

// dated 不发原话里的“明天”：过了一天，它就指错了日子
func dated(w domain.When, today string) string {
	left, span := domain.DaysBetween(today, w.To), w.From+" 到 "+w.To
	if w.From == w.To {
		span = w.To
	} else if w.From <= today || strings.HasSuffix(w.Text, "前") {
		span = "最晚 " + w.To
	}
	switch {
	case left < 0:
		return fmt.Sprintf("日期 %s，已过 %d 天", span, -left)
	case left == 0:
		return "日期 " + span + "，今天到期"
	}
	return fmt.Sprintf("日期 %s，还有 %d 天", span, left)
}

func taskLine(t *domain.Task, today string) string {
	all := []string{
		"[" + t.ID + "]「" + clip(t.Say) + "」",
		when(t.Priority != "", "优先级"+domain.Priorities[t.Priority]),
		when(t.Done != "", "完成标准「"+clip(t.Done)+"」"),
		when(t.Why != "", "理由「"+clip(t.Why)+"」"),
	}
	if t.When != nil {
		all = append(all, dated(*t.When, today))
	}
	all = append(all, when(t.Then != "", "做完以后接着「"+clip(t.Then)+"」"), when(t.Owner == "ai", "执行者 AI"))
	if t.Wait != nil {
		all = append(all, "在等「"+t.Wait.On+"」，"+t.Wait.Until+" 回访")
	} else if t.Awaits != "" {
		all = append(all, "做完以后要等"+domain.Awaits[t.Awaits].On)
	}
	return join("，", all...)
}

func projectLines(wb *domain.Bench, p *domain.Project, now time.Time) string {
	today := domain.ToDay(now)
	live := slices.SortedStableFunc(slices.Values(in(wb.TasksOf(p.ID), domain.IsLive)), domain.ByAge)
	head := fmt.Sprintf("- [%s]「%s」%s", p.ID, p.Name, domain.Kinds[p.Kind])
	if p.Priority != "" {
		head += "，优先级" + domain.Priorities[p.Priority]
	}
	head += "，状态「" + domain.StateOf(p.Kind, p.State).Name + "」"
	if !domain.IsPaused(p) {
		head += "，" + domain.Activities[wb.ActivityOf(p)]
	}
	head += fmt.Sprintf("，%d 天没有进展", wb.QuietProject(p, now))
	if p.AreaID != "" {
		head += "，领域「" + wb.Areas.Get(p.AreaID).Name + "」"
	}
	if d := domain.ReviewDay(p); d != "" {
		head += "，" + d + " 回访"
	}
	out := []string{head, when(p.Goal != "", "  目标「"+clip(p.Goal)+"」"), when(p.Stop != "", "  停止条件「"+clip(p.Stop)+"」")}
	for i, t := range wb.Underway(p.ID, today) {
		label := "进行中"
		if i == 0 {
			label = "下一步"
		}
		out = append(out, "  "+label+" "+taskLine(t, today))
	}
	for _, g := range []struct {
		label string
		state domain.TaskState
	}{{"提议中", domain.Proposed}, {"在等", domain.Waiting}, {"候选", domain.Candidate}} {
		for _, t := range live {
			if t.State == g.state {
				out = append(out, "  "+g.label+" "+taskLine(t, today))
			}
		}
	}
	if words := wb.EntriesOf(p.ID); len(words) > 0 {
		var said []string
		for _, e := range words[max(0, len(words)-4):] {
			said = append(said, domain.DayOf(e.At)+when(e.By != "", "（"+e.By+" 记的）")+"「"+clip(e.Text)+"」")
		}
		out = append(out, "  最近的原话 "+strings.Join(said, " "))
	}
	return join("\n", out...)
}

// stateLines：各类型的状态是什么样子，和用户在 Mindset 里看到的是同一份。只带这个空间用到的类型
func stateLines(wb *domain.Bench, projects []*domain.Project) string {
	var kinds []domain.Kind
	out := []string{"各状态是什么样子"}
	for _, p := range projects {
		if slices.Contains(kinds, p.Kind) {
			continue
		}
		kinds = append(kinds, p.Kind)
		out = append(out, "- "+domain.Kinds[p.Kind])
		for _, s := range domain.States[p.Kind] {
			out = append(out, "  「"+s.Name+"」"+wb.MeansOf(p.Kind, s))
		}
	}
	return when(len(kinds) > 0, strings.Join(out, "\n"))
}

// orNone：一段一行，一行也没有就写没有
func orNone(title string, lines []string) string {
	if len(lines) == 0 {
		lines = []string{"（没有）"}
	}
	return title + "\n" + strings.Join(lines, "\n")
}

// benchLines 是工作台现在的样子
func benchLines(wb *domain.Bench, space *domain.Space, about string, now time.Time) string {
	today := domain.ToDay(now)
	var projects []*domain.Project
	var works, loose []string
	for _, id := range wb.Ordered(space.ID) {
		if p := wb.Projects.Get(id); p != nil {
			projects = append(projects, p)
			works = append(works, projectLines(wb, p, now))
		}
		if t := wb.Tasks.Get(id); t != nil {
			line := "- " + taskLine(t, today)
			if wb.IsStale(t, now) {
				line += fmt.Sprintf("，%d 天没动静", wb.QuietTask(t, now)) + when(wb.IsFolded(t, now), "，已收起")
			} else if t.State == domain.Candidate {
				line += "，候选"
			}
			loose = append(loose, line)
		}
	}
	out := []string{
		"今天是 " + today + "，" + domain.DateLine(now) + "。当前空间「" + space.Name + "」。",
		when(space.Background != "", "这个空间的背景\n「"+space.Background+"」"),
	}
	if name := wb.Name(about); about != "" && name != "" {
		out = append(out, "用户正看着 ["+about+"]「"+name+"」，没说是哪个时，指的就是它。")
	}
	if h := wb.HomeOf(space, now, domain.AsksMost); h.Hero != nil {
		line := "首页最前面现在是「" + domain.HeroLine(h.Hero, now) + "」"
		if h.Hero.Project != nil {
			line += "（" + h.Hero.Project.Name + "）"
		}
		out = append(out, line+when(h.Why != "", "，因为"+h.Why)+"。")
	}
	out = append(out, orNone("项目", works), orNone("独立任务", loose), stateLines(wb, projects))
	if areas := wb.AreasOf(space.ID); len(areas) > 0 {
		line := "领域 "
		for _, a := range areas {
			line += "「" + a.Name + "」"
		}
		out = append(out, line)
	}
	if ended := wb.EndedIn(space.ID); len(ended) > 0 {
		lines := []string{"最近结束的"}
		for _, x := range ended[:min(10, len(ended))] {
			lines = append(lines, "- ["+x.ID+"]「"+clip(x.Name)+"」"+x.Note+"，"+domain.DayOf(x.At))
		}
		out = append(out, strings.Join(lines, "\n"))
	}
	return join("\n\n", out...)
}

func marks(ts []*domain.Task) string {
	out := ""
	for _, t := range ts {
		out += "[" + t.ID + "]"
	}
	return out
}

// homeLines 说首页上写着哪几件、哪几件没写，用户问“怎么没显示”时答得上。
// 只给对话用，排今天的先后时不给，免得照着旧的抄
func homeLines(wb *domain.Bench, space *domain.Space, now time.Time) string {
	d := wb.DayIn(space, now)
	var on []*domain.Task
	add := func(t *domain.Task) {
		if t != nil && !slices.ContainsFunc(on, func(x *domain.Task) bool { return x.ID == t.ID }) {
			on = append(on, t)
		}
	}
	for _, t := range slices.Concat(d.First, d.Then, d.Spare) {
		add(t)
	}
	if d.Ask != nil {
		add(d.Ask.Task)
	}
	for _, l := range d.Asks {
		add(l.Task)
	}
	off := in(wb.Actionable(space, now), func(t *domain.Task) bool {
		return !slices.ContainsFunc(on, func(x *domain.Task) bool { return x.ID == t.ID })
	})
	out := []string{when(len(on) > 0, "首页上写着 "+marks(on)+"。"), when(len(off) > 0, "能动手但首页没写的 "+marks(off)+"。")}
	if plan := wb.PlanOf(space.ID, domain.ToDay(now)); plan != nil {
		line := "今天的安排是 " + domain.Clock(plan.At, now) + " 排的，首页只写它挑中的，和用户说了先做、标了紧急、排好以后才标高的。"
		if fresh := wb.Unseen(space.ID, domain.ToDay(now)); len(fresh) > 0 {
			line += marks(fresh) + " 是那以后多出来的，还没排进去，回到首页会自己重排。"
		}
		out = append(out, line+"用户想换一换，就用 rearrange。")
	} else {
		out = append(out, when(len(off) > 0, "首页一次只说几件，其余在左下角“还有几件”里。"))
	}
	return join("\n", out...)
}

// noteLines 是项目的链接和说明。只给对话用：要改得先看得到。排今天的先后用不着，不带
func noteLines(wb *domain.Bench, space *domain.Space, about string) string {
	ids, seen := memos(wb, space.ID, about)
	lines := []string{"项目的链接和说明"}
	for i, id := range append(ids, wb.Ordered(space.ID)...) {
		p := wb.Projects.Get(id)
		if p == nil || p.Memo == "" && len(p.Links) == 0 || i >= len(ids) && slices.Contains(ids, id) {
			continue
		}
		lines = append(lines, "- ["+p.ID+"]「"+p.Name+"」")
		if len(p.Links) > 0 {
			var links []string
			for _, l := range p.Links {
				links = append(links, "「"+l.Label()+"」"+l.URL)
			}
			lines = append(lines, "  链接 "+strings.Join(links, "，"))
		}
		if p.Memo != "" {
			part := seen[id]
			some := ""
			if part != p.Memo {
				some = fmt.Sprintf("（共 %d 个字，只带了前 %d 个）", domain.Len(p.Memo), domain.Len(part))
			}
			lines = append(lines, "  说明"+some+"「"+part+"」")
		}
	}
	return when(len(lines) > 1, strings.Join(lines, "\n"))
}

func memoryLines(wb *domain.Bench, spaceID string) string {
	lines := []string{"长期记住的"}
	for _, m := range wb.MemoriesOf(spaceID) {
		lines = append(lines, "- ["+m.ID+"]「"+m.Text+"」")
	}
	return when(len(lines) > 1, strings.Join(lines, "\n"))
}
func digestLines(wb *domain.Bench, spaceID string) string {
	d := wb.Digests[spaceID]
	return when(d.Text != "", "更早聊过的，已压成摘要\n"+d.Text)
}

// Brief 是对话时告诉 AI 的全部：它是谁、能做什么、工作台现在的样子。
func Brief(wb *domain.Bench, space *domain.Space, about string, now time.Time) string {
	return join("\n\n", role, benchLines(wb, space, about, now), noteLines(wb, space, about), homeLines(wb, space, now), memoryLines(wb, space.ID), digestLines(wb, space.ID))
}

// Said 是聊过的一句。
type Said struct {
	// Mine 是 AI 说的
	Mine bool   `json:"mine,omitempty"`
	Text string `json:"text"`
}

func trim(s string, n int) string {
	if domain.Len(s) > n {
		return fmt.Sprintf("%s…（后面还有 %d 个字，没有带上）", slice(s, n), domain.Len(s)-n)
	}
	return s
}

// SaidOn：不是今天说的，写上是哪天说的，里面的“明天”才算得对。
func SaidOn(e *domain.Entry, now time.Time) string {
	day := domain.DayOf(e.At)
	return when(day != domain.ToDay(now), "（"+domain.DayText(day, now)+"说的）")
}
func saidAs(e *domain.Entry, now time.Time, n int) [2]Said {
	did := ""
	if e.Tell != "" && e.Undone {
		did = "（做了又被用户撤销：" + e.Tell + "）"
	} else if e.Tell != "" {
		did = "（已改：" + e.Tell + "）"
	}
	back := join("\n", trim(e.Reply, n), did, when(e.Reply != "" && e.Cut != "", "（说到这里断了）"))
	if back == "" {
		back = "（没有回答上）"
	}
	return [2]Said{{false, SaidOn(e, now) + trim(e.Text, n)}, {true, back}}
}

// since 是摘要之后说过的，到 before 为止。改过什么也算说过。
// 外面的 AI 来改的不算：那不是你说的，还可能写着别的空间里的事
func since(wb *domain.Bench, spaceID, before string) []*domain.Entry {
	at := make(map[string]int, len(wb.Entries))
	for i, e := range wb.Entries {
		at[e.ID] = i
	}
	from, to := -1, len(wb.Entries)
	if i, ok := at[wb.Digests[spaceID].Upto]; ok {
		from = i
	}
	if i, ok := at[before]; ok {
		to = i
	}
	return in(wb.SaidIn(spaceID), func(e *domain.Entry) bool { return e.By == "" && at[e.ID] > from && at[e.ID] < to })
}

// History 是跟着这句一起发的对话。一直没压成摘要时，只带最近的，不超过 most。
func History(wb *domain.Bench, spaceID string, now time.Time, before string) []Said {
	var out [][2]Said
	left := float64(most)
	for _, e := range slices.Backward(since(wb, spaceID, before)) {
		n := long
		if len(out) == 0 {
			n = longest
		}
		both := saidAs(e, now, n)
		if left -= Tokens(both[0].Text) + Tokens(both[1].Text); left < 0 {
			break
		}
		out = append(out, both)
	}
	var flat []Said
	for _, both := range slices.Backward(out) {
		flat = append(flat, both[:]...)
	}
	return flat
}

// Foldable 说现在压缩的话，会压掉哪几句。
func Foldable(wb *domain.Bench, spaceID string) []*domain.Entry {
	all := since(wb, spaceID, "")
	return all[:max(0, len(all)-keep)]
}
func script(es []*domain.Entry, now time.Time) string {
	var out []string
	for _, e := range es {
		both := saidAs(e, now, long)
		out = append(out, "用户："+both[0].Text, "你："+both[1].Text)
	}
	return strings.Join(out, "\n")
}

// Tokens 估一段文字多少 token：汉字约 0.7 个，其他约 4 个字符一个。发过一次以后，再按 Google 报的实际数校准。
func Tokens(s string) float64 {
	han, all := 0, 0
	for _, r := range s {
		all++
		if r > 0xffff {
			all++
		}
		if r >= 0x2e80 && r <= 0x9fff || r >= 0xf900 && r <= 0xffef {
			han++
		}
	}
	return float64(han)*0.7 + float64(all-han)/4
}

// Load 是一句话会带上什么、各占多少。
type Load struct{ Guide, Bench, Memory, Chat float64 }

// Total 是一共多少。
func (l Load) Total() float64 { return l.Guide + l.Bench + l.Memory + l.Chat }

func (l Load) times(n float64) Load { return Load{l.Guide * n, l.Bench * n, l.Memory * n, l.Chat * n} }

var guide = Tokens(role) + Tokens(tools)

// Weigh 算说下一句会带上多少。
func Weigh(wb *domain.Bench, space *domain.Space, about string, now time.Time) Load {
	chat := Tokens(digestLines(wb, space.ID))
	for _, m := range History(wb, space.ID, now, "") {
		chat += Tokens(m.Text)
	}
	return Load{
		Guide:  guide,
		Bench:  Tokens(benchLines(wb, space, about, now)) + Tokens(noteLines(wb, space, about)) + Tokens(homeLines(wb, space, now)),
		Memory: Tokens(memoryLines(wb, space.ID)),
		Chat:   chat,
	}
}

// IsFull 说该压了没有。scale 是实际数和估计数的比。
func IsFull(wb *domain.Bench, space *domain.Space, now time.Time, scale float64) bool {
	return len(Foldable(wb, space.ID)) > 0 && Weigh(wb, space, "", now).Total()*scale > Limit
}
