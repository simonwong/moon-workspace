package assistant

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	"moon-workspace/internal/domain"
)

var claude = Caller{"c1", "claude-code"}

// alter 照着改，改不成就停
func alter(t *testing.T, wb *domain.Bench, args string) Trial {
	t.Helper()
	wb, id := domain.Knock(wb, wb.Active, "claude-code", "claude-code 来改", domain.Stamp(noon))
	r, _ := Alter(wb, id, args, nil, true, noon)
	if !r.OK() {
		t.Fatal(r.Why)
	}
	return r
}
func refused(t *testing.T, wb *domain.Bench, args, why string) {
	t.Helper()
	if r, _ := Alter(wb, "", args, nil, false, noon); !strings.Contains(r.Why, why) {
		t.Errorf("%s\n  说的是「%s」，该说「%s」", args, r.Why, why)
	}
}
func projectNamed(t *testing.T, wb *domain.Bench, name string) *domain.Project {
	t.Helper()
	for _, p := range wb.Projects.All() {
		if p.Name == name {
			return p
		}
	}
	t.Fatal("没有项目 ", name)
	return nil
}

// 说明里写了的操作和栏，和认得的一样
func TestAlterSchema(t *testing.T) {
	var q struct {
		Properties struct {
			Changes struct {
				MaxItems int
				Items    struct {
					Properties map[string]struct{ Enum []any }
				}
			}
		}
	}
	if err := json.Unmarshal([]byte(alterSchema), &q); err != nil {
		t.Fatal(err)
	}
	all := q.Properties.Changes.Items.Properties
	var said []string
	for _, x := range all["op"].Enum {
		said = append(said, x.(string))
	}
	slices.Sort(said)
	if known := slices.Sorted(maps.Keys(verbs)); !slices.Equal(said, known) || q.Properties.Changes.MaxItems != alterMost {
		t.Errorf("说明里是 %v，认得的是 %v", said, known)
	}
	used := map[string]bool{"op": true}
	for _, v := range verbs {
		for _, k := range strings.Fields(v.must + " " + v.may) {
			used[k] = true
		}
	}
	if a, b := slices.Sorted(maps.Keys(all)), slices.Sorted(maps.Keys(used)); !slices.Equal(a, b) {
		t.Errorf("说明里的栏是 %v，用得上的是 %v", a, b)
	}
}

// 一批新建：后面的用自己起的编号指前面的，做完是一步，一起撤销
func TestAlterBuilds(t *testing.T) {
	d := bench(t)
	r := alter(t, d.wb, `{"changes":[
		{"op":"add_space","id":"s","name":"副业","background":"周末才做"},
		{"op":"add_area","id":"a","name":"网站","space_id":"s"},
		{"op":"add_project","id":"p","name":"云朵相册","kind":"site","space_id":"s","area_id":"a","goal":"上线","priority":"high","memo":"第一段\n第二段","links":[{"url":"github.com/a/b"},{"url":"https://a.com","name":"官网"}]},
		{"op":"add_task","id":"t","title":"画三张草图","project_id":"p","done_when":"三张都画完","due":{"text":"周五前","from":"2026-12-22","to":"2026-12-25"},"state":"open","priority":"medium"},
		{"op":"add_task","title":"等域名","project_id":"p","state":"waiting","wait_for":"小王","wait_until":"2026-12-24"},
		{"op":"add_task","title":"买过相框","space_id":"s","state":"done"},
		{"op":"add_project","name":"老相册","kind":"app","space_id":"s","state":"paused"},
		{"op":"add_memory","text":"周末才有空","space_id":"s"},
		{"op":"add_note","about_id":"t","text":"第一张画好了"},
		{"op":"update_space","id":"s","position":1}
	]}`)
	wb := r.Bench
	p := projectNamed(t, wb, "云朵相册")
	if s := wb.Spaces.Get(p.SpaceID); s.Name != "副业" || s.Background != "周末才做" || wb.SpaceList()[0] != s {
		t.Error(s)
	}
	if wb.Areas.Get(p.AreaID).Name != "网站" || p.Goal != "上线" || p.Priority != domain.High || p.Memo != "第一段\n第二段" || len(p.Links) != 2 || p.Links[1].Name != "官网" {
		t.Error(p)
	}
	draw, wait := taskNamed(wb, "画三张草图"), taskNamed(wb, "等域名")
	if draw.State != domain.Open || draw.Done != "三张都画完" || draw.When.To != "2026-12-25" || draw.Priority != domain.Medium || draw.ProjectID != p.ID {
		t.Error(draw)
	}
	if wait.State != domain.Waiting || wait.Wait.On != "小王" || wait.Wait.Until != "2026-12-24" {
		t.Error(wait)
	}
	if x := taskNamed(wb, "买过相框"); x.State != domain.Done || x.SpaceID != p.SpaceID {
		t.Error(x)
	}
	if projectNamed(t, wb, "老相册").State != domain.Paused || len(wb.MemoriesOf(p.SpaceID)) != 1 {
		t.Error("暂停的项目或者记忆没建成")
	}
	if wb.Active != d.wb.Active {
		t.Error("人被带到别的空间去了")
	}
	// 记的进展归到任务名下，不进对话
	if on := wb.EntriesOf(draw.ID); len(on) != 1 || on[0].Text != "第一张画好了" || on[0].By != "claude-code" {
		t.Error(on)
	}
	if said := wb.SaidIn(p.SpaceID); len(said) != 0 {
		t.Error(said)
	}
	if n := len(wb.Changes) - len(d.wb.Changes); n != 1 {
		t.Errorf("该是一步，却是 %d 步", n)
	}
	back := domain.Apply(wb, domain.Op{Do: "undo"}, domain.Stamp(noon)).Bench
	if back.Spaces.Len() != d.wb.Spaces.Len() || back.Projects.Len() != d.wb.Projects.Len() || back.Tasks.Len() != d.wb.Tasks.Len() {
		t.Error("没有一起撤销")
	}
	if on := back.EntriesOf(draw.ID); len(on) != 0 {
		t.Error("进展还在", on)
	}
}

func TestAlterTask(t *testing.T) {
	d := bench(t)
	one := func(wb *domain.Bench, id, rest string) (*domain.Bench, *domain.Task) {
		t.Helper()
		wb = alter(t, wb, `{"changes":[{"op":"update_task","id":"`+id+`",`+rest+`}]}`).Bench
		return wb, wb.Tasks.Get(id)
	}
	wb, x := one(d.wb, d.hair, `"title":"剪短头发","then":"买洗发水","priority":"high","owner":"ai","due":{"text":"明天","from":"2026-12-23","to":"2026-12-23"},"state":"waiting","wait_for":"理发师"`)
	if x.Say != "剪短头发" || x.Then != "买洗发水" || x.Priority != domain.High || x.Owner != "ai" || x.When == nil || x.State != domain.Waiting {
		t.Error(x)
	}
	// 只改哪天回来问，等的还是那个
	if wb, x = one(wb, d.hair, `"wait_until":"2026-12-30"`); x.Wait.On != "理发师" || x.Wait.Until != "2026-12-30" {
		t.Error(x.Wait)
	}
	if wb, x = one(wb, d.hair, `"state":"open","then":null,"priority":null,"due":null,"first_from":"2026-12-22"`); x.State != domain.Open || x.Then != "" || x.Priority != "" || x.When != nil || x.First == "" {
		t.Error(x)
	}
	if wb, x = one(wb, d.hair, `"first_from":null`); x.First != "" {
		t.Error(x)
	}
	// 换到别的空间的项目里，再拿出来
	over := alter(t, wb, `{"changes":[{"op":"add_project","name":"周报","kind":"ongoing","space_id":"`+d.work+`"}]}`).Bench
	home := projectNamed(t, over, "周报").ID
	if wb, x = one(over, d.hair, `"project_id":"`+home+`"`); x.ProjectID != home || x.SpaceID != d.work {
		t.Error(x)
	}
	if wb, x = one(wb, d.hair, `"project_id":null,"space_id":"`+d.mine+`"`); x.ProjectID != "" || x.SpaceID != d.mine {
		t.Error(x)
	}
	if wb, x = one(wb, d.hair, `"state":"done"`); x.State != domain.Done {
		t.Error(x)
	}
	// 结束了的，恢复和改名一起做
	if wb, x = one(wb, d.hair, `"state":"candidate","title":"再剪一次"`); x.State != domain.Candidate || x.Say != "再剪一次" {
		t.Error(x)
	}
	if wb, x = one(wb, d.hair, `"state":"dropped"`); x.State != domain.GivenUp {
		t.Error(x)
	}
	wb = alter(t, wb, `{"changes":[{"op":"delete_task","id":"`+d.hair+`"}]}`).Bench
	if wb.Tasks.Get(d.hair) != nil {
		t.Error("没删掉")
	}
}

func TestAlterProject(t *testing.T) {
	d := bench(t)
	n := len(d.wb.TasksOf(d.app))
	r := alter(t, d.wb, `{"changes":[{"op":"update_project","id":"`+d.app+`","name":"乙应用","kind":"tool","space_id":"`+d.work+`","stop_when":"没人用","memo":"头一回写","state":"care"}]}`)
	p := r.Bench.Projects.Get(d.app)
	if p.Name != "乙应用" || p.Kind != domain.Tool || p.SpaceID != d.work || p.Stop != "没人用" || p.Memo != "头一回写" || p.State != domain.Care {
		t.Error(p)
	}
	r = alter(t, d.wb, `{"changes":[{"op":"delete_project","id":"`+d.app+`"}]}`)
	if r.Bench.Projects.Get(d.app) != nil || len(r.Bench.TasksOf(d.app)) != 0 || !strings.Contains(r.Says[0], "连同") {
		t.Error(r.Says)
	}
	if back := domain.Apply(r.Bench, domain.Op{Do: "undo"}, domain.Stamp(noon)).Bench; back.Projects.Get(d.app) == nil || len(back.TasksOf(d.app)) != n {
		t.Error("删了撤不回来")
	}
	// 合并空间，里面的跟过去
	r = alter(t, d.wb, `{"changes":[{"op":"delete_space","id":"`+d.work+`","move_to":"`+d.mine+`"},{"op":"arrange_today"}]}`)
	if r.Bench.Spaces.Get(d.work) != nil || taskNamed(r.Bench, "公司机密周报").SpaceID != d.mine || r.Bench.Plans[d.mine].Again == "" {
		t.Error(r.Says)
	}
}

func TestAlterRefuses(t *testing.T) {
	d := bench(t)
	one := func(s string) string { return `{"changes":[{` + s + `}]}` }
	for args, why := range map[string]string{
		`{}`:                          "1 到 50 处",
		`{"changes":[]}`:              "1 到 50 处",
		`{"change":[]}`:               "没有 change 这个参数",
		one(`"op":"undo"`):            "没有这个操作",
		one(`"op":"update_settings"`): "没有这个操作",
		one(`"title":"a"`):            "缺少 op",
		one(`"op":"add_task"`):        "缺少 title",
		one(`"op":"add_task","title":"a","goal":"b"`):                                                "不能写 goal",
		one(`"op":"add_task","title":null`):                                                          "title 不能是 null",
		one(`"op":"add_task","title":3`):                                                             "title 的类型不对",
		one(`"op":"add_task","title":"a","state":"build"`):                                           "任务的 state 只能写",
		one(`"op":"add_task","title":"a","state":"waiting"`):                                         "要写 wait_for",
		one(`"op":"add_task","title":"a","wait_for":"小王"`):                                           "state 就要写 waiting",
		one(`"op":"add_task","title":"a","priority":"normal"`):                                       "priority 只能是 urgent、high、medium、low",
		one(`"op":"add_task","title":"a","first_from":"2026-13-40"`):                                 "2026-01-02 这样",
		one(`"op":"add_task","title":"a","due":{"text":"周五","from":"2026-12-25","to":"2026-12-01"}`): "不能比 to 晚",
		one(`"op":"add_task","title":"a","project_id":"x99"`):                                        "没有编号是 x99 的项目",
		one(`"op":"add_task","id":"` + d.hair + `","title":"a"`):                                     "已经有",
		one(`"op":"update_task","id":"` + d.app + `","title":"a"`):                                   "的任务",
		one(`"op":"update_task","id":"` + d.hair + `"`):                                              "没有要改的",
		one(`"op":"add_project","name":"丙","kind":"game"`):                                           "kind 只能是",
		one(`"op":"add_space","name":"个人"`):                                                          "已经有同名的空间",
		one(`"op":"arrange_today"`):                                                                  "没接 Gemini",
		`{"changes":[{"op":"add_task","title":"买米"},{"op":"delete_task","id":"x99"}]}`:               "第 2 处（delete_task）：没有编号是 x99 的任务。全部都没有改",
	} {
		refused(t, d.wb, args, why)
	}
}

// 外面的 AI 直接改，在对话里留一条，能一起撤销。没接 Gemini 也一样
func TestOutside(t *testing.T) {
	d := bench(t)
	_, to := fake(t)
	to.Disconnect()
	s := open(t, d.wb, to, &drawer{})
	n := s.wb.Tasks.Len()
	body, ok, err := s.Outside(claude, "change", `{"changes":[{"op":"add_task","id":"new1","title":"买牛奶","space_id":"`+d.work+`"},{"op":"update_task","id":"`+d.hair+`","state":"done"}]}`)
	milk := taskNamed(s.wb, "买牛奶")
	if !ok || err != nil || milk == nil || s.wb.Tasks.Get(d.hair).State != domain.Done {
		t.Fatal(body, ok, err)
	}
	if !strings.Contains(body, `"result":"done"`) || !strings.Contains(body, `"ids":{"new1":"`+milk.ID+`"}`) {
		t.Error(body)
	}
	if s.Live != nil || len(s.settled) != 1 || s.settled[0].SpaceID != d.work {
		t.Fatal("没有说一声", s.settled)
	}
	e := s.wb.Entry(s.settled[0].ID)
	if e.By != "claude-code" || e.Text != "claude-code 改了 2 处" || !strings.Contains(e.Tell, "买牛奶") || e.SpaceID != d.work || e.On != "" {
		t.Error(e)
	}
	// 不发给 Gemini：不是你说的，还写着别的空间里的事
	if said := History(s.wb, d.work, noon, ""); strings.Contains(domain.Encode(said), "买牛奶") {
		t.Error(said)
	}
	if s.wb = run(t, s.wb, domain.Op{Do: "undo"}); s.wb.Tasks.Len() != n || s.wb.Tasks.Get(d.hair).State == domain.Done {
		t.Error("没有一起撤销")
	}

	// 有一处做不成，就一处都不改，也不留话
	was := s.wb
	if _, _, err := s.Outside(claude, "change", `{"changes":[{"op":"add_task","title":"买牛奶"},{"op":"delete_task","id":"nope"}]}`); err == nil || s.wb != was {
		t.Error(err)
	}

	// 放手以后不再答
	s.Leave()
	if _, ok, _ := s.Outside(claude, "change", `{"changes":[{"op":"add_task","title":"买牛奶"}]}`); ok || s.wb != was {
		t.Error("放手了还在改")
	}
}

// 应用里的 AI 正等你点头时来改，两边都不耽误
func TestOutsideMeanwhile(t *testing.T) {
	d := bench(t)
	_, to := fake(t, turnOf(use("change_many", `{"changes":[{"do":"delete","id":"`+d.hair+`"}]}`)), turnOf(says("好")...))
	s := open(t, d.wb, to, &drawer{})
	s.ask(d, "理发那条删掉")
	s.line.until(t, s.Waiting)
	if _, _, err := s.Outside(claude, "change", `{"changes":[{"op":"add_task","title":"买牛奶"}]}`); err != nil {
		t.Fatal(err)
	}
	if !s.Waiting() {
		t.Fatal("清单没了")
	}
	s.Decide(true)
	s.line.until(t, func() bool { return !s.Waiting() })
	if taskNamed(s.wb, "买牛奶") == nil || s.wb.Tasks.Get(d.hair) != nil {
		t.Error("有一边没改成")
	}
}

// 已经写了的说明、链接、背景，没看过、看过以后又改了的，都不许整段换掉
func TestOutsideReadsFirst(t *testing.T) {
	d := bench(t)
	memo, links := "原来写的", []domain.Link{{URL: "https://a.com/", Name: "甲"}}
	wb := run(t, d.wb, domain.Op{Do: "edit-project", ID: d.app, Patch: &domain.Patch{Memo: &memo, Links: &links}}, domain.Op{Do: "set-background", ID: d.mine, Background: "原来的背景"})
	_, to := fake(t)
	s := open(t, wb, to, &drawer{})
	try := func(args string) error {
		t.Helper()
		_, _, err := s.Outside(claude, "change", `{"changes":[`+args+`]}`)
		return err
	}
	for _, args := range []string{
		`{"op":"update_project","id":"` + d.app + `","memo":"新的"}`,
		`{"op":"update_project","id":"` + d.app + `","links":[{"url":"https://b.com"}]}`,
		`{"op":"update_space","id":"` + d.mine + `","background":null}`,
	} {
		if err := try(args); err == nil || !strings.Contains(err.Error(), "先用 get") {
			t.Error(args, err)
		}
		if _, _, err := s.Outside(claude, "get", `{"ids":["`+d.app+`","`+d.mine+`"]}`); err != nil {
			t.Fatal(err)
		}
		if err := try(args); err != nil {
			t.Error("看过了还不让换：", err)
		}
		// 别的 AI 看过的不算
		s.wb = wb
		if _, _, err := s.Outside(Caller{"c2", ""}, "change", `{"changes":[`+args+`]}`); err == nil {
			t.Error("没看过也让换了")
		}
		s.eyes, s.wb = nil, wb
	}
	// 看过以后你又改了
	_, _, _ = s.Outside(claude, "get", `{"ids":["`+d.app+`"]}`)
	memo = "你又补了一句"
	s.wb = run(t, s.wb, domain.Op{Do: "edit-project", ID: d.app, Patch: &domain.Patch{Memo: &memo}})
	if err := try(`{"op":"update_project","id":"` + d.app + `","memo":"新的"}`); err == nil {
		t.Error("盖掉了刚写的")
	}
	// 留下的只写网址，名字不丢
	_, _, _ = s.Outside(claude, "get", `{"ids":["`+d.app+`"]}`)
	_, _, err := s.Outside(claude, "change", `{"changes":[{"op":"update_project","id":"`+d.app+`","links":[{"url":"https://a.com/"},{"url":"b.com"}]}]}`)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.wb.Projects.Get(d.app).Links; len(got) != 2 || got[0].Name != "甲" {
		t.Error(got)
	}
}

// 外面的 AI 在别的空间记了一句，在这里说“撤销”不能把它说出来
func TestUndoKeepsSpacesApart(t *testing.T) {
	d := bench(t)
	secret := taskNamed(d.wb, "公司机密周报")
	note := func(about, text string) string {
		return `{"op":"add_note","about_id":"` + about + `","text":"` + text + `"}`
	}
	undo := func(changes string) Trial {
		wb, id := domain.Ask(alter(t, d.wb, `{"changes":[`+changes+`]}`).Bench, d.mine, "撤销", domain.Stamp(noon), "")
		return Try(wb, d.mine, id, []Change{{Do: "undo"}}, noon, nil)
	}
	for _, x := range []string{note(secret.ID, "裁员名单"), note(d.app, "目录好了") + "," + note(secret.ID, "裁员名单")} {
		if r := undo(x); r.OK() || strings.Contains(r.Why, "裁员") {
			t.Error("说出了别的空间的事", r.Tell, r.Why)
		}
	}
	if r := undo(note(d.app, "目录好了")); !r.OK() {
		t.Error("这个空间里的撤不了", r.Why)
	}
}

// 照编号说的，不能因为重名动到别的
func TestAlterByID(t *testing.T) {
	d := bench(t)
	wb := run(t, d.wb, domain.Op{Do: "area", SpaceID: d.mine, Name: "Web"})
	wb = run(t, wb, domain.Op{Do: "area", SpaceID: d.mine, Name: "二"})
	one, two := wb.Areas.All()[0].ID, wb.Areas.All()[1].ID
	wb = run(t, wb, domain.Op{Do: "rename-area", ID: two, Name: "web"})
	r := alter(t, wb, `{"changes":[{"op":"update_project","id":"`+d.app+`","area_id":"`+two+`"}]}`)
	if r.Bench.Projects.Get(d.app).AreaID != two || !strings.Contains(r.Tell, "归入领域「web」") {
		t.Error(r.Tell)
	}
	if x := alter(t, wb, `{"changes":[{"op":"delete_area","id":"`+two+`"}]}`).Bench; x.Areas.Get(one) == nil || x.Areas.Get(two) != nil {
		t.Error("删错了领域")
	}
	// 有个项目正好叫这个任务的编号
	name := strings.ToUpper(d.hair)
	wb = run(t, wb, domain.Op{Do: "edit-project", ID: d.app, Patch: &domain.Patch{Name: &name}})
	if x := alter(t, wb, `{"changes":[{"op":"delete_task","id":"`+d.hair+`"}]}`).Bench; x.Projects.Get(d.app) == nil || x.Tasks.Get(d.hair) != nil {
		t.Error("删成了项目")
	}
}

func TestAlterWaiting(t *testing.T) {
	d := bench(t)
	add := `{"changes":[{"op":"add_task","title":"对账","first_from":"2026-12-22","state":`
	x := taskNamed(alter(t, d.wb, add+`"waiting","wait_for":"小王","wait_until":"2027-02-20"}]}`).Bench, "对账")
	if x.State != domain.Waiting || x.Wait.On != "小王" || x.Wait.Until != "2027-02-20" || x.First == "" {
		t.Error(x, x.Wait)
	}
	refused(t, d.wb, add+`"candidate"}]}`, "不能是 candidate")

	wb := alter(t, d.wb, `{"changes":[{"op":"update_task","id":"`+d.hair+`","state":"waiting","wait_for":"小王","wait_until":"2027-02-20"}]}`).Bench
	wb = alter(t, wb, `{"changes":[{"op":"update_task","id":"`+d.hair+`","wait_for":"小李"}]}`).Bench
	if w := wb.Tasks.Get(d.hair).Wait; w.On != "小李" || w.Until != "2027-02-20" {
		t.Error("没写的日子变了", w)
	}
	refused(t, d.wb, `{"changes":[{"op":"delete_space","id":"`+d.mine+`"},{"op":"add_task","title":"对账"}]}`, "要写 space_id")
}

// 等你点头的那个空间被删了，就不等了，也不留着
func TestOutsideDropsTheSpace(t *testing.T) {
	d := bench(t)
	notes := &drawer{}
	kept := func() string { notes.Lock(); defer notes.Unlock(); return notes.talk }
	_, to := fake(t, turnOf(use("change_many", two)))
	s := open(t, d.wb, to, notes)
	s.ask(d, "排一下")
	s.line.until(t, func() bool { return s.Waiting() && kept() != "" })
	if _, _, err := s.Outside(claude, "change", `{"changes":[{"op":"delete_space","id":"`+d.mine+`"}]}`); err != nil {
		t.Fatal(err)
	}
	if s.Waiting() || s.Live != nil {
		t.Error("还在等", s.Live)
	}
	s.line.until(t, func() bool { return kept() == "" })
}

// 状态说明也看得到全文；自己刚写的，不用再看一遍
func TestOutsideSeesWhatItWrote(t *testing.T) {
	d := bench(t)
	_, to := fake(t)
	links := []domain.Link{{URL: "https://github.com/a/b"}}
	s := open(t, run(t, d.wb, domain.Op{Do: "edit-project", ID: d.app, Patch: &domain.Patch{Links: &links}}, domain.Op{Do: "note-state", Kind: domain.App, State: domain.Build, Text: "我写的"}), to, &drawer{})
	change := func(x string) error {
		_, _, err := s.Outside(claude, "change", `{"changes":[`+x+`]}`)
		return err
	}
	note := func(text string) string { return `{"op":"update_state_note","id":"app.build","text":"` + text + `"}` }
	if err := change(note("换掉")); err == nil {
		t.Error("没看过就换掉了")
	}
	if body, _, _ := s.Outside(claude, "get", `{"ids":["app.build"]}`); !strings.Contains(body, "我写的") {
		t.Error(body)
	}
	if err := change(note("换掉")); err != nil {
		t.Error(err)
	}
	memo := func(text string) string { return `{"op":"update_project","id":"` + d.app + `","memo":"` + text + `"}` }
	for _, x := range []string{"第一稿", "第二稿"} {
		if err := change(memo(x)); err != nil {
			t.Error(err)
		}
	}
	// 只写过说明，链接还是没看过
	if err := change(`{"op":"update_project","id":"` + d.app + `","links":null}`); err == nil {
		t.Error("链接没看过也换掉了")
	}
	if body, _, _ := s.Outside(claude, "get", `{"ids":["`+d.app+`"]}`); strings.Contains(body, "仓库") {
		t.Error("没名字的链接，不该替它起一个", body)
	}
}

func TestCalled(t *testing.T) {
	for in, want := range map[string]string{"claude-code": "claude-code", " \n\u202e": "外面的 AI", strings.Repeat("长", 40): strings.Repeat("长", 24) + "…"} {
		if got := (Caller{Name: in}).called(); got != want {
			t.Errorf("%q 叫成了 %q", in, got)
		}
	}
}
