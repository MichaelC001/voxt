package compose

import (
	"embed"
	"fmt"
	"regexp"
	"strings"

	"github.com/hehehai/VoxtMini/internal/lang"
)

//go:embed templates
var templates embed.FS

func template(set, name string) string {
	b, err := templates.ReadFile("templates/" + set + "/" + name + ".txt")
	if err != nil {
		panic(fmt.Sprintf("compose: no template %s/%s", set, name))
	}
	return strings.TrimRight(string(b), "\n")
}

// TemplateSet is the set of rules for a main language: Chinese for
// Chinese, English for English and Japanese.
func TemplateSet(mainLanguage string) string {
	if lang.Canonical(mainLanguage) == lang.Chinese {
		return Chinese
	}
	return English
}

// Variables are the public variables of in, in template set set's
// language.
func Variables(in Input, set string) map[string]string {
	name := func(code string) string {
		if l, ok := lang.Lookup(code); ok {
			return l.NameIn(set)
		}
		return code
	}
	sep := ", "
	if set == Chinese {
		sep = "、"
	}
	var others []string
	for _, c := range in.OtherLanguages {
		if c = strings.TrimSpace(c); c != "" && lang.Canonical(c) != lang.Canonical(in.MainLanguage) {
			others = append(others, name(c))
		}
	}
	app := ""
	if in.Scene != nil {
		app = strings.TrimSpace(in.Scene.AppName)
	}
	main := name(in.MainLanguage)
	if strings.TrimSpace(in.MainLanguage) == "" {
		main = name("en")
	}
	return map[string]string{
		"USER_MAIN_LANGUAGE":   main,
		"USER_OTHER_LANGUAGES": strings.Join(others, sep),
		"TARGET_LANGUAGE":      LanguageName(in.TargetLanguage, set),
		"APP_NAME":             app,
	}
}

// VariableNames are the variables a user's prompt may use, for the
// feature pages.
var VariableNames = []string{"USER_MAIN_LANGUAGE", "USER_OTHER_LANGUAGES", "TARGET_LANGUAGE", "APP_NAME"}

// TaskVariables are the variables task's prompt can use: TARGET_LANGUAGE
// is Translate's only.
func TaskVariables(task Task) []string {
	var out []string
	for _, v := range VariableNames {
		if v != "TARGET_LANGUAGE" || task == Translate {
			out = append(out, v)
		}
	}
	return out
}

var variable = regexp.MustCompile(`\{\{[^{}]*\}\}`)
var ifBlock = regexp.MustCompile(`(?s)\{\{#if ([A-Z_]+)\}\}(.*?)\{\{/if\}\}`)

// Render fills a template: "{{#if NAME}}…{{/if}}" blocks, then
// "{{NAME}}" from vars and extra, in one pass (a value is never expanded
// again). Unknown names stay as written.
func Render(tpl string, vars, extra map[string]string) string {
	get := func(k string) (string, bool) {
		if v, ok := extra[k]; ok {
			return v, true
		}
		v, ok := vars[k]
		return v, ok
	}
	if strings.Contains(tpl, "{{#if ") {
		tpl = ifBlock.ReplaceAllStringFunc(tpl, func(m string) string {
			sub := ifBlock.FindStringSubmatch(m)
			if v, _ := get(sub[1]); strings.TrimSpace(v) != "" {
				return sub[2]
			}
			return ""
		})
	}
	if !strings.Contains(tpl, "{{") {
		return tpl
	}
	// Only inspect placeholders actually used by this layer. Values are
	// literal, including dollar signs and any placeholders within them.
	return variable.ReplaceAllStringFunc(tpl, func(token string) string {
		if v, ok := get(token[2 : len(token)-2]); ok {
			return v
		}
		return token
	})
}

// Clean tidies a model's answer to input: without the <input> tags a
// model echoed, or the quotes it wrapped the whole answer in (unless the
// input was quoted so itself).
func Clean(out, input string) string {
	s := strings.TrimSpace(out)
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(s, "<input>"), "</input>"))
	in := strings.TrimSpace(input)
	for _, q := range [][2]string{{`"`, `"`}, {"“", "”"}, {"「", "」"}} {
		wrapped := func(t string) bool {
			return len(t) > len(q[0])+len(q[1]) && strings.HasPrefix(t, q[0]) && strings.HasSuffix(t, q[1]) &&
				!strings.Contains(t[len(q[0]):len(t)-len(q[1])], q[0])
		}
		if wrapped(s) && !wrapped(in) {
			s = strings.TrimSpace(s[len(q[0]) : len(s)-len(q[1])])
		}
	}
	return s
}
