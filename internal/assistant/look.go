package assistant

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"moon-workspace/internal/domain"
)

// 照 docs/api.md 的“查”：list 列出来，get 看全文。给 MCP 用，改的那半在 alter.go。

var (
	taskStates    = []string{"open", "candidate", "waiting", "proposed", "done", "dropped"}
	projectStates = []string{"build", "iterate", "care", "paused", "completed", "dropped"}
)

const listMost = 50

// Tools 是外面的 AI 能用的，照它问 Assistant.Outside。Schema 是参数的说明，JSON Schema。Writes 是会改东西的。
var Tools = []struct {
	Name, Title, What, Schema string
	Writes                    bool
}{
	{"list", "列出", "列出空间、领域、项目、任务或记忆，能筛选。最多 50 件，按该先做的先后。长的说明不在里面，用 get 看", listSchema, false},
	{"get", "看全文", "按编号看全文，一次最多 10 个", getSchema, false},
	{"change", "修改", "新建、修改、删除空间、领域、项目、任务和记忆，一次能改好几处。没写的栏不动，写 null 是清空。马上生效，用户能在应用里撤销。危险操作先说给用户听，他同意了再做：delete 开头的，结束还有没做完任务的项目，换掉已经写了的说明、背景、链接、状态说明", alterSchema, true},
}

const listSchema = `{
  "type": "object",
  "additionalProperties": false,
  "required": ["type"],
  "properties": {
    "type": {"type": "string", "enum": ["space", "area", "project", "task", "memory"], "description": "space 空间；area 领域，项目的分组；project 项目；task 任务；memory 用户要长期记住的事"},
    "space_id": {"type": "string", "description": "只看哪个空间里的。不写就看全部空间"},
    "area_id": {"type": "string", "description": "只看哪个领域里的，用于 project 和 task"},
    "project_id": {"type": "string", "description": "只看哪个项目里的，用于 task"},
    "state": {"type": "array", "items": {"type": "string", "enum": ["open", "candidate", "waiting", "proposed", "done", "dropped", "build", "iterate", "care", "paused", "completed"]}, "description": "只看哪些状态，用于 project 和 task，不写就只列没结束的。任务：open 在做，candidate 候选，waiting 在等别人，proposed 应用提议的，done 做完，dropped 放弃。项目：build 开发，iterate 迭代，care 维护，paused 暂停，completed 完结，dropped 终止"},
    "query": {"type": "string", "description": "名字里有的字"}
  }
}`

const getSchema = `{
  "type": "object",
  "additionalProperties": false,
  "required": ["ids"],
  "properties": {
    "ids": {"type": "array", "items": {"type": "string"}, "minItems": 1, "maxItems": 10, "description": "list 给的编号，如 x5。看某类项目的某个状态是什么意思，写 app.build 这样"}
  }
}`

type (
	listed struct {
		Total int   `json:"total"`
		Items []any `json:"items"`
	}
	got struct {
		Items []any `json:"items"`
	}
	mark struct {
		Type string `json:"type,omitempty"`
		ID   string `json:"id"`
	}
	taskSeen struct {
		mark
		Title     string       `json:"title"`
		State     string       `json:"state"`
		ProjectID string       `json:"project_id,omitempty"`
		SpaceID   string       `json:"space_id"`
		Priority  string       `json:"priority,omitempty"`
		Due       *domain.When `json:"due,omitempty"`
		WaitFor   string       `json:"wait_for,omitempty"`
		WaitUntil string       `json:"wait_until,omitempty"`
		DoneWhen  string       `json:"done_when,omitempty"`
		Then      string       `json:"then,omitempty"`
		FirstFrom string       `json:"first_from,omitempty"`
		Owner     string       `json:"owner,omitempty"`
	}
	link struct {
		URL  string `json:"url"`
		Name string `json:"name,omitempty"`
	}
	projectSeen struct {
		mark
		Name     string `json:"name"`
		Kind     string `json:"kind"`
		State    string `json:"state"`
		SpaceID  string `json:"space_id"`
		AreaID   string `json:"area_id,omitempty"`
		Priority string `json:"priority,omitempty"`
		Goal     string `json:"goal,omitempty"`
		StopWhen string `json:"stop_when,omitempty"`
		Memo     string `json:"memo,omitempty"`
		Links    []link `json:"links,omitempty"`
	}
	otherSeen struct {
		mark
		Name       string `json:"name,omitempty"`
		Text       string `json:"text,omitempty"`
		Background string `json:"background,omitempty"`
		SpaceID    string `json:"space_id,omitempty"`
		Why        string `json:"why,omitempty"`
	}
)

func stateSeen(t *domain.Task) string {
	if t.State == domain.Declined {
		return "dropped"
	}
	return string(t.State)
}
func taskShort(t *domain.Task) taskSeen {
	x := taskSeen{ID: t.ID, Title: t.Say, State: stateSeen(t), ProjectID: t.ProjectID, SpaceID: t.SpaceID, Priority: string(t.Priority), Due: t.When}
	if t.Wait != nil {
		x.WaitFor, x.WaitUntil = t.Wait.On, t.Wait.Until
	}
	return x
}
func projectShort(p *domain.Project) projectSeen {
	return projectSeen{ID: p.ID, Name: p.Name, Kind: string(p.Kind), State: string(p.State), SpaceID: p.SpaceID, AreaID: p.AreaID, Priority: string(p.Priority)}
}

// tasksIn：能动手的照应用排的先后，再是别的没结束的，要紧的在前，最后是结束了的，新的在前
func tasksIn(wb *domain.Bench, spaceID string, now time.Time) []*domain.Task {
	today := domain.ToDay(now)
	turn := wb.Turn(spaceID, today)
	rest := in(wb.Tasks.All(), func(t *domain.Task) bool { return t.SpaceID == spaceID && !slices.Contains(turn, t) })
	live := in(rest, domain.IsLive)
	over := in(rest, func(t *domain.Task) bool { return !domain.IsLive(t) })
	slices.SortStableFunc(live, domain.ByPlan(today))
	slices.SortStableFunc(over, func(a, b *domain.Task) int { return cmp.Compare(b.ClosedAt, a.ClosedAt) })
	return slices.Concat(turn, live, over)
}
func projectsIn(wb *domain.Bench, spaceID string) (out []*domain.Project) {
	for _, id := range wb.Ordered(spaceID) {
		if p := wb.Projects.Get(id); p != nil {
			out = append(out, p)
		}
	}
	over := in(wb.Projects.All(), func(p *domain.Project) bool { return p.SpaceID == spaceID && domain.IsEnded(p) })
	slices.SortStableFunc(over, func(a, b *domain.Project) int { return cmp.Compare(b.Since, a.Since) })
	return append(out, over...)
}

// strict 只收认得的参数
func strict(args string, into any) error {
	d := json.NewDecoder(bytes.NewBufferString(args))
	d.DisallowUnknownFields()
	err := d.Decode(into)
	if err == nil && d.More() {
		err = io.ErrUnexpectedEOF
	}
	if err == nil {
		return nil
	}
	if name, found := strings.CutPrefix(err.Error(), "json: unknown field "); found {
		return fmt.Errorf("没有 %s 这个参数", strings.Trim(name, `"`))
	}
	return unreadable(err)
}

// Look 替外面的 AI 看工作台，返回 JSON。看不成时 err 说给它听。
func Look(wb *domain.Bench, tool, args string, now time.Time) (string, error) {
	var body any
	var err error
	switch tool {
	case "get":
		body, err = lookAt(wb, args)
	case "list":
		body, err = list(wb, args, now)
	default:
		err = fmt.Errorf("没有 %s 这个工具", tool)
	}
	if err != nil {
		return "", err
	}
	return domain.Encode(body), nil
}

func lookAt(wb *domain.Bench, args string) (any, error) {
	var q struct {
		IDs []string `json:"ids"`
	}
	if err := strict(args, &q); err != nil {
		return nil, err
	}
	if len(q.IDs) < 1 || len(q.IDs) > 10 {
		return nil, errors.New("ids 要有 1 到 10 个")
	}
	out := got{Items: []any{}}
	for _, id := range q.IDs {
		out.Items = append(out.Items, full(wb, id))
	}
	return out, nil
}

func list(wb *domain.Bench, args string, now time.Time) (any, error) {
	var q struct {
		Type      string   `json:"type"`
		SpaceID   string   `json:"space_id"`
		AreaID    string   `json:"area_id"`
		ProjectID string   `json:"project_id"`
		State     []string `json:"state"`
		Query     string   `json:"query"`
	}
	if err := strict(args, &q); err != nil {
		return nil, err
	}
	kinds := []string{"space", "area", "project", "task", "memory"}
	if !slices.Contains(kinds, q.Type) {
		return nil, fmt.Errorf("type 只能是 %s", strings.Join(kinds, "、"))
	}
	var known []string
	switch q.Type {
	case "task":
		known = taskStates
	case "project":
		known = projectStates
	}
	// 用不上的条件不能悄悄不管，不然 AI 会把全部当成筛过的
	if idle := join("、", when(len(q.State) > 0 && known == nil, "state"), when(q.AreaID != "" && known == nil, "area_id"), when(q.ProjectID != "" && q.Type != "task", "project_id")); idle != "" {
		return nil, fmt.Errorf("列 %s 时不能写 %s", q.Type, idle)
	}
	if odd := slices.DeleteFunc(slices.Clone(q.State), func(s string) bool { return slices.Contains(known, s) }); len(odd) > 0 {
		return nil, fmt.Errorf("%s 没有 %s 这个状态，有的是：%s", q.Type, strings.Join(odd, "、"), strings.Join(known, "、"))
	}
	from := in(wb.SpaceList(), func(s *domain.Space) bool { return q.SpaceID == "" || s.ID == q.SpaceID })
	if len(from) == 0 {
		return nil, fmt.Errorf("没有 %s 这个空间", q.SpaceID)
	}
	word := strings.ToLower(domain.Trim(q.Query))
	has := func(name string) bool { return strings.Contains(strings.ToLower(name), word) }
	out := listed{Items: []any{}}
	add := func(x any) {
		if out.Total++; len(out.Items) < listMost {
			out.Items = append(out.Items, x)
		}
	}
	for _, s := range from {
		switch q.Type {
		case "space":
			if has(s.Name) {
				add(otherSeen{ID: s.ID, Name: s.Name})
			}
		case "area":
			for _, a := range wb.Areas.All() {
				if a.SpaceID == s.ID && has(a.Name) {
					add(otherSeen{ID: a.ID, Name: a.Name, SpaceID: s.ID})
				}
			}
		case "memory":
			for _, m := range wb.MemoriesOf(s.ID) {
				if has(m.Text) {
					add(otherSeen{ID: m.ID, Text: m.Text, SpaceID: s.ID})
				}
			}
		case "project":
			for _, p := range projectsIn(wb, s.ID) {
				fits := !domain.IsEnded(p)
				if len(q.State) > 0 {
					fits = slices.Contains(q.State, string(p.State))
				}
				if fits && (q.AreaID == "" || p.AreaID == q.AreaID) && has(p.Name) {
					add(projectShort(p))
				}
			}
		case "task":
			for _, t := range tasksIn(wb, s.ID, now) {
				fits := domain.IsLive(t)
				if len(q.State) > 0 {
					fits = slices.Contains(q.State, stateSeen(t))
				}
				area := ""
				if p := wb.Projects.Get(t.ProjectID); p != nil {
					area = p.AreaID
				}
				if fits && (q.ProjectID == "" || t.ProjectID == q.ProjectID) && (q.AreaID == "" || area == q.AreaID) && has(t.Say) {
					add(taskShort(t))
				}
			}
		}
	}
	return out, nil
}

func full(wb *domain.Bench, id string) any {
	if s := wb.Spaces.Get(id); s != nil {
		return otherSeen{mark: mark{"space", id}, Name: s.Name, Background: s.Background}
	}
	if p := wb.Projects.Get(id); p != nil {
		x := projectShort(p)
		x.Type, x.Goal, x.StopWhen, x.Memo = "project", p.Goal, p.Stop, p.Memo
		for _, l := range p.Links {
			x.Links = append(x.Links, link{l.URL, l.Name})
		}
		return x
	}
	if t := wb.Tasks.Get(id); t != nil {
		x := taskShort(t)
		x.Type, x.DoneWhen, x.Then, x.Owner = "task", t.Done, t.Then, t.Owner
		if t.First != "" {
			x.FirstFrom = domain.DayOf(t.First)
		}
		return x
	}
	if a := wb.Areas.Get(id); a != nil {
		return otherSeen{mark: mark{"area", id}, Name: a.Name, SpaceID: a.SpaceID}
	}
	if m := wb.Memories.Get(id); m != nil {
		return otherSeen{mark: mark{"memory", id}, Text: m.Text, SpaceID: m.SpaceID}
	}
	if kind, state, ok := strings.Cut(id, "."); ok {
		for _, s := range domain.States[domain.Kind(kind)] {
			if string(s.ID) == state {
				return otherSeen{mark: mark{"state_note", id}, Text: wb.MeansOf(domain.Kind(kind), s)}
			}
		}
	}
	return otherSeen{ID: id, Why: "没有这个编号"}
}
