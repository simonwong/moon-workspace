package main

import (
	"os"
	"path/filepath"
	"runtime/debug"
	"testing"
)

func TestLogKeepsOnlyTheLastTwo(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.log")
	for _, line := range []string{"第一份，很长很长", "第二份，很长很长", "第三份，很长很长"} {
		f, err := openLog(path, 10)
		if err != nil {
			t.Fatal(err)
		}
		f.WriteString(line)
		f.Close()
	}
	now, _ := os.ReadFile(path)
	was, _ := os.ReadFile(path + ".1")
	if string(now) != "第三份，很长很长" || string(was) != "第二份，很长很长" {
		t.Fatalf("%q %q", now, was)
	}
}

func TestRevision(t *testing.T) {
	at := debug.BuildSetting{Key: "vcs.revision", Value: "c5439d5aaaaaaaa"}
	for want, from := range map[string][]debug.BuildSetting{
		"":         nil,
		"c5439d5":  {at, {Key: "vcs.modified", Value: "false"}},
		"c5439d5+": {{Key: "vcs.modified", Value: "true"}, at},
	} {
		if got := revision(from); got != want {
			t.Errorf("得到 %q，想要 %q", got, want)
		}
	}
}
