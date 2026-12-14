package session

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hehehai/VoxtMini/internal/compose"
	"github.com/hehehai/VoxtMini/internal/settings"
	"github.com/hehehai/VoxtMini/internal/store"
)

// BenchmarkPrepareDictation covers both prompt builds of a new dictation:
// the shared prefix sent while speaking, then cleanup of the transcript.
// Terms are in memory; timing excludes SQLite and model inference.
func BenchmarkPrepareDictation(b *testing.B) {
	for _, tc := range []struct {
		name             string
		count, sentences int
	}{
		{"small", 4, 1}, {"large-short", 10000, 1}, {"large-long", 10000, 400},
	} {
		b.Run(tc.name, func(b *testing.B) {
			prefs := settings.Defaults()
			prefs.General.MainLanguage = "zh"
			prefs.Dictionary.Enabled = true
			prefs.Dictionary.Glossary = true
			terms := make([]store.Term, tc.count)
			for i := range terms {
				terms[i] = store.Term{Term: fmt.Sprintf("Project%05d", i), Aliases: []string{fmt.Sprintf("project %05d", i)}, Enabled: true}
			}
			m := New(Config{})
			text := strings.Repeat("今天下午一起开会。请记得带上这周的进展报告。", tc.sentences) + "讨论 Project00003 的发布计划。"
			b.ReportAllocs()
			for b.Loop() {
				r := run{m: m, settings: prefs, terms: terms}
				r.startScene()
				if _, err := compose.Build(r.transcribeInput("")); err != nil {
					b.Fatal(err)
				}
				parts, err := compose.BuildParts(r.transcribeInput(text))
				if err != nil || len(parts) == 0 || !(strings.Contains(parts[0].Glossary, "Project00003") || strings.Contains(parts[0].System, "Project00003")) {
					b.Fatalf("missing glossary or parts: %v", err)
				}
			}
		})
	}
}
