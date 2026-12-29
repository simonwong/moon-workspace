package assistant

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"moon-workspace/internal/domain"
	"moon-workspace/internal/recorded"
)

// 录像里每一步记着工作台什么样、模型要改什么。这里照做一遍：发给模型的、改成的、排出来的，都得一样。
// 有意改了，加 -update 重录，见 internal/recorded。

type step struct {
	Put, Del     []domain.Stored
	Fresh        bool
	Plans        map[string]*domain.Plan
	Now          string
	Space, About string
	Entry        string
	Changes      []Change
	Big          []bool

	OK         bool
	Why, Tell  string
	Says       []string
	Seen       *Seen
	After      *domain.Diff
	AfterPlans map[string]*domain.Plan

	Brief, Script string
	History       []struct{ Role, Text string }
	Load          [3]float64
	Full          bool

	Fresh2     bool
	Sent, Back string
	Plan       *domain.Plan
	PlanWhy    string

	List, Get   string
	Listed, Got struct {
		OK   bool
		Body json.RawMessage
		Why  string
	}
}

func loosely(v any) any {
	s, ok := v.(string)
	if raw, is := v.(json.RawMessage); is {
		s, ok = string(raw), true
	}
	if !ok {
		s = domain.Encode(v)
	}
	var x any
	if json.Unmarshal([]byte(s), &x) != nil {
		return s
	}
	return x
}

// where 说出头一处不一样在哪
func where(got, want string) string {
	a, b := []rune(got), []rune(want)
	i := 0
	for i < len(a) && i < len(b) && a[i] == b[i] {
		i++
	}
	cut := func(r []rune) string { return string(r[min(len(r), max(0, i-30)):min(len(r), i+60)]) }
	return fmt.Sprintf("\n  现在 …%s\n  录的 …%s", cut(a), cut(b))
}

// canned 不管问什么都回同一句，记下收到的
type canned struct{ back, sent string }

func (c *canned) Talk(_ context.Context, _ string, body []byte, each func([]byte)) error {
	var r request
	if err := json.Unmarshal(body, &r); err != nil {
		return err
	}
	c.sent = *r.Contents[0].Parts[0].Text
	each([]byte(domain.Encode(map[string]any{"candidates": []any{map[string]any{"finishReason": "STOP", "content": content{"model", []part{{Text: &c.back}}}}}})))
	return nil
}

func TestRecorded(t *testing.T) {
	type answer = struct {
		OK   bool
		Body json.RawMessage
		Why  string
	}
	rows := map[string][]domain.Stored{}
	key := func(r domain.Stored) string { return r.Table + " " + r.ID }
	var all []string
	bad := 0
	recorded.Each(t, "testdata/talks.jsonl.gz", func(n int, s step, rec recorded.Step) {
		fail := func(what, got, want string) {
			t.Helper()
			if got == want || recorded.Updating() {
				return
			}
			if bad++; bad > 40 {
				t.Fatal("差得太多，先停")
			}
			t.Errorf("第 %d 步 %s：%s", n, what, where(got, want))
		}
		// same 比两样东西的内容，写法不同不算
		same := func(what string, got, want any) {
			t.Helper()
			if a, b := loosely(got), loosely(want); !reflect.DeepEqual(a, b) {
				fail(what, domain.Encode(a), domain.Encode(b))
			}
		}
		if s.Fresh {
			rows, all = map[string][]domain.Stored{}, nil
		}
		for _, r := range s.Del {
			delete(rows, key(r))
			all = slices.DeleteFunc(all, func(k string) bool { return k == key(r) })
		}
		for _, r := range s.Put {
			if rows[key(r)] == nil {
				all = append(all, key(r))
			}
			rows[key(r)] = []domain.Stored{r}
		}
		var now []domain.Stored
		for _, k := range all {
			now = append(now, rows[k]...)
		}
		wb, err := domain.FromRows(now)
		if err != nil {
			t.Fatal(n, err)
		}
		wb.Plans = s.Plans
		at := domain.At(s.Now)
		space := wb.Spaces.Get(s.Space)

		brief := Brief(wb, space, s.About, at)
		rec.Set("brief", brief)
		fail("发给模型的", brief, s.Brief)

		type line struct{ Role, Text string }
		var history []line
		var mine, theirs []string
		for _, m := range History(wb, s.Space, at, s.Entry) {
			role := map[bool]string{true: "assistant", false: "user"}[m.Mine]
			history = append(history, line{role, m.Text})
			mine = append(mine, role+m.Text)
		}
		for _, m := range s.History {
			theirs = append(theirs, m.Role+m.Text)
		}
		rec.Set("history", history)
		fail("前面聊过的", strings.Join(mine, "\n"), strings.Join(theirs, "\n"))

		old := script(Foldable(wb, s.Space), at)
		rec.Set("script", old)
		fail("要压缩的", old, s.Script)

		w := Weigh(wb, space, s.About, at)
		rec.Set("load", []float64{w.Bench, w.Memory, w.Chat})
		if math.Abs(w.Bench-s.Load[0])+math.Abs(w.Memory-s.Load[1])+math.Abs(w.Chat-s.Load[2]) > 0.01 {
			fail("用量", fmt.Sprint(w), fmt.Sprint(s.Load))
		}

		big := []bool{}
		for _, c := range s.Changes {
			big = append(big, IsBig(wb, s.Space, c))
			if err := c.check(); err != nil && !strings.Contains(err.Error(), "200") {
				t.Errorf("第 %d 步 %s", n, err)
			}
		}
		rec.Set("big", big)
		fail("要不要先看", fmt.Sprint(big), fmt.Sprint(s.Big))

		r := Try(wb, s.Space, s.Entry, s.Changes, at, nil)
		rec.Set("ok", r.OK())
		rec.Set("why", r.Why)
		rec.Set("says", r.Says)
		rec.Set("tell", r.Tell)
		fail("做不成的原因 "+domain.Encode(s.Changes), r.Why, s.Why)
		fail("清单", strings.Join(r.Says, "\n"), strings.Join(s.Says, "\n"))
		fail("说改了什么", r.Tell, s.Tell)
		if r.OK() {
			d := domain.DiffOf(wb, r.Bench)
			rec.Set("seen", r.Seen)
			rec.Set("after", d)
			rec.Set("afterPlans", r.Bench.Plans)
			if s.OK {
				if s.Seen.Memos != nil {
					same("看到的", r.Seen, s.Seen)
				}
				for _, x := range []struct {
					what      string
					got, want []domain.Stored
				}{{"写的行", d.Put, s.After.Put}, {"删的行", d.Del, s.After.Del}} {
					a, b := map[string]any{}, map[string]any{}
					for _, y := range x.got {
						if y.Table != "changes" && y.Table != "meta" {
							a[key(y)] = loosely(y.Body)
						}
					}
					for _, y := range x.want {
						if y.Table != "changes" && y.Table != "meta" {
							b[key(y)] = loosely(strings.Replace(y.Body, `"aliases":[],`, "", 1)) // 空的和没写一样
						}
					}
					same(x.what, a, b)
				}
				if len(r.Bench.Plans)+len(s.AfterPlans) > 0 {
					same("改完的安排", r.Bench.Plans, s.AfterPlans)
				}
			}
		} else {
			rec.Set("seen", nil)
			rec.Set("after", nil)
			rec.Set("afterPlans", nil)
		}

		to := &canned{back: s.Back}
		p, err := Arrange(context.Background(), wb, space, at, to, Default, s.Fresh2)
		why := ""
		if err != nil {
			why = err.Error()
		}
		rec.Set("sent", to.sent)
		rec.Set("planWhy", why)
		rec.Set("plan", p)
		fail("排今天时给的", to.sent, s.Sent)
		fail("没排成的原因", why, s.PlanWhy)
		same("排出来的", p, s.Plan)

		for _, x := range []struct {
			tool, args, name string
			want             answer
		}{{"list", s.List, "listed", s.Listed}, {"get", s.Get, "got", s.Got}} {
			body, err := Look(wb, x.tool, x.args, at)
			if err != nil {
				rec.Set(x.name, map[string]any{"ok": false, "why": err.Error()})
				fail(x.tool, err.Error(), x.want.Why)
			} else {
				rec.Set(x.name, map[string]any{"ok": true, "body": json.RawMessage(body)})
				same(x.tool, body, x.want.Body)
			}
		}
	})
}
