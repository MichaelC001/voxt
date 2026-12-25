package session

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/hehehai/VoxtMini/internal/compose"
	"github.com/hehehai/VoxtMini/internal/helper/proto"
	"github.com/hehehai/VoxtMini/internal/llm"
	"github.com/hehehai/VoxtMini/internal/store"
)

type svcResult struct {
	svc   Services
	terms []store.Term
	err   error
}

func (r *run) resolveServices(needs ModelNeeds) svcResult {
	cfg := r.m.cfg
	svc, err := cfg.Resolve(r.ctx, needs, r.settings)
	var terms []store.Term
	if err == nil && r.settings.Dictionary.Enabled && cfg.Glossary != nil {
		terms, _ = cfg.Glossary(r.ctx)
	}
	return svcResult{svc, terms, err}
}

// startServices resolves the models and loads the dictionary off the
// session loop so Stop and Cancel still work while a runtime starts.
func (r *run) startServices(needs ModelNeeds) <-chan svcResult {
	done := make(chan svcResult, 1)
	go func() { done <- r.resolveServices(needs) }()
	return done
}

// Non-recording sessions need not wait for the microphone.
func (r *run) awaitServices() bool {
	select {
	case s := <-r.startServices(ModelNeeds{Kind: r.req.Kind}):
		return r.useServices(s)
	case <-r.ctx.Done():
		r.endCancelled(nil)
		return false
	}
}

func (r *run) useServices(s svcResult) bool {
	if s.err != nil {
		r.fail(ProblemOf(s.err))
		return false
	}
	r.svc, r.terms = s.svc, s.terms
	r.m.update(r, func(sn *Snapshot) { sn.ASR, sn.LLM = s.svc.ASRInfo, s.svc.LLMInfo })
	return true
}

// lacks reports what the services lack for the session: a speech
// model, or the language model Translate and Rewrite need.
func (r *run) lacks() *Problem {
	if r.svc.ASR == nil {
		return ProblemOf(fmt.Errorf("%s: %w", r.req.Kind, ErrNoASR))
	}
	if r.svc.LLM == nil && r.req.Kind != store.KindTranscribe {
		return &Problem{Code: ProblemNoLLM, Err: errors.New("no language model is ready")}
	}
	return nil
}

// readSelection reads the selected text of the app in front (Translate,
// Rewrite) and puts it in the snapshot; "" for none, or when it could
// not be read (the session goes on without one).
func (r *run) readSelection() string {
	cfg := r.m.cfg
	ctx, cancel := context.WithTimeout(r.ctx, cfg.ReadTimeout)
	defer cancel()
	res, err := cfg.Select.Selection(ctx, proto.SelectionParams{AllowCopy: AllowCopy(r.req.Target.BundleID)})
	if err != nil {
		if r.ctx.Err() == nil {
			r.logf("warning", "reading the selection: %v", err)
		}
		return ""
	}
	text := res.Text
	if strings.TrimSpace(text) == "" {
		r.logf("info", "no selection (%s, %.0f ms)", res.Via, res.MS)
		return ""
	}
	r.logf("info", "selection: %s via %s in %.0f ms", r.logText(text), res.Via, res.MS)
	r.m.update(r, func(s *Snapshot) { s.Selection, s.SelectionVia = text, res.Via })
	return text
}

// warmLLM sends the language model the shared part of the prompt this
// session will send (the system prompt and the example turn) while the
// user speaks, when the model keeps a prompt cache (llm.Prefiller): the
// chat after the recording then evaluates little more than the
// transcript. Transcribe's clean-up and Translate of speech only:
// Rewrite's prompt depends on the selection, read meanwhile.
func (r *run) warmLLM() {
	p, ok := r.svc.LLM.(llm.Prefiller)
	if !ok {
		return
	}
	var in compose.Input
	var skill llm.Skill
	switch r.req.Kind {
	case store.KindTranscribe:
		if !r.enhances() {
			return
		}
		in, skill = r.transcribeInput(""), llm.SkillTranscribeEnhance
	case store.KindTranslate:
		in, skill = r.writeInput("", ""), llm.SkillTranslateText
	default:
		return
	}
	out, err := compose.Build(in)
	if err != nil {
		return
	}
	req := llm.Request{Skill: skill, Messages: llmMessages(out)}
	go func() {
		start := r.now()
		if err := p.Prefill(r.ctx, req); err != nil && r.ctx.Err() == nil {
			r.logf("info", "warming the language model up: %v", err)
			return
		}
		r.logf("debug", "warmed the language model up in %v", r.now().Sub(start).Round(time.Millisecond))
	}()
}

// transcribeInput is Transcribe's request to compose for raw.
func (r *run) transcribeInput(raw string) compose.Input {
	f := r.settings.Features.Transcribe
	return compose.Input{
		Task: compose.Transcribe, Cleanup: f.Cleanup, Structure: f.Structure, TaskPrompt: f.Prompt, Prompts: f.Prompts,
		MainLanguage: MainLanguage(r.settings, r.m.cfg.Locale()), OtherLanguages: r.settings.General.OtherLanguages, Text: raw,
		Glossary: r.glossary(),
		Scene:    r.composeScene(),
	}
}
