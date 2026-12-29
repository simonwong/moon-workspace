package gemini

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

type memory struct{ key string }

func (m *memory) Get() (string, error) {
	if m.key == "" {
		return "", ErrNoKey
	}
	return m.key, nil
}
func (m *memory) Set(k string) error { m.key = k; return nil }
func (m *memory) Delete() error      { m.key = ""; return nil }

func setup(t *testing.T, key string, google http.HandlerFunc) (*Gemini, *memory) {
	t.Helper()
	up := httptest.NewServer(google)
	t.Cleanup(up.Close)
	keys := &memory{key}
	return New(up.URL, keys, http.DefaultTransport), keys
}

// ask 说一句，收齐回来的几段
func ask(g *Gemini) (got []string, err error) {
	err = g.Talk(context.Background(), "gemini-x", []byte(`{"a":1}`), func(b []byte) { got = append(got, string(b)) })
	return got, err
}

func TestTalkAddsKey(t *testing.T) {
	g, _ := setup(t, "secret", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if got := r.Header.Values("x-goog-api-key"); len(got) != 1 || got[0] != "secret" {
			t.Errorf("密钥 %v", got)
		}
		if r.Method != http.MethodPost || r.URL.String() != "/v1beta/models/gemini-x:streamGenerateContent?alt=sse" || string(b) != `{"a":1}` {
			t.Errorf("发成了 %s %s %s", r.Method, r.URL, b)
		}
		io.WriteString(w, "data: {}\r\n\r\ndata: 2")
	})
	if got, err := ask(g); err != nil || !slices.Equal(got, []string{"{}", "2"}) {
		t.Fatal(got, err)
	}
}

// 第一段到了就给，不等整段说完
func TestTalkStreams(t *testing.T) {
	more := make(chan struct{})
	g, _ := setup(t, "secret", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "data: 1\n\n")
		w.(http.Flusher).Flush()
		select {
		case <-more:
		case <-time.After(5 * time.Second):
			t.Error("说完了才给")
		}
		io.WriteString(w, "data: 2\n\n")
	})
	var got []string
	err := g.Talk(context.Background(), "gemini-x", nil, func(b []byte) {
		if got = append(got, string(b)); len(got) == 1 {
			close(more)
		}
	})
	if err != nil || !slices.Equal(got, []string{"1", "2"}) {
		t.Fatal(got, err)
	}
}

// 不听了，Google 那边也要跟着停
func TestTalkStops(t *testing.T) {
	stopped := make(chan struct{})
	g, _ := setup(t, "secret", func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		io.WriteString(w, "data: 1\n\n")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
		close(stopped)
	})
	ctx, cancel := context.WithCancel(context.Background())
	if err := g.Talk(ctx, "gemini-x", nil, func([]byte) { cancel() }); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("这边停了，Google 那边还在跑")
	}
}

// 说到一半断了，和说完了要分得清
func TestTalkBreaks(t *testing.T) {
	g, _ := setup(t, "secret", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "data: 1\n\n")
		w.(http.Flusher).Flush()
		panic(http.ErrAbortHandler)
	})
	if got, err := ask(g); !errors.Is(err, ErrBroken) || len(got) != 1 {
		t.Error(got, err)
	}
}

func TestTalkWithoutKey(t *testing.T) {
	g, _ := setup(t, "", func(http.ResponseWriter, *http.Request) { t.Error("不该找到 Google 那里去") })
	if _, err := ask(g); !errors.Is(err, ErrNoKey) || !NeedsSettings(err.Error()) {
		t.Error(err)
	}
}

func TestPlainErrors(t *testing.T) {
	for _, c := range []struct {
		status     int
		body, want string
		settings   bool
	}{
		{400, `{"error":{"message":"API key not valid. Please pass a valid API key."}}`, "密钥无效", true},
		{400, `{"error":{"message":"User location is not supported for the API use."}}`, "地区", false},
		{429, `{"error":{"message":"Quota exceeded"}}`, "额度", false},
		{503, `<html>`, "暂时不可用", false},
		{400, `{"error":{"message":"Unknown field"}}`, "没有接受这次请求（400）", false},
		{404, `{"error":{"message":"models/gemini-old is not found for API version v1beta"}}`, "换一个型号", true},
		{400, `{"error":{"message":"The input token count (1200000) exceeds the maximum number of tokens allowed (1048576)."}}`, "压成摘要", false},
		{302, ``, "没有接受", false},
	} {
		g, _ := setup(t, "secret", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(c.status)
			io.WriteString(w, c.body)
		})
		_, err := ask(g)
		if err == nil || !strings.Contains(err.Error(), c.want) || strings.Contains(err.Error(), "secret") || NeedsSettings(err.Error()) != c.settings {
			t.Errorf("%d %s 说成了 %v", c.status, c.body, err)
		}
	}
	g := New("http://127.0.0.1:1", &memory{"secret"}, http.DefaultTransport)
	if _, err := ask(g); err == nil || !strings.Contains(err.Error(), "连不上") {
		t.Error(err)
	}
}

func TestConnect(t *testing.T) {
	g, keys := setup(t, "", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-goog-api-key") != "good" {
			w.WriteHeader(400)
			io.WriteString(w, `{"error":{"message":"API key not valid."}}`)
		}
	})
	if on, err := g.Connected(); on || err != nil {
		t.Fatal(on, err)
	}
	if err := g.Connect("  "); !errors.Is(err, ErrNoKey) {
		t.Error("空的也收了", err)
	}
	if err := g.Connect("bad"); err == nil || keys.key != "" {
		t.Error("不能用的密钥也存了", err)
	}
	if err := g.Connect(" good\n"); err != nil || keys.key != "good" {
		t.Error("没存上", err, keys.key)
	}
	if on, _ := g.Connected(); !on {
		t.Error("存了却说没有")
	}
	if err := g.Disconnect(); err != nil || keys.key != "" {
		t.Error("没删掉", err)
	}
}

func TestModels(t *testing.T) {
	g, _ := setup(t, "good", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1beta/models" || r.Header.Get("x-goog-api-key") != "good" {
			w.WriteHeader(400)
			return
		}
		if r.URL.Query().Get("pageToken") == "" {
			io.WriteString(w, `{"nextPageToken":"a b&c","models":[
				{"name":"models/gemini-helium","displayName":"Gemini Helium","supportedGenerationMethods":["generateContent"]},
				{"name":"models/gemini-2.5-flash-lite","supportedGenerationMethods":["generateContent"]},
				{"name":"models/gemini-3.1-flash-lite-image","supportedGenerationMethods":["generateContent"]},
				{"name":"models/gemini-embedding-001","supportedGenerationMethods":["embedContent"]},
				{"name":"models/gemma-4","supportedGenerationMethods":["generateContent"]},
				{"name":"models/gemini-old","supportedGenerationMethods":["countTokens"]}]}`)
			return
		}
		if r.URL.Query().Get("pageToken") != "a b&c" {
			w.WriteHeader(400)
			return
		}
		io.WriteString(w, `{"models":[{"name":"models/gemini-helium","supportedGenerationMethods":["generateContent"]},{"name":"models/gemini-3.8-flash","supportedGenerationMethods":["generateContent"]}]}`)
	})
	got, err := g.Models()
	if err != nil || len(got) != 2 || got[0] != (Model{"gemini-helium", "Gemini Helium"}) || got[1] != (Model{"gemini-3.8-flash", "gemini-3.8-flash"}) {
		t.Fatal(got, err)
	}
}
