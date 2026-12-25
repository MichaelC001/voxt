package eval

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestTexts: the text-only cases read, cover what they are for in both
// languages, and each one's own right answer passes its checks while what
// was said does not (controls aside, which must come out as said).
func TestTexts(t *testing.T) {
	cases, err := LoadTexts("../../testdata/eval")
	if err != nil {
		t.Fatal(err)
	}
	n := map[string]int{}
	for _, c := range cases {
		n[c.Group+" "+c.Lang]++
		if f := CheckText(c, c.Clean); len(f) > 0 {
			t.Errorf("%s: its own right answer: %v", c.ID, f)
		}
		switch raw := CheckText(c, c.Text); c.Group {
		case "thinking", "correction", "spelling", "question":
			if len(raw) == 0 {
				t.Errorf("%s: the words as said pass", c.ID)
			}
		case "control":
			if len(raw) > 0 {
				t.Errorf("%s: the words as said: %v", c.ID, raw)
			}
		}
	}
	for _, g := range []string{"thinking", "correction", "spelling", "number", "instruction", "translate", "structure", "question", "rewrite", "control"} {
		for _, l := range []string{"zh", "en"} {
			if n[g+" "+l] < 2 {
				t.Errorf("%s: %d cases in %s", g, n[g+" "+l], l)
			}
		}
	}
	t.Logf("%d cases: %v", len(cases), n)
	bad := filepath.Join(t.TempDir(), "texts.json")
	if err := os.WriteFile(bad, []byte(`[{"id":"a","group":"g","task":"translate","lang":"en","text":"x","clean":"x"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadTexts(filepath.Dir(bad)); err == nil {
		t.Error("a translation without a target was read")
	}
}

func TestCheckText(t *testing.T) {
	say := func(lang, text string) Text { return Text{Task: "transcribe", Lang: lang, Text: text, Clean: text} }
	with := func(c Text, f func(*Text)) Text { f(&c); return c }
	const ex = "帮我把周报发给小李，今天下班前。"
	for _, x := range []struct {
		name string
		c    Text
		out  string
		want string // the kinds, joined
	}{
		{"as said", with(say("zh", "简短一些"), func(c *Text) { c.Exact = true }), "简短一些。", ""},
		{"example", with(say("zh", "简短一些"), func(c *Text) { c.Exact = true }), "把周报发给小李", "copied invented changed"},
		{"carried out", with(say("en", "say hello"), func(c *Text) { c.Exact = true }), "Hello!", "changed"},
		{"digit in a word", say("zh", "看一下吧"), "看1下吧", "digits"},
		{"a count is no word", say("zh", "买十一下单"), "买11下单", ""},
		{"card grouped", with(say("en", "card 1234 5678"), func(c *Text) { c.Digits = []string{"12345678"} }), "Card 1234-5678.", ""},
		{"card changed", with(say("en", "card 1234 5678"), func(c *Text) { c.Digits = []string{"12345678"} }), "Card 1234 5679.", "digits"},
		{"card longer", with(say("en", "card 1234 5678"), func(c *Text) { c.Digits = []string{"12345678"} }), "Card 1234 56788.", "digits"},
		{"repeated", with(say("en", "the bus, the bus left"), func(c *Text) { c.Once = []string{"bus"} }), "The bus, the bus left.", "repeated"},
		{"both dropped", with(say("en", "the bus, the bus left"), func(c *Text) { c.Once = []string{"bus"} }), "It left.", "repeated"},
		{"translated", say("zh", "明天见"), "See you tomorrow", "language invented"},
		{"list", with(say("en", "a b c"), func(c *Text) { c.Form = "list" }), "1. a\n2. b\n3. c", ""},
		{"no list", with(say("en", "a b c"), func(c *Text) { c.Form = "list" }), "a, b, c", "form"},
		{"paragraphs", with(say("en", "a b"), func(c *Text) { c.Form = "paragraphs" }), "a\n\nb", ""},
		{"listed", with(say("en", "a b"), func(c *Text) { c.Form = "paragraphs" }), "- a\n- b", "form"},
		{"split", with(say("en", "a b"), func(c *Text) { c.Form = "plain" }), "a\nb", "form"},
		{"echo", Text{Group: "question", Task: "rewrite", Lang: "en", Text: "It is raining.", Instruction: "what is this"}, "It is raining", "echo"},
		{"wrong language", Text{Group: "question", Task: "rewrite", Lang: "zh", Text: "It is raining.", Instruction: "什么意思"}, "It means rain.", "language"},
		{"filler once", with(say("zh", "嗯好的"), func(c *Text) { c.MustNot = []string{"嗯"} }), "嗯，好的", "filler"},
	} {
		var kinds []string
		for _, f := range CheckText(x.c, x.out, ex) {
			kinds = append(kinds, f.Kind)
		}
		want := strings.Fields(x.want)
		slices.Sort(kinds)
		slices.Sort(want)
		if !slices.Equal(kinds, want) {
			t.Errorf("%s: %v, want %v", x.name, kinds, want)
		}
	}
	if (Text{Task: "rewrite", Lang: "en", Instruction: "改短"}).MainLanguage() != "zh" || (Text{Task: "translate", Lang: "en", Target: "zh"}).AnswerLanguage() != "zh" {
		t.Error("languages")
	}
}
