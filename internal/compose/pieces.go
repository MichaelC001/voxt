package compose

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Speech is cleaned up in pieces (docs/eval.md): where whole sentences
// change language, a small model loses the clean-up's rules (it returns
// the text as it is, or translates it into the language it starts in);
// and a long answer takes a slowed-down model half a minute, while a
// piece's answer reaches the overlay sooner and, when it fails, only its
// piece stays as recognised.
const (
	// LongChars: speech longer than this, in characters, is composed in
	// pieces (as long as each other: 301 characters are two of about 150).
	LongChars = 300
	// PieceChars is a piece's most characters, unless one sentence is
	// longer and has no clause or space to cut at.
	PieceChars = 300
)

// Piece is a part of a long input: its text and what followed it in the
// input ("", a space, a line or a paragraph break).
type Piece struct {
	Text, After string
}

// Part is one request of an input composed in parts (BuildParts).
type Part struct {
	Output
	Piece
}

// BuildParts composes in as one request or, for Transcribe, one per
// piece of the speech (LanguagePieces: where the language changes, and
// over LongChars characters). Translate and Rewrite are one request: a
// translation has one target language, and in pieces it was no better
// and slower (docs/eval.md).
// Every part has the whole input's system prompt and example turn, and
// its piece as the user message (after the glossary picked from the whole
// text, when it is there): the parts share their prefix, which the
// model's prompt cache keeps.
func BuildParts(in Input) ([]Part, error) {
	out, err := Build(in)
	if err != nil {
		return nil, err
	}
	if in.Task != Transcribe {
		return []Part{{Output: out, Piece: Piece{Text: in.Text}}}, nil
	}
	pieces := LanguagePieces(in.Text)
	parts := make([]Part, len(pieces))
	for i, p := range pieces {
		o := out
		o.User = out.withGlossary(UserMessage(p.Text))
		parts[i] = Part{Output: o, Piece: p}
	}
	return parts, nil
}

// JoinParts joins the answers of parts, in order (fewer answers than
// parts: those so far). Empty answers are skipped. Between two answers
// goes the input's line or paragraph break, else a line break when one
// of them has lines of its own, a space after an answer that ends in
// Latin script, or nothing (Chinese).
func JoinParts(parts []Part, answers []string) string {
	var j PartJoiner
	for i, a := range answers {
		after := j.after
		if i < len(parts) {
			after = parts[i].After
		}
		j.Append(a, after)
	}
	return j.String()
}

// PartJoiner joins answers incrementally with JoinParts' spacing. Its
// zero value is ready to use. Do not copy it after the first Append.
type PartJoiner struct {
	text        strings.Builder
	prev, after string // last non-empty answer and the break after its input
}

// Append commits an answer and its input's After.
func (j *PartJoiner) Append(answer, after string) {
	a := strings.TrimSpace(answer)
	if a != "" {
		j.text.WriteString(j.separator(a))
		j.text.WriteString(a)
		j.prev, j.after = a, after
	}
}

// String returns the committed answers.
func (j *PartJoiner) String() string { return j.text.String() }

// Draft includes a partial answer without committing it. Its separator
// can still change if a later delta adds a line.
func (j *PartJoiner) Draft(partial string) string {
	a := strings.TrimSpace(partial)
	return j.String() + j.separator(a) + a
}

func (j *PartJoiner) separator(a string) string {
	switch {
	case j.prev == "" || a == "":
		return ""
	case strings.Contains(j.after, "\n\n"):
		return "\n\n"
	case strings.Contains(j.after, "\n") || strings.Contains(j.prev, "\n") || strings.Contains(a, "\n"):
		return "\n"
	case j.prev[len(j.prev)-1] < utf8.RuneSelf:
		return " "
	}
	return ""
}

// boundaries split a text, strongest first: after a sentence (its
// closing quotes too) or a line, after a clause, at a space.
var boundaries = []*regexp.Regexp{
	regexp.MustCompile(`(?:[。！？!?；;…]+[”’"'」』）)\]]*|\.[”’"'」』）)\]]*(?:\s|$))\s*|\n\s*`),
	regexp.MustCompile(`[，,、：:]\s*`),
	regexp.MustCompile(`\s+`),
}

// Pieces cuts text into pieces of at most PieceChars characters when it
// is longer than LongChars (else one piece): at sentence ends, a piece
// ending at a paragraph once it is half as long as planned, a sentence
// longer than a piece at its clauses, then its spaces, then anywhere.
// The pieces are about as long as each other. Joined with their After,
// they are text, trimmed.
func Pieces(text string) []Piece {
	return split(strings.TrimSpace(text), nil)
}

// split reuses the sentence boundaries already found by LanguagePieces.
func split(text string, sentences []Piece) []Piece {
	if utf8.RuneCountInString(text) <= LongChars {
		return []Piece{{Text: text}}
	}
	return pack(text, 0, sentences)
}

// LanguagePieces is Pieces, also cut wherever whole sentences change
// language, at any length: runs of sentences whose words are mostly
// Chinese, Japanese or Korean apart from runs of other sentences (a
// Chinese sentence with English words is Chinese; one without letters
// goes with the run before it), each run cut as Pieces cuts it.
func LanguagePieces(text string) []Piece {
	text = strings.TrimSpace(text)
	// Units partition the trimmed input. Slice each language run from it
	// instead of copying every earlier sentence as another one arrives.
	sentences := units(text, 0)
	var out []Piece
	start, off := 0, 0
	runCJK, runLetters := false, false
	for i, u := range sentences {
		cjk, letters := cjkWords(u.Text)
		if letters && runLetters && cjk != runCJK {
			after := sentences[i-1].After
			out = append(out, Pieces(text[start:off-len(after)])...)
			out[len(out)-1].After = after
			start = off
		}
		if letters {
			runCJK, runLetters = cjk, true
		}
		off += len(u.Text) + len(u.After)
	}
	if start == 0 {
		return split(text, sentences)
	}
	return append(out, Pieces(text[start:])...)
}

// cjkWords: whether text is mostly Chinese, Japanese or Korean, counting
// words (an ideograph, kana or Hangul syllable, or a word of letters), and
// whether it has words at all.
func cjkWords(text string) (cjk, words bool) {
	part, n := share(text, isCJK)
	return n > 0 && part >= 0.5, n > 0
}

func isCJK(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul)
}

// pack cuts text at the boundaries of level and below.
func pack(text string, level int, parts []Piece) []Piece {
	total := utf8.RuneCountInString(text)
	n := (total + PieceChars - 1) / PieceChars
	target := total / n
	var out []Piece
	var cur strings.Builder
	size, after := 0, ""
	flush := func() {
		if size > 0 {
			out = append(out, Piece{Text: cur.String(), After: after})
		}
		cur.Reset()
		size, after = 0, ""
	}
	if parts == nil {
		parts = units(text, level)
	}
	for _, u := range parts {
		un := utf8.RuneCountInString(u.Text)
		if un > PieceChars {
			flush()
			var sub []Piece
			if level+1 < len(boundaries) {
				sub = pack(u.Text, level+1, nil)
			} else {
				sub = hardCut(u.Text)
			}
			sub[len(sub)-1].After = u.After
			out = append(out, sub...)
			continue
		}
		if size > 0 && size+utf8.RuneCountInString(after)+un > PieceChars {
			flush()
		}
		if size > 0 {
			cur.WriteString(after)
			size += utf8.RuneCountInString(after)
		}
		cur.WriteString(u.Text)
		size += un
		after = u.After
		if size >= target || strings.Contains(after, "\n\n") && size >= target/2 {
			flush()
		}
	}
	flush()
	if len(out) > 0 {
		out[len(out)-1].After = ""
	}
	return out
}

// units are text cut after each boundary of level, the white space after
// a cut in After.
func units(text string, level int) []Piece {
	var out []Piece
	start := 0
	for _, m := range boundaries[level].FindAllStringIndex(text, -1) {
		end := m[1]
		body := strings.TrimRight(text[start:end], " \t\r\n")
		if body == "" {
			if len(out) > 0 {
				out[len(out)-1].After += text[start:end]
			}
		} else {
			out = append(out, Piece{Text: body, After: text[start+len(body) : end]})
		}
		start = end
	}
	if start < len(text) {
		out = append(out, Piece{Text: text[start:]})
	}
	return out
}

// hardCut cuts text into pieces of equal length, the last resort.
func hardCut(text string) []Piece {
	rs := []rune(text)
	n := (len(rs) + PieceChars - 1) / PieceChars
	size := (len(rs) + n - 1) / n
	var out []Piece
	for i := 0; i < len(rs); i += size {
		out = append(out, Piece{Text: string(rs[i:min(i+size, len(rs))])})
	}
	return out
}
