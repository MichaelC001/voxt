package main

// TestEvalPrompts: the wording of the built-in prompts on the text-only
// cases (testdata/eval/texts.json, eval.Text) for the general language
// models (eval_test.go): thinking aloud and repeats, corrections,
// spelled-out names, numbers, dictations that read like an instruction,
// translations between English and Chinese, structure, questions about a
// selection, and controls the clean-up must leave as they are. It is for
// comparing two wordings: run it on each commit with a folder of its own.
//
// VOXTMINI_EVAL_REPEAT=N asks each case N times (default 1), each time with
// another seed; a greedy model (Transcribe and Translate on Qwen3.5) answers
// the same each time, sampling (Rewrite, some models) does not.
// VOXTMINI_EVAL_ONLY takes the ids of cases, or of whole groups;
// VOXTMINI_EVAL_QUICK=1 runs one case of each group. The report is
// prompts.md, and prompts.json has every request (promptsFile), written
// anew after each model.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/hehehai/VoxtMini/internal/compose"
	"github.com/hehehai/VoxtMini/internal/eval"
	"github.com/hehehai/VoxtMini/internal/llm"
	"github.com/hehehai/VoxtMini/internal/llmrt"
)

// promptsFile is prompts.json.
type promptsFile struct {
	Started time.Time `json:"started"`
	Quick   bool      `json:"quick,omitempty"`
	Repeat  int       `json:"repeat"`
	// Prompts is a digest of all the cases' requests: the same for the same
	// wording and cases.
	Prompts string         `json:"prompts"`
	Results []promptResult `json:"results"`
}

// promptResult is one request and its checked answer.
type promptResult struct {
	Case   string `json:"case"`
	Group  string `json:"group"`
	Task   string `json:"task"`
	Lang   string `json:"lang"`
	Model  string `json:"model"`
	Run    int    `json:"run"` // 1 to repeat
	Seed   int64  `json:"seed"`
	Prompt string `json:"prompt"` // a digest of the request's messages
	Input  string `json:"input"`
	// Instruction is Rewrite's, with Input the selection.
	Instruction string           `json:"instruction,omitempty"`
	Answer      string           `json:"answer"` // as the session takes it
	OK          bool             `json:"ok"`
	Faults      []eval.TextFault `json:"faults,omitempty"`
	FirstMS     int64            `json:"firstMs"` // to the first token
	TotalMS     int64            `json:"totalMs"`
	InTokens    int              `json:"promptTokens"`
	OutTokens   int              `json:"completionTokens"`
}

func TestEvalPrompts(t *testing.T) {
	e := evalSetup(t)
	repeat := 1
	if s := os.Getenv("VOXTMINI_EVAL_REPEAT"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 {
			t.Fatalf("VOXTMINI_EVAL_REPEAT=%q: a number from 1", s)
		}
		repeat = n
	}
	cases := pickTexts(evalTexts(t), os.Getenv("VOXTMINI_EVAL_ONLY"), e.quick)
	if len(cases) == 0 {
		t.Fatal("VOXTMINI_EVAL_ONLY names no case or group of texts.json")
	}
	file := promptsFile{Started: time.Now().UTC(), Quick: e.quick, Repeat: repeat, Prompts: promptsDigest(t, cases)}
	rt := evalLLMRuntime(t, nil)
	ctx := context.Background()
	for _, id := range e.llms(t, true) {
		b, err := llmrt.NewModel(rt, id, e.dir(t, id))
		if err != nil {
			t.Fatal(err)
		}
		if err := b.Warm(ctx); err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		file.Results = append(file.Results, runTexts(t, cases, id, repeat, (&llm.Client{Backend: b}).Chat)...)
		rt.Unload()
		file.write(t, e.out)
	}
	e.report(t, "prompts.md", promptsReport(file))
}

// write writes prompts.json into dir ("" for nowhere).
func (f promptsFile) write(t *testing.T, dir string) {
	t.Helper()
	if dir == "" {
		return
	}
	b, err := json.MarshalIndent(f, "", " ")
	if err == nil {
		err = os.MkdirAll(dir, 0o755)
	}
	if err == nil {
		err = os.WriteFile(filepath.Join(dir, "prompts.json"), append(b, '\n'), 0o644)
	}
	if err != nil {
		t.Error(err)
	}
}

func evalTexts(t *testing.T) []eval.Text {
	t.Helper()
	cases, err := eval.LoadTexts(filepath.Join("testdata", "eval"))
	if err != nil {
		t.Fatal(err)
	}
	return cases
}

// pickTexts are the cases whose id or group is in only (a list; "" for all),
// one of each group when quick.
func pickTexts(cases []eval.Text, only string, quick bool) []eval.Text {
	var out []eval.Text
	seen := map[string]bool{}
	for _, c := range cases {
		names := strings.Split(only, ",")
		if only != "" && !slices.Contains(names, c.ID) && !slices.Contains(names, c.Group) || quick && seen[c.Group] {
			continue
		}
		seen[c.Group] = true
		out = append(out, c)
	}
	return out
}

// textInput is c as the session composes it.
func textInput(c eval.Text) compose.Input {
	main := c.MainLanguage()
	return compose.Input{Task: compose.Task(c.Task), Cleanup: true, Structure: c.Structure, MainLanguage: main,
		OtherLanguages: []string{map[string]string{"zh": "en", "en": "zh"}[main]}, TargetLanguage: c.Target, Text: c.Text, Instruction: c.Instruction}
}

// runTexts asks model for every case, repeat times, and checks the answers.
// A request that fails is a fault of its case, not the end of the run.
func runTexts(t *testing.T, cases []eval.Text, model string, repeat int, chat func(context.Context, llm.Request) (llm.Response, error)) []promptResult {
	t.Helper()
	skills := map[string]llm.Skill{"transcribe": llm.SkillTranscribeEnhance, "translate": llm.SkillTranslateText, "rewrite": llm.SkillRewrite}
	var out []promptResult
	for run := 1; run <= repeat; run++ {
		for _, c := range cases {
			in := textInput(c)
			req := chatRequest(t, in, true, skills[c.Task])
			seed := int64(6 + run)
			req.Seed, req.Timeout = &seed, 2*time.Minute
			if c.Task == "translate" {
				req.Translate = &llm.TranslateHint{Text: c.Text, Target: c.Target}
			}
			r := promptResult{Case: c.ID, Group: c.Group, Task: c.Task, Lang: c.Lang, Model: model, Run: run, Seed: seed,
				Prompt: requestDigest(req)[:12], Input: c.Text, Instruction: c.Instruction}
			t0 := time.Now()
			first := false
			req.OnDelta = func(string) {
				if !first {
					first, r.FirstMS = true, time.Since(t0).Milliseconds()
				}
			}
			resp, err := chat(t.Context(), req)
			r.TotalMS = time.Since(t0).Milliseconds()
			if err != nil {
				t.Errorf("%s %s: %v", model, c.ID, err)
				r.Faults = []eval.TextFault{{Kind: eval.FaultError, Detail: err.Error()}}
			} else {
				r.InTokens, r.OutTokens = resp.Usage.PromptTokens, resp.Usage.CompletionTokens
				r.Answer = compose.Clean(resp.Text, c.Text)
				said, answer, _ := compose.Example(in)
				r.Faults = eval.CheckText(c, r.Answer, said, answer)
			}
			r.OK = len(r.Faults) == 0
			out = append(out, r)
		}
	}
	return out
}

// requestDigest is the hash of a request's messages.
func requestDigest(req llm.Request) string {
	b, _ := json.Marshal(req.Messages)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func promptsDigest(t *testing.T, cases []eval.Text) string {
	t.Helper()
	h := sha256.New()
	for _, c := range cases {
		fmt.Fprintln(h, c.ID, requestDigest(chatRequest(t, textInput(c), true, "")))
	}
	return hex.EncodeToString(h.Sum(nil))[:12]
}

func promptsReport(f promptsFile) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# The prompts' wording%s\n\nPrompts %s, %d run(s) of each case.\n\n", map[bool]string{true: " (quick)", false: ""}[f.Quick], f.Prompts, f.Repeat)
	type key struct{ model, group string }
	var order []key
	groups := map[key][]promptResult{}
	put := func(k key, r promptResult) {
		if len(groups[k]) == 0 {
			order = append(order, k)
		}
		groups[k] = append(groups[k], r)
	}
	for _, r := range f.Results {
		put(key{r.Model, "all"}, r)
		put(key{r.Model, r.Group}, r)
	}
	kinds := []string{eval.FaultCopied, eval.FaultChanged, eval.FaultLost, eval.FaultKept, eval.FaultRepeated, eval.FaultDigits, eval.FaultLanguage, eval.FaultForm}
	tb := table{head: slices.Concat([]string{"model", "group", "n", "no fault", "zh", "en"}, kinds, []string{"other", "first token (median)", "total (median)"})}
	for _, k := range order {
		ok, n := map[string]int{}, map[string]int{}
		count := map[string]int{}
		var firsts, totals []time.Duration
		for _, r := range groups[k] {
			n[r.Lang]++
			if r.OK {
				ok[r.Lang]++
			}
			seen := map[string]bool{} // an answer counts once for a kind
			for _, ft := range r.Faults {
				kind := ft.Kind
				if !slices.Contains(kinds, kind) {
					kind = "other"
				}
				if !seen[kind] {
					seen[kind] = true
					count[kind]++
				}
			}
			firsts = append(firsts, time.Duration(r.FirstMS)*time.Millisecond)
			totals = append(totals, time.Duration(r.TotalMS)*time.Millisecond)
		}
		all, good := n["zh"]+n["en"], ok["zh"]+ok["en"]
		row := []any{k.model, k.group, all, fmt.Sprintf("%d (%s)", good, pct(float64(good)/float64(all))),
			fmt.Sprintf("%d of %d", ok["zh"], n["zh"]), fmt.Sprintf("%d of %d", ok["en"], n["en"])}
		for _, kind := range append(slices.Clone(kinds), "other") {
			row = append(row, count[kind])
		}
		tb.add(append(row, ms(median(firsts)), ms(median(totals)))...)
	}
	b.WriteString(tb.String() + "\nAnswers with a fault:\n\n")
	ft := table{head: []string{"model", "case", "run", "input", "answer", "faults"}}
	at := table{head: []string{"model", "case", "run", "answer"}}
	for _, r := range f.Results {
		if !r.OK {
			var faults []string
			for _, x := range r.Faults {
				faults = append(faults, x.String())
			}
			input := r.Input
			if r.Instruction != "" {
				input = "[" + r.Instruction + "] " + input
			}
			ft.add(r.Model, r.Case, r.Run, mdText(input), mdText(r.Answer), mdText(strings.Join(faults, "; ")))
		}
		at.add(r.Model, r.Case, r.Run, mdText(r.Answer))
	}
	b.WriteString(ft.String() + "\nEvery answer:\n\n" + at.String())
	return b.String()
}

// TestPromptTexts runs TestEvalPrompts' parts without a model: the cases
// share no phrase with the prompts they test, a right answer has no fault,
// and the files say what happened.
func TestPromptTexts(t *testing.T) {
	cases := evalTexts(t)
	var prompts []string
	for _, main := range []string{"zh", "en"} {
		for _, in := range []compose.Input{
			{Task: compose.Transcribe, Cleanup: true, Structure: true}, {Task: compose.Transcribe, Cleanup: true},
			{Task: compose.Translate, Cleanup: true, TargetLanguage: "zh"}, {Task: compose.Translate, Cleanup: true, TargetLanguage: "en"},
			{Task: compose.Rewrite, Cleanup: true, Instruction: "x"}, {Task: compose.Rewrite, Cleanup: true, Instruction: "x", Text: "x"},
		} {
			in.MainLanguage = main
			out, err := compose.Build(in)
			if err != nil {
				t.Fatal(err)
			}
			prompts = append(prompts, out.System)
			for _, m := range out.History {
				prompts = append(prompts, m.Content)
			}
		}
	}
	for _, c := range cases {
		for _, s := range []string{c.Text, c.Clean, c.Instruction} {
			for _, p := range prompts {
				if run := eval.SharedRun(s, p, 5); run != "" {
					t.Errorf("%s: %q is in a prompt too", c.ID, run)
					break
				}
			}
		}
	}

	right := map[string]string{}
	for _, c := range cases {
		msgs := chatRequest(t, textInput(c), true, "").Messages
		right[msgs[len(msgs)-1].Content] = c.Clean
	}
	var rewrites int
	res := runTexts(t, cases, "fake", 2, func(_ context.Context, req llm.Request) (llm.Response, error) {
		if req.Skill == llm.SkillRewrite {
			rewrites++
		}
		text := right[req.Messages[len(req.Messages)-1].Content]
		req.OnDelta(text)
		return llm.Response{Text: text, Usage: llm.Usage{PromptTokens: 9}}, nil
	})
	if len(res) != 2*len(cases) || rewrites == 0 {
		t.Fatalf("%d results of %d cases", len(res), len(cases))
	}
	for _, r := range res {
		if !r.OK || r.Answer == "" || r.InTokens != 9 {
			t.Errorf("%s: its own right answer %q: %v", r.Case, r.Answer, r.Faults)
		}
	}
	res[0].OK, res[0].Faults = false, []eval.TextFault{{Kind: eval.FaultCopied}}
	dir := t.TempDir()
	f := promptsFile{Repeat: 2, Prompts: promptsDigest(t, cases), Results: res}
	f.write(t, dir)
	raw, err := os.ReadFile(filepath.Join(dir, "prompts.json"))
	var back promptsFile
	if err != nil || json.Unmarshal(raw, &back) != nil || len(back.Results) != len(res) || back.Results[0].Faults[0].Kind != "copied" {
		t.Errorf("prompts.json: %v, %d results", err, len(back.Results))
	}
	if md := promptsReport(back); !strings.Contains(md, "| fake | thinking |") || !strings.Contains(md, "copied") {
		t.Errorf("report:\n%.600s", md)
	}
	if got := pickTexts(cases, "ask-zh-1,control", false); len(got) != 17 || len(pickTexts(cases, "", true)) != 11 {
		t.Errorf("picked %d", len(got))
	}
}
