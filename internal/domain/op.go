package domain

import "encoding/json"

// Patch 是改哪几栏。nil 是不动，指着空的是去掉。
type Patch struct {
	Name     *string
	Goal     *string
	Stop     *string
	AreaID   *string
	Kind     *Kind
	Links    *[]Link
	Memo     *string
	Priority *Priority
	Say      *string
	Done     *string
	Owner    *string
	When     **When
	Then     *string
	// First 只用来去掉，要先做哪件用 lead
	First *string
}

// UnmarshalJSON 里写了 null 的是去掉。
func (p *Patch) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	for k, v := range raw {
		var err error
		switch k {
		case "name":
			err = into(&p.Name, v)
		case "goal":
			err = into(&p.Goal, v)
		case "stop":
			err = into(&p.Stop, v)
		case "areaId":
			err = into(&p.AreaID, v)
		case "kind":
			err = into(&p.Kind, v)
		case "links":
			err = into(&p.Links, v)
		case "memo":
			err = into(&p.Memo, v)
		case "priority":
			err = into(&p.Priority, v)
		case "say":
			err = into(&p.Say, v)
		case "done":
			err = into(&p.Done, v)
		case "owner":
			err = into(&p.Owner, v)
		case "when":
			err = into(&p.When, v)
		case "then":
			err = into(&p.Then, v)
		case "first":
			err = into(&p.First, v)
		}
		if err != nil {
			return err
		}
	}
	return nil
}
func into[T any](p **T, v json.RawMessage) error { *p = new(T); return json.Unmarshal(v, *p) }

// OpWait 是已经做了，在等结果。
type OpWait struct {
	On   string `json:"on"`
	Days int    `json:"days"`
}

// Op 是一处改动。Do 说改什么，别的栏用得上才填：
//
//	space               Name，Text
//	rename-space        ID，Name
//	set-background      ID，Background（空的就是不要了）
//	space-up、remove-space  ID
//	merge-space         ID，Into
//	delete-project、delete-task  ID（不留记录。项目连同它的任务）
//	area                SpaceID，Name，ProjectID（顺手放进去的项目）
//	rename-area         ID，Name
//	drop-area           ID
//	project             SpaceID，AreaID，Name，Kind，State，Text，First
//	edit-project        ID，Patch，Text
//	task                SpaceID，ProjectID，Draft，Text，Later，Wait
//	edit-task           ID，Patch，Text
//	assign              ID，ProjectID
//	note                On，Text，Hint（没听明白时，要怎么说才行）
//	accept、decline      ID
//	arrived、defer、drop-task、finish  ID，Text
//	wait                ID，On，Days，Text
//	set-state           ID，State，Text。暂停、恢复、结束、重新开始都是它。和现在一样，就是“照旧”，过一阵再问
//	keep                ID
//	reopen              ID，To（candidate 或 open，不填就看它是怎么结束的），Text
//	move-space          ID，SpaceID，Text
//	lead                ID，From（从哪天起，不填就是现在），High（说的是“优先级最高”，顺带标高），Text
//	remember            SpaceID，Text
//	edit-memory         ID，Text
//	forget              ID
//	note-state          Kind，State，Text（空的就换回原来的说明）
//	undo
type Op struct {
	Do         string  `json:"do"`
	ID         string  `json:"id,omitempty"`
	Name       string  `json:"name,omitempty"`
	Text       string  `json:"text,omitempty"`
	Background string  `json:"background,omitempty"`
	Into       string  `json:"into,omitempty"`
	SpaceID    string  `json:"spaceId,omitempty"`
	AreaID     string  `json:"areaId,omitempty"`
	ProjectID  string  `json:"projectId,omitempty"`
	Kind       Kind    `json:"kind,omitempty"`
	State      State   `json:"state,omitempty"`
	First      *Draft  `json:"first,omitempty"`
	Draft      *Draft  `json:"draft,omitempty"`
	Patch      *Patch  `json:"patch,omitempty"`
	Later      *bool   `json:"later,omitempty"`
	Wait       *OpWait `json:"wait,omitempty"`
	On         string  `json:"on,omitempty"`
	Days       int     `json:"days,omitempty"`
	Hint       string  `json:"hint,omitempty"`
	To         string  `json:"to,omitempty"`
	From       string  `json:"from,omitempty"`
	High       bool    `json:"high,omitempty"`
}

func (op Op) patch() *Patch {
	if op.Patch == nil {
		return &Patch{}
	}
	return op.Patch
}

// MarshalJSON 只写改到的，去掉的写 null。
func (p Patch) MarshalJSON() ([]byte, error) {
	m := map[string]any{}
	str := func(k string, v *string) {
		if v != nil && *v != "" {
			m[k] = *v
		} else if v != nil {
			m[k] = nil
		}
	}
	str("name", p.Name)
	str("goal", p.Goal)
	str("stop", p.Stop)
	str("areaId", p.AreaID)
	str("kind", (*string)(p.Kind))
	str("memo", p.Memo)
	str("priority", (*string)(p.Priority))
	str("say", p.Say)
	str("done", p.Done)
	str("owner", p.Owner)
	str("then", p.Then)
	str("first", p.First)
	if p.Links != nil {
		m["links"] = *p.Links
	}
	if p.When != nil {
		m["when"] = *p.When
	}
	return json.Marshal(m)
}
