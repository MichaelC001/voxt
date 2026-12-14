package compose

import (
	"fmt"
	"strings"
	"testing"
)

func BenchmarkBuildDictation(b *testing.B) {
	for _, n := range []int{0, 30, 5000} {
		b.Run(fmt.Sprintf("terms-%d", n), func(b *testing.B) {
			in := Input{Task: Transcribe, Cleanup: true, MainLanguage: "zh", Text: "今天用 voxt 10 和 voxt 20。"}
			for i := range n {
				in.Glossary = append(in.Glossary, Term{Term: fmt.Sprintf("Voxt%d", i), Aliases: []string{fmt.Sprintf("voice %d", i)}})
			}
			b.ReportAllocs()
			for b.Loop() {
				if _, err := Build(in); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkPartialAnswer(b *testing.B) {
	for _, tc := range []struct{ name, line string }{
		{"plain", `VoxtMini 0.1 ships on Friday. 请大家提前试用。`},
		{"escaped", `VoxtMini \"0.1\" ships on Friday. 请大家提前试用。\n`},
	} {
		b.Run(tc.name, func(b *testing.B) {
			draft := `{"title":"周五发布","content":"` + strings.Repeat(tc.line, 80)
			b.ReportAllocs()
			for b.Loop() {
				PartialAnswer(draft)
			}
		})
	}
}

func BenchmarkGlossary(b *testing.B) {
	const short = "周五发布 Deep Seek 的更新，麻烦让大家试一下。"
	long := strings.Repeat("今天的进度先同步到 GitHub，重点看语言模型部署的测试结果。 The release is ready for review.\n", 160) + short
	for _, tc := range []struct {
		name string
		n    int
		text string
	}{
		{"whole", 30, short},
		{"filtered", 500, short},
		{"long", 5000, long},
	} {
		b.Run(tc.name, func(b *testing.B) {
			var terms []Term
			for i := range tc.n - len(sampleTerms) {
				terms = append(terms, Term{Term: fmt.Sprintf("Project%04d", i), Aliases: []string{fmt.Sprintf("项目 %04d", i)}})
			}
			terms = append(terms, sampleTerms...)
			b.ReportAllocs()
			for b.Loop() {
				Glossary(terms, tc.text, Chinese)
			}
		})
	}
}
