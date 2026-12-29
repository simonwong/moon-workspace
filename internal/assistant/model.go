package assistant

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"slices"
	"strings"
)

// 换一家只改这个文件和 internal/gemini。

// Default 是没选过时用的型号。
const Default = "gemini-helium"

var (
	errFiltered = errors.New("Google 的内容审核拦下了后面的回答")
	errBlocked  = errors.New("Google 的内容审核没有放行这句话")
	errTooLong  = errors.New("回答太长，后面的断了")
	errBroken   = errors.New("连接断了，没有答完")
	errSlow     = errors.New("Google 太久没有回答，稍后再试")
	errMangled  = errors.New("没有改成，再试一次")
	errOdd      = errors.New("没有答完，再试一次")
)

// Model 是能说话的那头，见 gemini.Gemini.Talk。
type Model interface {
	Talk(ctx context.Context, model string, body []byte, each func([]byte)) error
}

type (
	part struct {
		Text     *string  `json:"text,omitempty"`
		Thought  bool     `json:"thought,omitempty"`
		Call     *call    `json:"functionCall,omitempty"`
		Response *replied `json:"functionResponse,omitempty"`
		// Sign 是思考签名，要原样还给它
		Sign string `json:"thoughtSignature,omitempty"`
	}
	call struct {
		ID   string          `json:"id"`
		Name string          `json:"name"`
		Args json.RawMessage `json:"args"`
	}
	replied struct {
		ID       string            `json:"id"`
		Name     string            `json:"name"`
		Response map[string]string `json:"response"`
	}
	content struct {
		Role  string `json:"role"`
		Parts []part `json:"parts"`
	}
)

func said(role, text string) content { return content{role, []part{{Text: &text}}} }

type request struct {
	Contents []content       `json:"contents"`
	System   content         `json:"systemInstruction"`
	Tools    json.RawMessage `json:"tools,omitempty"`
	Config   struct {
		Thinking *thinking `json:"thinkingConfig,omitempty"`
	} `json:"generationConfig"`
}
type thinking struct {
	Level string `json:"thinkingLevel"`
}

// turn 是它说完的一轮
type turn struct {
	parts  []part
	tokens int
	finish string
	block  string
}

func (t *turn) take(data []byte) {
	var x struct {
		Candidates []struct {
			Content content `json:"content"`
			Finish  string  `json:"finishReason"`
		} `json:"candidates"`
		Usage struct {
			Prompt int `json:"promptTokenCount"`
		} `json:"usageMetadata"`
		Feedback struct {
			Block string `json:"blockReason"`
		} `json:"promptFeedback"`
	}
	if json.Unmarshal(data, &x) != nil {
		return
	}
	if x.Usage.Prompt > 0 {
		t.tokens = x.Usage.Prompt
	}
	if x.Feedback.Block != "" {
		t.block = x.Feedback.Block
	}
	if len(x.Candidates) == 0 {
		return
	}
	if f := x.Candidates[0].Finish; f != "" {
		t.finish = f
	}
	for _, p := range x.Candidates[0].Content.Parts {
		// 一段话分几次到，拼成一段
		if n := len(t.parts) - 1; p.Text != nil && n >= 0 && t.parts[n].Text != nil && t.parts[n].Thought == p.Thought {
			all := *t.parts[n].Text + *p.Text
			t.parts[n].Text = &all
			if p.Sign != "" {
				t.parts[n].Sign = p.Sign
			}
			continue
		}
		if p.Text != nil || p.Call != nil {
			t.parts = append(t.parts, p)
		}
	}
}

// wrong 说这一轮为什么不能当成说完了
func (t *turn) wrong() error {
	switch t.finish {
	case "":
		if t.block != "" {
			return errBlocked
		}
		return errBroken
	case "MAX_TOKENS":
		return errTooLong
	case "MALFORMED_FUNCTION_CALL":
		return errMangled
	case "LANGUAGE":
		return errOdd
	case "SAFETY", "RECITATION", "BLOCKLIST", "PROHIBITED_CONTENT", "SPII", "IMAGE_SAFETY", "IMAGE_PROHIBITED_CONTENT", "IMAGE_RECITATION":
		return errFiltered
	}
	return nil
}

// once 问一句，等它全部说完。how 是要它怎么做，what 是给它的资料
func once(ctx context.Context, to Model, model, how, what string) (string, error) {
	body, err := json.Marshal(request{Contents: []content{said("user", what)}, System: said("user", how)})
	if err != nil {
		return "", err
	}
	var t turn
	if err := to.Talk(ctx, model, body, t.take); errors.Is(err, context.DeadlineExceeded) {
		return "", errSlow
	} else if err != nil {
		return "", err
	}
	// 说了一半的不能当成说完了，后半段会从此不见
	if err := t.wrong(); err != nil {
		return "", err
	}
	var out strings.Builder
	for _, p := range slices.DeleteFunc(t.parts, func(p part) bool { return p.Text == nil || p.Thought }) {
		out.WriteString(*p.Text)
	}
	return out.String(), nil
}
