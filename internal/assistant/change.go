// Package assistant 是接了 AI 以后的事：发什么给它、照它说的改什么、要不要先给你看。
// 只算和传话，不画也不存。
package assistant

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf16"

	"moon-workspace/internal/domain"
)

// Change 是 AI 要改的一处。各栏什么意思写在 prompts/tools.json 里，那份原样发给它，两处要一起改。
type Change struct {
	Do         string       `json:"do"`
	ID         string       `json:"id,omitempty"`
	Project    string       `json:"project,omitempty"`
	Say        string       `json:"say,omitempty"`
	Done       string       `json:"done,omitempty"`
	Later      *bool        `json:"later,omitempty"`
	Priority   string       `json:"priority,omitempty"`
	Then       string       `json:"then,omitempty"`
	When       *domain.When `json:"when,omitempty"`
	Owner      string       `json:"owner,omitempty"`
	Undated    bool         `json:"undated,omitempty"`
	Name       string       `json:"name,omitempty"`
	Kind       domain.Kind  `json:"kind,omitempty"`
	Area       string       `json:"area,omitempty"`
	Goal       string       `json:"goal,omitempty"`
	Stop       string       `json:"stop,omitempty"`
	Memo       string       `json:"memo,omitempty"`
	URL        string       `json:"url,omitempty"`
	Background string       `json:"background,omitempty"`
	Clear      []string     `json:"clear,omitempty"`
	State      string       `json:"state,omitempty"`
	On         string       `json:"on,omitempty"`
	Days       *int         `json:"days,omitempty"`
	Space      string       `json:"space,omitempty"`
	From       string       `json:"from,omitempty"`
	Text       string       `json:"text,omitempty"`
}

var (
	doable = []string{
		"add_task", "edit_task", "finish", "start", "decline", "defer", "drop_task", "wait", "arrived", "assign",
		"add_project", "edit_project", "add_link", "drop_link", "add_memo", "set_state", "keep", "reopen",
		"move_space", "lead", "delete", "add_area", "rename_area", "drop_area", "note",
		"remember", "edit_memory", "forget",
		"set_background", "note_state", "add_space", "rename_space", "space_up", "merge_space", "remove_space",
		"rearrange", "undo",
	}
	clearable = []string{"goal", "stop", "area", "memo", "done", "then", "first", "background"}
	aDay      = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
)

// check 看写法对不对。说给 AI 听，它照着改。
func (c Change) check() error {
	in := func(what, v string, all ...string) error {
		if v == "" || slices.Contains(all, v) {
			return nil
		}
		return fmt.Errorf("%s 不能是「%s」，只能是 %s", what, v, strings.Join(all, "、"))
	}
	day := func(what, v string) error {
		if v == "" || aDay.MatchString(v) {
			return nil
		}
		return fmt.Errorf("%s 要写成 2026-01-02 这样的日期", what)
	}
	errs := []error{
		in("priority", c.Priority, "urgent", "high", "normal", "low", "none"),
		in("owner", c.Owner, "me", "ai"),
		in("kind", string(c.Kind), "app", "site", "tool", "ongoing", "other"),
		day("from", c.From),
	}
	if !slices.Contains(doable, c.Do) {
		errs = append(errs, fmt.Errorf("没有「%s」这种改法", c.Do))
	}
	for _, x := range c.Clear {
		errs = append(errs, in("clear", x, clearable...))
	}
	if c.When != nil {
		if c.When.Text == "" || c.When.From == "" || c.When.To == "" {
			errs = append(errs, errors.New("when 的 text、from、to 都要写"))
		}
		errs = append(errs, day("when.from", c.When.From), day("when.to", c.When.To))
	}
	if c.Days != nil && (*c.Days < 1 || *c.Days > 365) {
		errs = append(errs, errors.New("days 只能是 1 到 365"))
	}
	if domain.Len(c.Text) > 200 {
		errs = append(errs, errors.New("text 最多 200 字"))
	}
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

func (c *Change) clears(what string) bool { return slices.Contains(c.Clear, what) }

// covers：每个操作由哪一种来做。domain.Op 加了操作，这里不补测试就过不了：不许有人能改、AI 改不了的
var covers = map[string]string{
	"task": "add_task", "edit-task": "edit_task", "finish": "finish", "accept": "start", "decline": "decline", "defer": "defer", "drop-task": "drop_task", "wait": "wait", "arrived": "arrived", "assign": "assign",
	"project": "add_project", "edit-project": "edit_project", "set-state": "set_state", "keep": "keep", "reopen": "reopen",
	"move-space": "move_space", "lead": "lead", "delete-task": "delete", "delete-project": "delete", "area": "add_area", "rename-area": "rename_area", "drop-area": "drop_area", "note": "note",
	"remember": "remember", "edit-memory": "edit_memory", "forget": "forget",
	"set-background": "set_background", "note-state": "note_state", "space": "add_space", "rename-space": "rename_space", "space-up": "space_up", "merge-space": "merge_space", "remove-space": "remove_space",
	"undo": "undo",
}

// IsBig 是一下子动整个空间的、删了不留记录的，和结束项目时会连带放弃任务的：只有一处也先给你看。
func IsBig(wb *domain.Bench, spaceID string, c Change) bool {
	if c.Do == "merge_space" || c.Do == "remove_space" || c.Do == "delete" {
		return true
	}
	if c.Do != "set_state" || wb.Spaces.Get(spaceID) == nil {
		return false
	}
	p, err := finder{wb, spaceID}.project(c.ID)
	if err != nil {
		return false // 没找到是哪个，照着做的时候会说
	}
	s, err := whichState(p.Kind, c.State)
	return err == nil && domain.IsEnd(s.ID) && slices.ContainsFunc(wb.TasksOf(p.ID), domain.IsLive)
}

const (
	// maxName 是空间和领域的名字最长几个字，和界面上一样
	maxName = 12
	// 正看着的项目，说明全带上；别的每个最多这么长，加起来也有个头
	memoSeen  = 1000
	memosSeen = 8000
)

// slice 取前 n 个字，算法和 domain.Len 一样
func slice(s string, n int) string {
	if domain.Len(s) <= n {
		return s
	}
	return string(utf16.Decode(utf16.Encode([]rune(s))[:max(0, n)]))
}

// memos 是对话时每个项目的说明带上多少，照这个先后。没带全的不许整段换掉，免得把没看到的弄丢
func memos(wb *domain.Bench, spaceID, about string) (ids []string, seen map[string]string) {
	seen = map[string]string{}
	at := ""
	if p := wb.Projects.Get(about); p != nil {
		at = p.ID
	} else if t := wb.Tasks.Get(about); t != nil {
		at = t.ProjectID
	}
	var all []string
	if p := wb.Projects.Get(at); p != nil && p.SpaceID == spaceID {
		all = append(all, at)
	}
	left := memosSeen
	for _, id := range append(all, wb.Ordered(spaceID)...) {
		p := wb.Projects.Get(id)
		if p == nil || p.Memo == "" || slices.Contains(ids, id) {
			continue
		}
		part := p.Memo
		if id != at {
			part = slice(part, min(memoSeen, left))
		}
		left = max(0, left-domain.Len(part))
		ids, seen[id] = append(ids, id), part
	}
	return ids, seen
}

// Seen 是回答这句话时，AI 眼里的背景和说明各是什么。整段换掉以前拿它比：你中途改过的，不能被旧稿盖掉。会存下来。
type Seen struct {
	Background string            `json:"background,omitempty"`
	Memos      map[string]string `json:"memos"`
}

// SeenOf 是现在的样子。
func SeenOf(wb *domain.Bench, spaceID, about string) Seen {
	_, m := memos(wb, spaceID, about)
	return Seen{backgroundOf(wb, spaceID), m}
}
func backgroundOf(wb *domain.Bench, spaceID string) string {
	if s := wb.Spaces.Get(spaceID); s != nil {
		return s.Background
	}
	return ""
}

// learn：AI 自己改过以后，新的样子它也知道。改以前就没看全的，还是没看全
func (seen Seen) learn(spaceID string, was, now *domain.Bench) Seen {
	before, after := backgroundOf(was, spaceID), backgroundOf(now, spaceID)
	out := Seen{seen.Background, map[string]string{}}
	maps.Copy(out.Memos, seen.Memos)
	for _, p := range now.Projects.All() {
		old := ""
		if q := was.Projects.Get(p.ID); q != nil {
			old = q.Memo
		}
		if p.Memo != "" && p.Memo != old && (old == "" || out.Memos[p.ID] == old) {
			out.Memos[p.ID] = p.Memo
		}
	}
	if before == "" || seen.Background == before {
		out.Background = after
	}
	return out
}

var spaces = regexp.MustCompile(`[\s\x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]+`)

func squash(s string) string { return spaces.ReplaceAllString(strings.ToLower(s), "") }
func bare(ref string) string { return strings.TrimSuffix(strings.TrimPrefix(ref, "["), "]") }

func need(x, what string) error {
	if x == "" {
		return fmt.Errorf("缺少 %s", what)
	}
	return nil
}
func tidy(c Change) Change {
	for _, p := range []*string{&c.ID, &c.Project, &c.Say, &c.Done, &c.Priority, &c.Then, &c.Owner, &c.Name, (*string)(&c.Kind), &c.Area, &c.Goal, &c.Stop, &c.Memo, &c.URL, &c.Background, &c.State, &c.On, &c.Space, &c.From, &c.Text} {
		*p = domain.Trim(*p)
	}
	return c
}

// rest：做成了，但和想的不完全一样：前面还有更急的、项目还停着。照实带上
var rest = regexp.MustCompile(`，((?:项目还暂停着|还没开始|项目已恢复|排在「|完成它不再|接下来等|[^，。]* 进入「).*)$`)

// finder 只认这个空间里的东西，别的空间的编号给了也不认
type finder struct {
	wb      *domain.Bench
	spaceID string
}

func pick[T any](all []*T, ref string, id func(*T) string, names func(*T) []string, alive func(*T) bool) *T {
	var named []*T
	at := bare(ref)
	for _, x := range all {
		if id(x) == at {
			return x
		}
		if slices.ContainsFunc(names(x), func(n string) bool { return n != "" && squash(n) == squash(ref) }) {
			named = append(named, x)
		}
	}
	for _, x := range named {
		if alive(x) {
			return x
		}
	}
	if len(named) > 0 {
		return named[0]
	}
	return nil
}
func in[T any](all []*T, is func(*T) bool) (out []*T) {
	for _, x := range all {
		if is(x) {
			out = append(out, x)
		}
	}
	return out
}
func (f finder) findProject(ref string) *domain.Project {
	return pick(in(f.wb.Projects.All(), func(p *domain.Project) bool { return p.SpaceID == f.spaceID }), ref,
		func(p *domain.Project) string { return p.ID },
		func(p *domain.Project) []string { return append([]string{p.Name}, p.Aliases...) },
		func(p *domain.Project) bool { return !domain.IsEnded(p) })
}
func (f finder) findTask(ref string) *domain.Task {
	return pick(in(f.wb.Tasks.All(), func(t *domain.Task) bool { return t.SpaceID == f.spaceID }), ref,
		func(t *domain.Task) string { return t.ID },
		func(t *domain.Task) []string { return append([]string{t.Say}, t.Aliases...) },
		domain.IsLive)
}
func missing(ref string) error { return fmt.Errorf("当前空间里没有「%s」", ref) }
func (f finder) project(ref string) (*domain.Project, error) {
	if err := need(ref, "项目"); err != nil {
		return nil, err
	}
	if p := f.findProject(ref); p != nil {
		return p, nil
	}
	return nil, missing(ref)
}
func (f finder) task(ref string) (*domain.Task, error) {
	if err := need(ref, "任务"); err != nil {
		return nil, err
	}
	if t := f.findTask(ref); t != nil {
		return t, nil
	}
	return nil, missing(ref)
}

// either 找项目或任务，返回编号和叫什么
func (f finder) either(ref string) (id, name string, err error) {
	if err := need(ref, "id"); err != nil {
		return "", "", err
	}
	// 两边都先认编号：任务的编号可能正好是哪个项目的名字
	p, t := f.findProject(ref), f.findTask(ref)
	if p != nil && (p.ID == bare(ref) || t == nil || t.ID != bare(ref)) {
		return p.ID, p.Name, nil
	}
	if t != nil {
		return t.ID, t.Say, nil
	}
	return "", "", missing(ref)
}
func (f finder) memory(ref string) (*domain.Memory, error) {
	if err := need(ref, "id"); err != nil {
		return nil, err
	}
	at := bare(ref)
	if m := f.wb.Memories.Get(at); m != nil && m.SpaceID == f.spaceID {
		return m, nil
	}
	for _, m := range f.wb.MemoriesOf(f.spaceID) {
		if squash(m.Text) == squash(at) {
			return m, nil
		}
	}
	return nil, missing(ref)
}
func (f finder) area(name string) (*domain.Area, error) {
	if a := f.wb.Areas.Get(bare(name)); a != nil && a.SpaceID == f.spaceID {
		return a, nil
	}
	for _, a := range f.wb.Areas.All() {
		if a.SpaceID == f.spaceID && squash(a.Name) == squash(name) {
			return a, nil
		}
	}
	return nil, missing(name)
}

// space：空间之间本来就隔着，只按用户说的名字找
func (f finder) space(ref string) (*domain.Space, error) {
	if s := f.wb.Spaces.Get(bare(ref)); s != nil {
		return s, nil
	}
	for _, s := range f.wb.Spaces.All() {
		if squash(s.Name) == squash(ref) {
			return s, nil
		}
	}
	return nil, fmt.Errorf("没有叫「%s」的空间", ref)
}

func level(p string) domain.Priority {
	switch p {
	case "normal":
		return domain.Medium
	case "none":
		return ""
	}
	return domain.Priority(p)
}
func named(name string) error {
	if err := need(name, "name"); err != nil {
		return err
	}
	if domain.Len(name) > maxName {
		return fmt.Errorf("名字最多 %d 个字", maxName)
	}
	return nil
}

// whichState：写代号写名字都认；写错了，说清有哪些
func whichState(kind domain.Kind, ref string) (domain.StateInfo, error) {
	all := domain.States[kind]
	var known []string
	for _, s := range all {
		if string(s.ID) == ref || s.Name == ref {
			return s, nil
		}
		known = append(known, string(s.ID)+"="+s.Name)
	}
	if err := need(ref, "state"); err != nil {
		return domain.StateInfo{}, err
	}
	return domain.StateInfo{}, fmt.Errorf("没有「%s」这个状态，有的是：%s", ref, strings.Join(known, "、"))
}

var breaks = regexp.MustCompile(`\s*\n\s*`)

// flat：分行写的一段话，在清单里只占一行，太长只露开头
func flat(s string) string {
	one := breaks.ReplaceAllString(domain.Trim(s), " ")
	if domain.Len(one) > 120 {
		return fmt.Sprintf("%s…（共 %d 个字）", slice(one, 120), domain.Len(s))
	}
	return one
}

var who = map[string]string{"me": "我", "ai": "AI"}

func some(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
func join(sep string, all ...string) string {
	return strings.Join(slices.DeleteFunc(all, func(s string) bool { return s == "" }), sep)
}
func when(ok bool, s string) string {
	if ok {
		return s
	}
	return ""
}

// read 读懂一处改动：要做的操作，和给用户看的一句话
func read(wb *domain.Bench, spaceID string, c Change, seen Seen, now time.Time) (domain.Op, string, error) {
	r := reader{finder{wb, spaceID}, c, seen, now}
	switch c.Do {
	case "add_task":
		return r.addTask()
	case "edit_task", "finish", "start", "decline", "defer", "drop_task", "wait", "arrived", "assign", "keep", "reopen":
		return r.onTask()
	case "add_project":
		return r.addProject()
	case "edit_project", "add_link", "drop_link", "add_memo", "set_state":
		return r.onProject()
	case "move_space", "lead", "note", "delete":
		return r.onEither()
	case "add_area", "rename_area", "drop_area":
		return r.onArea()
	case "set_background", "add_space", "rename_space", "space_up", "merge_space", "remove_space":
		return r.onSpace()
	case "note_state":
		return r.noteState()
	case "remember", "edit_memory", "forget":
		return r.onMemory()
	}
	// rearrange 和 undo 不落到操作上，Try 里先接走了
	return badly("只能单独用")
}

// reader 拿着一处改动去工作台里对：说的是哪个，做不做得成
type reader struct {
	finder
	c    Change
	seen Seen
	now  time.Time
}

func bad(err error) (domain.Op, string, error)            { return domain.Op{}, "", err }
func badly(f string, a ...any) (domain.Op, string, error) { return bad(fmt.Errorf(f, a...)) }

// addTask 加一件任务。没说放不放候选，就照工作台的规矩
func (r reader) addTask() (domain.Op, string, error) {
	c := r.c
	var p *domain.Project
	if c.Project != "" {
		var err error
		if p, err = r.project(c.Project); err != nil {
			return bad(err)
		}
	}
	if err := need(c.Say, "say"); err != nil {
		return bad(err)
	}
	pr := level(c.Priority)
	d := domain.Draft{Say: c.Say, Done: c.Done, When: c.When, Priority: pr, Then: c.Then, Owner: c.Owner}
	op := domain.Op{Do: "task", SpaceID: r.spaceID, Draft: &d}
	in := ""
	if p != nil {
		op.ProjectID, in = p.ID, p.Name+"："
	}
	if c.On != "" {
		op.Wait = &domain.OpWait{On: c.On, Days: days(c)}
		return op, in + "记下「" + c.Say + "」", nil
	}
	later := r.wb.GoesLater(op.ProjectID, domain.Draft{Priority: pr, When: c.When}, domain.ToDay(r.now))
	if c.Later != nil {
		later = *c.Later
	}
	op.Later = &later
	how := "加独立任务"
	if later {
		how = "加候选任务"
	} else if p != nil {
		how = "开始"
	}
	says := in + how + "「" + c.Say + "」"
	if c.When != nil {
		says += "，" + domain.DayText(c.When.To, r.now) + when(c.When.From != c.When.To, "前")
	}
	if pr != "" {
		says += "，优先级" + domain.Priorities[pr]
	}
	if c.Then != "" {
		says += "，做完接着「" + c.Then + "」"
	}
	return op, says + when(c.Owner == "ai", "，执行者是 AI"), nil
}

// onTask 只动一件任务的几种，先找到它
func (r reader) onTask() (domain.Op, string, error) {
	c := r.c
	t, err := r.task(c.ID)
	if err != nil {
		return bad(err)
	}
	switch c.Do {
	case "edit_task":
		return r.editTask(t)
	case "finish":
		return domain.Op{Do: "finish", ID: t.ID}, "完成「" + t.Say + "」", nil
	case "start":
		in := ""
		if t.ProjectID != "" {
			in = r.wb.Projects.Get(t.ProjectID).Name + "："
		}
		return domain.Op{Do: "accept", ID: t.ID}, in + "开始「" + t.Say + "」", nil
	case "decline":
		return domain.Op{Do: "decline", ID: t.ID}, "跳过提议「" + t.Say + "」", nil
	case "defer":
		return domain.Op{Do: "defer", ID: t.ID}, "「" + t.Say + "」放回候选", nil
	case "drop_task":
		return domain.Op{Do: "drop-task", ID: t.ID}, "放弃「" + t.Say + "」", nil
	case "wait":
		if err := need(c.On, "on"); err != nil {
			return bad(err)
		}
		return domain.Op{Do: "wait", ID: t.ID, On: c.On, Days: days(c)}, fmt.Sprintf("「%s」等待%s，%d 天后回访", t.Say, c.On, days(c)), nil
	case "arrived":
		return domain.Op{Do: "arrived", ID: t.ID}, "「" + t.Say + "」等到了，可以继续", nil
	case "assign":
		if c.Project == "" {
			return domain.Op{Do: "assign", ID: t.ID}, "「" + t.Say + "」改为独立任务", nil
		}
		p, err := r.project(c.Project)
		if err != nil {
			return bad(err)
		}
		return domain.Op{Do: "assign", ID: t.ID, ProjectID: p.ID}, "「" + t.Say + "」归入 " + p.Name, nil
	case "keep":
		return domain.Op{Do: "keep", ID: t.ID}, "「" + t.Say + "」还在做", nil
	case "reopen":
		op := domain.Op{Do: "reopen", ID: t.ID}
		if c.Later != nil && *c.Later {
			op.To = "candidate"
			return op, "「" + t.Say + "」恢复到候选", nil
		} else if c.Later != nil {
			op.To = "open"
		}
		return op, "重新开始「" + t.Say + "」", nil
	}
	return badly("没有「%s」这种改法", c.Do)
}

// editTask 改任务上写的
func (r reader) editTask(t *domain.Task) (domain.Op, string, error) {
	c := r.c
	patch := domain.Patch{Say: some(c.Say), Done: some(c.Done), Then: some(c.Then), Owner: some(c.Owner)}
	if patch.Done == nil && c.clears("done") {
		patch.Done = new("")
	}
	if patch.Then == nil && c.clears("then") {
		patch.Then = new("")
	}
	pr := level(c.Priority)
	if c.clears("first") {
		patch.First = new("")
	}
	if c.Priority != "" {
		patch.Priority = &pr
	}
	if c.When != nil || c.Undated {
		patch.When = &c.When
	}
	if patch == (domain.Patch{}) {
		return badly("没有说要改什么")
	}
	parts := []string{
		when(c.Say != "", "改为「"+c.Say+"」"), when(c.Done != "", "完成标准改为「"+c.Done+"」"), rank(c.Priority),
	}
	if c.When != nil {
		parts = append(parts, "日期改为 "+domain.DayText(c.When.To, r.now))
	} else if c.Undated {
		parts = append(parts, "去掉日期")
	}
	if c.Then != "" {
		parts = append(parts, "做完接着「"+c.Then+"」")
	} else if c.clears("then") {
		parts = append(parts, "去掉做完以后")
	}
	parts = append(parts, when(c.Done == "" && c.clears("done"), "去掉完成标准"), when(c.clears("first"), "不再先做"), when(c.Owner != "", "执行者改为"+who[c.Owner]))
	return domain.Op{Do: "edit-task", ID: t.ID, Patch: &patch}, "任务「" + t.Say + "」：" + join("，", parts...), nil
}

// addProject 新建一个项目
func (r reader) addProject() (domain.Op, string, error) {
	c := r.c
	if err := cmp.Or(need(c.Name, "name"), need(string(c.Kind), "kind")); err != nil {
		return bad(err)
	}
	op := domain.Op{Do: "project", SpaceID: r.spaceID, Name: c.Name, Kind: c.Kind}
	says := "新建项目「" + c.Name + "」，类型「" + domain.Kinds[c.Kind] + "」"
	if c.State != "" {
		s, err := whichState(c.Kind, c.State)
		if err != nil {
			return bad(err)
		}
		op.State = s.ID
		says += "，状态「" + s.Name + "」"
	}
	if c.Area != "" {
		a, err := r.area(c.Area)
		if err != nil {
			return bad(err)
		}
		op.AreaID = a.ID
	}
	return op, says, nil
}

// onProject 只动一个项目的几种，先找到它
func (r reader) onProject() (domain.Op, string, error) {
	c := r.c
	p, err := r.project(c.ID)
	if err != nil {
		return bad(err)
	}
	switch c.Do {
	case "edit_project":
		return r.editProject(p)
	case "add_link":
		return r.addLink(p)
	case "drop_link":
		return r.dropLink(p)
	case "add_memo":
		memo := cmp.Or(c.Memo, c.Text)
		if err := need(memo, "memo"); err != nil {
			return bad(err)
		}
		all := join("\n", p.Memo, memo)
		return domain.Op{Do: "edit-project", ID: p.ID, Patch: &domain.Patch{Memo: &all}}, p.Name + "：说明加上「" + flat(memo) + "」", nil
	case "set_state":
		s, err := whichState(p.Kind, c.State)
		if err != nil {
			return bad(err)
		}
		left := 0
		if domain.IsEnd(s.ID) {
			left = len(in(r.wb.TasksOf(p.ID), domain.IsLive))
		}
		says := ""
		switch {
		case s.ID == p.State:
			says = p.Name + "：照旧「" + s.Name + "」"
		case domain.IsEnd(s.ID) || s.ID == domain.Paused:
			says = s.Name + " " + p.Name + when(left > 0, fmt.Sprintf("，放弃剩下的 %d 个任务", left))
		default:
			says = p.Name + "：状态改为「" + s.Name + "」"
		}
		return domain.Op{Do: "set-state", ID: p.ID, State: s.ID}, says, nil
	}
	return badly("没有「%s」这种改法", c.Do)
}

// editProject 改项目上写的
func (r reader) editProject(p *domain.Project) (domain.Op, string, error) {
	c := r.c
	if c.URL != "" {
		return badly("网址用 add_link 加")
	}
	if c.Memo != "" && p.Memo != "" && r.seen.Memos[p.ID] != p.Memo {
		return badly("「%s」的说明 AI 没看全，或者刚被改过，整段换掉会丢内容。只是补充，可以加在后面；要改写，请打开这个项目再说一遍", p.Name)
	}
	patch := domain.Patch{Name: some(c.Name), Goal: some(c.Goal), Stop: some(c.Stop), Kind: (*domain.Kind)(some(string(c.Kind))), Memo: some(c.Memo)}
	if c.Area != "" {
		a, err := r.area(c.Area)
		if err != nil {
			return bad(err)
		}
		patch.AreaID, c.Area = &a.ID, a.Name
	}
	for what, to := range map[string]**string{"goal": &patch.Goal, "stop": &patch.Stop, "area": &patch.AreaID, "memo": &patch.Memo} {
		if *to == nil && c.clears(what) {
			*to = new("")
		}
	}
	if c.Priority != "" {
		pr := level(c.Priority)
		patch.Priority = &pr
	}
	parts := join("，",
		when(c.Name != "", "改名为「"+c.Name+"」"), when(c.Kind != "", "类型改为「"+domain.Kinds[c.Kind]+"」"), when(c.Area != "", "归入领域「"+c.Area+"」"),
		when(c.Goal != "", "目标改为「"+c.Goal+"」"), when(c.Stop != "", "停止条件改为「"+c.Stop+"」"), rank(c.Priority), when(c.Memo != "", "说明改为「"+flat(c.Memo)+"」"),
		when(c.Goal == "" && c.clears("goal"), "去掉目标"), when(c.Stop == "" && c.clears("stop"), "去掉停止条件"), when(c.Area == "" && c.clears("area"), "不归入领域"), when(c.Memo == "" && c.clears("memo"), "清空说明"))
	if parts == "" {
		return badly("没有说要改什么")
	}
	return domain.Op{Do: "edit-project", ID: p.ID, Patch: &patch}, p.Name + "：" + parts, nil
}

// addLink 加链接；已经有的，换了名字就只改名
func (r reader) addLink(p *domain.Project) (domain.Op, string, error) {
	c := r.c
	if err := need(c.URL, "url"); err != nil {
		return bad(err)
	}
	url := domain.WebURL(c.URL)
	if url == "" {
		return badly("「%s」不是网址", c.URL)
	}
	links, link := slices.Clone(p.Links), domain.Link{URL: url, Name: c.Name}
	says := p.Name + "：加链接 " + when(c.Name != "", "「"+c.Name+"」") + url
	if i := slices.IndexFunc(links, func(l domain.Link) bool { return l.URL == url }); i < 0 {
		links = append(links, link)
	} else if c.Name == "" || c.Name == links[i].Name {
		return badly("「%s」已经有这个链接了", p.Name)
	} else {
		links[i] = link
		says = p.Name + "：链接 " + url + " 改名为「" + c.Name + "」"
	}
	return domain.Op{Do: "edit-project", ID: p.ID, Patch: &domain.Patch{Links: &links}}, says, nil
}

// dropLink 删链接，说网址说名字都认
func (r reader) dropLink(p *domain.Project) (domain.Op, string, error) {
	c := r.c
	ref := cmp.Or(c.URL, c.Name)
	if err := need(ref, "url"); err != nil {
		return bad(err)
	}
	url := domain.WebURL(ref)
	i := slices.IndexFunc(p.Links, func(l domain.Link) bool { return l.URL == url })
	if i < 0 {
		i = slices.IndexFunc(p.Links, func(l domain.Link) bool { return squash(l.Label()) == squash(ref) })
	}
	if i < 0 {
		return badly("「%s」没有「%s」这个链接", p.Name, ref)
	}
	links := slices.Delete(slices.Clone(p.Links), i, i+1)
	return domain.Op{Do: "edit-project", ID: p.ID, Patch: &domain.Patch{Links: &links}}, p.Name + "：删链接 " + p.Links[i].URL, nil
}

// onEither 项目和任务都行的几种
func (r reader) onEither() (domain.Op, string, error) {
	c := r.c
	switch c.Do {
	case "move_space":
		id, name, err := r.either(c.ID)
		if err == nil {
			err = need(c.Space, "space")
		}
		if err != nil {
			return bad(err)
		}
		to, err := r.space(c.Space)
		if err != nil {
			return bad(err)
		}
		return domain.Op{Do: "move-space", ID: id, SpaceID: to.ID}, "「" + name + "」移到" + to.Name, nil
	case "lead":
		id, name, err := r.either(c.ID)
		return domain.Op{Do: "lead", ID: id, From: c.From, High: level(c.Priority).Weight() > 0}, "先做「" + name + "」", err
	case "delete":
		id, name, err := r.either(c.ID)
		if p := r.wb.Projects.Get(id); p != nil {
			n := len(r.wb.TasksOf(id))
			return domain.Op{Do: "delete-project", ID: id}, "删除项目「" + name + "」" + when(n > 0, fmt.Sprintf("，连同 %d 个任务", n)), nil
		}
		return domain.Op{Do: "delete-task", ID: id}, "删除任务「" + name + "」", err
	case "note":
		id, name, err := r.either(c.ID)
		return domain.Op{Do: "note", On: id}, "记到「" + name + "」", err
	}
	return badly("没有「%s」这种改法", c.Do)
}

// onArea 动领域的几种
func (r reader) onArea() (domain.Op, string, error) {
	c := r.c
	switch c.Do {
	case "add_area":
		return domain.Op{Do: "area", SpaceID: r.spaceID, Name: c.Name}, "新建领域「" + c.Name + "」", named(c.Name)
	case "rename_area", "drop_area":
		ref := cmp.Or(c.ID, c.Area)
		if c.Do == "drop_area" {
			ref = cmp.Or(ref, c.Name)
		}
		if err := need(ref, "id"); err != nil {
			return bad(err)
		}
		a, err := r.area(ref)
		if err != nil {
			return bad(err)
		}
		if c.Do == "drop_area" {
			return domain.Op{Do: "drop-area", ID: a.ID}, "解散领域「" + a.Name + "」，项目还在", nil
		}
		return domain.Op{Do: "rename-area", ID: a.ID, Name: c.Name}, "领域「" + a.Name + "」改名为「" + c.Name + "」", named(c.Name)
	}
	return badly("没有「%s」这种改法", c.Do)
}

// onSpace 动空间的几种
func (r reader) onSpace() (domain.Op, string, error) {
	c := r.c
	switch c.Do {
	case "set_background":
		return r.setBackground()
	case "add_space":
		return domain.Op{Do: "space", Name: c.Name}, "新建空间「" + c.Name + "」", named(c.Name)
	case "rename_space", "space_up":
		s, err := r.space(cmp.Or(c.ID, c.Space, r.spaceID))
		if err != nil {
			return bad(err)
		}
		if c.Do == "space_up" {
			return domain.Op{Do: "space-up", ID: s.ID}, "空间「" + s.Name + "」往前移一位", nil
		}
		return domain.Op{Do: "rename-space", ID: s.ID, Name: c.Name}, "空间「" + s.Name + "」改名为「" + c.Name + "」", named(c.Name)
	case "merge_space":
		if err := need(c.ID, "id"); err != nil {
			return bad(err)
		}
		s, err := r.space(c.ID)
		if err == nil {
			err = need(c.Space, "space")
		}
		if err != nil {
			return bad(err)
		}
		to, err := r.space(c.Space)
		if err != nil {
			return bad(err)
		}
		return domain.Op{Do: "merge-space", ID: s.ID, Into: to.ID}, "空间「" + s.Name + "」合并到「" + to.Name + "」", nil
	case "remove_space":
		ref := cmp.Or(c.ID, c.Space)
		if err := need(ref, "id"); err != nil {
			return bad(err)
		}
		s, err := r.space(ref)
		if err != nil {
			return bad(err)
		}
		return domain.Op{Do: "remove-space", ID: s.ID}, "删除空间「" + s.Name + "」", nil
	}
	return badly("没有「%s」这种改法", c.Do)
}

// setBackground 换空间的背景。AI 没看到的不能整段换掉
func (r reader) setBackground() (domain.Op, string, error) {
	c := r.c
	s, err := r.space(cmp.Or(c.ID, c.Space, r.spaceID))
	if err != nil {
		return bad(err)
	}
	op := domain.Op{Do: "set-background", ID: s.ID}
	if c.clears("background") {
		return op, "清空「" + s.Name + "」的背景", nil
	}
	op.Background = cmp.Or(c.Background, c.Text)
	if err := need(op.Background, "background"); err != nil {
		return bad(err)
	}
	if s.Background != "" && s.ID != r.spaceID {
		return badly("「%s」已经写了背景，你在这里看不到，不能整段换掉。请用户到那个空间里说", s.Name)
	}
	if s.Background != "" && r.seen.Background != s.Background {
		return badly("「%s」的背景刚被改过，整段换掉会丢内容。请再说一遍", s.Name)
	}
	return op, "「" + s.Name + "」的背景改为「" + flat(op.Background) + "」", nil
}

// noteState 改一个状态的说明
func (r reader) noteState() (domain.Op, string, error) {
	c := r.c
	if err := need(string(c.Kind), "kind"); err != nil {
		return bad(err)
	}
	s, err := whichState(c.Kind, c.State)
	if err != nil {
		return bad(err)
	}
	says := domain.Kinds[c.Kind] + "的「" + s.Name + "」换回原来的说明"
	if c.Text != "" {
		says = domain.Kinds[c.Kind] + "的「" + s.Name + "」改写为「" + c.Text + "」"
	}
	return domain.Op{Do: "note-state", Kind: c.Kind, State: s.ID, Text: c.Text}, says, nil
}

// onMemory 动记忆的几种
func (r reader) onMemory() (domain.Op, string, error) {
	c := r.c
	switch c.Do {
	case "remember":
		return domain.Op{Do: "remember", SpaceID: r.spaceID, Text: c.Text}, "记住「" + c.Text + "」", need(c.Text, "text")
	case "edit_memory", "forget":
		m, err := r.memory(c.ID)
		if err != nil {
			return bad(err)
		}
		if c.Do == "forget" {
			return domain.Op{Do: "forget", ID: m.ID}, "忘掉「" + m.Text + "」", nil
		}
		return domain.Op{Do: "edit-memory", ID: m.ID, Text: c.Text}, "记忆「" + m.Text + "」改为「" + c.Text + "」", need(c.Text, "text")
	}
	return badly("没有「%s」这种改法", c.Do)
}

func days(c Change) int {
	if c.Days == nil {
		return 7
	}
	return *c.Days
}
func rank(p string) string {
	if p == "" {
		return ""
	}
	if l := level(p); l != "" {
		return "优先级改为" + domain.Priorities[l]
	}
	return "去掉优先级"
}

// Trial 是照着做一遍的结果。做不成时只有 Why。
type Trial struct {
	Bench *domain.Bench
	Tell  string
	// Says 是给用户看的清单，一行一处
	Says []string
	Seen Seen
	Why  string
	// IDs 是外面的 AI 自己起的编号，各自对着哪个真的
	IDs map[string]string
}

// OK 说做得成。
func (t Trial) OK() bool { return t.Why == "" }

func no(why string) Trial { return Trial{Why: why} }

const gone = "说话的这个空间已经没有了，请用户到现在的空间里接着说"

// Try 先在副本上照着做一遍：做得成，返回改好的副本；做不成，说明原因。原来的数据不动。
// seen 是 AI 答这句话时看到的，不给就当它看到的是现在的。
func Try(wb *domain.Bench, spaceID, entryID string, changes []Change, now time.Time, seen *Seen) Trial {
	eyes := Seen{}
	was := wb.Entry(entryID)
	if seen != nil {
		eyes = *seen
	} else if was != nil {
		eyes = SeenOf(wb, spaceID, was.About)
	} else {
		eyes = SeenOf(wb, spaceID, "")
	}
	if slices.ContainsFunc(changes, func(c Change) bool { return c.Do == "undo" }) {
		if len(changes) > 1 {
			return no("undo 只能单独用")
		}
		return undoFor(wb, spaceID, entryID, now, eyes)
	}
	if wb.Spaces.Get(spaceID) == nil {
		return no(gone)
	}
	stamp := domain.Stamp(now)
	cur, again := wb, false
	var ops []domain.Op
	var says []string
	for _, one := range changes {
		for _, c := range whole(one) {
			if cur.Spaces.Get(spaceID) == nil {
				return no(gone)
			}
			if c.Do == "rearrange" {
				if len(cur.Turn(spaceID, domain.ToDay(now))) < 2 {
					return no("能动手的不到两件，没有先后可排")
				}
				if !again {
					says = append(says, "重新排今天的先后")
				}
				again = true
				continue
			}
			op, line, err := read(cur, spaceID, tidy(c), eyes, now)
			if err != nil {
				return no(err.Error())
			}
			r := domain.ApplyFor(cur, entryID, []domain.Op{op}, stamp, "")
			if r.Refused {
				return no(line + "：" + r.Tell)
			}
			ops = append(ops, op)
			says = append(says, lineOf(op, line, r.Tell))
			eyes = eyes.learn(spaceID, cur, r.Bench)
			cur = r.Bench
		}
	}
	var restart []string
	if again {
		restart = []string{spaceID}
	}
	t := seal(wb, entryID, ops, says, restart, now)
	t.Seen = eyes
	return t
}

// lineOf 是清单里的一行。做成的和想的不完全一样，照实带上
func lineOf(op domain.Op, line, tell string) string {
	switch m := rest.FindStringSubmatch(tell); {
	case op.Do == "lead":
		return tell
	case op.Do == "remove-space":
		return strings.TrimPrefix(tell, "已")
	case m != nil:
		return line + "，" + m[1]
	}
	return line
}

// seal 把试成了的几处合成一步。again 是要重新排今天的那几个空间
func seal(wb *domain.Bench, entryID string, ops []domain.Op, says, again []string, now time.Time) Trial {
	stamp, was := domain.Stamp(now), wb.Entry(entryID)
	// 是 AI 替你改的，就写清楚改了什么，一行一处
	tell := strings.Join(says, "\n")
	var all domain.Result
	if len(ops) > 0 {
		if all = domain.ApplyFor(wb, entryID, ops, stamp, tell); all.Refused {
			return no(all.Tell)
		}
	} else {
		before := ""
		if was != nil && !was.Undone {
			before = was.Tell
		}
		all = domain.Result{Bench: domain.TellOn(wb, entryID, join("\n", before, tell)), Tell: tell}
	}
	// 新建空间会跟着过去看；对话里建的，人还留在说话的地方
	next := *all.Bench
	if next.Spaces.Get(wb.Active) != nil {
		next.Active = wb.Active
	}
	out := &next
	for _, id := range again {
		out = askAgain(out, id, now)
	}
	return Trial{Bench: out, Tell: all.Tell, Says: says}
}

// whole：新建项目时一起说的目标、说明、网址：先建，再写上去
func whole(c Change) []Change {
	more := c.Goal != "" || c.Stop != "" || c.Priority != "" || c.Memo != ""
	if c.Do != "add_project" || !more && c.URL == "" {
		return []Change{c}
	}
	out := []Change{{Do: "add_project", Name: c.Name, Kind: c.Kind, Area: c.Area, State: c.State}}
	if more {
		out = append(out, Change{Do: "edit_project", ID: c.Name, Goal: c.Goal, Stop: c.Stop, Priority: c.Priority, Memo: c.Memo})
	}
	if c.URL != "" {
		out = append(out, Change{Do: "add_link", ID: c.Name, URL: c.URL})
	}
	return out
}

// askAgain 让首页再排一次：安排留着先用，排好才换
func askAgain(wb *domain.Bench, spaceID string, now time.Time) *domain.Bench {
	plan := domain.Plan{Picks: []domain.Pick{}}
	if p := wb.PlanOf(spaceID, domain.ToDay(now)); p != nil {
		plan = *p
	} else if p := wb.Plans[spaceID]; p != nil {
		plan.Folded = p.Folded
	}
	plan.Again = domain.Stamp(now)
	return wb.WithPlan(spaceID, &plan)
}

// undoFor 替用户撤销上一步。别的空间里改的不碰，也不说出来
func undoFor(wb *domain.Bench, spaceID, entryID string, now time.Time, seen Seen) Trial {
	if len(wb.Changes) == 0 {
		return no("没有可以撤销的改动")
	}
	last := wb.Changes[len(wb.Changes)-1]
	if slices.Contains(last.Entries, entryID) {
		return no("上一步就是这句话改的，请用户点“撤销”")
	}
	here := slices.ContainsFunc(wb.Entries, func(e *domain.Entry) bool {
		return slices.Contains(last.Entries, e.ID) && e.SpaceID == spaceID && e.By == ""
	})
	// 外面的 AI 一次能改几个空间，记的进展又不在 Before 里，要一条条看
	far := slices.ContainsFunc(wb.Entries, func(e *domain.Entry) bool {
		return e.By != "" && slices.Contains(last.Entries, e.ID) && spaceOf(wb, e) != spaceID
	})
	if far || !here && slices.ContainsFunc(last.Before, func(b domain.Before) bool { id := b.SpaceIn(wb); return id != "" && id != spaceID }) {
		return no("上一步改的是别的空间，请用户到那边撤销，或者按 ⌘Z")
	}
	r := domain.Apply(wb, domain.Op{Do: "undo"}, domain.Stamp(now))
	if r.Refused {
		return no(r.Tell)
	}
	line := strings.TrimPrefix(r.Tell, "已")
	return Trial{Bench: domain.TellOn(r.Bench, entryID, line), Tell: r.Tell, Says: []string{line}, Seen: seen}
}

// spaceOf 是这条在哪个空间：记在谁名下就跟着谁
func spaceOf(wb *domain.Bench, e *domain.Entry) string {
	if p := wb.Projects.Get(e.On); p != nil {
		return p.SpaceID
	}
	if t := wb.Tasks.Get(e.On); t != nil {
		return t.SpaceID
	}
	return e.SpaceID
}

// parse 读一次调用的参数。
func parse(name string, args json.RawMessage) ([]Change, error) {
	var out []Change
	if name == "change" {
		var c Change
		if err := json.Unmarshal(args, &c); err != nil {
			return nil, unreadable(err)
		}
		out = []Change{c}
	} else {
		var x struct {
			Changes []Change `json:"changes"`
		}
		if err := json.Unmarshal(args, &x); err != nil {
			return nil, unreadable(err)
		}
		if len(x.Changes) < 1 || len(x.Changes) > 20 {
			return nil, errors.New("changes 要有 1 到 20 处")
		}
		out = x.Changes
	}
	for _, c := range out {
		if err := c.check(); err != nil {
			return nil, err
		}
	}
	return out, nil
}
func unreadable(err error) error {
	if t, ok := errors.AsType[*json.UnmarshalTypeError](err); ok {
		return fmt.Errorf("参数 %s 的类型不对", t.Field)
	}
	return errors.New("参数不是 JSON")
}
