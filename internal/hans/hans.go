// Package hans writes Chinese in Simplified characters: VoxtMini's
// Chinese is Simplified Chinese only (user, 2026-11-13), whatever a
// speech or language model wrote (Whisper often writes Traditional for
// Mandarin, Qwen3-ASR and remote services sometimes). Simplify converts
// with OpenCC's Traditional-to-Simplified tables (t2s.txt, gen.go):
// phrases first, the longest that matches, else character by character.
//
// Japanese is never converted: many of its kanji are Traditional Chinese
// characters (東京, 時間, 電話, 後), which the tables would change. A text
// with kana in it is Japanese and left as it is; the caller skips a text
// it knows is Japanese (Japanese is the language in use). Other scripts,
// English among them, have no entry in the tables.
//
// Imports: none (leaf).
package hans

//go:generate go run gen.go

import (
	_ "embed"
	"strings"
	"sync"
	"unicode/utf8"
)

//go:embed t2s.txt
var table string

// gen.go writes single characters first, then sorted phrases. One lookup
// finds both the character conversion and the range of possible phrases.
type dictionary struct {
	chars   map[rune]character
	phrases []phrase
}

type character struct {
	to         rune   // single-character conversion (zero for none)
	first, end uint16 // slice of phrases starting with this character
}

type phrase struct{ key, value string }

var rules = sync.OnceValue(load)

func load() *dictionary {
	d := &dictionary{
		chars:   make(map[rune]character, 3400),
		phrases: make([]phrase, 0, 540),
	}
	for line := range strings.Lines(table) {
		key, value, ok := strings.Cut(strings.TrimSuffix(line, "\n"), "\t")
		if !ok || key == "" || key[0] == '#' || value == "" {
			continue
		}
		r, n := utf8.DecodeRuneInString(key)
		if len(key) == n {
			to, _ := utf8.DecodeRuneInString(value)
			d.chars[r] = character{to: to}
			continue
		}
		c := d.chars[r]
		if c.end == 0 {
			c.first = uint16(len(d.phrases))
		}
		d.phrases = append(d.phrases, phrase{key, value})
		c.end = uint16(len(d.phrases))
		d.chars[r] = c
	}
	return d
}

// A longer match sorts after its prefix (陰沈沈 after 陰沈), so the
// first match reading backwards is always the longest.
func (d *dictionary) match(text string, c character) phrase {
	for i := c.end; i > c.first; i-- {
		p := d.phrases[i-1]
		if strings.HasPrefix(text, p.key) {
			return p
		}
	}
	return phrase{}
}

// Simplify returns text with its Traditional Chinese in Simplified
// characters (頭髮 → 头发, 看著 → 看着; 乾隆 and 著名 stay), the rest
// as it is. A text with kana in it is Japanese: it comes back unchanged.
// Converting twice changes nothing more than once.
func Simplify(text string) string {
	var d *dictionary
	var out strings.Builder
	start := 0 // start of the unchanged span, copied only when needed
	next := 0  // skip to the end of a matched phrase, even one kept as is
	for i, r := range text {
		if r < 0x3400 || i < next { // below CJK Extension A or already matched
			continue
		}
		if d == nil {
			d = rules()
		}
		c, ok := d.chars[r]
		if !ok {
			continue
		}
		p := d.match(text[i:], c)
		if p.key != "" {
			next = i + len(p.key)
			if p.key == p.value {
				continue
			}
		} else if c.to == 0 {
			continue
		}
		if start == 0 {
			if Japanese(text) {
				return text
			}
			out.Grow(len(text))
		}
		out.WriteString(text[start:i])
		if p.key == "" {
			out.WriteRune(c.to)
			start = i + utf8.RuneLen(r)
		} else {
			out.WriteString(p.value)
			start = next
		}
	}
	if start == 0 {
		return text
	}
	out.WriteString(text[start:])
	return out.String()
}

// Japanese reports whether text has kana in it (hiragana, katakana, the
// half-width katakana) or 々: it is Japanese. The katakana middle dot
// (・) does not count: Chinese text uses it for names too.
func Japanese(text string) bool {
	for _, r := range text {
		switch {
		case r < 0x3005:
		case r == 0x3005: // 々
			return true
		case r >= 0x3041 && r <= 0x309F: // hiragana
			return true
		case r >= 0x30A0 && r <= 0x30FF && r != 0x30FB: // katakana
			return true
		case r >= 0x31F0 && r <= 0x31FF: // katakana phonetic extensions
			return true
		case r >= 0xFF66 && r <= 0xFF9F: // half-width katakana
			return true
		}
	}
	return false
}
