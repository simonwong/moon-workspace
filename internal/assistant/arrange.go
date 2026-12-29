package assistant

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"moon-workspace/internal/domain"
)

//go:embed prompts/arrange.txt
var arrangeHow string

// whyMost 是一条理由最长几个字
const whyMost = 60

var idMark = regexp.MustCompile(`[\s\x{3000}\x{a0}]*\[x\d+\]`)

// readPlan 读懂它的回答。编号不对的、重复的、没写理由的都不要；没收起的里一件也没挑，就算没排成
func readPlan(text string, wb *domain.Bench, space *domain.Space, now time.Time) (*domain.Plan, error) {
	odd := errors.New("AI 的回答读不懂，稍后再试")
	from, to := strings.Index(text, "{"), strings.LastIndex(text, "}")
	if from < 0 || to < from {
		return nil, odd
	}
	var said struct {
		Picks *[]struct {
			ID   *string         `json:"id"`
			Why  *string         `json:"why"`
			With json.RawMessage `json:"with"`
		} `json:"picks"`
		Fold json.RawMessage `json:"fold"`
	}
	if json.Unmarshal([]byte(text[from:to+1]), &said) != nil || said.Picks == nil {
		return nil, odd
	}
	can := wb.Turn(space.ID, domain.ToDay(now))
	saw := []domain.Born{}
	for _, t := range can {
		saw = append(saw, domain.Born{ID: t.ID, Born: t.At})
	}
	picks := []domain.Pick{}
	for _, x := range *said.Picks {
		if x.ID == nil || x.Why == nil {
			return nil, odd
		}
		why := strings.ReplaceAll(idMark.ReplaceAllString(*x.Why, ""), "**", "")
		why = strings.TrimSuffix(domain.Trim(spaces.ReplaceAllString(why, " ")), "。")
		i := slices.IndexFunc(can, func(t *domain.Task) bool { return t.ID == bare(*x.ID) })
		if i < 0 || why == "" || len(picks) >= domain.Most {
			continue
		}
		if domain.Len(why) > whyMost {
			why = slice(why, whyMost) + "…"
		}
		picks = append(picks, domain.Pick{ID: can[i].ID, Born: can[i].At, Why: why, With: len(picks) > 0 && string(x.With) == "true"})
		can = slices.Delete(slices.Clone(can), i, i+1)
	}
	var fold []string
	if json.Unmarshal(said.Fold, &fold) != nil {
		fold = nil
	}
	folded := []domain.Born{}
	for _, t := range can {
		if wb.IsStale(t, now) && slices.ContainsFunc(fold, func(id string) bool { return bare(id) == t.ID }) {
			folded = append(folded, domain.Born{ID: t.ID, Born: t.At})
		}
	}
	if len(picks) == 0 && len(folded) < len(can) {
		return nil, errors.New("AI 没有挑出能做的事，稍后再试")
	}
	return &domain.Plan{Day: domain.ToDay(now), At: domain.Stamp(now), Picks: picks, Folded: &folded, Saw: &saw}, nil
}

// before：只是手上多了几件，就把早先排的给它看，免得别的也跟着换位置
func before(wb *domain.Bench, space *domain.Space, now time.Time) string {
	plan, more := wb.PlanOf(space.ID, domain.ToDay(now)), wb.Unseen(space.ID, domain.ToDay(now))
	if plan == nil || plan.Again != "" || plan.Background != space.Background || len(more) == 0 {
		return ""
	}
	can := wb.Turn(space.ID, domain.ToDay(now))
	out := ""
	for _, x := range plan.Picks {
		if slices.ContainsFunc(can, func(t *domain.Task) bool { return t.ID == x.ID && t.At == x.Born }) {
			out += "- [" + x.ID + "] " + x.Why + "\n"
		}
	}
	return when(out != "", "今天早先排的，按先后\n"+out) + "这次重排，是因为排好以后手上多了 " + marks(more) + "。早先排的没有必要就不动先后，把多出来的放到该在的位置，不够要紧的可以不挑。"
}

// arrangeAsk 是排今天的先后时给它的资料。和对话里一样，只有这个空间
func arrangeAsk(wb *domain.Bench, space *domain.Space, now time.Time, fresh bool) string {
	can := wb.Turn(space.ID, domain.ToDay(now))
	stale := in(can, func(t *domain.Task) bool { return wb.IsStale(t, now) })
	out := []string{benchLines(wb, space, "", now), memoryLines(wb, space.ID), when(len(can) > 0, "能挑的 "+marks(can)), when(len(stale) > 0, "可以收起的 "+marks(stale))}
	if !fresh {
		out = append(out, before(wb, space, now))
	}
	return join("\n\n", out...)
}

// Arrange 让 AI 排今天的先后。fresh 是用户要重新排，不看早先排的。
func Arrange(ctx context.Context, wb *domain.Bench, space *domain.Space, now time.Time, to Model, model string, fresh bool) (*domain.Plan, error) {
	text, err := once(ctx, to, model, arrangeHow, arrangeAsk(wb, space, now, fresh))
	if err != nil {
		return nil, err
	}
	plan, err := readPlan(text, wb, space, now)
	if err == nil {
		plan.Background = space.Background
	}
	return plan, err
}
