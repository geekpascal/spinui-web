package tools

import (
	"encoding/json"
	"sort"
	"testing"
)

// The tool list goes at the start of every request, and providers cache a
// prompt by its start, so it must come out the same, in the same order,
// every time.
func TestDefinitionsComeOutInTheSameOrderEveryTime(t *testing.T) {
	reg, err := NewRegistry("definitions-order-test-" + t.Name())
	if err != nil {
		t.Fatal(err)
	}
	first := reg.Definitions()
	if len(first) < 10 {
		t.Fatalf("want the full tool list, got %d tools", len(first))
	}
	var names []string
	for _, def := range first {
		names = append(names, def["function"].(map[string]any)["name"].(string))
	}
	if !sort.StringsAreSorted(names) {
		t.Fatalf("tools aren't sorted by name: %v", names)
	}

	want, _ := json.Marshal(first)
	for i := 0; i < 5; i++ {
		got, _ := json.Marshal(reg.Definitions())
		if string(got) != string(want) {
			t.Fatalf("call %d gave a different tool list than the first", i+2)
		}
	}
}
