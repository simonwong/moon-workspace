package main

import "testing"

func TestCallName(t *testing.T) {
	for full, want := range map[string]string{"simon": "Simon", " Ada Lovelace ": "Ada", "王小明": "王小明", "": "", "élan vital": "Élan"} {
		if got := callName(full); got != want {
			t.Errorf("%q：%q，要的是 %q", full, got, want)
		}
	}
}
