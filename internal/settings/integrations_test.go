package settings

import (
	"encoding/json"
	"testing"
)

func TestIntegrationsDefaultsAndRoundTrip(t *testing.T) {
	d := Defaults()
	if d.MCP.Enabled || d.MCP.AllowManage || d.MCP.AllowLocalModels || d.MCP.AllowRemoteModels || d.MCP.AllowTrigger {
		t.Fatalf("MCP defaults should be all false: %+v", d.MCP)
	}
	if d.Trigger.Enabled {
		t.Fatalf("Trigger.Enabled should default false: %+v", d.Trigger)
	}
	if !d.Trigger.AllowURLOn() {
		t.Fatal("Trigger.AllowURLOn should default true")
	}

	off := false
	d.MCP.Enabled = true
	d.MCP.AllowLocalModels = true
	d.Trigger.Enabled = true
	d.Trigger.AllowURL = &off

	b, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Migrate(b)
	if err != nil {
		t.Fatal(err)
	}
	if !got.MCP.Enabled || !got.MCP.AllowLocalModels || got.MCP.AllowRemoteModels {
		t.Fatalf("MCP round-trip: %+v", got.MCP)
	}
	if !got.Trigger.Enabled || got.Trigger.AllowURLOn() {
		t.Fatalf("Trigger round-trip: %+v", got.Trigger)
	}
}

func TestIntegrationSettingsSnapshots(t *testing.T) {
	st := NewMemory()
	if err := st.Update(t.Context(), func(s *Settings) {
		s.MCP.Clients = []MCPClient{{Key: "client"}}
		s.Trigger.AllowURL = new(false)
	}); err != nil {
		t.Fatal(err)
	}
	before := st.Get()
	if err := st.Update(t.Context(), func(s *Settings) {
		s.MCP.Clients[0].AlwaysModels = true
		*s.Trigger.AllowURL = true
	}); err != nil {
		t.Fatal(err)
	}
	if before.MCP.Clients[0].AlwaysModels || before.Trigger.AllowURLOn() {
		t.Fatal("update modified an earlier settings snapshot")
	}
	view := st.Get()
	view.MCP.Clients[0].AlwaysModels = false
	*view.Trigger.AllowURL = false
	if got := st.Get(); !got.MCP.Clients[0].AlwaysModels || !got.Trigger.AllowURLOn() {
		t.Fatal("editing a snapshot modified saved settings")
	}
}
