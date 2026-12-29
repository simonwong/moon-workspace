// Package gemini 去找 Gemini：密钥从钥匙串取，在这里加上，别的包拿不到。
// 说什么、给什么工具都在 internal/assistant，这里只管发出去、把回答读回来。
package gemini

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Google 是 Gemini API 的地址。
const Google = "https://generativelanguage.googleapis.com"

const maxBody = 4 << 20

// ErrNoKey 表示还没有填密钥。
var ErrNoKey = errors.New("还没有填 Gemini 密钥")

// Keys 是存密钥的地方。没有时 Get 返回 ErrNoKey。
type Keys interface {
	Get() (string, error)
	Set(key string) error
	Delete() error
}

// Gemini 管着密钥。密钥只进不出。
type Gemini struct {
	base   string
	keys   Keys
	client *http.Client
}

// New 用 base 处的 Gemini API。transport 决定走不走代理。
func New(base string, keys Keys, transport http.RoundTripper) *Gemini {
	return &Gemini{base: strings.TrimSuffix(base, "/"), keys: keys, client: &http.Client{
		Transport: transport,
		// 带着密钥，不跟着跳到别处
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// Connected 说明填过密钥没有。
func (g *Gemini) Connected() (bool, error) {
	_, err := g.keys.Get()
	if errors.Is(err, ErrNoKey) {
		return false, nil
	}
	return err == nil, err
}

// Connect 先拿密钥问一次 Google，能用才存。
func (g *Gemini) Connect(key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return ErrNoKey
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := g.get(ctx, key, "/v1beta/models?pageSize=1", nil); err != nil {
		return err
	}
	return g.keys.Set(key)
}

// Model 是一个能用来对话的型号。
type Model struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// 列表里还有画图、朗读、向量这些，名字里都写着；2.x 不认现在的思考档位
var (
	chats  = regexp.MustCompile(`^gemini-[a-z0-9.-]+$`)
	others = regexp.MustCompile(`^gemini-[12]\.|image|banana|tts|audio|live|embedding|robotics|computer-use|transcri|translat|customtools`)
)

// Models 列出这个密钥能用来对话的型号，按 Google 给的先后。
func (g *Gemini) Models() ([]Model, error) {
	key, err := g.keys.Get()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	out, seen, page := []Model{}, map[string]bool{}, ""
	for range 10 {
		var got struct {
			Models []struct {
				Name        string   `json:"name"`
				DisplayName string   `json:"displayName"`
				Methods     []string `json:"supportedGenerationMethods"`
			} `json:"models"`
			Next string `json:"nextPageToken"`
		}
		if err := g.get(ctx, key, "/v1beta/models?pageSize=1000&pageToken="+url.QueryEscape(page), &got); err != nil {
			return nil, err
		}
		for _, m := range got.Models {
			id := strings.TrimPrefix(m.Name, "models/")
			if seen[id] || !chats.MatchString(id) || others.MatchString(id) || !slices.Contains(m.Methods, "generateContent") {
				continue
			}
			seen[id] = true
			name := m.DisplayName
			if name == "" {
				name = id
			}
			out = append(out, Model{ID: id, Name: name})
		}
		if page = got.Next; page == "" {
			break
		}
	}
	return out, nil
}

func (g *Gemini) get(ctx context.Context, key, path string, into any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, g.base+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("x-goog-api-key", key)
	res, err := g.client.Do(req)
	if err != nil {
		return errors.New(unreachable)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return errors.New(plain(res.StatusCode, read(res.Body)))
	}
	if into == nil {
		return nil
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxBody)).Decode(into); err != nil {
		return errors.New("Google 的回答读不懂，稍后再试")
	}
	return nil
}

// Disconnect 删掉密钥。
func (g *Gemini) Disconnect() error {
	if err := g.keys.Delete(); err != nil && !errors.Is(err, ErrNoKey) {
		return err
	}
	return nil
}

// 只转发对话这一种请求
var allowed = regexp.MustCompile(`^/v1beta/models/[a-z0-9.-]+:streamGenerateContent$`)

// Relay 只有以前的网页版用，跟 src/ 一起删。它把网页的请求加上密钥转给 Google，回来的内容到一段给一段。
// 网页停下，请求的 Context 就取消，Google 那边也跟着停。
func Relay(g *Gemini) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || !allowed.MatchString(r.URL.Path) {
			fail(w, http.StatusNotFound, "不支持的请求")
			return
		}
		key, err := g.keys.Get()
		if err != nil {
			fail(w, http.StatusUnauthorized, err.Error())
			return
		}
		req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, g.base+r.URL.Path+"?alt=sse", http.MaxBytesReader(w, r.Body, maxBody))
		if err != nil {
			fail(w, http.StatusBadRequest, err.Error())
			return
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("x-goog-api-key", key)
		res, err := g.client.Do(req)
		if err != nil {
			fail(w, http.StatusBadGateway, unreachable)
			return
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusOK {
			status := res.StatusCode
			if status < 400 {
				status = http.StatusBadGateway
			}
			fail(w, status, plain(res.StatusCode, read(res.Body)))
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		stream(w, res.Body)
	})
}

func stream(w http.ResponseWriter, from io.Reader) {
	flush := http.NewResponseController(w)
	_ = flush.Flush() // 还没开始说，先让网页知道接通了
	buf := make([]byte, 16<<10)
	for {
		n, err := from.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				return
			}
			_ = flush.Flush()
		}
		if err != nil {
			return
		}
	}
}

const unreachable = "连不上 Google，请检查网络或代理"

func fail(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": status, "message": message}})
}

// read 取出 Google 给的说明，取不出就是空的。
func read(body io.Reader) string {
	var e struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.NewDecoder(io.LimitReader(body, 64<<10)).Decode(&e)
	return e.Error.Message
}

// plain 把 Google 的报错换成能照着办的话，认不出的给个编号，原文写进日志。
func plain(status int, message string) string {
	switch {
	case strings.Contains(message, "location is not supported"):
		return "Google 不支持当前网络所在的地区"
	case strings.Contains(message, "API key"), status == http.StatusUnauthorized, status == http.StatusForbidden:
		return "密钥无效或没有权限，请重新填写"
	case status == http.StatusTooManyRequests:
		return "用得太频繁或额度已用完，稍后再试"
	case status >= 500:
		return "Google 暂时不可用，稍后再试"
	case status == http.StatusNotFound:
		return "现在的型号用不了了，去设置换一个型号"
	case strings.Contains(message, "exceeds the maximum number of tokens"):
		return "这次带上的内容太多，先把更早的对话压成摘要"
	}
	log.Printf("Google 没有接受（%d）：%s", status, message)
	return fmt.Sprintf("Google 没有接受这次请求（%d）", status)
}
