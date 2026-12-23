package gemini

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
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

func setup(t *testing.T, key string, google http.HandlerFunc) (*Gemini, *memory, string) {
	t.Helper()
	up := httptest.NewServer(google)
	t.Cleanup(up.Close)
	keys := &memory{key}
	g := New(up.URL, keys, http.DefaultTransport)
	down := httptest.NewServer(Relay(g))
	t.Cleanup(down.Close)
	return g, keys, down.URL
}

const talk = "/v1beta/models/gemini-x:streamGenerateContent?alt=sse"

func post(t *testing.T, url string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, url, strings.NewReader(`{"a":1}`))
	req.Header.Set("x-goog-api-key", "来自网页")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

func TestRelayAddsKey(t *testing.T) {
	_, _, url := setup(t, "secret", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if got := r.Header.Values("x-goog-api-key"); len(got) != 1 || got[0] != "secret" {
			t.Errorf("密钥 %v", got)
		}
		if r.URL.String() != talk || string(b) != `{"a":1}` {
			t.Errorf("转发成了 %s %s", r.URL, b)
		}
		io.WriteString(w, "data: {}\n\n")
	})
	if code, body := post(t, url+talk); code != 200 || body != "data: {}\n\n" {
		t.Fatalf("%d %s", code, body)
	}
}

// 第一段到了就给，不等整段说完
func TestRelayStreams(t *testing.T) {
	more := make(chan struct{})
	_, _, url := setup(t, "secret", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "data: 1\n\n")
		w.(http.Flusher).Flush()
		<-more
		io.WriteString(w, "data: 2\n\n")
	})
	res, err := http.Post(url+talk, "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	r := bufio.NewReader(res.Body)
	if line, _ := r.ReadString('\n'); line != "data: 1\n" {
		t.Fatalf("先到的是 %q", line)
	}
	close(more)
	if rest, _ := io.ReadAll(r); !strings.Contains(string(rest), "data: 2") {
		t.Fatalf("后到的是 %q", rest)
	}
}

func TestRelayStopsWithThePage(t *testing.T) {
	stopped := make(chan struct{})
	_, _, url := setup(t, "secret", func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
		close(stopped)
	})
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, url+talk, strings.NewReader("{}"))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	cancel()
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("网页停了，Google 那边还在跑")
	}
}

func TestRelayRefuses(t *testing.T) {
	called := false
	google := func(http.ResponseWriter, *http.Request) { called = true }
	_, _, url := setup(t, "secret", google)
	for _, path := range []string{"/v1beta/files", "/v1beta/models/x:generateContent", "/v1beta/models/../files/x:streamGenerateContent", "/"} {
		if code, _ := post(t, url+path); code != 404 {
			t.Errorf("%s 得到 %d", path, code)
		}
	}
	_, _, url = setup(t, "", google)
	if code, body := post(t, url+talk); code != 401 || !strings.Contains(body, "还没有填") {
		t.Errorf("没有密钥时 %d %s", code, body)
	}
	if called {
		t.Error("不该找到 Google 那里去")
	}
}

func TestPlainErrors(t *testing.T) {
	for _, c := range []struct {
		status     int
		body, want string
	}{
		{400, `{"error":{"message":"API key not valid. Please pass a valid API key."}}`, "密钥无效"},
		{400, `{"error":{"message":"User location is not supported for the API use."}}`, "地区"},
		{429, `{"error":{"message":"Quota exceeded"}}`, "额度"},
		{503, `<html>`, "暂时不可用"},
		{400, `{"error":{"message":"Unknown field"}}`, "没有接受这次请求（400）"},
		{404, `{"error":{"message":"models/gemini-old is not found for API version v1beta"}}`, "换一个型号"},
		{400, `{"error":{"message":"The input token count (1200000) exceeds the maximum number of tokens allowed (1048576)."}}`, "压成摘要"},
		{302, ``, "没有接受"},
	} {
		_, _, url := setup(t, "secret", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(c.status)
			io.WriteString(w, c.body)
		})
		code, body := post(t, url+talk)
		if code < 400 || !strings.Contains(body, c.want) || strings.Contains(body, "secret") {
			t.Errorf("%d %s 说成了 %d %s", c.status, c.body, code, body)
		}
	}
}

func TestConnect(t *testing.T) {
	g, keys, _ := setup(t, "", func(w http.ResponseWriter, r *http.Request) {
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
	g, _, _ := setup(t, "good", func(w http.ResponseWriter, r *http.Request) {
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
