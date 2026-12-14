package dict

import (
	"cmp"
	"slices"
	"strings"

	"github.com/hehehai/VoxtMini/internal/store"
)

func compareUse(a, b *store.Term) int {
	if a.Uses != b.Uses {
		return cmp.Compare(b.Uses, a.Uses)
	}
	return b.LastUsed.Compare(a.LastUsed)
}

// ByCategory groups references to terms, keeping the store order unless
// sorted by use. Unknown categories belong to the default (empty ID).
func ByCategory(terms []store.Term, cats []store.Category, byUse bool) map[string][]*store.Term {
	groups := make(map[string][]*store.Term, len(cats)+1)
	for _, cat := range cats {
		groups[cat.ID] = nil
	}
	for i := range terms {
		id := terms[i].Category
		if _, ok := groups[id]; !ok {
			id = ""
		}
		groups[id] = append(groups[id], &terms[i])
	}
	if byUse {
		for _, group := range groups {
			slices.SortStableFunc(group, func(a, b *store.Term) int {
				if order := compareUse(a, b); order != 0 {
					return order
				}
				return strings.Compare(strings.ToLower(a.Term), strings.ToLower(b.Term))
			})
		}
	}
	return groups
}

// Hints are enabled terms (not aliases), once each ignoring case.
// The session's group comes first, then the most used, last used and
// most recently changed. Services with a limit cut the list from the end.
func Hints(terms []store.Term, group string) []string {
	ts := make([]*store.Term, 0, len(terms))
	for i := range terms {
		if terms[i].Enabled {
			ts = append(ts, &terms[i])
		}
	}
	slices.SortStableFunc(ts, func(a, b *store.Term) int {
		if ga, gb := a.Group == group, b.Group == group; group != "" && ga != gb {
			if ga {
				return -1
			}
			return 1
		}
		if order := compareUse(a, b); order != 0 {
			return order
		}
		return b.UpdatedAt.Compare(a.UpdatedAt)
	})
	out := make([]string, 0, len(ts))
	seen := make(map[string]bool, len(ts))
	for _, t := range ts {
		w := oneLine(t.Term)
		key := strings.ToLower(w)
		if w != "" && !seen[key] {
			seen[key] = true
			out = append(out, w)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
