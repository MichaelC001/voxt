package dict

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hehehai/VoxtMini/internal/store"
)

// BenchmarkDictation includes building the matcher on each call. The larger
// dictionary has families of related names with the same first few letters.
func BenchmarkDictation(b *testing.B) {
	terms := []store.Term{
		{ID: "a", Term: "Auralink", Aliases: []string{"Or Link", "奥拉"}, Enabled: true},
		{ID: "v", Term: "VoxtMini", Aliases: []string{"Vox New"}, Enabled: true},
		{ID: "s", Term: "SGLang", Aliases: []string{"S G Long"}, Enabled: true},
		{ID: "d", Term: "豆包", Aliases: []string{"逗包"}, Enabled: true},
	}
	for i := len(terms); i < MaxImportRows; i++ {
		name := fmt.Sprintf("%c%c%d", 'A'+i%26, 'A'+i/26%26, i/676)
		terms = append(terms, store.Term{ID: name, Term: name + "Cloud", Aliases: []string{name + " Cloud"}, Enabled: true})
	}
	const miss = "今天请把会议纪要发给项目组。Next week we'll review the launch plan and discuss the budget. "
	const hit = "今天请把 Or  Link 的会议纪要发给豆包。Next week we'll review VoxtMini with the S G Long team. "
	for _, tc := range []struct {
		name, text string
		n          int
	}{
		{"small", hit, 4},
		{"miss", strings.Repeat(miss, 65), len(terms)},
		{"hit", strings.Repeat(hit, 63), len(terms)},
	} {
		b.Run("ReplaceChanges/"+tc.name, func(b *testing.B) {
			for b.Loop() {
				ReplaceChanges(tc.text, terms[:tc.n])
			}
		})
		b.Run("Used/"+tc.name, func(b *testing.B) {
			for b.Loop() {
				Used(tc.text, terms[:tc.n])
			}
		})
	}
}
