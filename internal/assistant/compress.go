package assistant

import (
	"context"
	_ "embed"
	"errors"
	"regexp"
	"strings"
	"time"

	"moon-workspace/internal/domain"
)

//go:embed prompts/compress.txt
var compressHow string

var nothing = regexp.MustCompile(`^无。?$`)

// Compress 把更早的几句并进摘要。不碰原话；没有可压的返回 nil。
func Compress(ctx context.Context, wb *domain.Bench, spaceID string, now time.Time, to Model, model string) (*domain.Digest, error) {
	old := Foldable(wb, spaceID)
	if len(old) == 0 {
		return nil, nil
	}
	was := wb.Digests[spaceID]
	what := when(was.Text != "", "原来的摘要\n"+was.Text+"\n\n") + "要压缩的对话\n" + script(old, now)
	text, err := once(ctx, to, model, compressHow, what)
	if err != nil {
		return nil, err
	}
	text = strings.ReplaceAll(domain.Trim(text), "**", "")
	if text == "" {
		return nil, errors.New("没有压出摘要，稍后再试")
	}
	if nothing.MatchString(text) {
		text = ""
	}
	return &domain.Digest{Text: text, Upto: old[len(old)-1].ID, Count: was.Count + len(old)}, nil
}
