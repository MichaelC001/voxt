// Package compose is VoxtMini's prompt composer (plan §4.3): it builds the
// one language-model request of a session from layers, in a fixed order,
// instead of a long prompt per feature that repeats the same rules (Voxt's
// docs/TextEnhancementPromptLayeringPlan, which Voxt itself never landed):
//
//	system = Role            what VoxtMini is doing
//	       + Input policy    what the input is (speech, a selection, an instruction)
//	       + [Cleanup]       basic clean-up of speech recognition
//	       + [Structure]     lists and paragraphs (Transcribe only), or Form: keep it as said
//	       + Task            what to produce
//	       + [Scene]         app enhancement: the app and the group's rules (M5)
//	       + [Glossary]      the dictionary's terms (a dictionary of up to GlossaryAllUpTo), or the rule for a <glossary> block
//	       + Output contract only the final text
//	[user, assistant]        the clean-up's example (speech: Example)
//	user   = [<glossary>…</glossary>]  a larger dictionary's terms that the text mentions
//	         <input>…</input>
//
// The input text is only ever in the user message, never in the system
// prompt (no {{RAW_TRANSCRIPTION}}): the system prompt stays the same for
// the same settings, and dictated text cannot pose as rules. For the same
// reason a glossary that depends on the text goes in the user message:
// the system prompt and the example, which the model's prompt cache
// keeps, stay the same from one dictation to the next.
//
// The rules are embedded templates in two sets, English and Simplified
// Chinese, chosen by the user's main language. Role, Cleanup, Structure or
// Form, and Task are the user's to edit (prompts.go): Input.TaskPrompt and
// Input.Prompts replace the built-in text (DefaultPrompt), layer by layer,
// and a layer that is switched off is not sent, edited or not. What the
// app needs to work (the input policy, the strict retry, a follow-up, the
// scene, the glossary, the output contract with the target language and
// Simplified Chinese) stays the app's; so does what an edited layer must
// still say of a selection (the templates "selected-…"). Variables, in
// the templates and in the user's prompts: {{USER_MAIN_LANGUAGE}},
// {{USER_OTHER_LANGUAGES}}, {{TARGET_LANGUAGE}}, {{APP_NAME}};
// "{{#if NAME}}…{{/if}}" keeps its text only when NAME is not empty.
//
// Translate builds on the same layers: speech gets the clean-up first (the
// clean-up layer's rules for translation), a selection is translated as
// it is (Input policy for a selection, no clean-up, its form kept); a
// Strict layer asks again when a first answer came back untranslated
// (Untranslated). Rewrite reads a spoken instruction (its own clean-up
// layer, for reading it, never applied to the selection) and either
// rewrites the selection or writes from scratch, then as a JSON answer
// {title, content} for the answer card (ParseAnswer, PartialAnswer);
// Previous turns make a follow-up.
//
// Imports: lang.
package compose

import (
	"errors"
	"fmt"
	"maps"
	"strings"

	"github.com/hehehai/VoxtMini/internal/lang"
)

// Task is the feature a request is for.
type Task string

const (
	Transcribe Task = "transcribe"
	Translate  Task = "translate"
	Rewrite    Task = "rewrite"
)

// ErrTask: the task has no layers.
var ErrTask = errors.New("compose: unknown task")

// ErrInput: the input lacks what the task needs (Translate a target
// language, Rewrite an instruction).
var ErrInput = errors.New("compose: incomplete input")

// Template sets.
const (
	English = "en"
	Chinese = "zh-Hans"
)

// Term is a glossary entry: a term as it must be written and what speech
// recognition tends to make of it.
type Term struct {
	Term    string
	Aliases []string
}

// Scene is app enhancement's layer: the app in front and the matched
// group's prompt (M5).
type Scene struct {
	AppName string
	Prompt  string
}

// Input is everything a request is built from.
type Input struct {
	Task Task
	// Cleanup and Structure are the capability layers the feature has on
	// (settings.Transcribe.Cleanup, Structure; Structure only for
	// Transcribe).
	Cleanup   bool
	Structure bool
	// TaskPrompt is the Task layer as the user edited it
	// (settings.Feature.Prompt), Prompts the other layers by their key
	// (settings.Feature.Prompts: LayerRole, LayerCleanup…). Each replaces
	// the built-in text (DefaultPrompt); a blank or missing one leaves it,
	// and a key the task has no layer for changes nothing.
	TaskPrompt string
	Prompts    map[string]string
	// Scene is the matched app enhancement group; nil for none.
	Scene *Scene
	// Glossary are the dictionary's enabled terms (Build keeps the ones
	// that fit: all of a small dictionary, of a large one those found in
	// Text).
	Glossary []Term
	// MainLanguage and OtherLanguages are lang codes ("zh", "en"):
	// settings.General's, with "" resolved by the caller. TargetLanguage
	// is a translation's (M4).
	MainLanguage   string
	OtherLanguages []string
	TargetLanguage string
	// Text is the input: the recognised speech (Transcribe, Translate),
	// the selection (Translate with Selected, Rewrite; "" when Rewrite
	// writes from scratch).
	Text string
	// Selected: Translate's Text is selected text, not speech (no clean-up,
	// its form kept).
	Selected bool
	// Instruction is Rewrite's spoken instruction.
	Instruction string
	// Strict asks Translate again, more firmly (Untranslated).
	Strict bool
	// Answer asks Rewrite for a JSON answer {title, content} (writing from
	// scratch, for the answer card).
	Answer bool
	// Previous are a Rewrite conversation's earlier turns, oldest first
	// (a follow-up from the answer card).
	Previous []Turn
}

// Turn is an earlier request of a conversation and its answer.
type Turn struct {
	Instruction, Selection string
	Answer                 Answer
}

// Message is a chat message of a composed request.
type Message struct {
	Role    string // "system", "user", "assistant"
	Content string
}

// Output is a composed request.
type Output struct {
	System string
	User   string
	// History are the messages between System and User: a follow-up's
	// earlier turns, or the clean-up's example turn (Example).
	History []Message
	// Glossary is the <glossary> block of a dictionary of more than
	// GlossaryAllUpTo terms (the terms the text mentions), which opens
	// User; "" for none (a smaller dictionary's is in System).
	Glossary string
	// Language is the template set used (English, Chinese).
	Language string
	// Layers names the layers in the system prompt, in order ("custom" is
	// an edited Task layer), and Edited the keys of those the user edited;
	// Profile joins them for logs and history
	// ("transcribe:cleanup+structure"). Neither holds the user's text.
	Layers []string
	Edited []string
	// Parts are the layers' texts, which System joins, for showing the
	// prompt layer by layer.
	Parts []LayerText
}

// LayerText is one layer of a system prompt.
type LayerText struct {
	Layer string // its name in Output.Layers
	Key   string // the key of a layer the user may edit, "" for the app's
	Text  string
}

// Profile is a short name of the composition: "custom" once, whichever
// layers the user edited.
func (o Output) Profile() string {
	if len(o.Layers) == 0 {
		return ""
	}
	task, rest := o.Layers[0], o.Layers[1:]
	var caps []string
	for _, l := range rest {
		switch l {
		case "selection", "cleanup", "structure", "strict", "scene", "glossary", "answer", "followup":
			caps = append(caps, l)
		case "task", "custom":
			if len(o.Edited) > 0 {
				caps = append(caps, "custom")
			}
		}
	}
	if len(caps) == 0 {
		return task
	}
	return task + ":" + strings.Join(caps, "+")
}

// Messages is the request's messages, in order: System, History, User.
func (o Output) Messages() []Message {
	out := []Message{{Role: "system", Content: o.System}}
	out = append(out, o.History...)
	return append(out, Message{Role: "user", Content: o.User})
}

// Build composes the request of in.
func Build(in Input) (Output, error) {
	switch in.Task {
	case Transcribe, Translate, Rewrite:
	default:
		return Output{}, fmt.Errorf("%w: %s", ErrTask, in.Task)
	}
	if in.Task == Translate && strings.TrimSpace(in.TargetLanguage) == "" {
		return Output{}, fmt.Errorf("%w: no target language", ErrInput)
	}
	if in.Task == Rewrite && strings.TrimSpace(in.Instruction) == "" {
		return Output{}, fmt.Errorf("%w: no instruction", ErrInput)
	}
	set := TemplateSet(in.MainLanguage)
	vars := Variables(in, set)
	out := Output{Language: set}
	var parts []string
	addKey := func(layer, key, text string) {
		text = strings.TrimSpace(text)
		if text == "" {
			return
		}
		parts = append(parts, text)
		out.Layers = append(out.Layers, layer)
		out.Parts = append(out.Parts, LayerText{Layer: layer, Key: key, Text: text})
	}
	add := func(layer, text string) { addKey(layer, "", text) }
	selected := in.Task == Rewrite && strings.TrimSpace(in.Text) != "" || in.Task == Translate && in.Selected
	// The templates' own switches.
	flags := map[string]string{
		"FOR_TRANSCRIBE": flag(in.Task == Transcribe),
		"FOR_TRANSLATE":  flag(in.Task == Translate),
		"SELECTED":       flag(selected),
		// Chinese in Simplified characters (behavior.md 5.30), but for
		// Translate (its target says it) and a Japanese speaker (kanji).
		"SIMPLIFIED": flag(in.Task != Translate && lang.Canonical(in.MainLanguage) != lang.Japanese),
	}
	render := func(name string, extra map[string]string) string {
		x := flags
		if len(extra) > 0 {
			x = maps.Clone(flags)
			maps.Copy(x, extra)
		}
		return Render(template(set, name), vars, x)
	}
	// layer adds a layer the user may edit: their text, which sees the
	// public variables only, not the templates' switches (what the
	// built-in text says of a selection follows it), else the built-in
	// one, also when theirs comes to nothing.
	layer := func(name, key string) {
		text := strings.TrimSpace(Render(in.prompt(key), vars, nil))
		if text == "" {
			addKey(name, key, render(layerTemplate(in.Task, key), nil))
			return
		}
		if key == LayerTask {
			name = "custom"
		}
		out.Edited = append(out.Edited, key)
		addKey(name, key, text)
		if note := selectedTemplate(in.Task, key); selected && note != "" {
			add("selected", render(note, nil))
		}
	}

	layer(string(in.Task), LayerRole)
	switch in.Task {
	case Transcribe:
		add("input", render("input-speech", nil))
		if in.Cleanup {
			layer("cleanup", LayerCleanup)
		}
		if in.Structure {
			layer("structure", LayerStructure)
		} else {
			layer("form", LayerForm)
		}
		layer("task", LayerTask)
	case Translate:
		if in.Selected {
			add("selection", render("input-selection", nil))
		} else {
			add("input", render("input-speech", nil))
			if in.Cleanup {
				layer("cleanup", LayerCleanup)
			}
			layer("form", LayerForm)
		}
		layer("task", LayerTask)
		if in.Strict {
			add("strict", render("strict", nil))
		}
	case Rewrite:
		name := "input"
		if selected {
			name = "selection"
		}
		add(name, render("input-rewrite", nil))
		if in.Cleanup {
			layer("cleanup", LayerCleanup)
		}
		layer("task", LayerTask)
		if len(in.Previous) > 0 {
			add("followup", render("followup", nil))
		}
	}
	if s := in.Scene; s != nil && strings.TrimSpace(s.AppName) != "" {
		add("scene", render("scene", map[string]string{"SCENE_PROMPT": Render(strings.TrimSpace(s.Prompt), vars, nil)}))
	}
	g, filtered := glossary(in.Glossary, in.Instruction, in.Text, set)
	if filtered {
		// The rule is the same for every dictation; the terms, which the
		// text picks, open the user message.
		add("glossary", render("glossary-user", nil))
		if g != "" {
			out.Glossary = wrap("glossary", g)
		}
	} else if g != "" {
		add("glossary", render("glossary", map[string]string{"GLOSSARY": g}))
	}
	switch {
	case in.Task == Rewrite && in.Answer:
		add("answer", render("output-answer", nil))
	case in.Task == Rewrite:
		add("output", render("output-rewrite", nil))
	default:
		add("output", render("output-"+string(in.Task), nil))
	}
	out.System = strings.Join(parts, "\n\n")
	if in.Task == Rewrite {
		for _, t := range in.Previous {
			out.History = append(out.History,
				Message{Role: "user", Content: RewriteMessage(t.Instruction, t.Selection)},
				Message{Role: "assistant", Content: t.Answer.reply(in.Answer)})
		}
		out.User = out.withGlossary(RewriteMessage(in.Instruction, in.Text))
	} else {
		out.User = out.withGlossary(UserMessage(in.Text))
		if input, answer, ok := Example(in); ok {
			out.History = []Message{{Role: "user", Content: UserMessage(input)}, {Role: "assistant", Content: answer}}
		}
	}
	return out, nil
}

// withGlossary is a user message msg after the glossary block, if any.
func (o Output) withGlossary(msg string) string {
	if o.Glossary == "" {
		return msg
	}
	return o.Glossary + "\n\n" + msg
}

// RewriteMessage is Rewrite's user message: the instruction, then the
// selection when there is one.
func RewriteMessage(instruction, selection string) string {
	msg := wrap("instruction", instruction)
	if strings.TrimSpace(selection) != "" {
		msg += "\n\n" + wrap("selected_text", selection)
	}
	return msg
}

func wrap(tag, text string) string {
	text = strings.ReplaceAll(strings.TrimSpace(text), "</"+tag+">", "<\\/"+tag+">")
	return "<" + tag + ">\n" + text + "\n</" + tag + ">"
}

// UserMessage wraps the input for the user message.
func UserMessage(text string) string { return wrap("input", text) }
