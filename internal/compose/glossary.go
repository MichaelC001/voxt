package compose

import (
	"bytes"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Limits of the glossary. A dictionary of up to GlossaryAllUpTo terms
// goes in whole, in its order; a larger one only with the terms found in
// the text: unrelated terms would only cost tokens and distract the model.
const (
	MaxGlossaryTerms = 60
	MaxGlossaryChars = 2000
	GlossaryAllUpTo  = 30
)

// Glossary lists the terms that fit the limits, one per line ("- Term
// (heard as: alias, alias)"): a dictionary of at most GlossaryAllUpTo
// terms whole, in its order, whatever text says (the system prompt stays
// the same from one dictation to the next, which the model's prompt cache
// keeps); a larger one only with the terms found in text (their spelling
// or an alias, ignoring case and spaces). "" when there are none.
func Glossary(terms []Term, text, set string) string {
	g, _ := glossary(terms, "", text, set)
	return g
}

// Keep the first GlossaryAllUpTo distinct terms without touching the text.
// On crossing the threshold, filter those too. Record even unmatched terms:
// a duplicate cannot add an alias its first occurrence didn't have.
func glossary(terms []Term, instruction, text, set string) (lines string, filtered bool) {
	// Store all lowercase keys in one buffer instead of allocating per term.
	var keys strings.Builder
	var size int
	for i := range terms {
		size += len(terms[i].Term)
	}
	keys.Grow(size)
	seen := make(map[string]struct{}, len(terms))
	selected := make([]Term, 0, MaxGlossaryTerms)
	var matches func(string) bool
	absent := func(t Term) bool {
		return !matches(t.Term) && !slices.ContainsFunc(t.Aliases, matches)
	}
	for _, t := range terms {
		t.Term = strings.TrimSpace(t.Term)
		key := termKey(&keys, t.Term)
		if _, ok := seen[key]; ok || key == "" {
			continue
		}
		seen[key] = struct{}{}
		if len(seen) == GlossaryAllUpTo+1 {
			matches = glossaryMatcher(instruction, text)
			if matches == nil {
				return "", true
			}
			selected = slices.DeleteFunc(selected, absent)
		}
		if matches != nil && absent(t) {
			continue
		}
		selected = append(selected, t)
		if len(selected) == MaxGlossaryTerms {
			break
		}
	}
	return glossaryLines(selected, set), matches != nil
}

// termKey appends strings.ToLower(s), retaining spaces, dashes and
// underscores: those are ignored only when matching against the speech.
func termKey(keys *strings.Builder, s string) string {
	start := keys.Len()
	for _, r := range s {
		r = unicode.ToLower(r)
		if r < utf8.RuneSelf {
			keys.WriteByte(byte(r))
		} else {
			keys.WriteRune(r)
		}
	}
	return keys.String()[start:]
}

// Normalize the text once and reuse scratch space for terms and aliases.
// Whitespace drops out, including the newline between instruction and text.
func glossaryMatcher(instruction, text string) func(string) bool {
	haystack := make([]byte, 0, len(instruction)+len(text))
	haystack = normalizeTerm(haystack, instruction)
	haystack = normalizeTerm(haystack, text)
	if len(haystack) == 0 {
		return nil
	}
	// A long transcript is expensive to rescan for every miss. Record its
	// adjacent byte pairs (one bit per pair); a missing pair rules out the
	// whole word. Always check surviving words against the actual text.
	var pairs *[256][4]uint64
	if len(haystack) > 1024 {
		pairs = new([256][4]uint64)
		for i := 1; i < len(haystack); i++ {
			pairs[haystack[i-1]][haystack[i]/64] |= 1 << (haystack[i] % 64)
		}
	}
	var needle []byte
	return func(s string) bool {
		needle = normalizeTerm(needle[:0], s)
		if pairs != nil {
			for i := 1; i < len(needle); i++ {
				if pairs[needle[i-1]][needle[i]/64]&(1<<(needle[i]%64)) == 0 {
					return false
				}
			}
		}
		return len(needle) > 0 && bytes.Contains(haystack, needle)
	}
}

func normalizeTerm(dst []byte, s string) []byte {
	for _, r := range s {
		if !unicode.IsSpace(r) && r != '-' && r != '_' {
			dst = utf8.AppendRune(dst, unicode.ToLower(r))
		}
	}
	return dst
}

func glossaryLines(terms []Term, set string) string {
	open, sep, close := " (heard as: ", ", ", ")"
	if set == Chinese {
		open, sep, close = "（可能被听成：", "、", "）"
	}
	buf := make([]byte, 0, MaxGlossaryChars)
	for _, t := range terms {
		start := len(buf)
		if start > 0 {
			buf = append(buf, '\n')
		}
		buf = append(buf, "- "...)
		buf = append(buf, t.Term...)
		prefix := open
		for _, a := range t.Aliases {
			if a = strings.TrimSpace(a); a != "" && !strings.EqualFold(a, t.Term) {
				buf = append(buf, prefix...)
				prefix = sep
				buf = append(buf, a...)
			}
		}
		if prefix == sep {
			buf = append(buf, close...)
		}
		if len(buf) > MaxGlossaryChars {
			buf = buf[:start]
			break
		}
	}
	return string(buf)
}
