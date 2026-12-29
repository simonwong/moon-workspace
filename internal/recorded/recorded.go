// Package recorded 读写测试用的录像：一行一步，记着做什么、结果该是什么。
//
// 录像最初由换成 Go 以前的网页版写下，那边的代码已经删了。规则有意改了，就重录：
//
//	go test ./internal/domain ./internal/assistant -run Recorded -update
//
// 重录只换结果，不换做什么。录完先看测试原来说哪里不一样，确实是想要的再提交。
package recorded

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"flag"
	"os"
	"testing"
)

var update = flag.Bool("update", false, "用现在的结果重录")

// Updating 是正在重录，这时不比。
func Updating() bool { return *update }

// Step 是录像里的一行。
type Step map[string]json.RawMessage

// Set 重录时换掉一栏结果，nil 是去掉这一栏。平时什么都不做。
func (s Step) Set(name string, v any) {
	switch {
	case !*update:
	case v == nil:
		delete(s, name)
	default:
		s[name] = encode(v)
	}
}

func encode(v any) json.RawMessage {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if err := e.Encode(v); err != nil {
		panic(err)
	}
	return bytes.TrimSpace(b.Bytes())
}

// Each 一步一步放。重录时放完写回去，中途没过就不写。
func Each[T any](t *testing.T, path string, do func(n int, q T, s Step)) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	in, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	lines := bufio.NewScanner(in)
	lines.Buffer(nil, 16<<20)
	n := 0
	for lines.Scan() {
		n++
		var q T
		s := Step{}
		if err := json.Unmarshal(lines.Bytes(), &q); err != nil {
			t.Fatalf("第 %d 步：%v", n, err)
		}
		if *update {
			if err := json.Unmarshal(lines.Bytes(), &s); err != nil {
				t.Fatalf("第 %d 步：%v", n, err)
			}
		}
		do(n, q, s)
		if *update {
			out.Write(append(encode(s), '\n'))
		}
	}
	if err := lines.Err(); err != nil {
		t.Fatal(err)
	}
	// 录像空了，下面什么都没比，也会显得过了
	if n < 100 {
		t.Fatalf("%s 只有 %d 步", path, n)
	}
	t.Logf("放了 %d 步", n)
	if !*update || t.Failed() {
		return
	}
	var zip bytes.Buffer
	w, _ := gzip.NewWriterLevel(&zip, gzip.BestCompression)
	if _, err := w.Write(out.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, zip.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}
