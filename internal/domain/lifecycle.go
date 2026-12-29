package domain

import "slices"

// Kind 是项目的类型，只决定提议什么。
type Kind string

// State 是项目的状态。哪种类型都是这六个，哪个都能直接换到哪个。
type State string

const (
	App     Kind = "app"
	Site    Kind = "site"
	Tool    Kind = "tool"
	Ongoing Kind = "ongoing"
	Other   Kind = "other"

	Build     State = "build"
	Iterate   State = "iterate"
	Care      State = "care"
	Paused    State = "paused"
	Completed State = "completed"
	Dropped   State = "dropped"
)

// KindList 是选类型时的先后。
var KindList = []Kind{App, Site, Tool, Ongoing, Other}

// Kinds 是各类型怎么叫。
var Kinds = map[Kind]string{App: "APP", Site: "站点", Tool: "工具", Ongoing: "长期", Other: "其他"}

// Await 是做完以后还得等结果的几件事：等什么、几天后来问、结果怎么说。Yes 是这件完了，No 是得接着做。
type Await struct {
	On   string
	Days int
	Yes  string
	No   string
}

// Awaits 见 Await。
var Awaits = map[string]Await{
	"review": {"商店审核", 2, "通过了", "被拒，接着改"},
	"index":  {"搜索引擎收录", 28, "收录了", "没收录，接着查"},
	"effect": {"搜索表现", 28, "有效果", "没效果，接着改"},
}

// Draft 是还没成为任务的一件事。
type Draft struct {
	Say string `json:"say"`
	// Done 是完成标准
	Done  string `json:"done,omitempty"`
	Owner string `json:"owner,omitempty"`
	Why   string `json:"why,omitempty"`
	// Awaits 是做完它还要等什么结果
	Awaits string `json:"awaits,omitempty"`
	// Ships 是做成了，第一版就出来了：开发进到迭代
	Ships    bool     `json:"ships,omitempty"`
	When     *When    `json:"when,omitempty"`
	Aliases  []string `json:"aliases,omitempty"`
	Priority Priority `json:"priority,omitempty"`
	Then     string   `json:"then,omitempty"`
}

// StateInfo 说一个状态是什么样子。
type StateInfo struct {
	ID   State
	Name string
	// Means 说这时候是什么样子，该做什么。给你看，也给 AI 看；你可以在 Mindset 里改写
	Means string
	// Propose 是手上空出来时提议什么，轮着来。{name} 会换成项目名
	Propose []Draft
}

const (
	// QuietDays：开发中的，回放 12 个仓库的提交，30 天没动静问一句，误判最少；已经在用的不拿没动静当停
	QuietDays = 30
	// CareDays 是维护中的，多久问一次
	CareDays = 30
)

var (
	scope    = Draft{Say: "确定 {name} 下一版的范围", Done: "写下要改的一两处，其余明确不做"}
	begin    = Draft{Say: "确定 {name} 接下来要做的一件事", Done: "写成一件能做完的任务"}
	submit   = Draft{Say: "提交 {name} 到商店审核", Done: "后台显示等待审核", Awaits: "review", Ships: true}
	release  = Draft{Say: "发布 {name} 的一个可用版本", Done: "换一个空目录，按 README 能跑通", Ships: true}
	index    = Draft{Say: "提交 {name} 给搜索引擎收录", Done: "站点地图已提交", Awaits: "index"}
	improve  = Draft{Say: "挑出 {name} 最该改进的一页并更新", Done: "改动已上线，更新日期同步修改", Awaits: "effect"}
	outreach = Draft{Say: "给 {name} 发一批外链", Done: "记下发在哪几个地方"}
	deploy   = Draft{Say: "把 {name} 部署上线", Done: "正式域名可以访问", Ships: true}
)

func states(build, iterate StateInfo) []StateInfo {
	build.ID, iterate.ID, iterate.Name = Build, Iterate, "迭代"
	if build.Name == "" {
		build.Name = "开发"
	}
	return []StateInfo{
		build, iterate,
		{ID: Care, Name: "维护", Means: "差不多了，没什么新功能。每月看一眼，出了问题或有了新想法再动。"},
		{ID: Paused, Name: "暂停", Means: "先放着。不提议，也不来问。"},
		{ID: Completed, Name: "完结", Means: "目标达到了，不再投入。需要时可以重新开始。"},
		{ID: Dropped, Name: "终止", Means: "没做成，或者不值得再做，到此为止。"},
	}
}

// States 是各类型的六个状态。表就是数据，docs/two-layer.md 里写着同一份。
var States = map[Kind][]StateInfo{
	App: states(
		StateInfo{Means: "把第一版做出来。只做定好的范围，审核通过、别人能下载了，就进到迭代。", Propose: []Draft{submit}},
		StateInfo{Means: "已经上架，还在加东西。看用的人怎么说，一次只定一版的范围。", Propose: []Draft{scope, submit}},
	),
	Site: states(
		StateInfo{Means: "把网站做到能上线。内容够看就行，正式域名能打开，就进到迭代。", Propose: []Draft{deploy}},
		StateInfo{Means: "已经上线，还在长。一次只挑一批页面改，改完等几周看效果；隔一阵发一批外链。", Propose: []Draft{improve, outreach, index}},
	),
	Tool: states(
		StateInfo{Means: "做到自己能用。换一个空目录按 README 能跑通，就进到迭代。", Propose: []Draft{release}},
		StateInfo{Means: "已经在用，还在改。记下不顺手的地方，攒够了改一版。", Propose: []Draft{scope, release}},
	),
	// 没有终点，只能由你结束
	Ongoing: states(
		StateInfo{Means: "刚起步，先定一件能做完的事。", Propose: []Draft{begin}},
		StateInfo{Means: "一直做下去，没有终点。每次只定一件能做完的事。", Propose: []Draft{begin}},
	),
	// 哪种都不像，但做得完
	Other: states(
		StateInfo{Name: "进行", Means: "说不清属于哪种，但做得完。做完就完结。", Propose: []Draft{begin}},
		StateInfo{Means: "做成过一次了，还在往下加。", Propose: []Draft{begin}},
	),
}

// shipped：第一版刚出来，先提议这件
var shipped = map[Kind]*Draft{Site: &index}

// repair：你说了出问题，马上开始的那件
var repair = map[Kind]*Draft{
	App:  {Say: "修复 {name} 的问题并重新提交", Done: "新版已提交审核", Awaits: "review"},
	Site: {Say: "修复 {name} 的线上问题", Done: "线上恢复正常"},
	Tool: {Say: "修复 {name} 的问题并发布", Done: "问题不再出现，新版已发布"},
}

// sent：说到“提交了”“上线了一批”，手上却没有这件时，照它补记一件
var sent = map[Kind]*Draft{App: &submit, Site: &improve}

// StateOf 取一个状态的说明。认不出的状态照它自己的编号显示。
func StateOf(kind Kind, id State) StateInfo {
	for _, s := range States[kind] {
		if s.ID == id {
			return s
		}
	}
	return StateInfo{ID: id, Name: string(id)}
}

func firstState(kind Kind) State {
	if kind == Ongoing {
		return Iterate
	}
	return Build
}

// Working 是还在动的三个。暂停和结束以后，恢复到其中一个。
var Working = []State{Build, Iterate, Care}

func isWorking(s State) bool { return slices.Contains(Working, s) }

// IsEnd 说这个状态算不算结束。
func IsEnd(s State) bool { return s == Completed || s == Dropped }
