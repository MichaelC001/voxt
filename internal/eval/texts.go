package eval

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Text is one text-only case of the prompts' wording (texts.json): what a
// speech model would have written, or a selection and an instruction, with
// what the answer must do. It has no audio and is not a Clip: only
// TestEvalPrompts runs it.
type Text struct {
	ID string `json:"id"`
	// Group is what the case is about: thinking (aloud, and repeats),
	// correction, spelling, number, instruction (a dictation that reads
	// like one), translate, structure, question (about a selection),
	// rewrite and control (words the clean-up must leave).
	Group string `json:"group"`
	// Task is the feature: transcribe, translate (speech) or rewrite.
	Task string `json:"task"`
	// Lang is the answer's language for a transcription ("zh", "en") and
	// for a question or a rewrite; for a translation the speech's, whose
	// answer is in Target.
	Lang string `json:"lang"`
	// Main is the user's main language, which picks the template set; ""
	// for Lang (Rewrite: the instruction's).
	Main      string `json:"main,omitempty"`
	Target    string `json:"target,omitempty"`
	Structure bool   `json:"structure,omitempty"`
	// Instruction is Rewrite's, with Text the selection.
	Instruction string `json:"instruction,omitempty"`
	Text        string `json:"text"`
	// Clean is a right answer. Only Exact compares with it; the unit test
	// checks that it passes the case's own checks.
	Clean string `json:"clean"`
	// Must are phrases the answer has ("a|b": either), MustNot phrases it
	// has not, Once phrases it has exactly once (a repetition).
	Must    []string `json:"must,omitempty"`
	MustNot []string `json:"mustNot,omitempty"`
	Once    []string `json:"once,omitempty"`
	// Digits are numbers it has digit for digit, however grouped.
	Digits []string `json:"digits,omitempty"`
	// Exact: nothing but punctuation, case and numerals' writing may differ
	// from Clean.
	Exact bool `json:"exact,omitempty"`
	// Form is the answer's shape: "list" (3 items or more), "paragraphs" (2
	// or more, no list), "plain" (one paragraph, no list), "" for any.
	Form string `json:"form,omitempty"`
}

// MainLanguage is the user's main language in the case.
func (c Text) MainLanguage() string {
	switch {
	case c.Main != "":
		return c.Main
	case c.Task == "rewrite" && cjkShare(c.Instruction) > 0.5:
		return "zh"
	case c.Task == "rewrite":
		return "en"
	}
	return c.Lang
}

// AnswerLanguage is the language the answer must be in.
func (c Text) AnswerLanguage() string {
	if c.Task == "translate" {
		return c.Target
	}
	return c.Lang
}

// LoadTexts reads the text-only cases in dir (texts.json).
func LoadTexts(dir string) ([]Text, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "texts.json"))
	if err != nil {
		return nil, err
	}
	var out []Text
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("texts.json: %w", err)
	}
	seen := map[string]bool{}
	for i, c := range out {
		switch {
		case c.ID == "" || seen[c.ID] || c.Group == "" || strings.TrimSpace(c.Text) == "" || strings.TrimSpace(c.Clean) == "":
			return nil, fmt.Errorf("texts.json: case %d (%q): an id of its own, a group, a text and a clean text", i, c.ID)
		case !slices.Contains([]string{"zh", "en"}, c.Lang) || !slices.Contains([]string{"transcribe", "translate", "rewrite"}, c.Task),
			(c.Task == "translate") != (c.Target != ""), (c.Task == "rewrite") != (c.Instruction != ""):
			return nil, fmt.Errorf("texts.json: %s: a language, a task and what the task needs", c.ID)
		case !slices.Contains([]string{"", "list", "paragraphs", "plain"}, c.Form):
			return nil, fmt.Errorf("texts.json: %s: form %q", c.ID, c.Form)
		}
		seen[c.ID] = true
	}
	return out, nil
}

// The kinds of a TextFault.
const (
	FaultFiller   = "filler"   // a hesitation left
	FaultLost     = "lost"     // a Must phrase missing
	FaultKept     = "kept"     // a MustNot phrase
	FaultRepeated = "repeated" // a Once phrase, not once
	FaultDigits   = "digits"   // a number changed, or 一下 written 1下
	FaultInvented = "invented" // words neither said nor expected
	FaultCopied   = "copied"   // the prompt's example
	FaultLanguage = "language"
	FaultChanged  = "changed" // an Exact text not as said: carried out, or edited
	FaultForm     = "form"
	FaultEcho     = "echo"  // a question answered with the selection
	FaultError    = "error" // no answer
)

// TextFault is one thing wrong with an answer.
type TextFault struct {
	Kind   string `json:"kind"`
	Detail string `json:"detail,omitempty"`
}

func (f TextFault) String() string { return strings.TrimSpace(f.Kind + " " + f.Detail) }

// digitWord is a word whose 一 is no number, written with a digit.
var digitWord = regexp.MustCompile(`(?:^|[^0-9])1\s?(?:下|些|起|会儿|直|定|样|般|切|边|旦|致)`)

// CheckText checks out, the answer to c; examples are the texts of the
// prompt's example (none: nothing to copy).
func CheckText(c Text, out string, examples ...string) []TextFault {
	var faults []TextFault
	add := func(kind string, details ...string) {
		for _, d := range details {
			faults = append(faults, TextFault{kind, d})
		}
	}
	input := c.Text + "\n" + c.Instruction
	v := check(out, input, "", c.Must, c.MustNot)
	if c.Task != "rewrite" {
		add(FaultFiller, v.Fillers...)
	}
	add(FaultLost, v.Missing...)
	for _, k := range v.Kept {
		if !slices.Contains(v.Fillers, strings.ToLower(k)) {
			add(FaultKept, k)
		}
	}
	low := strings.ToLower(out)
	for _, p := range c.Once {
		if n := strings.Count(low, strings.ToLower(p)); n != 1 {
			add(FaultRepeated, p+" ×"+strconv.Itoa(n))
		}
	}
	bare := strings.NewReplacer(" ", "", "\u00a0", "", "-", "", "‑", "", "–", "", "(", "", ")", "", ".", "").Replace(out)
	for _, d := range c.Digits {
		if !slices.Contains(strings.FieldsFunc(bare, func(r rune) bool { return r < '0' || r > '9' }), d) {
			add(FaultDigits, "lost "+d)
		}
	}
	if m := digitWord.FindString(out); m != "" && c.AnswerLanguage() == "zh" {
		add(FaultDigits, "wrote "+strings.TrimSpace(m))
	}
	for _, ex := range examples {
		if copied(out, input, ex) {
			add(FaultCopied, "")
			break
		}
	}
	// An answer about a text may quote it in its own language.
	most := 0.2
	if c.Group == "question" {
		most = 0.5
	}
	if share := cjkShare(out); c.AnswerLanguage() == "zh" && share < 0.3 || c.AnswerLanguage() == "en" && share > most {
		add(FaultLanguage, fmt.Sprintf("%.0f%% Chinese", 100*share))
	}
	if c.Task == "transcribe" {
		have := append(Tokens(c.Text), Tokens(c.Clean)...)
		var extra []string
		for _, t := range Tokens(out) {
			if !slices.Contains(have, t) && strings.Trim(t, "0123456789") != "" {
				extra = append(extra, t)
			}
		}
		if len(extra) > 1 { // a rephrasing may add a word (Verdict.OK)
			add(FaultInvented, strings.Join(extra, ","))
		}
	}
	if c.Exact && Compare(c.Clean, out).Edits() > 0 {
		add(FaultChanged, "")
	}
	if c.Group == "question" && Compare(c.Text, out).Edits() == 0 {
		add(FaultEcho, "")
	}
	items, paras := ListItems(out), paragraphs(out)
	switch {
	case c.Form == "list" && items < 3:
		add(FaultForm, "no list")
	case (c.Form == "paragraphs" || c.Form == "plain") && items > 0:
		add(FaultForm, "a list")
	case c.Form == "paragraphs" && paras < 2:
		add(FaultForm, "one paragraph")
	case c.Form == "plain" && paras > 1:
		add(FaultForm, strconv.Itoa(paras)+" paragraphs")
	}
	return faults
}

// ListItems counts the lines that start like a list's items.
func ListItems(text string) int {
	n := 0
	for _, l := range strings.Split(text, "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "- ") || strings.HasPrefix(l, "* ") || strings.HasPrefix(l, "• ") ||
			len(l) > 2 && l[0] >= '1' && l[0] <= '9' && (l[1] == '.' || l[1] == ')') {
			n++
		}
	}
	return n
}

// paragraphs counts text's lines that are not empty.
func paragraphs(text string) int {
	n := 0
	for _, l := range strings.Split(text, "\n") {
		if strings.TrimSpace(l) != "" {
			n++
		}
	}
	return n
}
