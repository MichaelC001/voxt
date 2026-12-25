package settings

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"strings"
	"sync"
)

// Key is the document the settings are stored under (store.Documents).
const Key = "settings:app"

// Documents is where a Store keeps its document; store.Documents
// satisfies it.
type Documents interface {
	Get(ctx context.Context, key string) ([]byte, bool, error)
	Put(ctx context.Context, key string, doc []byte) error
}

// Scales are the UI scales Appearance offers (90, 100, 110 and 125 %).
var Scales = []float64{0.9, 1, 1.1, 1.25}

// Themes are the values of Appearance.Theme.
var Themes = []string{"system", "light", "dark"}

// Sidebar width bounds, DIPs at 100 %.
const (
	MinSidebarWidth = 170
	MaxSidebarWidth = 320
)

// Store implements Service over Documents.
type Store struct {
	docs    Documents
	publish func(Changed)

	update sync.Mutex // serializes Update: read, save, swap
	mu     sync.RWMutex
	cur    Settings
}

var _ Service = (*Store)(nil)

// Open loads the settings document from docs and returns a Store that
// saves there. publish (may be nil) receives Changed after each saved
// update; main wires it to the core.Bus. A document that does not decode
// is replaced by the defaults at the next update: Open returns the Store
// with defaults and the error, for the log.
func Open(ctx context.Context, docs Documents, publish func(Changed)) (*Store, error) {
	s := &Store{docs: docs, publish: publish}
	data, ok, err := docs.Get(ctx, Key)
	if err == nil && ok {
		s.cur, err = Migrate(data)
	} else {
		s.cur = Defaults()
	}
	if err != nil {
		return s, fmt.Errorf("settings: %w", err)
	}
	return s, nil
}

// NewMemory returns a Store with the defaults that keeps them in memory,
// for tests.
func NewMemory() *Store {
	return &Store{cur: Defaults()}
}

// Get returns a copy of the current settings, from memory.
func (s *Store) Get() Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return clone(s.cur)
}

// Update applies fn to a copy, normalizes it, saves it, swaps it in and
// publishes Changed. Nothing is saved or published when fn changes
// nothing.
func (s *Store) Update(ctx context.Context, fn func(*Settings)) error {
	s.update.Lock()
	// Updates replace cur, never mutate it. Readers still get their own
	// copy; keep the old snapshot for comparison and clone for subscribers.
	old := s.cur
	next := clone(old)
	fn(&next)
	next = normalize(next)
	if reflect.DeepEqual(old, next) {
		s.update.Unlock()
		return nil
	}
	data, err := json.MarshalIndent(next, "", "  ")
	if err == nil && s.docs != nil {
		err = s.docs.Put(ctx, Key, data)
	}
	if err != nil {
		s.update.Unlock()
		return fmt.Errorf("settings: %w", err)
	}
	s.mu.Lock()
	s.cur = next
	s.mu.Unlock()
	s.update.Unlock()
	if s.publish != nil {
		s.publish(Changed{Old: clone(old), New: clone(next)})
	}
	return nil
}

func cloneValue[T any](p *T) *T {
	if p == nil {
		return nil
	}
	return new(*p)
}

// clone copies s deeply (its slices), so callers never share state.
func clone(s Settings) Settings {
	s.General.OtherLanguages = slices.Clone(s.General.OtherLanguages)
	s.Appearance.ClosedSections = slices.Clone(s.Appearance.ClosedSections)
	s.Audio.Devices = slices.Clone(s.Audio.Devices)
	s.Models.Hidden = slices.Clone(s.Models.Hidden)
	s.Models.Params = cloneParams(s.Models.Params)
	s.Models.LegacyLLMParams = cloneParams(s.Models.LegacyLLMParams)
	s.Audio.DeviceNames = maps.Clone(s.Audio.DeviceNames)
	s.Audio.MuteOutput = cloneValue(s.Audio.MuteOutput)
	s.Trigger.AllowURL = cloneValue(s.Trigger.AllowURL)
	s.Updates.Beta = cloneValue(s.Updates.Beta)
	s.MCP.Clients = slices.Clone(s.MCP.Clients)
	for _, f := range s.Features.all() {
		f.Hotkeys = slices.Clone(f.Hotkeys)
		f.Prompts = maps.Clone(f.Prompts)
	}
	s.AppEnhancement.Browsers = slices.Clone(s.AppEnhancement.Browsers)
	s.Family.Follow = maps.Clone(s.Family.Follow)
	s.Family.Conflicts = slices.Clone(s.Family.Conflicts)
	s.Family.Prompted = slices.Clone(s.Family.Prompted)
	s.Family.KeysSince = maps.Clone(s.Family.KeysSince)
	s.Providers = cloneProviders(s.Providers)
	return s
}

func (f *Features) all() [3]*Feature {
	return [3]*Feature{&f.Transcribe.Feature, &f.Translate.Feature, &f.Rewrite.Feature}
}

// normalize keeps values in their ranges.
func normalize(s Settings) Settings {
	s.Version = Version
	ap := &s.Appearance
	if !slices.Contains(Themes, ap.Theme) {
		ap.Theme = "system"
	}
	best := 1.0 // snap the scale to the nearest offered one
	for _, v := range Scales {
		if math.Abs(v-ap.Scale) < math.Abs(best-ap.Scale) {
			best = v
		}
	}
	ap.Scale = best
	if ap.SidebarWidth != 0 {
		ap.SidebarWidth = min(max(ap.SidebarWidth, MinSidebarWidth), MaxSidebarWidth)
	}
	ap.ClosedSections = uniq(ap.ClosedSections)
	s.General.MainLanguage = strings.TrimSpace(s.General.MainLanguage)
	s.Features.EndCommand.Word = strings.Join(strings.Fields(s.Features.EndCommand.Word), " ")
	s.General.OtherLanguages = uniq(s.General.OtherLanguages)
	s.Audio.Devices = uniq(s.Audio.Devices)
	for id := range s.Audio.DeviceNames { // names of the listed devices only
		if !slices.Contains(s.Audio.Devices, id) {
			delete(s.Audio.DeviceNames, id)
		}
	}
	if len(s.Audio.DeviceNames) == 0 {
		s.Audio.DeviceNames = nil
	}
	o := &s.Overlay
	if o.Position != "top" {
		o.Position = "bottom"
	}
	if o.Opacity == 0 {
		o.Opacity = DefaultOpacity
	}
	o.Opacity = min(max(o.Opacity, 0.5), 1)
	o.Radius = min(max(o.Radius, 0), 40)
	o.Margin = min(max(o.Margin, 0), 400)
	for _, f := range s.Features.all() {
		f.ASR, f.LLM = strings.TrimSpace(f.ASR), strings.TrimSpace(f.LLM)
		for i, h := range f.Hotkeys {
			f.Hotkeys[i] = normalizeHotkey(h)
		}
		f.Hotkeys = slices.DeleteFunc(f.Hotkeys, func(h Hotkey) bool { return h.Keys == "" })
	}
	if s.Features.PasteLast.Keys != "" {
		s.Features.PasteLast = normalizeHotkey(s.Features.PasteLast)
	}
	s.Models = normalizeParams(s.Models)
	return s
}

func normalizeHotkey(h Hotkey) Hotkey {
	h.Keys = strings.TrimSpace(h.Keys)
	switch h.Trigger {
	case TriggerTap, TriggerDouble, TriggerLong:
	default:
		h.Trigger = TriggerTap
	}
	return h
}

// uniq trims list's strings and drops empty and repeated ones.
func uniq(list []string) []string {
	var out []string
	for _, v := range list {
		if v = strings.TrimSpace(v); v != "" && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}
