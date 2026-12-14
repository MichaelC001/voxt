package session

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hehehai/VoxtMini/internal/appctx"
	"github.com/hehehai/VoxtMini/internal/compose"
	"github.com/hehehai/VoxtMini/internal/dict"
	"github.com/hehehai/VoxtMini/internal/settings"
	"github.com/hehehai/VoxtMini/internal/store"
)

// TestDictionaryScopeUsesCorrections: a session uses the terms of no
// group, of its own group and of a group that no longer exists (not
// another group's); its own group's terms go first in the hints; the
// history keeps what the aliases became, and the terms the result has
// (or whose alias it replaced) count a use. A try (no group) counts
// none.
func TestDictionaryScopeUsesCorrections(t *testing.T) {
	terms := []store.Term{
		{ID: "t1", Term: "VoxtMini", Aliases: []string{"aura link"}, Enabled: true, Uses: 5},
		{ID: "t2", Term: "Slackbot", Aliases: []string{"slack bought"}, Enabled: true, Group: "g-chat"},
		{ID: "t3", Term: "Codex", Aliases: []string{"code ex"}, Enabled: true, Group: "g-code"},
		{ID: "t4", Term: "Gone", Aliases: []string{"gone term"}, Enabled: true, Group: "g-deleted"},
		{ID: "t5", Term: "Kubernetes", Enabled: true},
		{ID: "t6", Term: "Unused", Enabled: true},
	}
	for _, try := range []bool{false, true} {
		var mu sync.Mutex
		var used [][]string
		file := &fakeFile{text: "aura link and slack bought, code ex, gone term, Aura Link, Kubernetes"}
		h := newHarness(t, file, nil, func(c *Config, s *settings.Settings) {
			c.Glossary = func(context.Context) ([]store.Term, error) { return terms, nil }
			c.RecordUses = func(_ context.Context, ids []string, at time.Time) error {
				mu.Lock()
				used = append(used, ids)
				mu.Unlock()
				return nil
			}
			c.Scene = &SceneConfig{Rules: sceneRules}
		})
		id, err := h.m.Start(StartRequest{Kind: store.KindTranscribe, Target: slack, Try: try})
		if err != nil {
			t.Fatal(err)
		}
		h.speak(id, 3)
		end := h.rec.wait(t)
		result, wantHints := "VoxtMini and Slackbot, code ex, Gone, VoxtMini, Kubernetes", []string{"Slackbot", "VoxtMini", "Gone", "Kubernetes", "Unused"}
		if try {
			result, wantHints = "VoxtMini and slack bought, code ex, Gone, VoxtMini, Kubernetes", []string{"VoxtMini", "Gone", "Kubernetes", "Unused"}
		}
		if end.Result != result {
			t.Fatalf("try %v: result %q", try, end.Result)
		}
		file.mu.Lock()
		hints := file.hints
		file.mu.Unlock()
		if !slices.Equal(hints, wantHints) {
			t.Errorf("try %v: hints %q, want %q", try, hints, wantHints)
		}
		mu.Lock()
		got := used
		mu.Unlock()
		if try {
			if len(got) != 0 || len(h.hist.all()) != 0 {
				t.Errorf("a try counted %q", got)
			}
			continue
		}
		if len(got) != 1 {
			t.Fatalf("uses %q", got)
		}
		if ids := got[0]; !slices.Equal(ids, []string{"t1", "t2", "t4", "t5"}) {
			t.Errorf("used %q", ids)
		}
		es := h.hist.all()
		want := []store.Correction{{From: "aura link", To: "VoxtMini"}, {From: "slack bought", To: "Slackbot"}, {From: "gone term", To: "Gone"}, {From: "Aura Link", To: "VoxtMini"}}
		if len(es) != 1 || !reflect.DeepEqual(es[0].Corrections, want) {
			t.Errorf("corrections %+v", es)
		}
	}
}

// A translation may omit a corrected term. Count it once, after the
// terms in the result, but keep each distinct spelling in the history.
func TestDictionaryAliasOnlyUses(t *testing.T) {
	r := run{m: &Manager{}, terms: []store.Term{
		{ID: "a", Term: "Auralink", Aliases: []string{"Or Link"}, Enabled: true},
		{ID: "v", Term: "VoxtMini", Aliases: []string{"Vox"}, Enabled: true},
		{ID: "b", Term: "Other", Aliases: []string{"Or Link"}, Enabled: true},
	}}
	r.settings.Dictionary.Enabled = true
	r.m.cfg.Now = time.Now
	var used []string
	r.m.cfg.RecordUses = func(_ context.Context, ids []string, _ time.Time) error {
		used = ids
		return nil
	}
	r.startScene()
	_, r.changes = dict.ReplaceChanges("Or Link, Vox, Or  Link, Or Link", r.sceneTerms())
	r.recordUses("VoxtMini")
	if !slices.Equal(used, []string{"v", "a"}) {
		t.Errorf("used %q", used)
	}
	want := []store.Correction{{From: "Or Link", To: "Auralink"}, {From: "Vox", To: "VoxtMini"}, {From: "Or  Link", To: "Auralink"}}
	if got := corrections(r.changes); !slices.Equal(got, want) {
		t.Errorf("corrections %+v", got)
	}
}

// Compare each step with a fresh scope, even when the live rule IDs
// change in place while the session's matched site stays the same.
func TestDictionaryScopeChanges(t *testing.T) {
	rules := sceneRules()
	r := run{m: &Manager{}, terms: []store.Term{
		{Term: "Browser", Group: "g-browser", Enabled: true},
		{Term: "global", Enabled: true, Uses: 99},
		{Term: "Code", Group: "g-code", Aliases: []string{"coed"}, Enabled: true},
		{Term: "GLOBAL", Group: "g-code", Enabled: true},
		{Term: "Off", Group: "g-off", Enabled: true},
		{Term: "Disabled"},
		{Term: "Deleted", Group: "gone", Enabled: true},
	}}
	r.settings.Dictionary.Enabled, r.settings.Dictionary.ASRHints, r.settings.Dictionary.Glossary = true, true, true
	r.m.cfg.Scene = &SceneConfig{Rules: func() appctx.Rules { return rules }}
	r.sc.done = make(chan struct{})
	r.sc.fallback.Group = &rules.Groups[1]
	fresh := func(group string) []store.Term {
		return dict.Scoped(r.terms, group, func(id string) bool {
			return slices.ContainsFunc(rules.Groups, func(g appctx.Group) bool { return g.ID == id })
		})
	}
	if got, want := r.hints(), dict.Hints(fresh("g-browser"), "g-browser"); !slices.Equal(got, want) {
		t.Fatalf("early hints %q, want %q", got, want)
	}
	r.sc.match.Group = &rules.Groups[0]
	close(r.sc.done)
	check := func() {
		t.Helper()
		terms := fresh("g-code")
		var want []compose.Term
		for _, term := range terms {
			if term.Enabled {
				want = append(want, compose.Term{Term: term.Term, Aliases: term.Aliases})
			}
		}
		if got := r.glossary(); !reflect.DeepEqual(got, want) {
			t.Fatalf("glossary %v, want %v", got, want)
		}
		if got := r.sceneTerms(); !reflect.DeepEqual(got, terms) {
			t.Fatalf("terms %v, want %v", got, terms)
		}
		if got, want := r.hints(), dict.Hints(terms, "g-code"); !slices.Equal(got, want) {
			t.Fatalf("hints %q, want %q", got, want)
		}
	}
	check()
	check()
	rules.Groups[3].ID = "gone"
	check()
	rules.Groups = nil
	check()
}

func TestDictionaryGlossarySparse(t *testing.T) {
	for _, enabled := range []int{0, 1} {
		r := run{m: &Manager{}, terms: make([]store.Term, 10_000)}
		r.settings.Dictionary.Enabled, r.settings.Dictionary.Glossary = true, true
		r.startScene()
		if enabled != 0 {
			r.terms[9999] = store.Term{Term: "Only", Enabled: true}
		}
		if got := r.glossary(); len(got) != enabled || cap(got) != enabled || enabled == 0 && got != nil {
			t.Errorf("%d enabled: glossary len %d cap %d", enabled, len(got), cap(got))
		}
	}
}

// BenchmarkDictionaryChanges measures two ordinary replacements and a
// long transcript where every alias is different.
func BenchmarkDictionaryChanges(b *testing.B) {
	for _, n := range []int{2, 4096} {
		r := run{m: &Manager{}, terms: make([]store.Term, n)}
		r.m.cfg.Now = time.Now
		r.m.cfg.RecordUses = func(context.Context, []string, time.Time) error { return nil }
		r.settings.Dictionary.Enabled = true
		r.startScene()
		aliases := make([]string, n)
		for i := range r.terms {
			id := fmt.Sprintf("%03x", i)
			aliases[i] = id + " Cloud"
			r.terms[i] = store.Term{ID: id, Term: id + "Cloud", Aliases: []string{aliases[i]}, Enabled: true}
		}
		text := strings.Join(aliases, ", ")
		_, changes := dict.ReplaceChanges(text, r.terms)
		b.Run(fmt.Sprintf("%d/History", n), func(b *testing.B) {
			for b.Loop() {
				corrections(changes)
			}
		})
		b.Run(fmt.Sprintf("%d/All", n), func(b *testing.B) {
			for b.Loop() {
				result, changes := dict.ReplaceChanges(text, r.terms)
				r.changes = changes
				r.recordUses(result)
				corrections(changes)
			}
		})
	}
}

func BenchmarkDictionary10K(b *testing.B) {
	rules := appctx.Rules{Groups: make([]appctx.Group, 16)}
	for i := range rules.Groups {
		rules.Groups[i].ID = fmt.Sprintf("group-%02d", i)
	}
	r := run{m: &Manager{}, terms: make([]store.Term, 10_000)}
	r.m.cfg.Scene = &SceneConfig{Rules: func() appctx.Rules { return rules }}
	r.sc.fallback.Group = &rules.Groups[0]
	r.settings.Dictionary.Enabled, r.settings.Dictionary.ASRHints = true, true
	for i := range r.terms {
		r.terms[i] = store.Term{Term: fmt.Sprintf("Project %04d", i), Enabled: i%11 != 0, Uses: i * 37 % 113}
	}
	for _, name := range []string{"Global", "Mixed"} {
		if name == "Mixed" {
			for i := 0; i < len(r.terms); i += 3 {
				r.terms[i].Group = rules.Groups[i%len(rules.Groups)].ID
			}
		}
		b.Run(name+"/Scope", func(b *testing.B) {
			for b.Loop() {
				r.scope = nil
				r.termsIn(rules.Groups[0].ID)
			}
		})
		b.Run(name+"/Hints", func(b *testing.B) {
			for b.Loop() {
				r.scope = nil
				r.hints()
			}
		})
	}
}

// Measure one run, not a hot cache: warm-up and the real prompt, plus
// scope lookups for alias replacement and counting uses.
func BenchmarkSessionGlossary(b *testing.B) {
	rules := sceneRules()
	m := &Manager{}
	m.cfg.Scene = &SceneConfig{Rules: func() appctx.Rules { return rules }}
	done := make(chan struct{})
	close(done)
	for _, n := range []int{12, 10_000} {
		for _, scope := range []string{"Global", "Mixed"} {
			terms := make([]store.Term, n)
			for i := range terms {
				terms[i] = store.Term{Term: fmt.Sprintf("Project %04d", i), Enabled: i%11 != 0}
				if scope == "Mixed" && i%3 == 0 {
					terms[i].Group = rules.Groups[i%len(rules.Groups)].ID
				}
			}
			b.Run(fmt.Sprintf("%d/%s", n, scope), func(b *testing.B) {
				r := run{m: m, terms: terms}
				r.sc.done, r.sc.match.Group = done, &rules.Groups[0]
				r.settings.Dictionary.Enabled, r.settings.Dictionary.Glossary = true, true
				for b.Loop() {
					r.scope = nil
					r.glossary()
					r.sceneTerms()
					r.glossary()
					r.sceneTerms()
				}
			})
		}
	}
}
