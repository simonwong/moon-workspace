package assistant

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"moon-workspace/internal/domain"
	"moon-workspace/internal/gemini"
)

var noon = time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)

type desk struct {
	wb                    *domain.Bench
	work, mine, app, hair string
}

func run(t *testing.T, wb *domain.Bench, ops ...domain.Op) *domain.Bench {
	t.Helper()
	for _, op := range ops {
		r := domain.Apply(wb, op, domain.Stamp(noon))
		if r.Refused {
			t.Fatal(r.Tell)
		}
		wb = r.Bench
	}
	return wb
}
func taskNamed(wb *domain.Bench, say string) *domain.Task {
	for _, t := range wb.Tasks.All() {
		if t.Say == say {
			return t
		}
	}
	return nil
}

// bench：工作里一件；个人里一个 APP 和一个独立任务
func bench(t *testing.T) desk {
	var d desk
	wb := run(t, domain.Empty(), domain.Op{Do: "space", Name: "工作"})
	d.work = wb.Active
	wb = run(t, wb, domain.Op{Do: "task", SpaceID: d.work, Draft: &domain.Draft{Say: "公司机密周报"}, Text: "公司机密周报要写"}, domain.Op{Do: "space", Name: "个人"})
	d.mine = wb.Active
	wb = run(t, wb, domain.Op{Do: "project", SpaceID: d.mine, Name: "甲应用", Kind: domain.App, First: &domain.Draft{Say: "补上邮箱"}, Text: "做甲应用"},
		domain.Op{Do: "task", SpaceID: d.mine, Draft: &domain.Draft{Say: "剪头发"}})
	d.wb, d.app, d.hair = wb, wb.Projects.All()[0].ID, taskNamed(wb, "剪头发").ID
	return d
}

// google 是假的 Gemini：按顺序给出准备好的回答，并记下收到了什么
type google struct {
	sync.Mutex
	turns []reply
	got   []request
	gone  int
	base  string
}
type reply struct {
	parts  []part
	end    string
	status int
	body   string
	hang   bool
}

func says(s ...string) (out []part) {
	for _, x := range s {
		out = append(out, part{Text: &x})
	}
	return out
}

var calls int

func use(name, args string) part {
	calls++
	return part{Call: &call{ID: fmt.Sprint("k", calls), Name: name, Args: json.RawMessage(args)}, Sign: "sig"}
}
func turnOf(ps ...part) reply { return reply{parts: ps, end: "STOP"} }

func (g *google) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	var q request
	_ = json.Unmarshal(body, &q)
	g.Lock()
	g.got = append(g.got, q)
	x := reply{status: 500, body: `{"error":{"code":500,"message":"没有准备这一轮"}}`}
	if len(g.turns) > 0 {
		x, g.turns = g.turns[0], g.turns[1:]
	}
	n := len(g.got)
	g.Unlock()
	if x.status != 0 {
		w.WriteHeader(x.status)
		_, _ = io.WriteString(w, x.body)
		return
	}
	event := func(end string, ps ...part) {
		c := map[string]any{"content": content{"model", ps}}
		m := map[string]any{"candidates": []any{c}}
		if end != "" {
			c["finishReason"] = end
			m["usageMetadata"] = map[string]any{"promptTokenCount": 1000 + n}
		}
		fmt.Fprintf(w, "data: %s\n\n", domain.Encode(m))
		w.(http.Flusher).Flush()
	}
	if x.hang {
		event("", says("说到一半")...)
		<-r.Context().Done()
		g.Lock()
		g.gone++
		g.Unlock()
		return
	}
	for i, p := range x.parts {
		end := ""
		if i == len(x.parts)-1 {
			end = x.end
		}
		event(end, p)
	}
}

type pocket struct{ key string }

func (p *pocket) Get() (string, error) {
	if p.key == "" {
		return "", gemini.ErrNoKey
	}
	return p.key, nil
}
func (p *pocket) Set(k string) error { p.key = k; return nil }
func (p *pocket) Delete() error      { p.key = ""; return nil }

func fake(t *testing.T, turns ...reply) (*google, *gemini.Gemini) {
	g := &google{turns: turns}
	s := httptest.NewServer(g)
	t.Cleanup(func() { s.CloseClientConnections(); s.Close() })
	g.base = s.URL
	return g, gemini.New(s.URL, &pocket{"k"}, http.DefaultTransport)
}

// line 是主线：别处排进来的事，在测试里一件一件做
type line chan func()

func (l line) post(f func()) { l <- f }
func (l line) until(t *testing.T, ok func() bool) {
	t.Helper()
	late := time.After(5 * time.Second)
	for !ok() {
		select {
		case f := <-l:
			f()
		case <-time.After(5 * time.Millisecond):
		case <-late:
			t.Fatal("等了 5 秒还没等到")
		}
	}
}

type chat struct {
	*Conversation
	line   line
	wb     *domain.Bench
	id     string
	heard  []Talk
	counts []int
}

func (c *chat) last() Talk {
	if len(c.heard) == 0 {
		return Talk{}
	}
	return c.heard[len(c.heard)-1]
}
func (c *chat) asks() (n int) {
	for _, t := range c.heard {
		if t.State == Asking {
			n++
		}
	}
	return n
}

// end 等它答完。decide 是每次看到清单以后怎么选
func (c *chat) end(t *testing.T, decide func() bool) Talk {
	t.Helper()
	for {
		c.line.until(t, func() bool { return c.last().State != Running })
		if c.last().State != Asking {
			return c.last()
		}
		if decide == nil {
			t.Fatal("没想到要点头", c.last())
		}
		c.Decide(decide())
	}
}
func yes() bool    { return true }
func refuse() bool { return false }

func speak(t *testing.T, to Model, d desk, text string, more Job) *chat {
	wb, id := domain.Ask(d.wb, d.mine, text, domain.Stamp(noon), "")
	c := &chat{line: make(line, 1000), wb: wb, id: id}
	eyes := SeenOf(wb, d.mine, "")
	more.Model, more.Text = Default, text
	more.System, more.History = Brief(wb, wb.Spaces.Get(d.mine), "", noon), History(wb, d.mine, noon, id)
	more.Preview = func(cs []Change) Trial { return Try(c.wb, d.mine, id, cs, noon, &eyes) }
	more.Change = func(cs []Change) Outcome {
		r := more.Preview(cs)
		if r.OK() {
			c.wb, eyes = r.Bench, r.Seen
			return Outcome{OK: true, Tell: r.Tell}
		}
		return Outcome{Why: r.Why}
	}
	more.IsBig = func(x Change) bool { return IsBig(c.wb, d.mine, x) }
	more.Counted = func(n int) { c.counts = append(c.counts, n) }
	c.Conversation = Start(more, to, c.line.post, func(x Talk) { c.heard = append(c.heard, x) })
	return c
}
func same(t *testing.T, got, want Talk) {
	t.Helper()
	if got.State != want.State || got.Text != want.Text || got.Why != want.Why {
		t.Errorf("得到 %+v，应当是 %+v", got, want)
	}
}

const two = `{"changes":[{"do":"finish","id":"剪头发"},{"do":"add_task","project":"甲应用","say":"截三张图"}]}`

func TestAsk(t *testing.T) {
	d := bench(t)
	g, to := fake(t, turnOf(says("先补", "邮箱。")...))
	c := speak(t, to, d, "先做哪件？", Job{})
	same(t, c.end(t, nil), Talk{State: Finished, Text: "先补邮箱。"})
	if len(c.wb.Changes) != len(d.wb.Changes) {
		t.Error("只是问，不该改")
	}
	q := g.got[0]
	if last := q.Contents[len(q.Contents)-1]; last.Role != "user" || *last.Parts[0].Text != "先做哪件？" {
		t.Error(last)
	}
	if all := domain.Encode(q); !strings.Contains(all, "甲应用") || strings.Contains(all, "机密") || q.Config.Thinking.Level != "MEDIUM" {
		t.Error("带的内容不对")
	}
}

func TestChangeOne(t *testing.T) {
	d := bench(t)
	g, to := fake(t, turnOf(use("change", `{"do":"finish","id":"剪头发"}`)), turnOf(says("还剩甲应用。")...))
	c := speak(t, to, d, "头发剪了", Job{})
	same(t, c.end(t, nil), Talk{State: Finished, Text: "还剩甲应用。"})
	if c.wb.Tasks.Get(d.hair).State != domain.Done {
		t.Error("没改成")
	}
	// 工具的结果和思考签名都要还给模型
	back := domain.Encode(g.got[1].Contents)
	if !strings.Contains(back, `"thoughtSignature":"sig"`) || !strings.Contains(back, "完成「剪头发」") {
		t.Error(back)
	}
	// 用量只数第一轮，后面带着工具结果的不算
	if !slices.Equal(c.counts, []int{1001}) {
		t.Error(c.counts)
	}
}

func TestList(t *testing.T) {
	d := bench(t)
	list := turnOf(append(says("这样改："), use("change_many", two))...)
	t.Run("点头才生效", func(t *testing.T) {
		_, to := fake(t, list, turnOf(says("好了。")...))
		c := speak(t, to, d, "都排上", Job{})
		same(t, c.end(t, yes), Talk{State: Finished, Text: "这样改：\n好了。"})
		i := slices.IndexFunc(c.heard, func(x Talk) bool { return x.State == Asking })
		if a := c.heard[i]; a.Text != "这样改：" || !slices.Equal(a.Changes, []string{"完成「剪头发」", "甲应用：加候选任务「截三张图」"}) {
			t.Error(a)
		}
		if c.wb.Tasks.Get(d.hair).State != domain.Done || len(c.wb.TasksOf(d.app)) != 2 {
			t.Error("没改成")
		}
	})
	t.Run("不用", func(t *testing.T) {
		g, to := fake(t, list, turnOf(says("那先不动。")...), list, turnOf(says("")...))
		c := speak(t, to, d, "都排上", Job{})
		same(t, c.end(t, refuse), Talk{State: Finished, Text: "这样改：\n那先不动。"})
		if len(g.got) != 2 || !strings.Contains(domain.Encode(g.got[1].Contents), "User declined") {
			t.Error("模型该知道被拒绝")
		}
		c = speak(t, to, d, "都排上", Job{})
		same(t, c.end(t, refuse), Talk{State: Finished, Text: "这样改：\n没有改动。"})
		if len(c.wb.Changes) != len(d.wb.Changes) {
			t.Error("不该改")
		}
	})
	t.Run("没答复就停下，也算不用", func(t *testing.T) {
		_, to := fake(t, list)
		c := speak(t, to, d, "都排上", Job{})
		c.line.until(t, func() bool { return c.asks() == 1 })
		c.Stop()
		same(t, c.last(), Talk{State: Finished, Text: "这样改：\n没有改动。"})
	})
	t.Run("过时了", func(t *testing.T) {
		_, to := fake(t, list, turnOf(says("")...))
		c := speak(t, to, d, "都排上", Job{})
		got := c.end(t, func() bool { c.wb = run(t, c.wb, domain.Op{Do: "drop-task", ID: d.hair}); return true })
		if !strings.HasPrefix(got.Text, "这样改：\n没有改动：") || len(c.wb.TasksOf(d.app)) != 1 {
			t.Error(got)
		}
	})
	t.Run("说了不用，不能绕过清单；重新列了又点头，不再说没有改动", func(t *testing.T) {
		_, to := fake(t, list, turnOf(use("change", `{"do":"finish","id":"剪头发"}`)), turnOf(says("那先不动。")...))
		c := speak(t, to, d, "都排上", Job{})
		c.end(t, refuse)
		if len(c.wb.Changes) != len(d.wb.Changes) {
			t.Error("绕过去了")
		}
		_, to = fake(t, turnOf(use("change_many", two)), turnOf(use("change_many", `{"changes":[{"do":"finish","id":"剪头发"}]}`)), turnOf(says("")...))
		c = speak(t, to, d, "都排上", Job{})
		n := 0
		same(t, c.end(t, func() bool { n++; return n > 1 }), Talk{State: Finished})
		if c.wb.Tasks.Get(d.hair).State != domain.Done {
			t.Error("没改成")
		}
	})
	t.Run("两张清单一张一张问", func(t *testing.T) {
		for _, say := range [][]bool{{true, false}, {false, true}, {true, true}} {
			_, to := fake(t, turnOf(use("change_many", two), use("change_many", `{"changes":[{"do":"add_task","say":"买牛奶"},{"do":"add_task","say":"买面包"}]}`)), turnOf(says("好。")...))
			c := speak(t, to, d, "都排上", Job{})
			n := 0
			c.end(t, func() bool { n++; return say[n-1] })
			if (c.wb.Tasks.Get(d.hair).State == domain.Done) != say[0] || (taskNamed(c.wb, "买牛奶") != nil) != say[1] {
				t.Error(say)
			}
		}
	})
	t.Run("做不成的退回去重列", func(t *testing.T) {
		g, to := fake(t, turnOf(use("change_many", `{"changes":[{"do":"add_link","id":"甲应用","url":"不是网址"},{"do":"add_task","say":"买牛奶"}]}`)), list, turnOf(says("好了。")...))
		c := speak(t, to, d, "都排上", Job{})
		c.end(t, yes)
		if c.asks() != 1 || !strings.Contains(domain.Encode(g.got[1].Contents), "「不是网址」不是网址") {
			t.Error("该退回去")
		}
	})
	t.Run("清单等着时你改了说明，点头也不会盖掉", func(t *testing.T) {
		d := d
		memo := "旧的"
		d.wb = run(t, d.wb, domain.Op{Do: "edit-project", ID: d.app, Patch: &domain.Patch{Memo: &memo}})
		_, to := fake(t, turnOf(use("change_many", `{"changes":[{"do":"edit_project","id":"甲应用","memo":"AI 写的"},{"do":"finish","id":"剪头发"}]}`)), turnOf(says("。")...))
		c := speak(t, to, d, "改写说明，头发剪了", Job{})
		fresh := "我刚写的"
		got := c.end(t, func() bool {
			c.wb = run(t, c.wb, domain.Op{Do: "edit-project", ID: d.app, Patch: &domain.Patch{Memo: &fresh}})
			return true
		})
		if !strings.Contains(got.Text, "没有改动") || c.wb.Projects.Get(d.app).Memo != fresh || c.wb.Tasks.Get(d.hair).State != domain.Open {
			t.Error(got)
		}
	})
}

func TestBig(t *testing.T) {
	d := bench(t)
	t.Run("删空间只有一处也先看", func(t *testing.T) {
		g, to := fake(t, turnOf(use("change", `{"do":"remove_space","id":"工作"}`)), turnOf(use("change_many", `{"changes":[{"do":"remove_space","id":"工作"}]}`)), turnOf(says("删了")...))
		c := speak(t, to, d, "把工作空间删了", Job{})
		c.end(t, yes)
		if c.asks() != 1 || !strings.Contains(domain.Encode(g.got[1].Contents), "先给用户看") || c.wb.Spaces.Get(d.work) != nil {
			t.Error("不对")
		}
	})
	t.Run("结束会放弃任务的项目先看", func(t *testing.T) {
		_, to := fake(t, turnOf(use("change", `{"do":"set_state","id":"甲应用","state":"dropped"}`)), turnOf(use("change_many", `{"changes":[{"do":"set_state","id":"甲应用","state":"dropped"}]}`)), turnOf(says("。")...))
		c := speak(t, to, d, "甲应用不做了", Job{})
		c.end(t, yes)
		i := slices.IndexFunc(c.heard, func(x Talk) bool { return x.State == Asking })
		if !slices.Equal(c.heard[i].Changes, []string{"终止 甲应用，放弃剩下的 1 个任务"}) || !domain.IsEnded(c.wb.Projects.Get(d.app)) {
			t.Error(c.heard)
		}
	})
	t.Run("拆开多次改绕不过清单", func(t *testing.T) {
		_, to := fake(t, turnOf(use("change", `{"do":"finish","id":"剪头发"}`), use("change", `{"do":"set_state","id":"甲应用","state":"paused"}`)), turnOf(says("先这样。")...))
		c := speak(t, to, d, "都弄了", Job{})
		c.end(t, nil)
		if c.wb.Tasks.Get(d.hair).State != domain.Done || c.wb.Projects.Get(d.app).State != domain.Build {
			t.Error("只该改一处")
		}
	})
	t.Run("写法不对的，说清哪里不对", func(t *testing.T) {
		g, to := fake(t, turnOf(use("change", `{"do":"fly"}`), use("change", `{"do":"finish","id":3}`), use("change_many", `{"changes":[]}`), use("shout", `{}`)), turnOf(says("好")...))
		c := speak(t, to, d, "飞", Job{})
		c.end(t, nil)
		for _, why := range []string{"没有「fly」这种改法", "id 的类型不对", "1 到 20 处", "没有 shout"} {
			if !strings.Contains(domain.Encode(g.got[1].Contents), why) {
				t.Error(why, domain.Encode(g.got[1].Contents))
			}
		}
	})
}

func TestResume(t *testing.T) {
	d := bench(t)
	g, to := fake(t, turnOf(append(says("两件："), use("change_many", two))...))
	first := speak(t, to, d, "排一下", Job{})
	first.line.until(t, func() bool { return first.asks() == 1 })
	var p Paused
	if err := json.Unmarshal([]byte(domain.Encode(first.Pause())), &p); err != nil {
		t.Fatal(err)
	}
	first.Leave()
	g.turns = []reply{turnOf(says("都好了。")...)}
	c := speak(t, to, d, "排一下", Job{Paused: &p})
	same(t, c.end(t, yes), Talk{State: Finished, Text: "两件：\n都好了。"})
	if len(c.wb.TasksOf(d.app)) != 2 || len(g.got) != 2 || !strings.Contains(domain.Encode(g.got[1].Contents), `"thoughtSignature":"sig"`) {
		t.Error("该接着点头，只做一次")
	}
	// 退出以前改过的，接着说时不能再直接改；没话说时回的那个句号不拿出来
	g.turns = []reply{turnOf(use("change", `{"do":"finish","id":"剪头发"}`)), turnOf(says("说完了。")...), turnOf(says("。")...)}
	c = speak(t, to, d, "接着说", Job{Changed: true, Said: "先前说的。"})
	same(t, c.end(t, nil), Talk{State: Finished, Text: "先前说的。\n说完了。"})
	if len(c.wb.Changes) != len(d.wb.Changes) {
		t.Error("不该再改")
	}
	c = speak(t, to, d, "接着说", Job{Changed: true, Said: "先前说的。"})
	same(t, c.end(t, nil), Talk{State: Finished, Text: "先前说的。"})
}

func TestCutOff(t *testing.T) {
	d := bench(t)
	for _, x := range []struct{ end, why string }{{"SAFETY", errFiltered.Error()}, {"MAX_TOKENS", errTooLong.Error()}, {"", errBroken.Error()}} {
		_, to := fake(t, reply{parts: says("说到一半"), end: x.end})
		same(t, speak(t, to, d, "讲讲", Job{}).end(t, nil), Talk{State: Failed, Text: "说到一半", Why: x.why})
	}
	_, to := fake(t, reply{status: 429, body: `{"error":{"code":429,"message":"quota"}}`})
	same(t, speak(t, to, d, "在吗", Job{}).end(t, nil), Talk{State: Failed, Why: "用得太频繁或额度已用完，稍后再试"})
	g, to := fake(t, reply{hang: true})
	c := speak(t, to, d, "讲讲", Job{})
	c.line.until(t, func() bool { return c.last().Text != "" })
	c.Stop()
	same(t, c.last(), Talk{State: Finished, Text: "说到一半"})
	c.line.until(t, func() bool { g.Lock(); defer g.Unlock(); return g.gone == 1 })
}

func chatter(wb *domain.Bench, space string, n int) *domain.Bench {
	for i := range n {
		var id string
		wb, id = domain.Ask(wb, space, fmt.Sprint("随便聊聊", i), domain.Stamp(noon), "")
		wb = domain.Answered(wb, id, fmt.Sprint("回答", i), "")
	}
	return wb
}

func TestCompress(t *testing.T) {
	d := bench(t)
	wb := chatter(d.wb, d.mine, 10)
	wb = domain.Condense(wb, d.mine, &domain.Digest{Text: "旧摘要", Upto: d.wb.Entries[len(d.wb.Entries)-1].ID, Count: 3})
	old := Foldable(wb, d.mine)
	g, to := fake(t, turnOf(says("定了先补", "邮箱")...), reply{status: 429, body: "{}"}, turnOf(says("")...), reply{parts: says("定了先"), end: "SAFETY"}, turnOf(says("无。")...))
	do := func(wb *domain.Bench) (*domain.Digest, error) {
		return Compress(context.Background(), wb, d.mine, noon, to, Default)
	}
	got, err := do(wb)
	if err != nil || *got != (domain.Digest{Text: "定了先补邮箱", Upto: old[len(old)-1].ID, Count: 3 + len(old)}) {
		t.Fatal(got, err)
	}
	sent := domain.Encode(g.got[0])
	if !strings.Contains(sent, "旧摘要") || !strings.Contains(sent, "随便聊聊0") || strings.Contains(sent, "随便聊聊9") || strings.Contains(sent, "机密") || g.got[0].Tools != nil {
		t.Error(sent)
	}
	// 都压过了，就不再去问
	if again, err := do(domain.Condense(wb, d.mine, got)); again != nil || err != nil || len(g.got) != 1 {
		t.Error(again, err)
	}
	for _, why := range []string{"稍后再试", "没有压出摘要", "内容审核"} {
		if _, err := do(wb); err == nil || !strings.Contains(err.Error(), why) {
			t.Error(why, err)
		}
	}
	if got, err := do(wb); err != nil || got.Text != "" {
		t.Error(got, err)
	}
}

func TestCovers(t *testing.T) {
	for op, by := range covers {
		if !slices.Contains(doable, by) {
			t.Error(op, by)
		}
	}
	// 说明里的名单和认的一样
	var all []struct {
		Functions []struct {
			Schema struct {
				Properties struct {
					Do struct {
						Enum []string `json:"enum"`
					} `json:"do"`
				} `json:"properties"`
			} `json:"parametersJsonSchema"`
		} `json:"functionDeclarations"`
	}
	if err := json.Unmarshal([]byte(tools), &all); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(all[0].Functions[0].Schema.Properties.Do.Enum, doable) {
		t.Error("tools.json 里能做的和代码里的不一样")
	}
}

// drawer 是本机存东西的地方
type drawer struct {
	sync.Mutex
	model, talk string
}

func (d *drawer) Model() (string, error)   { return d.model, nil }
func (d *drawer) SetModel(id string) error { d.model = id; return nil }
func (d *drawer) Talk() (string, error)    { d.Lock(); defer d.Unlock(); return d.talk, nil }
func (d *drawer) KeepTalk(b string) error  { d.Lock(); defer d.Unlock(); d.talk = b; return nil }

type stage struct {
	*Assistant
	line    line
	wb      *domain.Bench
	settled []Live
}

func open(t *testing.T, wb *domain.Bench, keys Keys, notes Notes) *stage {
	s := &stage{line: make(line, 1000), wb: wb}
	s.Assistant = New(Host{
		Bench: func() *domain.Bench { return s.wb }, Commit: func(wb *domain.Bench) { s.wb = wb }, Settled: func(l Live) { s.settled = append(s.settled, l) },
		Saved: func() {}, Changed: func() {}, Post: s.line.post, Now: func() time.Time { return noon },
	}, keys, notes)
	s.line.until(t, func() bool { return s.Link != Unsure })
	return s
}
func (s *stage) ask(d desk, text string) string {
	wb, id := domain.Ask(s.wb, d.mine, text, domain.Stamp(noon), "")
	s.wb = wb
	s.Start(id, d.mine, "")
	return id
}

func TestAssistant(t *testing.T) {
	d := bench(t)
	notes := &drawer{}
	kept := func() string { notes.Lock(); defer notes.Unlock(); return notes.talk }
	g, to := fake(t, turnOf(append(says("两件："), use("change_many", two))...))
	s := open(t, d.wb, to, notes)
	id := s.ask(d, "排一下")
	s.line.until(t, func() bool { return s.Waiting() && strings.Contains(kept(), "paused") })
	s.Leave()

	// 重开以后，清单还在，点头就改；答完了不再留着
	g.turns = []reply{turnOf(says("都好了。")...)}
	s = open(t, s.wb, to, notes)
	s.line.until(t, s.Waiting)
	s.Decide(true)
	if !s.Acting {
		t.Error("该看得出刚改过")
	}
	s.line.until(t, func() bool { return s.Live == nil && kept() == "" })
	if e := s.wb.Entry(id); e.Reply != "两件：\n都好了。" || !strings.Contains(e.Tell, "剪头发") {
		t.Error(e)
	}

	// 不用的，写明没有改动，也不留着
	g.turns = []reply{turnOf(use("change_many", `{"changes":[{"do":"add_task","say":"买牛奶"},{"do":"add_task","say":"买面包"}]}`)), {hang: true}}
	id = s.ask(d, "再加")
	s.line.until(t, s.Waiting)
	s.Decide(false)
	if e := s.wb.Entry(id); e.Reply != none {
		t.Error(e)
	}
	s.line.until(t, func() bool { return s.Live.Talk.Text != "" })
	s.Stop()
	s.line.until(t, func() bool { return kept() == "" })

	// 没答完的记下原因，能再来
	g.turns = []reply{{status: 500, body: "{}"}, turnOf(says("好")...)}
	id = s.ask(d, "在吗")
	s.line.until(t, func() bool { return s.Live.Talk.State == Failed })
	if e := s.wb.Entry(id); e.Cut != "Google 暂时不可用，稍后再试" {
		t.Error(e)
	}
	s.Start(id, d.mine, "")
	s.line.until(t, func() bool { return s.Live == nil })
	if e := s.wb.Entry(id); e.Cut != "" || e.Reply != "好" {
		t.Error(e)
	}

	// 以前网页版存下的，清单接不上，话接着问
	wb, old := domain.Ask(s.wb, d.mine, "早先的", domain.Stamp(noon), "")
	past := &drawer{}
	past.talk = fmt.Sprintf(`{"id":%q,"spaceId":%q,"at":%d,"asked":%q,"said":"说了一半","paused":{"messages":[{"id":"1"}],"resume":{}},"by":"0.1 2"}`, old, d.mine, noon.UnixMilli(), domain.Stamp(noon))
	g.turns = []reply{turnOf(says("接着答的")...)}
	s = open(t, wb, to, past)
	s.line.until(t, func() bool { return s.wb.Entry(old).Reply != "" })
	if e := s.wb.Entry(old); e.Reply != "接着答的" {
		t.Error(e)
	}
}

// 清单还没点头就接着说：上一句已经说出来的，它要看得到
func TestTalkOverList(t *testing.T) {
	d := bench(t)
	g, to := fake(t, turnOf(append(says("我打算改这两件"), use("change_many", two))...), turnOf(says("好")...))
	s := open(t, d.wb, to, &drawer{})
	s.ask(d, "排一下")
	s.line.until(t, s.Waiting)
	s.ask(d, "先别动，我再想想")
	s.line.until(t, func() bool { return !s.Busy() })
	g.Lock()
	defer g.Unlock()
	if got := domain.Encode(g.got[len(g.got)-1].Contents); !strings.Contains(got, "我打算改这两件") {
		t.Error("上一句的回答没带上：", got)
	}
}

// 换了一份数据以后，后台还在问的要断开，也不再回话
func TestLeaveStopsAsking(t *testing.T) {
	d := bench(t)
	g, to := fake(t, reply{hang: true})
	s := open(t, d.wb, to, &drawer{})
	s.Arrange(d.mine, false, func(*domain.Plan, string) { t.Error("已经放手，不该再回话") })
	s.line.until(t, func() bool { g.Lock(); defer g.Unlock(); return len(g.got) == 1 })
	s.Leave()
	s.Leave() // 退出时会再来一次
	s.line.until(t, func() bool { g.Lock(); defer g.Unlock(); return g.gone == 1 })
}
