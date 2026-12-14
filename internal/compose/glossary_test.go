package compose

import (
	"fmt"
	"strings"
	"testing"
)

func TestGlossaryDistinctThreshold(t *testing.T) {
	terms := []Term{
		{Term: " Écho ", Aliases: []string{"écho", " é cho ", "", "回声"}},
		{Term: "Alpha"}, {Term: " ABC "}, {Term: "_ -"},
	}
	for len(terms) < GlossaryAllUpTo {
		terms = append(terms, Term{Term: fmt.Sprintf("item%02d", len(terms))})
	}
	// Empty and duplicate spellings don't turn a whole glossary into a
	// filtered one. Only the first spelling's aliases count.
	whole := Glossary(terms, "", English)
	terms = append(terms, Term{Term: "\u3000"}, Term{Term: "alpha", Aliases: []string{"mentioned"}})
	if got := Glossary(terms, "mentioned", English); got != whole {
		t.Fatalf("expected whole dictionary, got %q", got)
	}
	terms = append(terms, Term{Term: "Last", Aliases: []string{"blue bird"}})
	// Every byte pair in ABC occurs, but not the whole term. Check both
	// the short and long paths, including a match across the input boundary.
	const want = "- Écho (heard as: é cho, 回声)\n- Last (heard as: blue bird)"
	for _, pad := range []string{"", strings.Repeat("没有提到。", 500)} {
		in := Input{Task: Rewrite, MainLanguage: "en", Glossary: terms, Instruction: pad + "AB BC mentioned blUE", Text: "b_I-rd 回\u2003声"}
		out, err := Build(in)
		if err != nil {
			t.Fatal(err)
		}
		if out.Glossary != "<glossary>\n"+want+"\n</glossary>" {
			t.Errorf("filtered glossary %q", out.Glossary)
		}
	}
	if got := Glossary(terms, "\t- _\n", Chinese); got != "" {
		t.Errorf("empty normalized text matched %q", got)
	}
}

func TestGlossaryByteLimit(t *testing.T) {
	// The newline counts too; stop at the first line that doesn't fit.
	second := strings.Repeat("界", 664) + "ab"
	terms := []Term{{Term: "A"}, {Term: second}, {Term: "B"}}
	if got := Glossary(terms, "", Chinese); got != "- A\n- "+second || len(got) != MaxGlossaryChars {
		t.Errorf("at limit: got %d bytes", len(got))
	}
	terms[1].Term += "c"
	if got := Glossary(terms, "", Chinese); got != "- A" {
		t.Errorf("over limit: got %d bytes", len(got))
	}
}
