//go:build e2e

package main

import (
	"os"

	_ "github.com/egoist/mygo/plugins/automation"
	"moon-workspace/internal/edition"
	"moon-workspace/internal/gemini"
)

// 试的时候不碰钥匙串，也不连 Google
func init() {
	mem := &inMemory{}
	keys = func(edition.Edition) gemini.Keys { return mem }
	google = os.Getenv("WORKBENCH_GEMINI")
}

type inMemory struct{ key string }

func (m *inMemory) Get() (string, error) {
	if m.key == "" {
		return "", gemini.ErrNoKey
	}
	return m.key, nil
}
func (m *inMemory) Set(key string) error { m.key = key; return nil }
func (m *inMemory) Delete() error        { m.key = ""; return nil }
