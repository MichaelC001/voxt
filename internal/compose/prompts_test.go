package compose

import (
	"slices"
	"strings"
	"testing"
)

// editableInputs have every layer of their task that the user may edit:
// Transcribe's in two, as Structure chooses between two of them.
var editableInputs = []Input{
	{Task: Transcribe, Cleanup: true, Structure: true, MainLanguage: "en", Text: "x"},
	{Task: Transcribe, Cleanup: true, MainLanguage: "zh", Text: "x"},
	{Task: Translate, Cleanup: true, MainLanguage: "zh", TargetLanguage: "en", Text: "x"},
	{Task: Rewrite, Cleanup: true, MainLanguage: "en", Instruction: "shorter"},
	{Task: Rewrite, Cleanup: true, MainLanguage: "zh", Instruction: "shorter", Text: "x"},
}

// edit is in with the layer key edited.
func edit(in Input, key, text string) Input {
	if key == LayerTask {
		in.TaskPrompt = text
	} else {
		in.Prompts = map[string]string{key: text}
	}
	return in
}

func build(t *testing.T, in Input) Output {
	t.Helper()
	out, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestDefaultPrompt: the built-in text of every editable layer shows the
// public variables and none of the templates' switches, and is what an
// unedited request without a selection has.
func TestDefaultPrompt(t *testing.T) {
	for task, want := range map[Task][]string{
		Transcribe: {LayerRole, LayerCleanup, LayerStructure, LayerForm, LayerTask},
		Translate:  {LayerRole, LayerCleanup, LayerForm, LayerTask},
		Rewrite:    {LayerRole, LayerCleanup, LayerTask},
		"x":        nil,
	} {
		keys := EditableLayers(task)
		if !slices.Equal(keys, want) {
			t.Errorf("%s: layers %v", task, keys)
		}
		for _, key := range keys {
			for _, set := range []string{English, Chinese} {
				d := DefaultPrompt(task, key, set)
				if d == "" || d != strings.TrimSpace(d) || !IsDefault(task, key, "\n"+d+" ") {
					t.Errorf("%s/%s/%s: %q", task, key, set, d)
				}
				for _, v := range variable.FindAllString(d, -1) {
					if !slices.Contains(TaskVariables(task), strings.Trim(v, "{}")) {
						t.Errorf("%s/%s/%s shows %s", task, key, set, v)
					}
				}
			}
			if IsDefault(task, key, "Write tersely.") || !IsDefault(task, key, " ") {
				t.Errorf("%s/%s: IsDefault", task, key)
			}
		}
	}
	if DefaultPrompt("x", LayerTask, English) != "" || DefaultPrompt(Translate, LayerStructure, English) != "" || DefaultPrompt(Rewrite, "x", English) != "" {
		t.Error("a text for no layer")
	}
	for _, in := range editableInputs {
		if strings.TrimSpace(in.Text) != "" && in.Task == Rewrite {
			continue // a selection: its sentence is not the user's to edit
		}
		out := build(t, in)
		for _, l := range out.Parts {
			if l.Key != "" && l.Text != Render(DefaultPrompt(in.Task, l.Key, out.Language), Variables(in, out.Language), nil) {
				t.Errorf("%s/%s: sent %q", in.Task, l.Key, l.Text)
			}
		}
	}
	if !slices.Equal(TaskVariables(Translate), VariableNames) || slices.Contains(TaskVariables(Rewrite), "TARGET_LANGUAGE") {
		t.Error("TaskVariables")
	}
}

// TestEditedLayer: the user's text takes the place of one layer, with the
// public variables filled once and the templates' switches unknown to it;
// every other layer and the messages stay. The profile says the prompt is
// custom, and no name holds the user's words.
func TestEditedLayer(t *testing.T) {
	const typed = "Secret words for {{USER_MAIN_LANGUAGE}}{{#if SELECTED}} x{{/if}}{{#if FOR_TRANSCRIBE}} y{{/if}}, {{UNKNOWN}}, {{APP_NAME}}."
	for _, in := range editableInputs {
		in.Scene = &Scene{AppName: "{{USER_MAIN_LANGUAGE}}"} // a value is not expanded again
		before := build(t, in)
		for _, l := range before.Parts {
			if l.Key == "" {
				continue
			}
			out := build(t, edit(in, l.Key, "\n"+typed+"\n"))
			want := "Secret words for " + Variables(in, out.Language)["USER_MAIN_LANGUAGE"] + ", {{UNKNOWN}}, {{USER_MAIN_LANGUAGE}}."
			i := slices.IndexFunc(out.Parts, func(p LayerText) bool { return p.Key == l.Key })
			if i < 0 || out.Parts[i].Text != want || strings.Contains(out.System, l.Text) || !strings.Contains(out.System, want) {
				t.Fatalf("%s/%s: %+v", in.Task, l.Key, out.Parts)
			}
			var rest, wasRest []LayerText
			for _, p := range out.Parts {
				if p.Key != l.Key && p.Layer != "selected" {
					rest = append(rest, p)
				}
			}
			for _, p := range before.Parts {
				if p.Key != l.Key {
					wasRest = append(wasRest, p)
				}
			}
			if !slices.Equal(rest, wasRest) || out.User != before.User || !slices.Equal(out.History, before.History) {
				t.Errorf("%s/%s changed more than the layer: %+v", in.Task, l.Key, out.Parts)
			}
			if !slices.Equal(out.Edited, []string{l.Key}) || strings.Count(out.Profile(), "custom") != 1 || strings.Contains(before.Profile(), "custom") ||
				strings.Contains(strings.Join(out.Layers, " ")+out.Profile(), "Secret") || out.Layers[0] != string(in.Task) {
				t.Errorf("%s/%s: edited %v, layers %v, profile %s", in.Task, l.Key, out.Edited, out.Layers, out.Profile())
			}
		}
	}
}

// TestEditedLayerSelection: with a selection the app says of it what the
// built-in layer says, after the user's text; without one it adds nothing.
func TestEditedLayerSelection(t *testing.T) {
	for _, c := range []struct {
		in    Input
		key   string
		notes map[string]string // by main language
	}{
		{Input{Task: Translate, TargetLanguage: "ja", Selected: true, Text: "x"}, LayerRole, map[string]string{"en": "your translation takes its place", "zh": "你的译文会替换它"}},
		{Input{Task: Rewrite, Instruction: "shorter", Text: "x"}, LayerRole, map[string]string{"en": "your text takes its place", "zh": "你写出的文字会替换它"}},
		{Input{Task: Rewrite, Cleanup: true, Instruction: "shorter", Text: "x"}, LayerCleanup, map[string]string{"en": "the selected text changes only as the instruction asks", "zh": "选中的文字只按指令的要求修改"}},
	} {
		for main, note := range c.notes {
			in := edit(c.in, c.key, "My own words.")
			in.MainLanguage = main
			out := build(t, in)
			i := strings.Index(out.System, "My own words.\n\n")
			if i < 0 || strings.Count(out.System, note) != 1 || strings.Index(out.System, note) < i {
				t.Errorf("%s/%s/%s: %s", in.Task, c.key, main, out.System)
			}
			in.Selected = false
			if in.Task == Rewrite {
				in.Text = ""
			}
			if out := build(t, in); strings.Contains(out.System, note) || slices.Contains(out.Layers, "selected") {
				t.Errorf("%s/%s/%s: without a selection: %s", in.Task, c.key, main, out.System)
			}
		}
	}
	// The sentence kept for an edited clean-up is the built-in one's.
	for _, set := range []string{English, Chinese} {
		if !strings.Contains(template(set, "cleanup-instruction"), template(set, "selected-cleanup")) {
			t.Errorf("%s: selected-cleanup differs from cleanup-instruction", set)
		}
	}
}

// TestEditedLayerOff: a layer that is switched off, or that the task does
// not have, is not sent; a blank text, or one that comes to nothing, is
// the built-in one.
func TestEditedLayerOff(t *testing.T) {
	all := map[string]string{LayerCleanup: "MINE", LayerStructure: "MINE", LayerForm: "MINE", "x": "MINE", LayerTask: "MINE"}
	for _, c := range []struct {
		in   Input
		sent []string
	}{
		{Input{Task: Transcribe}, []string{LayerForm}},
		{Input{Task: Transcribe, Structure: true}, []string{LayerStructure}},
		{Input{Task: Transcribe, Cleanup: true}, []string{LayerCleanup, LayerForm}},
		{Input{Task: Translate, TargetLanguage: "en"}, []string{LayerForm}},
		{Input{Task: Translate, TargetLanguage: "en", Cleanup: true, Structure: true}, []string{LayerCleanup, LayerForm}},
		{Input{Task: Translate, TargetLanguage: "en", Cleanup: true, Selected: true}, nil},
		{Input{Task: Rewrite, Instruction: "y"}, nil},
		{Input{Task: Rewrite, Instruction: "y", Cleanup: true}, []string{LayerCleanup}},
	} {
		c.in.Text, c.in.Prompts = "x", all
		out := build(t, c.in)
		if !slices.Equal(out.Edited, c.sent) || strings.Count(out.System, "MINE") != len(c.sent) {
			t.Errorf("%+v: %v\n%s", c.in, out.Edited, out.System)
		}
	}
	for _, in := range editableInputs {
		want := build(t, in)
		for _, blank := range []string{" \n", "{{APP_NAME}}"} {
			in.TaskPrompt = blank
			in.Prompts = map[string]string{LayerRole: blank, LayerCleanup: blank, LayerStructure: blank, LayerForm: blank}
			if out := build(t, in); out.System != want.System || out.Profile() != want.Profile() || out.Edited != nil {
				t.Errorf("%s with %q: %s", in.Task, blank, out.System)
			}
		}
	}
}

// TestTaskPrompt: the app's layers (output contract, target language,
// Simplified Chinese) stay whatever the Task layer says.
func TestTaskPrompt(t *testing.T) {
	out := build(t, Input{Task: Translate, MainLanguage: "zh", TargetLanguage: "en", Text: "你好", TaskPrompt: "只译成{{TARGET_LANGUAGE}}，{{#if SELECTED}}x{{/if}}保持简短。"})
	if !slices.Contains(out.Layers, "custom") || slices.Contains(out.Layers, "task") || !strings.Contains(out.System, "只译成英语，保持简短。") ||
		strings.Contains(out.System, "全部翻译") || !strings.Contains(out.System, "只输出英语译文") {
		t.Errorf("layers %v\n%s", out.Layers, out.System)
	}
	// Rewrite has one task prompt for a selection and for writing anew.
	d := DefaultPrompt(Rewrite, LayerTask, English)
	for _, text := range []string{"some text", ""} {
		if out := build(t, Input{Task: Rewrite, MainLanguage: "en", Instruction: "shorter", Text: text}); !strings.Contains(out.System, d) {
			t.Error("rewrite's task prompt")
		}
	}
}
