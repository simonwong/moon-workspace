package assistant

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"moon-workspace/internal/domain"
)

// 从 src/ai 搬过来的。bun tests/parity/ai.ts 写下那边每一步发什么、改成什么，这里照做一遍，每一步都得一样。
// 运行：PARITY_AI=那个文件 go test ./internal/assistant -run Parity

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
	return fmt.Sprintf("\n  Go …%s\n  TS …%s", cut(a), cut(b))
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

func TestParity(t *testing.T) {
	path := os.Getenv("PARITY_AI")
	if path == "" {
		t.Skip("没有给题目")
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	in := bufio.NewReaderSize(f, 1<<20)
	rows := map[string][]domain.Stored{}
	key := func(r domain.Stored) string { return r.Table + " " + r.ID }
	var all []string
	bad := 0
	fail := func(n int, what, got, want string) {
		if got != want {
			if bad++; bad <= 40 {
				t.Errorf("第 %d 步 %s：%s", n, what, where(got, want))
			}
		}
	}
	for n := 1; ; n++ {
		line, err := in.ReadString('\n')
		if err != nil {
			t.Logf("%d 步，%d 处不一样", n-1, bad)
			return
		}
		var s step
		if err := json.Unmarshal([]byte(line), &s); err != nil {
			t.Fatal(n, err)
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

		fail(n, "发给模型的", Brief(wb, space, s.About, at), s.Brief)
		var h []string
		for _, m := range s.History {
			h = append(h, m.Role+m.Text)
		}
		var mine []string
		for _, m := range History(wb, s.Space, at, s.Entry) {
			mine = append(mine, map[bool]string{true: "assistant", false: "user"}[m.Mine]+m.Text)
		}
		fail(n, "前面聊过的", strings.Join(mine, "\n"), strings.Join(h, "\n"))
		fail(n, "要压缩的", script(Foldable(wb, s.Space), at), s.Script)
		w := Weigh(wb, space, s.About, at)
		if math.Abs(w.Bench-s.Load[0])+math.Abs(w.Memory-s.Load[1])+math.Abs(w.Chat-s.Load[2]) > 0.01 {
			fail(n, "用量", fmt.Sprint(w), fmt.Sprint(s.Load))
		}
		for i, c := range s.Changes {
			fail(n, "要不要先看", fmt.Sprint(IsBig(wb, s.Space, c)), fmt.Sprint(s.Big[i]))
			if err := c.check(); err != nil && !strings.Contains(err.Error(), "200") {
				t.Errorf("第 %d 步 %s", n, err)
			}
		}
		r := Try(wb, s.Space, s.Entry, s.Changes, at, nil)
		fail(n, "做不成的原因 "+domain.Encode(s.Changes), r.Why, s.Why)
		fail(n, "清单", strings.Join(r.Says, "\n"), strings.Join(s.Says, "\n"))
		fail(n, "说改了什么", r.Tell, s.Tell)
		if r.OK() && s.OK {
			if got, want := loosely(r.Seen), loosely(s.Seen); !reflect.DeepEqual(got, want) && s.Seen.Memos != nil {
				fail(n, "看到的", domain.Encode(got), domain.Encode(want))
			}
			d := domain.DiffOf(wb, r.Bench)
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
				if !reflect.DeepEqual(a, b) {
					fail(n, x.what, domain.Encode(a), domain.Encode(b))
				}
			}
			if a, b := loosely(r.Bench.Plans), loosely(s.AfterPlans); !reflect.DeepEqual(a, b) && len(r.Bench.Plans)+len(s.AfterPlans) > 0 {
				fail(n, "改完的安排", domain.Encode(a), domain.Encode(b))
			}
		}
		to := &canned{back: s.Back}
		p, err := Arrange(context.Background(), wb, space, at, to, Default, s.Fresh2)
		why := ""
		if err != nil {
			why = err.Error()
		}
		fail(n, "排今天时给的", to.sent, s.Sent)
		fail(n, "没排成的原因", why, s.PlanWhy)
		if a, b := loosely(p), loosely(s.Plan); !reflect.DeepEqual(a, b) {
			fail(n, "排出来的", domain.Encode(a), domain.Encode(b))
		}
		for _, x := range []struct {
			tool, args string
			want       struct {
				OK   bool
				Body json.RawMessage
				Why  string
			}
		}{{"list", s.List, s.Listed}, {"get", s.Get, s.Got}} {
			body, err := Look(wb, x.tool, x.args, at)
			if err != nil {
				fail(n, x.tool, err.Error(), x.want.Why)
			} else if a, b := loosely(body), loosely(x.want.Body); !reflect.DeepEqual(a, b) {
				fail(n, x.tool, domain.Encode(a), domain.Encode(b))
			}
		}
	}
}
