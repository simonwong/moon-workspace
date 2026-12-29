package assistant

import (
	"encoding/json"
	"slices"
	"testing"
)

// 说明里写了能用的，就真的能用；能用的，说明里都写了
func TestLooksMatchTheirSchema(t *testing.T) {
	d := bench(t)
	for _, l := range Looks {
		var schema struct {
			Properties map[string]struct {
				Enum  []string
				Items struct{ Enum []string }
			}
		}
		if err := json.Unmarshal([]byte(l.Schema), &schema); err != nil {
			t.Fatal(l.Name, err)
		}
		if l.Name != "list" {
			continue
		}
		for _, kind := range schema.Properties["type"].Enum {
			if _, err := Look(d.wb, "list", `{"type":"`+kind+`"}`, noon); err != nil {
				t.Error(kind, err)
			}
		}
		said, known := schema.Properties["state"].Items.Enum, append(slices.Clone(taskStates), projectStates...)
		slices.Sort(known)
		slices.Sort(said)
		if !slices.Equal(said, slices.Compact(known)) {
			t.Errorf("说明里的状态是 %v，认得的是 %v", said, known)
		}
	}
}
