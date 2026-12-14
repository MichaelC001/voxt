package dict

import (
	"iter"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/hehehai/VoxtMini/internal/store"
)

// Change is a replacement ReplaceChanges made: From as it was in the text, To
// the term (TermID) written instead.
type Change struct {
	TermID   string
	From, To string
}

// ReplaceChanges writes the enabled terms' spelling for their aliases in text,
// a transcript: aliases are, by definition, what speech recognition
// writes for a term ("Or Link" for Auralink). Latin aliases match whole
// words, ignoring case, any run of spaces for a space; Chinese,
// Japanese and Korean ones match anywhere. At each place the longest
// match wins, and a term already written as itself stays (so it
// changes its own output no further). An alias two terms share goes to
// the first.
// It also returns what it replaced: each (From, To) once, in the text's
// order.
func ReplaceChanges(text string, terms []store.Term) (string, []Change) {
	type match struct {
		end      int
		term, id string
	}
	best := make(map[int]match)
	index := textIndex{text: text, small: len(terms) < indexThreshold}
	add := func(s, term, id string) {
		for i, end := range index.matches(s) {
			// From the same start, a longer pattern always consumes more
			// text, even across runs of spaces. Keep the first on a tie.
			if end > best[i].end {
				best[i] = match{end, term, id}
			}
		}
	}
	for _, t := range terms {
		term := strings.TrimSpace(t.Term)
		if !t.Enabled || term == "" {
			continue
		}
		replaced := false
		for _, a := range t.Aliases {
			if a = strings.TrimSpace(a); a != "" && !strings.EqualFold(a, term) {
				add(a, term, t.ID)
				replaced = true
			}
		}
		if replaced {
			add(term, "", t.ID)
		}
	}

	if len(best) == 0 {
		return text, nil
	}
	var changes []Change
	seen := make(map[store.Correction]bool)
	var b strings.Builder
	written, skip := 0, 0
	for i := range text {
		if i < skip {
			continue
		}
		m, ok := best[i]
		if !ok {
			continue
		}
		skip = m.end
		if m.term == "" {
			continue
		}
		if written == 0 {
			b.Grow(len(text))
			changes = make([]Change, 0, min(len(best), len(terms)))
		}
		b.WriteString(text[written:i])
		b.WriteString(m.term)
		written = m.end
		pair := store.Correction{From: text[i:m.end], To: m.term}
		if !seen[pair] {
			seen[pair] = true
			changes = append(changes, Change{TermID: m.id, From: pair.From, To: pair.To})
		}
	}
	if written == 0 {
		return text, nil
	}
	b.WriteString(text[written:])
	return b.String(), changes
}

// Used lists the ids of the enabled terms written in text, as their
// spelling (ignoring case, any run of spaces for a space; Latin terms as
// whole words, as ReplaceChanges matches): the terms a session's result used.
func Used(text string, terms []store.Term) []string {
	var ids []string
	index := textIndex{text: text, small: len(terms) < indexThreshold}
	for _, t := range terms {
		if t.Enabled {
			for range index.matches(strings.TrimSpace(t.Term)) {
				ids = append(ids, t.ID)
				break
			}
		}
	}
	return ids
}

const indexThreshold = 8 // A handful of terms is cheaper to check directly.

// Index the transcript, not the dictionary. Each pattern looks up the
// offsets of its first three non-space letters (or a shorter first word).
// Build only the prefix lengths in use; most patterns need no further work.
type textIndex struct {
	text      string
	small     bool
	positions [4]map[uint64][]int
}

func (x *textIndex) matches(s string) iter.Seq2[int, int] {
	return func(yield func(int, int) bool) {
		if s == "" || x.text == "" {
			return
		}
		if x.small {
			first, _ := utf8.DecodeRuneInString(s)
			first = fold(first)
			for i, r := range x.text {
				if fold(r) != first {
					continue
				}
				if n := matchAt(x.text, i, s); n > 0 && !yield(i, i+n) {
					return
				}
			}
			return
		}
		key, size := prefix(s, 3)
		pos := x.positions[size]
		if pos == nil {
			pos = make(map[uint64][]int)
			for i := range x.text {
				if k, n := prefix(x.text[i:], size); n == size {
					pos[k] = append(pos[k], i)
				}
			}
			x.positions[size] = pos
		}
		for _, i := range pos[key] {
			if n := matchAt(x.text, i, s); n > 0 && !yield(i, i+n) {
				return
			}
		}
	}
}

// Each Unicode code point fits in 21 bits. Pack up to three in a key.
func prefix(s string, limit int) (key uint64, n int) {
	for _, r := range s {
		if unicode.IsSpace(r) {
			break
		}
		key = key<<21 | uint64(fold(r))
		n++
		if n == limit {
			break
		}
	}
	return key, n
}

// Use the smallest rune in the SimpleFold cycle so K, k and K share a key.
func fold(r rune) rune {
	if r < utf8.RuneSelf {
		if 'a' <= r && r <= 'z' {
			return r - ('a' - 'A')
		}
		return r
	}
	smallest := r
	for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
		smallest = min(smallest, f)
	}
	return smallest
}

// matchAt returns how many bytes of text[i:] match the trimmed pattern,
// allowing runs of whitespace and requiring word boundaries at Latin ends.
func matchAt(text string, i int, pattern string) int {
	j := i
	rest := pattern
	for len(rest) > 0 {
		if j == len(text) {
			return 0
		}
		want, n := utf8.DecodeRuneInString(rest)
		got, size := utf8.DecodeRuneInString(text[j:])
		if unicode.IsSpace(want) {
			if !unicode.IsSpace(got) {
				return 0
			}
			rest = strings.TrimLeftFunc(rest[n:], unicode.IsSpace)
			j = len(text) - len(strings.TrimLeftFunc(text[j+size:], unicode.IsSpace))
			continue
		}
		if got != want && fold(got) != fold(want) {
			return 0
		}
		rest = rest[n:]
		j += size
	}
	first, _ := utf8.DecodeRuneInString(pattern)
	last, _ := utf8.DecodeLastRuneInString(pattern)
	if before, _ := utf8.DecodeLastRuneInString(text[:i]); i > 0 && wordRune(first) && wordRune(before) {
		return 0
	}
	if after, _ := utf8.DecodeRuneInString(text[j:]); j < len(text) && wordRune(last) && wordRune(after) {
		return 0
	}
	return j - i
}

// wordRune: a letter or digit of a script that separates its words with
// spaces (not Chinese, Japanese or Korean, whose aliases match anywhere).
func wordRune(r rune) bool {
	if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
		return false
	}
	return !unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul)
}
