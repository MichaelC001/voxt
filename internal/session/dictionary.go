package session

// The dictionary in a session: the terms of the session's app
// enhancement group (dict.Scoped), the aliases replaced in what was
// heard (spoken, cleanup.go), the hints and the glossary, and the uses
// counted when the session ends with a result.

import (
	"context"
	"time"

	"github.com/hehehai/VoxtMini/internal/appctx"
	"github.com/hehehai/VoxtMini/internal/compose"
	"github.com/hehehai/VoxtMini/internal/dict"
	"github.com/hehehai/VoxtMini/internal/store"
)

// termScope holds one read-only view of the run's dictionary. The match
// can change from a browser to a site, and deleting a group makes its
// terms global, so check the current group IDs on each use.
type termScope struct {
	group  string
	ids    []string
	terms  []store.Term
	prompt []compose.Term
}

func (s *termScope) matches(group string, groups []appctx.Group) bool {
	if s == nil || group != s.group || len(groups) != len(s.ids) {
		return false
	}
	for i, id := range s.ids {
		if id != groups[i].ID {
			return false
		}
	}
	return true
}

// termsIn runs serially: warmLLM builds its prompt before openStream,
// and listen waits for the open (including hints) before using terms again.
func (r *run) termsIn(group string) []store.Term {
	if len(r.terms) == 0 {
		return nil
	}
	sc := r.m.cfg.Scene
	var rules appctx.Rules
	if sc != nil && sc.Rules != nil {
		rules = sc.Rules()
	}
	if r.scope.matches(group, rules.Groups) {
		return r.scope.terms
	}
	s := &termScope{group: group}
	var exists func(string) bool
	if sc != nil && sc.Rules != nil {
		s.ids = make([]string, len(rules.Groups))
		groups := make(map[string]bool, len(rules.Groups))
		for i := range rules.Groups {
			s.ids[i] = rules.Groups[i].ID
			groups[s.ids[i]] = true
		}
		exists = func(id string) bool { return groups[id] }
	}
	s.terms = dict.Scoped(r.terms, group, exists)
	r.scope = s
	return s.terms
}

// sceneTerms are the terms of the session's group (waiting for it, as
// the composer does).
func (r *run) sceneTerms() []store.Term { return r.termsIn(r.scene().GroupID()) }

// glossary shares the enabled terms between warm-up and the real
// prompt. Keep no spare capacity for disabled terms.
func (r *run) glossary() []compose.Term {
	if !r.settings.Dictionary.Enabled || !r.settings.Dictionary.Glossary {
		return nil
	}
	terms := r.sceneTerms()
	if len(terms) == 0 {
		return nil
	}
	if r.scope.prompt != nil {
		return r.scope.prompt
	}
	n := 0
	for i := range terms {
		if terms[i].Enabled {
			n++
		}
	}
	if n == 0 {
		return nil
	}
	out := make([]compose.Term, 0, n)
	for i := range terms {
		if t := &terms[i]; t.Enabled {
			out = append(out, compose.Term{Term: t.Term, Aliases: t.Aliases})
		}
	}
	r.scope.prompt = out
	return out
}

// earlyGroup is the session's group as far as it is known, without
// waiting: a browser whose address is still being read counts as an app
// (the speech model's hints go out as the recording starts).
func (r *run) earlyGroup() string {
	if m, ok := r.knownScene(); ok {
		return m.GroupID()
	}
	r.sc.mu.Lock()
	defer r.sc.mu.Unlock()
	return r.sc.fallback.GroupID()
}

// hints are the dictionary's terms for the speech model (dict.Hints:
// the enabled ones of the session's group, its own first, then the most
// used).
func (r *run) hints() []string {
	if !r.settings.Dictionary.Enabled || !r.settings.Dictionary.ASRHints {
		return nil
	}
	g := r.earlyGroup()
	return dict.Hints(r.termsIn(g), g)
}

// recordUses counts a use of each term the session's result has, or
// whose alias it replaced (Config.RecordUses). Not for tries.
func (r *run) recordUses(result string) {
	cfg := r.m.cfg
	if r.req.Try || cfg.RecordUses == nil || !r.settings.Dictionary.Enabled || result == "" || len(r.terms) == 0 {
		return
	}
	ids := dict.Used(result, r.sceneTerms())
	if len(r.changes) != 0 {
		// Used already visits each term once. Count a replaced term even
		// if clean-up removed it, but not again for each spelling.
		seen := make(map[string]bool, len(ids))
		for _, id := range ids {
			seen[id] = true
		}
		for _, c := range r.changes {
			if !seen[c.TermID] {
				seen[c.TermID] = true
				ids = append(ids, c.TermID)
			}
		}
	}
	if len(ids) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := cfg.RecordUses(ctx, ids, r.now()); err != nil {
		r.logf("warning", "dictionary uses: %v", err)
	}
}

// ReplaceChanges already gives us each exact (From, To) pair once, in order.
func corrections(cs []dict.Change) []store.Correction {
	if len(cs) == 0 {
		return nil
	}
	out := make([]store.Correction, len(cs))
	for i, c := range cs {
		out[i] = store.Correction{From: c.From, To: c.To}
	}
	return out
}
