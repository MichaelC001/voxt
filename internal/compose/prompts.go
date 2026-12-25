package compose

import "strings"

// The layers the user may edit, by their key in settings.Feature.Prompts
// (LayerTask's text is settings.Feature.Prompt). They are the layers that
// say how to write; the app keeps the others (package comment).
const (
	LayerRole      = "role"
	LayerCleanup   = "cleanup"
	LayerStructure = "structure"
	LayerForm      = "form"
	LayerTask      = "task"
)

// EditableLayers are the keys of the layers of task the user may edit, in
// the prompt's order.
func EditableLayers(task Task) []string {
	var out []string
	for _, key := range []string{LayerRole, LayerCleanup, LayerStructure, LayerForm, LayerTask} {
		if layerTemplate(task, key) != "" {
			out = append(out, key)
		}
	}
	return out
}

// layerTemplate is the built-in template of task's layer key, "" when
// task has no such layer.
func layerTemplate(task Task, key string) string {
	switch task {
	case Transcribe, Translate, Rewrite:
	default:
		return ""
	}
	switch key {
	case LayerRole, LayerTask:
		return key + "-" + string(task)
	case LayerCleanup:
		if task == Rewrite {
			return "cleanup-instruction"
		}
		return "cleanup"
	case LayerForm:
		if task != Rewrite {
			return "form"
		}
	case LayerStructure:
		if task == Transcribe {
			return "structure"
		}
	}
	return ""
}

// selectedTemplate is what the app adds after an edited layer when text
// is selected, "" for nothing: what the built-in layer says of the
// selection in its {{#if SELECTED}} part, which DefaultPrompt leaves out.
func selectedTemplate(task Task, key string) string {
	switch {
	case key == LayerRole && task != Transcribe:
		return "selected-role-" + string(task)
	case key == LayerCleanup && task == Rewrite:
		return "selected-cleanup"
	}
	return ""
}

// prompt is the user's text of layer key, "" for the built-in one.
func (in Input) prompt(key string) string {
	if key == LayerTask {
		return in.TaskPrompt
	}
	return in.Prompts[key]
}

// DefaultPrompt is the built-in text of task's layer key in template set
// set, as the user edits it: with its variables ("{{TARGET_LANGUAGE}}")
// unfilled and without the templates' switches. "" when task has no such
// layer.
func DefaultPrompt(task Task, key, set string) string {
	name := layerTemplate(task, key)
	if name == "" {
		return ""
	}
	return Render(template(set, name), nil, map[string]string{
		"FOR_TRANSCRIBE": flag(task == Transcribe),
		"FOR_TRANSLATE":  flag(task == Translate),
		"SELECTED":       "",
	})
}

// IsDefault says whether prompt is the built-in text of task's layer key
// in either set (or blank): the settings keep "" for it, so that it
// follows the main language and later versions' wording.
func IsDefault(task Task, key, prompt string) bool {
	p := strings.TrimSpace(prompt)
	return p == "" || p == DefaultPrompt(task, key, English) || p == DefaultPrompt(task, key, Chinese)
}

// flag is a templates' switch ("{{#if SELECTED}}").
func flag(on bool) string {
	if on {
		return "1"
	}
	return ""
}
