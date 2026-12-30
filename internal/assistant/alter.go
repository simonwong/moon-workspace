package assistant

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"moon-workspace/internal/domain"
)

// 照 docs/api.md 的 change：外面的 AI 说改成什么样，这里换成一处一处的改动，
// 和应用里的 AI 走同一套说法、同一套规则。

// alterMost 是一次最多改几处。
const alterMost = 50

// verbs 是能用的操作：哪几栏必填，哪几栏可以写。alterSchema 里的名单和它一样，有测试比着。
var verbs = map[string]struct{ must, may string }{
	"add_space":         {"name", "id background position"},
	"update_space":      {"id", "name background position"},
	"delete_space":      {"id", "move_to"},
	"add_area":          {"name", "id space_id"},
	"update_area":       {"id name", ""},
	"delete_area":       {"id", ""},
	"add_project":       {"name kind", "id state space_id area_id goal stop_when priority memo links"},
	"update_project":    {"id", "name kind state space_id area_id goal stop_when priority memo links"},
	"delete_project":    {"id", ""},
	"add_task":          {"title", "id state project_id space_id done_when due then priority first_from owner wait_for wait_until"},
	"update_task":       {"id", "title state project_id space_id done_when due then priority first_from owner wait_for wait_until"},
	"delete_task":       {"id", ""},
	"add_memory":        {"text", "id space_id"},
	"update_memory":     {"id text", ""},
	"delete_memory":     {"id", ""},
	"add_note":          {"about_id text", ""},
	"update_state_note": {"id text", ""},
	"arrange_today":     {"", "space_id"},
}

var (
	// clearing 是写 null 就清空的几栏
	clearing = strings.Fields("project_id area_id done_when due then priority first_from goal stop_when memo links background")
	// longestOf 是各栏最多几个字，没写的由后面的规则管
	longestOf = map[string]int{"title": 200, "done_when": 200, "then": 200, "goal": 200, "stop_when": 200, "wait_for": 200, "memo": domain.MaxMemo, "background": domain.MaxBackground}
	oneOf     = map[string][]string{"priority": {"urgent", "high", "medium", "low"}, "owner": {"me", "ai"}, "kind": {"app", "site", "tool", "ongoing", "other"}}
)

const alterSchema = `{
  "type": "object",
  "additionalProperties": false,
  "required": ["changes"],
  "properties": {
    "changes": {
      "type": "array", "minItems": 1, "maxItems": 50,
      "description": "要改的，照先后做，马上生效。要么全做，要么全不做",
      "items": {
        "type": "object",
        "additionalProperties": false,
        "required": ["op"],
        "properties": {
          "op": {"type": "string", "enum": ["add_space", "update_space", "delete_space", "add_area", "update_area", "delete_area", "add_project", "update_project", "delete_project", "add_task", "update_task", "delete_task", "add_memory", "update_memory", "delete_memory", "add_note", "update_state_note", "arrange_today"], "description": "做什么。area 是领域，项目的分组；memory 是用户要长期记住的一句话；add_note 给项目或任务记一句进展；update_state_note 改写某类项目的某个状态是什么意思；arrange_today 重新排今天的先后。delete 不留记录，只是不做了用 state: dropped"},
          "id": {"type": "string", "description": "改哪个，list 给的编号。新建时可以自己起一个，如 new1，同一批里后面用它来指。update_state_note 写成 app.build 这样，用户改写过的先 get"},
          "title": {"type": "string", "description": "task 必填：一件能做完的事，动词开头，最多 200 字"},
          "name": {"type": "string", "description": "space、area 最多 12 字，project 最多 24 字"},
          "kind": {"type": "string", "enum": ["app", "site", "tool", "ongoing", "other"], "description": "project 必填：应用、网站、自用工具、一直做下去的、其他"},
          "state": {"type": "string", "enum": ["open", "candidate", "waiting", "done", "dropped", "build", "iterate", "care", "paused", "completed"], "description": "任务：open 在做，等到了、重新开始也写它；candidate 候选；waiting 在等别人，要写 wait_for；done 做完；dropped 放弃。新建任务时不写，由应用决定现在做还是先放候选。项目：build 开发，iterate 迭代，care 维护，paused 暂停，completed 完结，dropped 终止；结束时没做完的任务会一起放弃"},
          "space_id": {"type": "string", "description": "在哪个空间，不写就是用户正看着的。项目换空间会带走全部任务；有项目的任务跟着项目走"},
          "project_id": {"type": ["string", "null"], "description": "task：属于哪个项目，null 是独立任务"},
          "area_id": {"type": ["string", "null"], "description": "project：归入哪个领域，要在同一个空间"},
          "done_when": {"type": ["string", "null"], "description": "task：做到什么样算完成"},
          "due": {"type": ["object", "null"], "additionalProperties": false, "required": ["text", "from", "to"], "properties": {"text": {"type": "string", "description": "用户的原话，如 周五前"}, "from": {"type": "string", "description": "2026-01-02"}, "to": {"type": "string", "description": "2026-01-02"}}, "description": "task：日期，用户说了才写"},
          "then": {"type": ["string", "null"], "description": "task：做完以后接着做哪件，做完时自动变成任务"},
          "priority": {"type": ["string", "null"], "enum": ["urgent", "high", "medium", "low", null], "description": "task、project：优先级。任务没定的跟着项目"},
          "first_from": {"type": ["string", "null"], "description": "task：从哪天起先做这件，今天就写今天，如 2026-01-02。null 是不再先做"},
          "owner": {"type": "string", "enum": ["me", "ai"], "description": "task：谁来做，只做记录"},
          "wait_for": {"type": "string", "description": "task：在等谁、等什么"},
          "wait_until": {"type": "string", "description": "task：哪天回来问等到了没有，不写是 7 天后"},
          "goal": {"type": ["string", "null"], "description": "project：目标"},
          "stop_when": {"type": ["string", "null"], "description": "project：出现什么情况就停"},
          "memo": {"type": ["string", "null"], "description": "project：说明，整段换掉，最多 5000 字。已经写了的，先 get 看全文，把该留的原样写进来"},
          "links": {"type": ["array", "null"], "maxItems": 12, "items": {"type": "object", "additionalProperties": false, "required": ["url"], "properties": {"url": {"type": "string"}, "name": {"type": "string"}}}, "description": "project：全部链接，整个换掉。已经有的先 get，要留的也写上，只写网址名字不会丢"},
          "background": {"type": ["string", "null"], "description": "space：背景，整段换掉，最多 1000 字。已经写了的先 get"},
          "position": {"type": "integer", "minimum": 1, "description": "space：排第几"},
          "move_to": {"type": "string", "description": "delete_space：里面的东西搬到哪个空间，等于合并。不写就一起删掉"},
          "text": {"type": ["string", "null"], "description": "memory、note、state_note 的内容，最多 200 字。state_note 写 null 换回原来的说明"},
          "about_id": {"type": "string", "description": "add_note 必填：记在哪个项目或任务上"}
        }
      }
    }
  }
}`

// Glimpse 是外面的 AI 用 get 看到的全文。整段换掉以前拿它比：没看过的、你中途改过的，不能盖掉。
type Glimpse struct {
	Text  string        `json:"text,omitempty"`
	Links []domain.Link `json:"links,omitempty"`
}

// glimpseOf 是现在的全文：项目的说明和链接，空间的背景，用户改写过的状态说明。别的没有长文
func glimpseOf(wb *domain.Bench, id string) (Glimpse, bool) {
	if p := wb.Projects.Get(id); p != nil {
		return Glimpse{p.Memo, p.Links}, true
	}
	if s := wb.Spaces.Get(id); s != nil {
		return Glimpse{Text: s.Background}, true
	}
	if note := wb.Notes[id]; note != "" {
		return Glimpse{Text: note}, true
	}
	return Glimpse{}, false
}

// batch 照着一批改动往下做。先都在 cur 上试，原来的不动
type batch struct {
	cur   *domain.Bench
	entry string
	now   time.Time
	seen  map[string]Glimpse
	// here 是没说在哪个空间时用的，linked 是接了 Gemini
	here   string
	linked bool
	// ids 是这一批里新建的：自己起的编号对着真的
	ids   map[string]string
	ops   []domain.Op
	says  []string
	again []string
	// home 是头一处改在哪个空间，就记在那里的对话里
	home string
}

// Alter 照外面的 AI 说的试一遍，home 是该记在哪个空间的对话里。做不成时原因说给它听。
func Alter(wb *domain.Bench, entryID, args string, seen map[string]Glimpse, linked bool, now time.Time) (t Trial, home string) {
	var q struct {
		Changes []map[string]json.RawMessage `json:"changes"`
	}
	if err := strict(args, &q); err != nil {
		return no(err.Error()), ""
	}
	if len(q.Changes) < 1 || len(q.Changes) > alterMost {
		return no(fmt.Sprintf("changes 要有 1 到 %d 处", alterMost)), ""
	}
	b := &batch{cur: wb, entry: entryID, now: now, seen: seen, here: wb.Active, linked: linked, ids: map[string]string{}}
	for i, raw := range q.Changes {
		if err := b.one(raw); err != nil {
			return no(fmt.Sprintf("第 %d 处%s：%v。全部都没有改", i+1, op(raw), err)), ""
		}
	}
	if len(b.says) == 0 {
		return no("没有要改的，已经是这样了"), ""
	}
	t = seal(wb, entryID, b.ops, b.says, b.again, now)
	t.IDs = b.ids
	return t, cmp.Or(b.home, b.here)
}

// op 是报错时说的是哪种操作
func op(raw map[string]json.RawMessage) string {
	var s string
	if json.Unmarshal(raw["op"], &s) != nil || s == "" {
		return ""
	}
	return "（" + slice(s, 30) + "）"
}

// ———— 读一处 ————

// fields 是一处改动写了哪几栏。没写的不动，写了 null 的是空的
type fields struct {
	op   string
	text map[string]string
	due  *domain.When
	// links 是写了的链接，pos 是排第几
	links []domain.Link
	pos   int
	has   map[string]bool
}

func (b *batch) read(raw map[string]json.RawMessage) (*fields, error) {
	f := &fields{text: map[string]string{}, has: map[string]bool{}}
	if json.Unmarshal(raw["op"], &f.op) != nil || f.op == "" {
		return nil, errors.New("缺少 op")
	}
	v, known := verbs[f.op]
	if !known {
		return nil, fmt.Errorf("没有这个操作，有的是：%s", strings.Join(slices.Sorted(maps.Keys(verbs)), "、"))
	}
	must := strings.Fields(v.must)
	can := append(slices.Clone(must), strings.Fields(v.may)...)
	for _, k := range slices.Sorted(maps.Keys(raw)) {
		if k == "op" {
			continue
		}
		if !slices.Contains(can, k) {
			return nil, fmt.Errorf("不能写 %s，能写的是：%s", k, strings.Join(can, "、"))
		}
		if err := f.take(k, raw[k]); err != nil {
			return nil, err
		}
	}
	for _, k := range must {
		if !f.has[k] || f.text[k] == "" && !(k == "text" && f.op == "update_state_note") {
			return nil, fmt.Errorf("缺少 %s", k)
		}
	}
	return f, nil
}

// take 读一栏
func (f *fields) take(k string, v json.RawMessage) error {
	f.has[k] = true
	odd := fmt.Errorf("%s 的类型不对", k)
	if string(v) == "null" {
		if slices.Contains(clearing, k) || k == "text" && f.op == "update_state_note" {
			return nil
		}
		return fmt.Errorf("%s 不能是 null", k)
	}
	switch k {
	case "due":
		if strict(string(v), &f.due) != nil {
			return odd
		}
		if f.due.Text == "" {
			return errors.New("due 的 text、from、to 都要写")
		}
		for _, d := range []string{f.due.From, f.due.To} {
			if err := aDate("due 的 from 和 to", d); err != nil {
				return err
			}
		}
		if f.due.From > f.due.To {
			return errors.New("due 的 from 不能比 to 晚")
		}
		return nil
	case "links":
		var all []struct{ URL, Name string }
		if json.Unmarshal(v, &all) != nil {
			return odd
		}
		for _, l := range all {
			url := domain.WebURL(l.URL)
			if url == "" {
				return fmt.Errorf("「%s」不是网址", l.URL)
			}
			f.links = append(f.links, domain.Link{URL: url, Name: domain.Trim(l.Name)})
		}
		return nil
	case "position":
		if json.Unmarshal(v, &f.pos) != nil || f.pos < 1 {
			return errors.New("position 要是从 1 起的整数")
		}
		f.text[k] = strconv.Itoa(f.pos)
		return nil
	}
	var s string
	if json.Unmarshal(v, &s) != nil {
		return odd
	}
	s = domain.Trim(s)
	f.text[k] = s
	if s == "" {
		if slices.Contains(clearing, k) || k == "text" && f.op == "update_state_note" {
			return nil
		}
		return fmt.Errorf("%s 不能是空的", k)
	}
	if n := longestOf[k]; n > 0 && domain.Len(s) > n {
		return fmt.Errorf("%s 最多 %d 字", k, n)
	}
	if all := oneOf[k]; all != nil && !slices.Contains(all, s) {
		return fmt.Errorf("%s 只能是 %s", k, strings.Join(all, "、"))
	}
	if k == "first_from" || k == "wait_until" {
		return aDate(k, s)
	}
	return nil
}
func aDate(what, s string) error {
	if _, err := time.Parse(time.DateOnly, s); err != nil {
		return fmt.Errorf("%s 要写成 2026-01-02 这样的日期", what)
	}
	return nil
}

// ———— 做一处 ————

// put 做一个操作，line 是清单里怎么说。空的就不列
func (b *batch) put(space string, op domain.Op, line string) error {
	r := domain.ApplyFor(b.cur, b.entry, []domain.Op{op}, domain.Stamp(b.now), "")
	if r.Refused {
		return errors.New(r.Tell)
	}
	b.cur, b.ops, b.home = r.Bench, append(b.ops, op), cmp.Or(b.home, space)
	if line != "" {
		b.says = append(b.says, lineOf(op, line, r.Tell))
	}
	return nil
}

// do 照应用里的 AI 的说法做
func (b *batch) do(space string, c Change) error {
	if err := c.check(); err != nil {
		return err
	}
	// 该不该整段换掉，在 fresh 里已经比过
	eyes := Seen{backgroundOf(b.cur, space), map[string]string{}}
	if p := b.cur.Projects.Get(c.ID); p != nil {
		eyes.Memos[p.ID] = p.Memo
	}
	op, line, err := read(b.cur, space, tidy(c), eyes, b.now)
	if err != nil {
		return err
	}
	return b.put(space, op, line)
}

// real 是真的编号：这一批里自己起的，换成新建出来的
func (b *batch) real(id string) string { return cmp.Or(b.ids[id], id) }

// find 照编号找一行
func find[T any](b *batch, t *domain.Table[T], id, what string) (*T, error) {
	if x := t.Get(b.real(id)); x != nil {
		return x, nil
	}
	return nil, fmt.Errorf("没有编号是 %s 的%s", id, what)
}

// name 记住新建的那个：自己起的编号以后指它
func (b *batch) name(f *fields, id string) error {
	mine := f.text["id"]
	if mine == "" {
		return nil
	}
	if _, taken := glimpseOf(b.cur, mine); taken || b.ids[mine] != "" || b.cur.Tasks.Get(mine) != nil || b.cur.Areas.Get(mine) != nil || b.cur.Memories.Get(mine) != nil {
		return fmt.Errorf("已经有 %s 这个编号了，换一个", mine)
	}
	b.ids[mine] = id
	return nil
}

// space 是写了的空间，没写就是用户正看着的
func (b *batch) space(f *fields) (string, error) {
	if !f.has["space_id"] {
		if b.cur.Spaces.Get(b.here) == nil {
			return "", errors.New("用户正看着的空间刚删掉了，要写 space_id")
		}
		return b.here, nil
	}
	s, err := find(b, b.cur.Spaces, f.text["space_id"], "空间")
	if err != nil {
		return "", err
	}
	return s.ID, nil
}

// newest 是 now 里比 was 多出来的头一行
func newest[T any](was, now *domain.Table[T], id func(*T) string) string {
	for _, x := range now.All() {
		if was.Get(id(x)) == nil {
			return id(x)
		}
	}
	return ""
}

func (b *batch) one(raw map[string]json.RawMessage) error {
	f, err := b.read(raw)
	if err != nil {
		return err
	}
	switch f.op {
	case "add_task":
		return b.addTask(f)
	case "update_task":
		return b.updateTask(f)
	case "add_project":
		return b.addProject(f)
	case "update_project":
		return b.updateProject(f)
	case "add_space", "update_space", "delete_space":
		return b.onSpace(f)
	case "add_area", "update_area", "delete_area":
		return b.onArea(f)
	case "add_memory", "update_memory", "delete_memory":
		return b.onMemory(f)
	case "delete_task":
		t, err := find(b, b.cur.Tasks, f.text["id"], "任务")
		if err != nil {
			return err
		}
		return b.do(t.SpaceID, Change{Do: "delete", ID: t.ID})
	case "delete_project":
		p, err := find(b, b.cur.Projects, f.text["id"], "项目")
		if err != nil {
			return err
		}
		return b.do(p.SpaceID, Change{Do: "delete", ID: p.ID})
	case "add_note":
		return b.addNote(f)
	case "update_state_note":
		kind, state, _ := strings.Cut(f.text["id"], ".")
		if domain.States[domain.Kind(kind)] == nil {
			return errors.New("id 要写成 app.build 这样：类型.状态")
		}
		old := b.cur.Notes[f.text["id"]]
		if err := b.fresh(f, f.text["id"], "text", old != "", func(g Glimpse) bool { return g.Text == old }); err != nil {
			return err
		}
		return b.do(b.here, Change{Do: "note_state", Kind: domain.Kind(kind), State: state, Text: f.text["text"]})
	}
	return b.arrange(f)
}

func (b *batch) arrange(f *fields) error {
	id, err := b.space(f)
	switch {
	case err != nil:
		return err
	case !b.linked:
		return errors.New("应用里没接 Gemini，排不了")
	case len(b.cur.Turn(id, domain.ToDay(b.now))) < 2:
		return errors.New("能动手的不到两件，没有先后可排")
	case !slices.Contains(b.again, id):
		b.again, b.home = append(b.again, id), cmp.Or(b.home, id)
		b.says = append(b.says, "重新排「"+b.cur.Spaces.Get(id).Name+"」今天的先后")
	}
	return nil
}

func (b *batch) addNote(f *fields) error {
	id, text := b.real(f.text["about_id"]), f.text["text"]
	name := b.cur.Name(id)
	if name == "" {
		return fmt.Errorf("没有编号是 %s 的项目或任务", id)
	}
	if domain.Len(text) > 200 {
		return errors.New("text 最多 200 字")
	}
	space := ""
	if p := b.cur.Projects.Get(id); p != nil {
		space = p.SpaceID
	} else {
		space = b.cur.Tasks.Get(id).SpaceID
	}
	return b.put(space, domain.Op{Do: "note", On: id, Text: text}, "给「"+name+"」记一句「"+flat(text)+"」")
}

// ———— 任务 ————

// outerLevel 是优先级在应用里的 AI 那边怎么写
func outerLevel(f *fields) string {
	switch p := f.text["priority"]; {
	case !f.has["priority"]:
		return ""
	case p == "":
		return "none"
	case p == "medium":
		return "normal"
	default:
		return p
	}
}

var taskTo = []string{"open", "candidate", "waiting", "done", "dropped"}

func taskState(f *fields) (string, error) {
	want := f.text["state"]
	if want != "" && !slices.Contains(taskTo, want) {
		return "", fmt.Errorf("任务的 state 只能写 %s", strings.Join(taskTo, "、"))
	}
	return want, nil
}

// wait 是在等什么、几天后回来问
func (b *batch) wait(f *fields, was string) (on string, days int, err error) {
	if on, days = cmp.Or(f.text["wait_for"], was), 7; on == "" {
		return "", 0, errors.New("state 是 waiting 时要写 wait_for")
	}
	if day := f.text["wait_until"]; day != "" {
		if days = domain.DaysBetween(domain.ToDay(b.now), day); days < 1 || days > 365 {
			return "", 0, errors.New("wait_until 要在明天到一年之内")
		}
	}
	return on, days, nil
}

// leads 看 first_from 和 state 能不能一起写
func (f *fields) leads(want string) error {
	if f.text["first_from"] != "" && slices.Contains([]string{"candidate", "done", "dropped"}, want) {
		return errors.New("写了 first_from 就是要做它，state 不能是 " + want)
	}
	return nil
}

func (b *batch) addTask(f *fields) error {
	want, err := taskState(f)
	if err != nil {
		return err
	}
	space, err := b.space(f)
	if err != nil {
		return err
	}
	if err := f.leads(want); err != nil {
		return err
	}
	day := f.text["first_from"]
	c := Change{Do: "add_task", Say: f.text["title"], Done: f.text["done_when"], Then: f.text["then"], Owner: f.text["owner"], When: f.due, Priority: outerLevel(f)}
	if id := f.text["project_id"]; id != "" {
		p, err := find(b, b.cur.Projects, id, "项目")
		if err != nil {
			return err
		}
		if f.has["space_id"] && space != p.SpaceID {
			return errors.New("这个项目不在 space_id 那个空间。有项目的任务跟着项目走，不用写 space_id")
		}
		c.Project, space = p.ID, p.SpaceID
	}
	switch want {
	case "waiting":
		on, days, err := b.wait(f, "")
		if err != nil {
			return err
		}
		// 先做它会让它变成在做，所以那时放到最后再等
		if day == "" {
			c.On, c.Days = on, &days
		}
	case "open":
		c.Later = new(false)
	case "candidate", "done", "dropped":
		c.Later = new(true)
	}
	if want != "waiting" && (f.has["wait_for"] || f.has["wait_until"]) {
		return errors.New("写了 wait_for 或 wait_until，state 就要写 waiting")
	}
	was := b.cur
	if err := b.do(space, c); err != nil {
		return err
	}
	id := newest(was.Tasks, b.cur.Tasks, func(t *domain.Task) string { return t.ID })
	if err := b.name(f, id); err != nil {
		return err
	}
	if day != "" {
		if err := b.do(space, Change{Do: "lead", ID: id, From: day}); err != nil {
			return err
		}
	}
	switch want {
	case "waiting":
		if day != "" {
			return b.settle(id, "", want, f)
		}
	case "done":
		return b.do(space, Change{Do: "finish", ID: id})
	case "dropped":
		return b.do(space, Change{Do: "drop_task", ID: id})
	}
	return nil
}

func (b *batch) updateTask(f *fields) error {
	want, err := taskState(f)
	if err != nil {
		return err
	}
	if err := f.leads(want); err != nil {
		return err
	}
	was, err := find(b, b.cur.Tasks, f.text["id"], "任务")
	if err != nil {
		return err
	}
	id := was.ID
	// 结束了的先恢复，才能改别的
	if !domain.IsLive(was) && slices.Contains(taskTo[:3], want) {
		if err := b.do(was.SpaceID, Change{Do: "reopen", ID: id, Later: new(want != "open")}); err != nil {
			return err
		}
	}
	if err := b.place(id, f); err != nil {
		return err
	}
	c := Change{Do: "edit_task", ID: id, Say: f.text["title"], Done: f.text["done_when"], Then: f.text["then"], Owner: f.text["owner"], When: f.due, Undated: f.has["due"] && f.due == nil, Priority: outerLevel(f)}
	c.Clear = f.cleared("done_when", "done", "then", "then", "first_from", "first")
	if c.Say+c.Done+c.Then+c.Owner+c.Priority != "" || c.When != nil || c.Undated || len(c.Clear) > 0 {
		if err := b.do(b.cur.Tasks.Get(id).SpaceID, c); err != nil {
			return err
		}
	}
	if day := f.text["first_from"]; day != "" {
		if err := b.do(b.cur.Tasks.Get(id).SpaceID, Change{Do: "lead", ID: id, From: day}); err != nil {
			return err
		}
	}
	return b.settle(id, was.State, want, f)
}

// cleared 是写了 null 的几栏。两个两个写：这里叫什么，应用里的 AI 那边叫什么
func (f *fields) cleared(pairs ...string) (out []string) {
	for i := 0; i < len(pairs); i += 2 {
		if f.has[pairs[i]] && f.text[pairs[i]] == "" {
			out = append(out, pairs[i+1])
		}
	}
	return out
}

// place 把任务放进项目、拿出来，或者换空间
func (b *batch) place(id string, f *fields) error {
	if !f.has["project_id"] && !f.has["space_id"] {
		return nil
	}
	t := b.cur.Tasks.Get(id)
	project, space := t.ProjectID, t.SpaceID
	if f.has["project_id"] {
		project = b.real(f.text["project_id"])
	}
	if f.has["space_id"] {
		var err error
		if space, err = b.space(f); err != nil {
			return err
		}
	}
	if project != "" {
		p, err := find(b, b.cur.Projects, project, "项目")
		if err != nil {
			return err
		}
		if f.has["space_id"] && space != p.SpaceID {
			return errors.New("有项目的任务跟着项目走。要单独换空间，把 project_id 写成 null")
		}
		space = p.SpaceID
	}
	if space != t.SpaceID {
		if t.ProjectID != "" {
			if err := b.do(t.SpaceID, Change{Do: "assign", ID: id}); err != nil {
				return err
			}
		}
		if err := b.do(t.SpaceID, Change{Do: "move_space", ID: id, Space: space}); err != nil {
			return err
		}
	}
	if b.cur.Tasks.Get(id).ProjectID != project {
		return b.do(space, Change{Do: "assign", ID: id, Project: project})
	}
	return nil
}

// settle 换到想要的状态。was 是动手以前的，写的和它一样就是“还在做”
func (b *batch) settle(id string, was domain.TaskState, want string, f *fields) error {
	t, until := b.cur.Tasks.Get(id), ""
	do := func(what string) error { return b.do(t.SpaceID, Change{Do: what, ID: id}) }
	if want == "" && (f.has["wait_for"] || f.has["wait_until"]) {
		if t.State != domain.Waiting {
			return errors.New("它现在不在等，要连 state: waiting 一起写")
		}
		// 只换了在等谁，哪天回来问不动。那天已经到了的，重新算
		want, until = "waiting", t.Wait.Until
	} else if want != "" && want != "waiting" && (f.has["wait_for"] || f.has["wait_until"]) {
		return errors.New("写了 wait_for 或 wait_until，state 就要写 waiting")
	}
	switch want {
	case "open":
		switch t.State {
		case domain.Waiting:
			return do("arrived")
		case domain.Candidate, domain.Proposed:
			return do("start")
		case was:
			return do("keep")
		}
	case "candidate":
		if t.State != domain.Candidate {
			return do("defer")
		}
	case "waiting":
		on := ""
		if t.Wait != nil {
			on = t.Wait.On
		}
		on, days, err := b.wait(f, on)
		if err != nil {
			return err
		}
		if left := domain.DaysBetween(domain.ToDay(b.now), until); until != "" && !f.has["wait_until"] && left > 0 {
			days = left
		}
		return b.do(t.SpaceID, Change{Do: "wait", ID: id, On: on, Days: &days})
	case "done":
		return do("finish")
	case "dropped":
		if t.State == domain.Proposed {
			return do("decline")
		}
		return do("drop_task")
	}
	return nil
}

// ———— 项目 ————

func (b *batch) addProject(f *fields) error {
	space, err := b.space(f)
	if err != nil {
		return err
	}
	kind := domain.Kind(f.text["kind"])
	c := Change{Do: "add_project", Name: f.text["name"], Kind: kind}
	if domain.Len(c.Name) > 24 {
		return errors.New("name 最多 24 字")
	}
	state := f.text["state"]
	if state != "" {
		s, err := projectState(state)
		if err != nil {
			return err
		}
		// 暂停和结束的先建起来，再换过去
		if s != domain.Paused && !domain.IsEnd(s) {
			c.State, state = string(s), ""
		}
	}
	was := b.cur
	if err := b.do(space, c); err != nil {
		return err
	}
	id := newest(was.Projects, b.cur.Projects, func(p *domain.Project) string { return p.ID })
	if err := b.name(f, id); err != nil {
		return err
	}
	return b.fill(id, "", "", state, f)
}

func projectState(s string) (domain.State, error) {
	if !slices.Contains(projectStates, s) {
		return "", fmt.Errorf("项目的 state 只能写 %s", strings.Join(projectStates, "、"))
	}
	return domain.State(s), nil
}

func (b *batch) updateProject(f *fields) error {
	p, err := find(b, b.cur.Projects, f.text["id"], "项目")
	if err != nil {
		return err
	}
	if domain.Len(f.text["name"]) > 24 {
		return errors.New("name 最多 24 字")
	}
	if s := f.text["state"]; s != "" {
		if _, err := projectState(s); err != nil {
			return err
		}
	}
	if err := b.fresh(f, p.ID, "memo", p.Memo != "", func(g Glimpse) bool { return g.Text == p.Memo }); err != nil {
		return err
	}
	if err := b.fresh(f, p.ID, "links", len(p.Links) > 0, func(g Glimpse) bool { return slices.Equal(g.Links, p.Links) }); err != nil {
		return err
	}
	if f.has["space_id"] {
		space, err := b.space(f)
		if err != nil {
			return err
		}
		if space != p.SpaceID {
			if err := b.do(p.SpaceID, Change{Do: "move_space", ID: p.ID, Space: space}); err != nil {
				return err
			}
		}
	}
	return b.fill(p.ID, f.text["name"], domain.Kind(f.text["kind"]), f.text["state"], f)
}

// fresh：整段换掉以前，得看过现在的全文。这一批里新建的不用
func (b *batch) fresh(f *fields, id, field string, written bool, same func(Glimpse) bool) error {
	if !f.has[field] || !written || slices.Contains(slices.Collect(maps.Values(b.ids)), id) {
		return nil
	}
	if g, seen := b.seen[id]; seen && same(g) {
		return nil
	}
	return fmt.Errorf("%s 已经写了内容，你没看过全文，或者看过以后又改了。先用 get 看 %s，把该留的一起写进来", field, id)
}

// fill 写上名字、目标、说明这些，最后换状态
func (b *batch) fill(id, name string, kind domain.Kind, state string, f *fields) error {
	p := b.cur.Projects.Get(id)
	c := Change{Do: "edit_project", ID: id, Name: name, Kind: kind, Goal: f.text["goal"], Stop: f.text["stop_when"], Memo: f.text["memo"], Priority: outerLevel(f)}
	if a := f.text["area_id"]; a != "" {
		area, err := find(b, b.cur.Areas, a, "领域")
		if err != nil {
			return err
		}
		if area.SpaceID != p.SpaceID {
			return errors.New("这个领域和项目不在同一个空间")
		}
		c.Area = area.ID
	}
	c.Clear = f.cleared("goal", "goal", "stop_when", "stop", "memo", "memo", "area_id", "area")
	if c.Name+string(c.Kind)+c.Goal+c.Stop+c.Memo+c.Priority+c.Area != "" || len(c.Clear) > 0 {
		if err := b.do(p.SpaceID, c); err != nil {
			return err
		}
	}
	if f.has["links"] {
		if err := b.link(id, f.links); err != nil {
			return err
		}
	}
	if state != "" {
		return b.do(p.SpaceID, Change{Do: "set_state", ID: id, State: state})
	}
	return nil
}

// link 把链接换成 want 这几个，说清加了、删了、改名了哪些
func (b *batch) link(id string, want []domain.Link) error {
	p := b.cur.Projects.Get(id)
	at := func(all []domain.Link, url string) int {
		return slices.IndexFunc(all, func(l domain.Link) bool { return l.URL == url })
	}
	var lines []string
	for i, l := range want {
		switch j := at(p.Links, l.URL); {
		case j < 0:
			lines = append(lines, "加链接 "+when(l.Name != "", "「"+l.Name+"」")+l.URL)
		case l.Name == "":
			want[i].Name = p.Links[j].Name
		case l.Name != p.Links[j].Name:
			lines = append(lines, "链接 "+l.URL+" 改名为「"+l.Name+"」")
		}
	}
	for _, l := range p.Links {
		if at(want, l.URL) < 0 {
			lines = append(lines, "删链接 "+l.URL)
		}
	}
	if slices.Equal(want, p.Links) {
		return nil
	}
	if len(lines) == 0 {
		lines = []string{"链接换了先后"}
	}
	return b.put(p.SpaceID, domain.Op{Do: "edit-project", ID: id, Patch: &domain.Patch{Links: &want}}, p.Name+"："+strings.Join(lines, "，"))
}

// ———— 空间、领域、记忆 ————

func (b *batch) onSpace(f *fields) error {
	var id string
	if f.op == "add_space" {
		was := b.cur
		if err := b.do(b.here, Change{Do: "add_space", Name: f.text["name"]}); err != nil {
			return err
		}
		id = newest(was.Spaces, b.cur.Spaces, func(s *domain.Space) string { return s.ID })
		if err := b.name(f, id); err != nil {
			return err
		}
	} else {
		s, err := find(b, b.cur.Spaces, f.text["id"], "空间")
		if err != nil {
			return err
		}
		id = s.ID
		if f.op == "delete_space" {
			if !f.has["move_to"] {
				return b.do(id, Change{Do: "remove_space", ID: id})
			}
			to, err := find(b, b.cur.Spaces, f.text["move_to"], "空间")
			if err != nil {
				return err
			}
			return b.do(id, Change{Do: "merge_space", ID: id, Space: to.ID})
		}
		if err := b.fresh(f, id, "background", s.Background != "", func(g Glimpse) bool { return g.Text == s.Background }); err != nil {
			return err
		}
		if name := f.text["name"]; name != "" && name != s.Name {
			if err := b.do(id, Change{Do: "rename_space", ID: id, Name: name}); err != nil {
				return err
			}
		}
	}
	if f.has["background"] {
		c := Change{Do: "set_background", ID: id, Background: f.text["background"], Clear: f.cleared("background", "background")}
		if err := b.do(id, c); err != nil {
			return err
		}
	}
	if f.has["position"] {
		return b.order(id, f.pos-1)
	}
	return nil
}

// order 把空间排到第几，一位一位换过去
func (b *batch) order(id string, to int) error {
	where := func() (int, []*domain.Space) {
		all := b.cur.SpaceList()
		return slices.IndexFunc(all, func(s *domain.Space) bool { return s.ID == id }), all
	}
	at, all := where()
	if to = min(to, len(all)-1); at == to {
		return nil
	}
	for ; at != to; at, all = where() {
		up := id
		if at < to {
			up = all[at+1].ID
		}
		if err := b.put(id, domain.Op{Do: "space-up", ID: up}, ""); err != nil {
			return err
		}
	}
	b.says = append(b.says, fmt.Sprintf("空间「%s」排到第 %d", b.cur.Spaces.Get(id).Name, to+1))
	return nil
}

func (b *batch) onArea(f *fields) error {
	if f.op == "add_area" {
		space, err := b.space(f)
		if err != nil {
			return err
		}
		was := b.cur
		if err := b.do(space, Change{Do: "add_area", Name: f.text["name"]}); err != nil {
			return err
		}
		return b.name(f, newest(was.Areas, b.cur.Areas, func(a *domain.Area) string { return a.ID }))
	}
	a, err := find(b, b.cur.Areas, f.text["id"], "领域")
	if err != nil {
		return err
	}
	if f.op == "delete_area" {
		return b.do(a.SpaceID, Change{Do: "drop_area", ID: a.ID})
	}
	return b.do(a.SpaceID, Change{Do: "rename_area", ID: a.ID, Name: f.text["name"]})
}

func (b *batch) onMemory(f *fields) error {
	if f.op == "add_memory" {
		space, err := b.space(f)
		if err != nil {
			return err
		}
		was := b.cur
		if err := b.do(space, Change{Do: "remember", Text: f.text["text"]}); err != nil {
			return err
		}
		return b.name(f, newest(was.Memories, b.cur.Memories, func(m *domain.Memory) string { return m.ID }))
	}
	m, err := find(b, b.cur.Memories, f.text["id"], "记忆")
	if err != nil {
		return err
	}
	if f.op == "delete_memory" {
		return b.do(m.SpaceID, Change{Do: "forget", ID: m.ID})
	}
	return b.do(m.SpaceID, Change{Do: "edit_memory", ID: m.ID, Text: f.text["text"]})
}
