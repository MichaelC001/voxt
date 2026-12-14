package session

import (
	"fmt"

	"github.com/hehehai/VoxtMini/internal/compose"
	"github.com/hehehai/VoxtMini/internal/dict"
	"github.com/hehehai/VoxtMini/internal/llm"
)

// spoken is the recognised text with the dictionary's aliases replaced
// by their terms (dict.Replace), when the dictionary is on: before the
// clean-up, so it holds without a language model too. The snapshot's
// Raw, and the history's, stay as recognised.
func (r *run) spoken(raw string) string {
	if !r.settings.Dictionary.Enabled {
		return raw
	}
	replaced, changes := dict.ReplaceChanges(raw, r.sceneTerms())
	r.changes = changes
	text := r.heard(replaced) // a term the user wrote in Traditional too
	if text != raw {
		r.logf("info", "the dictionary's aliases replaced: %s", r.logText(text))
		r.m.update(r, func(s *Snapshot) { s.Partial = text })
	}
	return text
}

func (r *run) enhances() bool {
	return r.settings.Features.Transcribe.Enhance && r.svc.LLM != nil
}

// transcribe delivers the text even when clean-up fails: keep the
// affected pieces as recognised and show a warning.
func (r *run) transcribe(text string) {
	if !r.enhances() {
		r.finish(nil, text, finishOpts{})
		return
	}
	r.m.update(r, func(s *Snapshot) { s.State = Composing })
	start := r.now()
	result, profile, err := r.cleanUp(text)
	elapsed, ok := r.composed(start, profile)
	if !ok {
		return
	}
	var problem *Problem
	switch {
	case err != nil:
		r.logf("warning", "language model %s (%s) failed after %v, the text goes on as recognised: %v", r.svc.LLMInfo.ID, r.svc.LLMInfo.Model, elapsed, err)
		problem = &Problem{Code: ProblemLLM, Err: err, Degraded: true}
	case result == "":
		problem = &Problem{Code: ProblemNoSpeech}
	default:
		r.logf("info", "composed %s in %v", r.logText(result), elapsed)
	}
	r.finish(problem, result, finishOpts{})
}

// cleanUp runs the language model over text, a request per part, each
// answer streaming into the snapshot's Draft after those before it. A
// part that fails keeps its text as recognised; err is the first
// failure (the text itself when the request could not be composed).
func (r *run) cleanUp(text string) (string, string, error) {
	parts, err := compose.BuildParts(r.transcribeInput(text))
	if err != nil {
		return text, "", err
	}
	if len(parts) > 1 {
		r.logf("info", "cleaning up %d characters in %d pieces", len([]rune(text)), len(parts))
	}
	var answers compose.PartJoiner
	publish := func(text string) {
		draft := r.written(text) // kana anywhere protect the whole draft
		r.m.update(r, func(s *Snapshot) { s.Draft = draft })
	}
	var failed error
	for i, p := range parts {
		req := llm.Request{Messages: llmMessages(p.Output), Skill: llm.SkillTranscribeEnhance}
		resp, err := r.streamChat(req, p.Text, func(part string) { publish(answers.Draft(part)) })
		answer := p.Text
		switch {
		case r.ctx.Err() != nil:
			return text, p.Profile(), r.ctx.Err()
		case err != nil:
			if len(parts) > 1 {
				err = fmt.Errorf("piece %d of %d: %w", i+1, len(parts), err)
				r.logf("warning", "%v: kept as recognised", err)
			}
			if failed == nil {
				failed = err
			}
		default:
			answer = r.written(compose.Clean(resp.Text, p.Text))
		}
		answers.Append(answer, p.After)
		publish(answers.String())
	}
	return answers.String(), parts[0].Profile(), failed
}

// llmMessages are a composed request's messages for the model.
func llmMessages(out compose.Output) []llm.Message {
	msgs := make([]llm.Message, 0, len(out.History)+2)
	for _, m := range out.Messages() {
		msgs = append(msgs, llm.Message{Role: llm.Role(m.Role), Content: m.Content})
	}
	return msgs
}
