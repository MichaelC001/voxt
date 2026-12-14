package session

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/hehehai/VoxtMini/internal/deliver"
	"github.com/hehehai/VoxtMini/internal/helper/proto"
	"github.com/hehehai/VoxtMini/internal/settings"
	"github.com/hehehai/VoxtMini/internal/store"
)

var textEdit = proto.App{PID: 531, BundleID: "com.apple.TextEdit", Name: "TextEdit"}

// TestDeliverWhereTyping: a session started in Slack (the chat group,
// which presses Return) delivers where the user is when the result is
// ready: Slack, another app's text field (no Return there; the history
// keeps Slack and its rule and names the app it went into apart), or
// the card when nothing
// there takes text, a password field has the focus, or a selection made
// in Slack is to be replaced elsewhere.
func TestDeliverWhereTyping(t *testing.T) {
	inSlack := proto.FocusResult{PID: slack.PID, App: &slack, Role: "AXTextArea", Editable: true}
	inTextEdit := proto.FocusResult{PID: textEdit.PID, App: &textEdit, Role: "AXTextArea", Editable: true}
	for _, tc := range []struct {
		name      string
		kind      Kind
		selection string
		focus     proto.FocusResult
		into      proto.App // inserted into; none: the card
		press     bool
		reason    deliver.Reason
	}{
		{name: "the same app", kind: store.KindTranscribe, focus: inSlack, into: slack, press: true},
		{name: "another app's text field", kind: store.KindTranscribe, focus: inTextEdit, into: textEdit},
		{name: "nothing focused in another app", kind: store.KindTranscribe, focus: proto.FocusResult{PID: 410, Error: "no focused element"}, reason: deliver.ReasonNotEditable},
		{name: "a password field", kind: store.KindTranscribe, focus: proto.FocusResult{PID: textEdit.PID, Role: "AXTextField", Subrole: "AXSecureTextField", Editable: true}, reason: deliver.ReasonSecure},
		{name: "VoxtMini's own window", kind: store.KindTranscribe, focus: proto.FocusResult{PID: 77, Role: "AXTextField", Editable: true}, reason: deliver.ReasonNotFront},
		{name: "translated speech into another app", kind: store.KindTranslate, focus: inTextEdit, into: textEdit},
		{name: "a selection, another app in front", kind: store.KindTranslate, selection: "Good morning", focus: inTextEdit, reason: deliver.ReasonNotFront},
		{name: "a selection in the same app", kind: store.KindTranslate, selection: "Good morning", focus: inSlack, into: slack},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, &fakeFile{text: "hello"}, &fakeLLM{text: "Hello."}, func(c *Config, s *settings.Settings) {
				c.Select = &fakeSelector{text: tc.selection}
				c.Self = 77 // no Activate: VoxtMini in front stays so
				c.Scene = &SceneConfig{Rules: sceneRules, URL: (&fakeURL{}).read}
				c.LLMFirstToken, c.LLMTimeout = time.Second, time.Second
			})
			h.text.focus = tc.focus
			id, err := h.m.Start(StartRequest{Kind: tc.kind, Target: slack})
			if err != nil {
				t.Fatal(err)
			}
			if tc.selection == "" {
				h.speak(id, 3)
			}
			end := h.rec.wait(t)
			h.text.mu.Lock()
			pasted, presses := h.text.pasted, h.text.presses
			h.text.mu.Unlock()
			es := h.hist.all()
			if end.State != Done || len(es) != 1 {
				t.Fatalf("end %+v, entries %+v", end, es)
			}
			e := es[0]
			if tc.into.PID == 0 {
				if len(pasted) != 0 || end.Inserted || !end.Card || end.Delivery != tc.reason || e.AppName != "Slack" || e.Delivery != "card" || e.InsertedBundle != "" {
					t.Errorf("card: pasted %q, end %+v, entry %s %s", pasted, end, e.AppName, e.Delivery)
				}
				return
			}
			if len(pasted) != 1 || !end.Inserted || end.Card || end.InsertedInto != tc.into || e.AppName != "Slack" || e.AppBundle != slack.BundleID || e.Delivery != "insert" {
				t.Errorf("inserted: pasted %q, end %+v, entry %s %s %s", pasted, end, e.AppName, e.AppBundle, e.Delivery)
			}
			moved := tc.into.PID != slack.PID
			if moved && (e.InsertedBundle != tc.into.BundleID || e.InsertedName != tc.into.Name) || !moved && (e.InsertedBundle != "" || e.InsertedName != "") {
				t.Errorf("inserted into %q %q, want %+v", e.InsertedBundle, e.InsertedName, tc.into)
			}
			if (presses[0] != nil) != tc.press {
				t.Errorf("auto key %+v, want %v", presses[0], tc.press)
			}
			if tc.kind == store.KindTranscribe && e.RuleID != "g-chat" {
				t.Errorf("rule %q: the start app's group composed it", e.RuleID)
			}
		})
	}
}

// TestDeliverUnconfirmed: a paste the focused element did not show (the
// helper's check) is no insert: the card shows the result with why, the
// history says card, the log says what the element read; with secure
// input on in another app, the reason says so. A check that cannot tell
// is an insert, as before.
func TestDeliverUnconfirmed(t *testing.T) {
	terminal := &proto.App{PID: 1702, BundleID: "com.apple.Terminal", Name: "Terminal"}
	for _, tc := range []struct {
		name     string
		check    string
		secure   *proto.App
		inserted bool
		reason   deliver.Reason
	}{
		{name: "inserted", check: proto.CheckInserted, inserted: true},
		{name: "unknown", check: proto.CheckUnknown, inserted: true},
		{name: "unchanged", check: proto.CheckUnchanged, reason: deliver.ReasonUnconfirmed},
		{name: "unchanged, secure input", check: proto.CheckUnchanged, secure: terminal, reason: deliver.ReasonSecureInput},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, &fakeFile{text: "hello"}, nil, nil)
			h.text.focus = proto.FocusResult{PID: slack.PID, App: &slack, Role: "AXTextArea", Editable: true}
			h.text.check, h.text.secure = tc.check, tc.secure
			id, err := h.m.Start(StartRequest{Kind: store.KindTranscribe, Target: slack})
			if err != nil {
				t.Fatal(err)
			}
			h.speak(id, 3)
			end := h.rec.wait(t)
			es := h.hist.all()
			if end.State != Done || len(es) != 1 {
				t.Fatalf("end %+v, entries %+v", end, es)
			}
			h.text.mu.Lock()
			verify := h.text.verify
			h.text.mu.Unlock()
			if len(verify) != 1 || verify[0] != deliver.DefaultVerifyMS {
				t.Errorf("verify %v: every insert is checked", verify)
			}
			want := "insert"
			if !tc.inserted {
				want = "card"
			}
			if end.Inserted != tc.inserted || end.Card == tc.inserted || end.Delivery != tc.reason || es[0].Delivery != want {
				t.Errorf("end inserted %v card %v delivery %q, entry %q", end.Inserted, end.Card, end.Delivery, es[0].Delivery)
			}
			h.mu.Lock()
			logs := strings.Join(h.logs, "\n")
			h.mu.Unlock()
			if !strings.Contains(logs, "delivery: focus AXTextArea in Slack") {
				t.Errorf("no delivery line in the log:\n%s", logs)
			}
		})
	}
}

// TestKeepClipboard: a pasted result stays on the clipboard unless the
// settings restore the earlier content.
func TestKeepClipboard(t *testing.T) {
	for _, restore := range []bool{false, true} {
		h := newHarness(t, &fakeFile{text: "hello"}, nil, func(_ *Config, s *settings.Settings) {
			s.General.RestoreClipboard = restore
		})
		h.speak(h.start(), 3)
		if end := h.rec.wait(t); !end.Inserted {
			t.Fatalf("restore %v: end %+v", restore, end)
		}
		h.text.mu.Lock()
		keep := h.text.keep
		h.text.mu.Unlock()
		if len(keep) != 1 || keep[0] == restore {
			t.Errorf("restore %v: keepClipboard %v", restore, keep)
		}
	}
}

// A trigger can ask for a card or clipboard even when the focused app
// is editable. A failed clipboard operation must not turn into an insert.
func TestExplicitDelivery(t *testing.T) {
	for _, tc := range []struct {
		name string
		copy func(string) error
		want string
	}{
		{"card", nil, "card"},
		{"clipboard", func(string) error { return nil }, "copy"},
		{"missing", nil, ""},
		{"failed", func(string) error { return context.Canceled }, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, &fakeFile{text: "hello"}, nil, func(c *Config, _ *settings.Settings) { c.Copy = tc.copy })
			h.audio.maxFrame = 6
			card := tc.name == "card"
			if _, err := h.m.Start(StartRequest{Kind: store.KindTranscribe, Target: slack, Card: card, Clipboard: !card}); err != nil {
				t.Fatal(err)
			}
			s := h.rec.wait(t)
			if s.State != Done || s.Result != "hello" || s.Card != card || s.Copied != (tc.want == "copy") || s.Inserted || len(h.text.pastes()) != 0 {
				t.Fatalf("state=%s card=%t inserted=%t result=%q", s.State, s.Card, s.Inserted, s.Result)
			}
			if e := h.hist.all(); len(e) != 1 || e[0].Delivery != tc.want {
				t.Fatalf("want history delivery %q, got %+v", tc.want, e)
			}
		})
	}
}
