package mcp

import (
	"bytes"
	"encoding/json"
	"testing"
)

func BenchmarkBridgeState(b *testing.B) {
	for _, tc := range []struct {
		name   string
		policy Policy
	}{
		{"disabled", Policy{}},
		{"read", Policy{Enabled: true}},
		{"all", Policy{Enabled: true, AllowManage: true, AllowLocalModels: true, AllowTrigger: true}},
	} {
		b.Run(tc.name, func(b *testing.B) {
			for b.Loop() {
				BridgeState("1", tc.policy, false)
			}
		})
	}
}

func TestBridgeToolsMatchLiveDefinitions(t *testing.T) {
	for _, p := range []Policy{{}, {Enabled: true}, {Enabled: true, AllowManage: true, AllowLocalModels: true, AllowTrigger: true}} {
		want := []any{}
		for _, tool := range toolset() {
			if tool.scope.allowed(p) {
				want = append(want, sdkTool(tool))
			}
		}
		raw, err := json.Marshal(want)
		if err != nil {
			t.Fatal(err)
		}
		state := BridgeState("test", p, false)
		if !bytes.Equal(raw, state.Tools) {
			t.Fatalf("offline tools differ from live definitions for %+v", p)
		}
		state.Tools[0] = '!'
		if !bytes.Equal(raw, BridgeState("test", p, false).Tools) {
			t.Fatal("caller can mutate the registry")
		}
	}
}
