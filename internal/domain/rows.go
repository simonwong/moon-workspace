package domain

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
)

// 工作台和数据库的行互相转换。改动都会换新的一行，所以比指针就知道哪几行要写。

// Stored 是数据库里的一行。
type Stored struct{ Table, ID, Body string }

// Diff 是要写和要删的行。
type Diff struct{ Put, Del []Stored }

// Encode 是存下来的写法。和 JavaScript 的一样，不把 <、>、& 换成编码。
func Encode(v any) string {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if err := e.Encode(v); err != nil {
		panic(err)
	}
	return string(bytes.TrimRight(b.Bytes(), "\n"))
}

type cell struct {
	table, id string
	// row 是那一行的指针，meta 没有，直接比 body
	row  any
	body string
}

func (c cell) stored() Stored {
	if c.row != nil {
		c.body = Encode(c.row)
	}
	return Stored{c.table, c.id, c.body}
}
func cells[T any](out []cell, name string, t *Table[T]) []cell {
	for _, id := range t.ids {
		out = append(out, cell{table: name, id: id, row: t.rows[id]})
	}
	return out
}

func (wb *Bench) cells() []cell {
	meta := func(id string, v any) cell { return cell{table: "meta", id: id, body: Encode(v)} }
	out := []cell{meta("version", 5), meta("activeSpaceId", wb.Active), meta("seq", wb.Seq), meta("digests", wb.Digests), meta("notes", wb.Notes)}
	out = cells(out, "spaces", wb.Spaces)
	out = cells(out, "areas", wb.Areas)
	out = cells(out, "projects", wb.Projects)
	out = cells(out, "tasks", wb.Tasks)
	out = cells(out, "memories", wb.Memories)
	for _, e := range wb.Entries {
		out = append(out, cell{table: "entries", id: e.ID, row: e})
	}
	// 改动记录自己没有编号，存的时候给一个
	n := 0
	for _, c := range wb.Changes {
		n = max(n, idNum(c.row))
	}
	for _, c := range wb.Changes {
		if c.row == "" {
			n++
			c.row = "c" + strconv.Itoa(n)
		}
		out = append(out, cell{table: "changes", id: c.row, row: c})
	}
	return out
}

type cellKey struct{ table, id string }

// DiffOf 是从 from 到 to 要写和要删的行。from 是 nil 表示数据库还是空的。
func DiffOf(from, to *Bench) Diff {
	was := map[cellKey]cell{}
	var old []cell
	if from != nil {
		old = from.cells()
	}
	for _, c := range old {
		was[cellKey{c.table, c.id}] = c
	}
	var d Diff
	now := map[cellKey]bool{}
	for _, c := range to.cells() {
		k := cellKey{c.table, c.id}
		now[k] = true
		if w, had := was[k]; !had || w.row != c.row || w.body != c.body {
			d.Put = append(d.Put, c.stored())
		}
	}
	for _, c := range old {
		if !now[cellKey{c.table, c.id}] {
			d.Del = append(d.Del, Stored{Table: c.table, ID: c.id})
		}
	}
	return d
}

// CatchUp 是打开旧版的数据以后要补写的：哪些行换了样子，哪些没有了。
func CatchUp(rows []Stored, wb *Bench) Diff {
	was, now := map[cellKey]string{}, map[cellKey]bool{}
	for _, r := range rows {
		was[cellKey{r.Table, r.ID}] = r.Body
	}
	var d Diff
	for _, c := range wb.cells() {
		k, s := cellKey{c.table, c.id}, c.stored()
		now[k] = true
		if was[k] != s.Body {
			d.Put = append(d.Put, s)
		}
	}
	for _, r := range rows {
		if !now[cellKey{r.Table, r.ID}] {
			d.Del = append(d.Del, Stored{Table: r.Table, ID: r.ID})
		}
	}
	return d
}

// IsOld 说这是不是第 4 版的数据。
func IsOld(rows []Stored) bool {
	for _, r := range rows {
		if r.Table == "meta" && r.ID == "version" {
			return r.Body == "4"
		}
	}
	return false
}

func read[T any](r Stored, t *Table[T]) error {
	x := new(T)
	if err := json.Unmarshal([]byte(r.Body), x); err != nil {
		return err
	}
	t.put(r.ID, x)
	return nil
}

// FromRows 读回工作台。行要按写入先后给。第 4 版的顺手换成现在的。内容不完整就报错，不拿残缺的数据继续。
func FromRows(rows []Stored) (*Bench, error) {
	old := IsOld(rows)
	if old {
		var err error
		if rows, err = upgrade(rows); err != nil {
			return nil, err
		}
	}
	wb, version := Empty(), 0
	for _, r := range rows {
		var err error
		switch r.Table {
		case "meta":
			var to any
			switch r.ID {
			case "version":
				to = &version
			case "activeSpaceId":
				to = &wb.Active
			case "seq":
				to = &wb.Seq
			case "digests":
				to = &wb.Digests
			case "notes":
				to = &wb.Notes
			default:
				continue
			}
			err = json.Unmarshal([]byte(r.Body), to)
		case "spaces":
			err = read(r, wb.Spaces)
		case "areas":
			err = read(r, wb.Areas)
		case "projects":
			err = read(r, wb.Projects)
		case "tasks":
			err = read(r, wb.Tasks)
		case "memories":
			err = read(r, wb.Memories)
		case "entries":
			e := &Entry{}
			if err = json.Unmarshal([]byte(r.Body), e); err == nil {
				wb.Entries = append(wb.Entries, e)
			}
		case "changes":
			c := &Change{row: r.ID}
			if err = json.Unmarshal([]byte(r.Body), c); err == nil {
				wb.Changes = append(wb.Changes, c)
			}
		default:
			err = errors.New("不认识的表")
		}
		if err != nil {
			return nil, fmt.Errorf("数据不完整：%s/%s：%w", r.Table, r.ID, err)
		}
	}
	if version != 5 {
		return nil, fmt.Errorf("不认识的数据版本：%d", version)
	}
	if wb.Digests == nil {
		wb.Digests = map[string]Digest{}
	}
	if wb.Notes == nil {
		wb.Notes = map[string]string{}
	}
	if wb.Space() == nil {
		return nil, errors.New("数据不完整：找不到当前空间")
	}
	return wb, nil
}
