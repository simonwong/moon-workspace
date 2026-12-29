package domain

import (
	"cmp"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
)

// 第 4 版换成第 5 版。第 4 版的阶段分类型，等审核、看效果这些都是阶段，暂停另存一栏；
// 现在项目只有一栏状态，在等的结果是任务。只看存下来的内容，不看今天几号，同一份数据换几次都一样。

type project4 struct {
	Project
	Stage  string `json:"stage"`
	Paused bool   `json:"paused"`
	// 要写标签，不然读进 Project 自己的那栏去了
	Visits []struct{ Stage, At, Note string } `json:"visits"`
}

// task4 的 Fires：做完它，项目就发生了哪个阶段事件
type task4 struct {
	Task
	Fires string `json:"fires"`
}

// stages 是第 4 版各类型有哪些阶段
var stages = map[Kind][]string{
	App:     {"build", "review", "live", "care", "completed", "dropped"},
	Site:    {"build", "index", "grow", "watch", "care", "completed", "dropped"},
	Tool:    {"build", "trial", "care", "completed", "dropped"},
	Ongoing: {"active", "care", "completed", "dropped"},
	Other:   {"active", "completed", "dropped"},
}

// wasOut：走到过这些，就是第一版已经出来了
func wasOut(stage string) bool {
	return slices.Contains([]string{"live", "index", "grow", "watch", "trial", "care"}, stage)
}
func toState(kind Kind, stage string, out bool) State {
	switch {
	case stage == "care" || IsEnd(State(stage)):
		return State(stage)
	case stage == "active" && kind == Ongoing:
		return Iterate
	case stage != "active" && out:
		return Iterate
	}
	return Build
}

// waited：原来在这些阶段里等的，现在是一件在等的任务
var waited = map[string]struct {
	say        string
	days       int
	awaits, on string
}{
	"review": {"提交 {name} 到商店审核", 2, "review", ""},
	"live":   {"收集 {name} 的用户反馈", 14, "", "用户反馈"},
	"index":  {"提交 {name} 给搜索引擎收录", 28, "index", ""},
	"watch":  {"看 {name} 这批改动的效果", 28, "effect", ""},
	"trial":  {"试用 {name}", 14, "", "实际使用"},
}

// noted：阶段说明改写过的，留给哪个状态。几个阶段并成一个，靠前的优先
var noted = []struct {
	to   State
	from []string
}{
	{Build, []string{"build", "active"}}, {Iterate, []string{"active", "grow", "live", "trial"}},
	{Care, []string{"care"}}, {Completed, []string{"completed"}}, {Dropped, []string{"dropped"}},
}

func upgrade(rows []Stored) ([]Stored, error) {
	var out []Stored
	var added []*Task
	seq, notes := 0, map[string]string{}
	for _, r := range rows {
		if r.Table != "meta" {
			continue
		}
		var err error
		switch r.ID {
		case "seq":
			err = json.Unmarshal([]byte(r.Body), &seq)
		case "notes":
			err = json.Unmarshal([]byte(r.Body), &notes)
		}
		if err != nil {
			return nil, err
		}
	}
	for _, r := range rows {
		switch r.Table {
		case "changes":
			// 撤销记录里是旧的样子，退回去会和现在的对不上，所以从这里重新记
			continue
		case "meta":
			if r.ID == "version" || r.ID == "seq" || r.ID == "notes" {
				continue
			}
		case "tasks":
			var t task4
			if err := json.Unmarshal([]byte(r.Body), &t); err != nil {
				return nil, err
			}
			if IsLive(&t.Task) {
				switch t.Fires {
				case "submitted":
					t.Awaits, t.Ships = "review", true
				case "launched", "released":
					t.Ships = true
				case "shipped":
					t.Awaits = "effect"
				}
			}
			r.Body = Encode(t.Task)
		case "projects":
			var old project4
			if err := json.Unmarshal([]byte(r.Body), &old); err != nil {
				return nil, err
			}
			p, held, out := old.Project, old.Paused && !IsEnd(State(old.Stage)), false
			for _, v := range old.Visits {
				out = out || wasOut(v.Stage)
				p.Visits = append(p.Visits, Visit{toState(p.Kind, v.Stage, out), v.At, v.Note})
			}
			p.State = toState(p.Kind, old.Stage, out || wasOut(old.Stage))
			if len(p.Visits) == 0 || last(p.Visits).State != p.State {
				p.Visits = append(p.Visits, Visit{State: p.State, At: p.Since})
			}
			if held {
				p.State = Paused
				p.Visits = append(p.Visits, Visit{State: Paused, At: p.Since})
			}
			r.Body = Encode(p)
			if w, ok := waited[old.Stage]; ok {
				seq++
				added = append(added, &Task{
					ID: "x" + strconv.Itoa(seq), SpaceID: p.SpaceID, ProjectID: p.ID, Say: strings.Replace(w.say, "{name}", p.Name, 1), Owner: "me", State: Waiting, At: p.Since,
					Awaits: w.awaits, Ships: old.Stage == "review", Wait: &Wait{cmp.Or(w.on, Awaits[w.awaits].On), AddDays(DayOf(p.Since), w.days)},
				})
			}
		}
		out = append(out, r)
	}
	for _, t := range added {
		out = append(out, Stored{"tasks", t.ID, Encode(t)})
	}
	kept := map[string]string{}
	for kind, has := range stages {
		for _, n := range noted {
			for _, s := range n.from {
				if text := notes[string(kind)+"."+s]; text != "" && slices.Contains(has, s) && toState(kind, s, wasOut(s)) == n.to {
					kept[string(kind)+"."+string(n.to)] = text
					break
				}
			}
		}
	}
	return append(out, Stored{"meta", "version", "5"}, Stored{"meta", "seq", Encode(seq)}, Stored{"meta", "notes", Encode(kept)}), nil
}
