package hans

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestSimplify(t *testing.T) {
	for in, want := range map[string]string{
		"頭髮":       "头发",
		"乾淨":       "干净",
		"後來我們去了公園": "后来我们去了公园",
		"這裡":       "这里",
		"這裏":       "这里",
		"看著他":      "看着他",
		"他著急地等著":   "他着急地等着",
		"著名作家的名著":  "著名作家的名著",
		"效果顯著":     "效果显著",
		"土著居民":     "土著居民",
		"乾隆年間":     "乾隆年间",
		"乾坤":       "乾坤",
		"為什麼":      "为什么",
		"這麼":       "这么",
		"我們用 Swift 寫了一個應用程式": "我们用 Swift 写了一个应用程式",
		"開會時間是下午三點，記得帶電腦。":   "开会时间是下午三点，记得带电脑。",
		// Simplified, English, empty: unchanged.
		"这里的头发很干净，后来著名的作家看着它。": "这里的头发很干净，后来著名的作家看着它。",
		"Hello, world!":           "Hello, world!",
		"":                        "",
		"Mixed 中文 and English 繁體": "Mixed 中文 and English 繁体",
		"張・三":                     "张・三",
		"陰沈沈":                     "阴沉沉",         // longest match, not 陰沈 + 沈
		"頭髮\xff乾\xe9":             "头发\xff干\xe9", // keep invalid UTF-8 bytes, even after a possible phrase start
	} {
		if got := Simplify(in); got != want {
			t.Errorf("Simplify(%q) = %q, want %q", in, got, want)
		}
	}
}

// Japanese with kanji that the tables convert (東, 時, 間, 電, 話, 後,
// 髮…): a text with kana is never changed.
func TestJapaneseUnchanged(t *testing.T) {
	for _, s := range []string{
		"東京駅で電話を掛けました。",
		"会議の後で、時間があれば連絡してください。",
		"彼女の髪は長くて綺麗です。",
		"日本の芸術と國語の歴史について話しましょう。",
		"気をつけて帰ってね。",
		"アプリの設定画面を開いて、言語を選んでください。",
		"人々は東京で働いている。",
		"ｶﾀｶﾅ 東京",
		"陰沈沈と",
	} {
		if !Japanese(s) {
			t.Errorf("Japanese(%q) = false", s)
		}
		if got := Simplify(s); got != s {
			t.Errorf("Simplify(%q) = %q: Japanese changed", s, got)
		}
	}
	for _, s := range []string{"東京", "張・三", "hello", "头发"} {
		if Japanese(s) {
			t.Errorf("Japanese(%q) = true", s)
		}
	}
}

// Check the table layout load relies on and every conversion, including
// entries an indexing mistake might have dropped. Values are fixed points.
func TestIdempotent(t *testing.T) {
	chars, phrases := 0, 0
	lastPhrase := ""
	for line := range strings.Lines(table) {
		line = strings.TrimSuffix(line, "\n")
		if line == "" || line[0] == '#' {
			continue
		}
		k, v, ok := strings.Cut(line, "\t")
		if !ok || !utf8.ValidString(line) || k == "" || v == "" || Japanese(k) {
			t.Fatalf("bad conversion %q", line)
		}
		r, size := utf8.DecodeRuneInString(k)
		if r < 0x3400 {
			t.Errorf("%s below the CJK blocks: Simplify skips it", k)
		}
		if size == len(k) {
			if phrases != 0 || utf8.RuneCountInString(v) != 1 {
				t.Errorf("unexpected character entry %q", line)
			}
			chars++
		} else {
			if k <= lastPhrase {
				t.Errorf("phrases out of order: %s after %s", k, lastPhrase)
			}
			lastPhrase = k
			phrases++
		}
		if got := Simplify(k); got != v {
			t.Errorf("Simplify(%s) = %s, want %s", k, got, v)
		}
		if again := Simplify(v); again != v {
			t.Errorf("%s → %s → %s", k, v, again)
		}
	}
	if chars < 3000 || phrases < 400 || phrases > 65535 { // uint16 phrase offsets
		t.Errorf("%d characters, %d phrases", chars, phrases)
	}
}

// A stream converted as it grows: each text so far converted whole, the
// end is the conversion of the whole text, whatever the pieces.
func TestStreamPrefixes(t *testing.T) {
	full := "乾隆年間，他看著那些著名的名著，頭髮都白了。"
	want := Simplify(full)
	var acc strings.Builder
	for _, r := range full {
		acc.WriteRune(r)
		_ = Simplify(acc.String())
	}
	if got := Simplify(acc.String()); got != want || want != "乾隆年间，他看着那些著名的名著，头发都白了。" {
		t.Errorf("stream %q, whole %q", got, want)
	}
}

func TestUnchangedNoAlloc(t *testing.T) {
	s := "This is English, 这是简体中文。"
	if n := testing.AllocsPerRun(100, func() { _ = Simplify(s) }); n != 0 {
		t.Errorf("%v allocations for a text with nothing to convert", n)
	}
}

func BenchmarkSimplify(b *testing.B) {
	s := strings.Repeat("後來我們在這裡開會，看著時間過去，頭髮都白了。", 40)
	b.SetBytes(int64(len(s)))
	for b.Loop() {
		Simplify(s)
	}
}
