package domain

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"moon-workspace/internal/recorded"
)

// 录像里是随机做的八千多步：每一步怎么改、说什么、首页成了什么样。这里照做一遍，每一步都得一样。
// 规则有意改了，加 -update 重录，见 internal/recorded。

type question struct {
	Start []Stored
	Now   string

	// Stored 是存着的数据，Cells 是打开以后有哪些行，没有就是打不开
	Stored, Cells []Stored

	Hear, About string
	Heard       *struct {
		Op     json.RawMessage
		AsTask json.RawMessage
	}
	Op      json.RawMessage
	Tell    *string
	Refused bool

	Plan   *Plan
	Space  string
	Digest json.RawMessage

	Ask                        *string
	Entry, Summary, Reply, Cut string
	Ops                        []Op

	Put, Del []Stored
	Look     []any
	Find     string
	Found    [][]string

	Parse *string
	When  *struct{ Text, From, To, Rest string }
	Day   []string

	Web              *string
	URL, Repo, Label string
	Memo             *string
	Blocks           []struct {
		List  string
		Line  []Span
		Items [][]Span
	}
}

// asked 说这一步做的是什么
func (q question) asked() string {
	return Encode(map[string]any{"now": q.Now, "hear": q.Hear, "about": q.About, "op": q.Op, "ops": q.Ops, "ask": q.Ask, "plan": q.Plan, "parse": q.Parse, "web": q.Web, "memo": q.Memo})
}

// bare 去掉空的：null、""、false、空表。录的没写的，现在可能是空的
func bare(v any) any {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			if e = bare(e); e == nil {
				delete(x, k)
			} else {
				x[k] = e
			}
		}
		if len(x) == 0 {
			return nil
		}
		return x
	case []any:
		if len(x) == 0 {
			return nil
		}
		for i := range x {
			x[i] = bare(x[i])
		}
		return x
	case string:
		if x == "" {
			return nil
		}
	case bool:
		if !x {
			return nil
		}
	}
	return v
}
func loose(v any) any {
	s, ok := v.(string)
	if raw, is := v.(json.RawMessage); is {
		s, ok = string(raw), true
	}
	if !ok {
		s = Encode(v)
	}
	if s == "" {
		return nil
	}
	var x any
	if err := json.Unmarshal([]byte(s), &x); err != nil {
		panic(err)
	}
	return bare(x)
}

// clears：去掉一栏的写成 null，不能当没写
func opOf(raw json.RawMessage) any {
	return loose(strings.ReplaceAll(string(raw), ":null", `:"（去掉）"`))
}

// apart 说出哪几处不一样
func apart(at string, got, want any) (out []string) {
	if reflect.DeepEqual(got, want) {
		return nil
	}
	a, isMap := got.(map[string]any)
	b, both := want.(map[string]any)
	if isMap && both {
		for k := range a {
			out = append(out, apart(at+"."+k, a[k], b[k])...)
		}
		for k := range b {
			if _, had := a[k]; !had {
				out = append(out, apart(at+"."+k, nil, b[k])...)
			}
		}
		return out
	}
	x, isList := got.([]any)
	y, both := want.([]any)
	if isList && both && len(x) == len(y) {
		for i := range x {
			out = append(out, apart(fmt.Sprintf("%s[%d]", at, i), x[i], y[i])...)
		}
		return out
	}
	return []string{fmt.Sprintf("%s：现在 %s，录的 %s", at, Encode(got), Encode(want))}
}

func seen(l *Line, now time.Time) any {
	if l == nil {
		return nil
	}
	m := map[string]any{"id": l.ID, "urgent": l.Urgent, "others": l.Others, "says": "", "ask": l.Ask}
	if l.Task != nil {
		m["task"] = l.Task.ID
	}
	if l.Task != nil || l.Ask != nil {
		m["says"] = HeroLine(l, now)
	}
	return m
}
func idsOf(ts []*Task) []string {
	out := []string{}
	for _, t := range ts {
		out = append(out, t.ID)
	}
	return out
}
func namesOf(ps []*Project) []string {
	out := []string{}
	for _, p := range ps {
		out = append(out, p.ID)
	}
	return out
}

func look(wb *Bench, now time.Time) []any {
	var out []any
	for _, s := range wb.Spaces.All() {
		h, d := wb.HomeOf(s, now, AsksMost), wb.DayIn(s, now)
		list := func(ls []*Line) (out []any) {
			for _, l := range ls {
				out = append(out, seen(l, now))
			}
			return out
		}
		asks, askID := []string{}, ""
		for _, l := range d.Asks {
			asks = append(asks, l.ID)
		}
		if d.Ask != nil {
			askID = d.Ask.ID
		}
		var groups, all, ended [][]string
		for _, g := range wb.TaskGroups(s, now) {
			groups = append(groups, append([]string{g.ID, g.Name}, idsOf(g.Tasks)...))
		}
		areas, paused := wb.AllOf(s)
		for _, g := range areas {
			all = append(all, append([]string{g.ID, g.Name}, namesOf(g.Projects)...))
		}
		for _, r := range wb.EndedIn(s.ID) {
			ended = append(ended, []string{r.ID, r.Name, r.Note, r.At})
		}
		var thread, memories, since, tasks []string
		for _, e := range wb.ThreadOf(s.ID) {
			thread = append(thread, e.ID)
		}
		for _, m := range wb.MemoriesOf(s.ID) {
			memories = append(memories, m.ID)
		}
		for _, p := range wb.Projects.All() {
			if p.SpaceID == s.ID {
				since = append(since, fmt.Sprintf("%s %d", SinceOf(p, now), wb.QuietProject(p, now)))
			}
		}
		for _, t := range wb.Tasks.All() {
			if t.SpaceID != s.ID || !IsLive(t) {
				continue
			}
			line := fmt.Sprintf("%s %d", Deadline(t, now), wb.QuietTask(t, now))
			if t.Wait != nil {
				line += " " + WaitAsk(t).Say
			}
			tasks = append(tasks, line)
		}
		out = append(out, map[string]any{
			"hero": seen(h.Hero, now), "why": h.Why, "rest": list(h.Rest), "out": list(h.Out),
			"today":  map[string]any{"mood": d.Mood, "line": d.Line, "ask": askID, "first": idsOf(d.First), "forced": d.Forced, "why": d.Why, "then": idsOf(d.Then), "spare": idsOf(d.Spare), "asks": asks},
			"groups": groups, "all": all, "paused": namesOf(paused), "ended": ended, "thread": thread, "memories": memories,
			"unseen": idsOf(wb.Unseen(s.ID, ToDay(now))), "since": since, "tasks": tasks,
		})
	}
	return out
}

// rows 不比改动记录的编号：各数各的
func rows(all []Stored) map[string]any {
	out := map[string]any{}
	for i, r := range all {
		if r.Table == "changes" && r.Body == "" {
			continue
		}
		if r.Table == "changes" {
			r.ID = "+" + fmt.Sprint(len(slices.DeleteFunc(slices.Clone(all[:i]), func(r Stored) bool { return r.Table != "changes" })))
		}
		var body any
		if r.Body != "" {
			body = loose(r.Body)
			// 先动哪张表不要紧
			if m, ok := body.(map[string]any); ok && r.Table == "changes" {
				if b, ok := m["before"].([]any); ok {
					slices.SortFunc(b, func(a, b any) int { return strings.Compare(Encode(a), Encode(b)) })
				}
			}
		}
		out[r.Table+"/"+r.ID] = body
	}
	return out
}

// shelf 照数据库那样存：已有的行原地改，新的行接在后面
type shelf struct {
	keys []cellKey
	body map[cellKey]string
}

func (s *shelf) put(d Diff) {
	for _, r := range d.Del {
		k := cellKey{r.Table, r.ID}
		delete(s.body, k)
		s.keys = slices.DeleteFunc(s.keys, func(x cellKey) bool { return x == k })
	}
	for _, r := range d.Put {
		k := cellKey{r.Table, r.ID}
		if _, had := s.body[k]; !had {
			s.keys = append(s.keys, k)
		}
		s.body[k] = r.Body
	}
}
func (s *shelf) list() (out []Stored) {
	for _, k := range s.keys {
		out = append(out, Stored{k.table, k.id, s.body[k]})
	}
	return out
}
func (s *shelf) count(table string) (n int) {
	for _, k := range s.keys {
		n += toInt(k.table == table)
	}
	return n
}

// fresh 只留真换了内容的
func fresh(s *shelf, all []Stored) []Stored {
	return filter(all, func(r Stored) bool {
		was, had := s.body[cellKey{r.Table, r.ID}]
		return !had || !reflect.DeepEqual(loose(was), loose(r.Body))
	})
}

func TestRecorded(t *testing.T) {
	var wb *Bench
	var mine, theirs *shelf
	bad := 0
	recorded.Each(t, "testdata/rules.jsonl.gz", func(n int, q question, s recorded.Step) {
		// must 不管录没录都得一样
		must := func(what string, got, want any) {
			t.Helper()
			if !reflect.DeepEqual(got, want) {
				bad++
				t.Errorf("第 %d 步 %s\n题：%s\n%s", n, what, q.asked(), strings.Join(apart("", loose(got), loose(want)), "\n"))
			}
			if bad > 12 {
				t.Fatal("差得太多，先停")
			}
		}
		same := func(what string, got, want any) {
			t.Helper()
			if !recorded.Updating() {
				must(what, got, want)
			}
		}
		now := At(q.Now)
		switch {
		case q.Start != nil:
			var err error
			if wb, err = FromRows(q.Start); err != nil {
				t.Fatal(err)
			}
			mine, theirs = &shelf{body: map[cellKey]string{}}, &shelf{body: map[cellKey]string{}}
			mine.put(Diff{Put: q.Start})
			theirs.put(Diff{Put: q.Start})
			return
		case q.Stored != nil:
			got, err := FromRows(q.Stored)
			same("打不开", err != nil, q.Cells == nil)
			if err != nil {
				s.Set("cells", nil)
				s.Set("look", nil)
				return
			}
			cells := DiffOf(nil, got).Put
			s.Set("cells", cells)
			s.Set("look", look(got, now))
			same("打开以后", rows(cells), rows(q.Cells))
			same("打开以后的样子", loose(look(got, now)), loose(q.Look))
			return
		case q.Parse != nil:
			w, rest := ParseWhen(*q.Parse, now)
			var got []string
			if w != nil {
				got = []string{w.Text, w.From, w.To, rest}
				s.Set("when", map[string]string{"text": w.Text, "from": w.From, "to": w.To, "rest": rest})
			} else {
				s.Set("when", nil)
			}
			var want []string
			if q.When != nil {
				want = []string{q.When.Text, q.When.From, q.When.To, q.When.Rest}
			}
			same("认日子", got, want)
			day := []string{DayText(ToDay(now), At("2027-01-01T04:00:00.000Z")), DateLine(now), Greet(now), Clock(q.Now, At(q.Day[4]))}
			s.Set("day", append(slices.Clone(day), q.Day[4]))
			same("写日子", day, q.Day[:4])
			return
		case q.Web != nil:
			url := WebURL(*q.Web)
			repo, label := "", ""
			if url != "" {
				repo, label = Link{URL: url}.Repo(), Link{URL: url}.Label()
			}
			s.Set("url", url)
			s.Set("repo", repo)
			s.Set("label", label)
			same("网址", []string{url, repo, label}, []string{q.URL, q.Repo, q.Label})
			return
		case q.Memo != nil:
			var want []Block
			for _, b := range q.Blocks {
				if b.List == "" && b.Items == nil {
					b.Items = [][]Span{b.Line}
				}
				want = append(want, Block{b.List, b.Items})
			}
			got := ParseMemo(*q.Memo)
			s.Set("blocks", got)
			same("说明", got, want)
			return
		}
		if q.Heard != nil {
			heard := Listen(wb, q.Hear, now, q.About)
			op := json.RawMessage(Encode(heard.Op))
			var as json.RawMessage
			if heard.AsTask != nil {
				as = json.RawMessage(Encode(heard.AsTask))
			}
			same("听成", opOf(op), opOf(q.Heard.Op))
			same("改成任务", opOf(as), opOf(q.Heard.AsTask))
			s.Set("heard", map[string]any{"op": op, "asTask": as})
			if q.Tell == nil {
				return
			}
			if recorded.Updating() {
				q.Op = op
				s.Set("op", op)
			}
		}
		was, r := wb, Result{Bench: wb}
		switch {
		case q.Plan != nil:
			r.Bench = wb.WithPlan(q.Space, q.Plan)
		case q.Digest != nil:
			var d *Digest
			if err := json.Unmarshal(q.Digest, &d); err != nil {
				t.Fatal(err)
			}
			r.Bench = Condense(wb, q.Space, d)
		case q.Entry != "":
			asked, id := wb, q.Entry
			if q.Ask != nil {
				asked, id = Ask(wb, wb.Active, *q.Ask, q.Now, q.About)
				s.Set("entry", id)
			}
			same("编号", id, q.Entry)
			r = ApplyFor(asked, id, q.Ops, q.Now, q.Summary)
			r.Bench = Answered(r.Bench, id, q.Reply, q.Cut)
		default:
			var op Op
			if err := json.Unmarshal(q.Op, &op); err != nil {
				t.Fatal(err)
			}
			r = Apply(wb, op, q.Now)
		}
		if q.Tell != nil {
			s.Set("tell", r.Tell)
			s.Set("refused", r.Refused)
			same("说法", []any{r.Tell, r.Refused}, []any{*q.Tell, q.Refused})
		}
		wb = r.Bench
		d := DiffOf(was, wb)
		s.Set("put", d.Put)
		s.Set("del", d.Del)
		if recorded.Updating() {
			q.Put, q.Del = d.Put, d.Del
		}
		// 录的换了一份一样的也重写一遍，现在不写
		same("写", rows(fresh(mine, d.Put)), rows(fresh(theirs, q.Put)))
		same("删", rows(d.Del), rows(q.Del))
		mine.put(d)
		theirs.put(Diff{q.Put, q.Del})
		if n%29 == 0 {
			again, err := FromRows(mine.list())
			if err != nil {
				t.Fatal(err)
			}
			if c := CatchUp(mine.list(), wb); len(fresh(mine, c.Put))+len(c.Del) > 0 {
				must("存下的和手上的", c, nil)
			}
			if c := CatchUp(mine.list(), again); len(fresh(mine, c.Put))+len(c.Del) > 0 {
				must("读回来再存", c, nil)
			}
			must("改动记录", mine.count("changes"), theirs.count("changes"))
			again.Plans = wb.Plans
			wb = again
		}
		s.Set("look", look(wb, now))
		same("看", loose(look(wb, now)), loose(q.Look))
		found := [][]string{}
		for _, r := range wb.FindText(q.Find) {
			found = append(found, []string{r.ID, r.Name, r.Note})
		}
		s.Set("found", found)
		same("找", found, q.Found)
	})
}
