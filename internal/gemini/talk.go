package gemini

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
)

// Broken 是说到一半断了。
var Broken = errors.New("连接断了，没有答完")

// Talk 说一句，回来的内容到一段给一段，都是 JSON。密钥在这里加上。报错都换成了能看懂的话；ctx 取消时返回它的原因。
func (g *Gemini) Talk(ctx context.Context, model string, body []byte, each func([]byte)) error {
	key, err := g.keys.Get()
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.base+"/v1beta/models/"+url.PathEscape(model)+":streamGenerateContent?alt=sse", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", key)
	res, err := g.client.Do(req)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return errors.New(unreachable)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return errors.New(plain(res.StatusCode, read(res.Body)))
	}
	lines := bufio.NewReaderSize(res.Body, 64<<10)
	for {
		line, err := lines.ReadBytes('\n')
		if data, ok := bytes.CutPrefix(line, []byte("data:")); ok {
			each(bytes.TrimSpace(data))
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return Broken
		}
	}
}
