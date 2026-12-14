package local

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"

	"github.com/hehehai/VoxtMini/internal/asr"
	"github.com/hehehai/VoxtMini/internal/models"
	fammodels "github.com/hehehai/actnowkit/models"
)

// ASROpener opens speech model id (a models catalogue id) from dir, its
// installed and verified folder. It is called off the main thread for
// each session that needs the model: it may start the runtime and load
// the model, and should be quick once they are.
type ASROpener func(ctx context.Context, id, dir string) (asr.Provider, error)

// LLMOpener opens language model id from dir, as ASROpener.
type LLMOpener func(ctx context.Context, id, dir string) (Chat, error)

// Openers are the runtimes behind the models; nil: that runtime is not
// in this build (ErrNoRuntime).
type Openers struct {
	ASR ASROpener
	LLM LLMOpener
	// Unload stops what a runtime has loaded of model id, before its
	// files are deleted (Library.Delete); nil: nothing to stop.
	Unload func(id string)
}

// ErrNoRuntime: the model is installed, but this build has no runtime
// to run it.
var ErrNoRuntime = errors.New("local: runtime not available")

// Library is the local models of the app: those models.Manager installed,
// opened by the Openers. A model a session opens is claimed for VoxtMini
// first when it is not yet (another app installed it): the family then
// keeps it while VoxtMini uses it. Goroutine-safe.
type Library struct {
	models *models.Manager
	open   Openers
	name   func(id string) string
}

// NewLibrary is the models of m, opened by open; name says a model's
// Name (the UI's words, uitext.ModelName), nil: its id.
func NewLibrary(m *models.Manager, open Openers, name func(id string) string) *Library {
	if name == nil {
		name = func(id string) string { return id }
	}
	return &Library{models: m, open: open, name: name}
}

// Installed lists kind's installed models in the catalogue's order, the
// recommended first. Memory only.
func (l *Library) Installed(kind Kind) []Model {
	var out []Model
	for _, m := range models.Catalog() {
		if Kind(m.Kind) == kind && l.models.Installed(m.ID) {
			out = append(out, l.model(m))
		}
	}
	return out
}

// Delete unloads model id from its runtime (Openers.Unload), then
// removes it from VoxtMini (models.Manager.Delete: its files go unless
// another ActNow app uses them, or whoever does with scope AllApps).
func (l *Library) Delete(ctx context.Context, id string, scope fammodels.Scope) ([]fammodels.Result, error) {
	if l.open.Unload != nil {
		l.open.Unload(id)
	}
	return l.models.Delete(ctx, id, scope)
}

// Dir is the folder of an installed model ("" when it is not), for the
// openers' wiring (the speech runtime's VAD: models.VADSilero).
func (l *Library) Dir(id string) string { return l.models.Dir(id) }

func (l *Library) model(m models.Model) Model {
	return Model{Kind: Kind(m.Kind), ID: m.ID, Name: l.name(m.ID), Features: m.Features}
}

func (l *Library) ASR(ctx context.Context, id string) (asr.Provider, Model, error) {
	return open(ctx, l, ASR, id, "speech recognition", l.open.ASR)
}

func (l *Library) LLM(ctx context.Context, id string) (Chat, Model, error) {
	return open(ctx, l, LLM, id, "language model", l.open.LLM)
}

// Recheck just the chosen model, falling back in catalogue order if it
// has since disappeared. Avoid rebuilding the list for each open.
func (l *Library) resolve(kind Kind, id string) (models.Model, bool) {
	m, ok := models.Lookup(strings.TrimSpace(id))
	if ok && Kind(m.Kind) == kind && l.models.Installed(m.ID) {
		return m, true
	}
	for _, m := range models.Catalog() {
		if Kind(m.Kind) == kind && l.models.Installed(m.ID) {
			return m, true
		}
	}
	return models.Model{}, false
}

func open[T any](ctx context.Context, l *Library, kind Kind, id, runtime string,
	run func(context.Context, string, string) (T, error),
) (T, Model, error) {
	var zero T
	m, ok := l.resolve(kind, id)
	if !ok {
		return zero, Model{}, NotInstalledError(kind, id)
	}
	if run == nil {
		return zero, Model{}, fmt.Errorf("%w: %s (%s)", ErrNoRuntime, runtime, m.ID)
	}
	// Claim the model and its dependencies before opening. A failed claim
	// is logged but does not stop the session.
	for _, x := range append([]string{m.ID}, m.Needs...) {
		if err := l.models.EnsureClaimed(ctx, x); err != nil {
			log.Printf("local: claim %s: %v", x, err)
		}
	}
	dir, err := l.models.RunDir(m.ID)
	if err != nil {
		return zero, Model{}, err
	}
	client, err := run(ctx, m.ID, dir)
	if err != nil {
		return zero, Model{}, err
	}
	return client, l.model(m), nil
}
