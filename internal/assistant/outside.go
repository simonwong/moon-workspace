package assistant

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"moon-workspace/internal/domain"
)

// 外面的 AI 经 MCP 来看、来改。直接改，在对话里留一条，能撤销。
// 删除这类要先问用户的，由它自己在那边问：说明写在 Tools 和 outside.Server 里。

// Caller 是外面的一个 AI。ID 每次启动各不相同，Name 是它报的名字。
type Caller struct{ ID, Name string }

// called 是怎么称呼它。名字是它自己写的，只留能看的，也不许太长
func (c Caller) called() string {
	name := strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return -1
	}, c.Name)
	if name = domain.Trim(name); name == "" {
		return "外面的 AI"
	}
	return domain.Clip(name, 24)
}

// eyes 是一个 AI 看过哪些全文
type eyes struct {
	who string
	saw map[string]Glimpse
}

// eyesMost 是记几个 AI 看过什么。更早的忘掉，它要改就再看一遍
const eyesMost = 16

func (a *Assistant) sawBy(who string) map[string]Glimpse {
	for _, e := range a.eyes {
		if e.who == who {
			return e.saw
		}
	}
	saw := map[string]Glimpse{}
	a.eyes = append(a.eyes, eyes{who, saw})
	a.eyes = a.eyes[max(0, len(a.eyes)-eyesMost):]
	return saw
}

// wrote：它自己刚写进去的，算它看过。没写的那栏不算
func wrote(saw map[string]Glimpse, was, now *domain.Bench) {
	var all []string
	for _, p := range now.Projects.All() {
		all = append(all, p.ID)
	}
	for _, s := range now.Spaces.All() {
		all = append(all, s.ID)
	}
	for id := range now.Notes {
		all = append(all, id)
	}
	for _, id := range all {
		old, _ := glimpseOf(was, id)
		g, _ := glimpseOf(now, id)
		seen := saw[id]
		if g.Text != old.Text {
			seen.Text = g.Text
		}
		if !slices.Equal(g.Links, old.Links) {
			seen.Links = g.Links
		}
		if g.Text != old.Text || !slices.Equal(g.Links, old.Links) {
			saw[id] = seen
		}
	}
}

// look 记下它这次看到的全文
func (a *Assistant) look(who, args string) {
	saw := a.sawBy(who)
	var q struct {
		IDs []string `json:"ids"`
	}
	_ = json.Unmarshal([]byte(args), &q)
	for _, id := range q.IDs {
		if g, ok := glimpseOf(a.host.Bench(), id); ok {
			saw[id] = g
		}
	}
}

// Outside 答外面的 AI 问的一句，返回 JSON。没做成时 err 说给它听。
// ok 为 false 是正在换数据，过会儿再问。
func (a *Assistant) Outside(from Caller, tool, args string) (body string, ok bool, err error) {
	if a.left {
		return "", false, nil
	}
	if tool == "change" {
		body, err = a.alter(from, args)
		return body, true, err
	}
	if body, err = Look(a.host.Bench(), tool, args, a.host.Now()); err == nil && tool == "get" {
		a.look(from.ID, args)
	}
	return body, true, err
}

// alter 照它说的直接改，在对话里留一条，写明改了什么，能一起撤销。
func (a *Assistant) alter(from Caller, args string) (string, error) {
	wb, now, saw := a.host.Bench(), a.host.Now(), a.sawBy(from.ID)
	t, space := Alter(wb, "", args, saw, a.Link == On, now)
	if !t.OK() {
		return "", errors.New(t.Why)
	}
	next, id := domain.Knock(wb, space, from.called(), fmt.Sprintf("%s 改了 %d 处", from.called(), len(t.Says)), domain.Stamp(now))
	if t, _ = Alter(next, id, args, saw, a.Link == On, now); !t.OK() {
		return "", errors.New(t.Why)
	}
	a.host.Commit(t.Bench)
	wrote(saw, wb, t.Bench)
	a.Stray()
	a.host.Settled(Live{id, space, Talk{State: Finished}})
	a.host.Changed()
	return domain.Encode(struct {
		Result string            `json:"result"`
		Says   []string          `json:"says"`
		IDs    map[string]string `json:"ids,omitempty"`
	}{"done", t.Says, t.IDs}), nil
}
