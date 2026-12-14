package i18n

import (
	"testing"
	"time"
)

func TestEnglishIsIdentity(t *testing.T) {
	SetLocale("en")
	if got := T("Settings"); got != "Settings" {
		t.Error(got)
	}
	if got := T("%d lines", 3); got != "3 lines" {
		t.Error(got)
	}
	if got := T("100%"); got != "100%" {
		t.Error("a message without args must not be formatted:", got)
	}
	if got := N(1, "%d line", "%d lines", 1); got != "1 line" {
		t.Error(got)
	}
	if got := N(2, "%d line", "%d lines", 2); got != "2 lines" {
		t.Error(got)
	}
	if got := X("verb", "Record"); got != "Record" {
		t.Error(got)
	}
}

func TestChinese(t *testing.T) {
	defer SetLocale("en")
	if got := SetLocale("zh_CN"); got != "zh-Hans" || Locale() != "zh-Hans" {
		t.Fatal(got)
	}
	if got := T("Settings"); got != "设置" {
		t.Error(got)
	}
	// Missing translations fall back to English.
	if got := T("A message nobody translated"); got != "A message nobody translated" {
		t.Error(got)
	}
	if got := N(1, "%d line", "%d lines", 1); got != "1 行" {
		t.Error("zh-Hans has no singular, so it uses the translation of other:", got)
	}
}

func TestSpanish(t *testing.T) {
	defer SetLocale("en")
	if got := SetLocale("es_MX"); got != "es" || Locale() != "es" {
		t.Fatal(got)
	}
	if got := T("Settings"); got != "Ajustes" {
		t.Error(got)
	}
	// Missing translations fall back to English.
	if got := T("A message nobody translated"); got != "A message nobody translated" {
		t.Error(got)
	}
	if got := N(1, "%d line", "%d lines", 1); got != "1 línea" {
		t.Error("es uses singular for n=1:", got)
	}
	if got := N(2, "%d line", "%d lines", 2); got != "2 líneas" {
		t.Error("es uses plural for n=2:", got)
	}
}

func TestMatch(t *testing.T) {
	for in, want := range map[string]string{
		"": "en", "en": "en", "en-GB": "en", "fr-FR": "en",
		"zh": "zh-Hans", "zh-CN": "zh-Hans", "zh-Hans": "zh-Hans", "zh_Hans_CN": "zh-Hans", "zh-TW": "en", "ZH-HANS": "zh-Hans",
		"es": "es", "es-ES": "es", "es-MX": "es", "es-419": "es", "es_AR": "es", "ES": "es",
	} {
		if got := Match(in); got != want {
			t.Errorf("Match(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCatalogsParse(t *testing.T) {
	defer SetLocale("en")
	for _, tag := range Supported() {
		if got := SetLocale(tag); got != tag {
			t.Errorf("SetLocale(%s) = %s", tag, got)
		}
	}
}

func TestNames(t *testing.T) {
	if Name("en") != "English" || Name("zh-Hans") != "简体中文" || Name("es") != "Español" || Name("xx") != "xx" {
		t.Error(Name("en"), Name("zh-Hans"), Name("es"))
	}
}

func TestDates(t *testing.T) {
	defer SetLocale("en")
	now := time.Now()
	this := time.Date(now.Year(), 3, 4, 15, 6, 0, 0, time.Local)
	old := time.Date(2024, 11, 22, 9, 5, 0, 0, time.Local)
	SetLocale("en")
	if got := DateTime(this); got != "Mar 4 15:06" {
		t.Errorf("en this year: %q", got)
	}
	if got := DateTime(old); got != "Nov 22, 2024 09:05" {
		t.Errorf("en: %q", got)
	}
	SetLocale("zh-Hans")
	if got := DateTime(this); got != "3月4日 15:06" {
		t.Errorf("zh this year: %q", got)
	}
	if got, want := DateTime(old), "2024年11月22日 09:05"; got != want {
		t.Errorf("zh: %q", got)
	}
	SetLocale("es")
	if got := DateTime(this); got != "4 mar 15:06" {
		t.Errorf("es this year: %q", got)
	}
	if got, want := DateTime(old), "22 nov 2024 09:05"; got != want {
		t.Errorf("es: %q", got)
	}
}

func BenchmarkReapplyLocale(b *testing.B) {
	prev := Locale()
	b.Cleanup(func() { SetLocale(prev) })
	SetLocale("zh-Hans")
	for b.Loop() {
		SetLocale("zh-Hans")
	}
}
