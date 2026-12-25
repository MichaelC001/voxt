package settings

import (
	"encoding/json"
	"maps"
	"strings"
	"testing"
)

// TestPrompts: a document without the prompts by layer loads as it was
// (its prompt stays the Task layer) and is written without them; they
// survive a round trip, an unknown layer's too; a clone has its own.
func TestPrompts(t *testing.T) {
	old := `{"version":5,"features":{"rewrite":{"prompt":"Be brief."}}}`
	s, err := Migrate([]byte(old))
	if err != nil || s.Features.Rewrite.Prompt != "Be brief." || s.Features.Rewrite.Prompts != nil || s.Version != 5 {
		t.Fatalf("%+v %v", s.Features.Rewrite, err)
	}
	if data, _ := json.Marshal(s); strings.Contains(string(data), `"prompts"`) {
		t.Errorf("written %s", data)
	}
	want := map[string]string{"role": "You are terse.", "later": "x"}
	s.Features.Rewrite.Prompts = maps.Clone(want)
	data, _ := json.Marshal(s)
	again, err := Migrate(data)
	if err != nil || !maps.Equal(again.Features.Rewrite.Prompts, want) || again.Features.Rewrite.Prompt != "Be brief." {
		t.Errorf("again %+v %v", again.Features.Rewrite, err)
	}
	c := clone(s)
	c.Features.Rewrite.Prompts["role"] = "changed"
	if s.Features.Rewrite.Prompts["role"] != "You are terse." {
		t.Error("a clone shares the prompts")
	}
}
