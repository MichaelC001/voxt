package settings

import (
	"encoding/json"
)

// Migrate reads a stored document, fills what it lacks with the defaults
// and brings it to Version. Unknown fields are dropped.
func Migrate(data []byte) (Settings, error) {
	s := Defaults()
	if len(data) == 0 {
		return s, nil
	}
	if err := json.Unmarshal(data, &s); err != nil {
		return Defaults(), err
	}
	// An older version's default, which nobody could tell from a choice,
	// becomes this one's; a value the user chose stays.
	if s.Version < 2 && s.Overlay.Opacity == 1 || s.Version < 3 && s.Overlay.Opacity == 0.72 {
		// Version 2: the overlay is translucent over a blur (1 was version
		// 1's default); version 3: 0.8 (version 2's was 0.72).
		s.Overlay.Opacity = DefaultOpacity
	}
	if s.Version < 3 && s.Overlay.Radius == 16 {
		s.Overlay.Radius = DefaultRadius // version 3: rounder, as Voxt's
	}
	if s.Version < 4 {
		migrateShortcuts(&s.Features)
	}
	if s.Version < 5 {
		// Version 5: Prompt is the whole task prompt, no longer rules
		// added to it; session.MergeRules makes one of the rules.
		for _, f := range s.Features.all() {
			if f.Rules == "" {
				f.Rules, f.Prompt = f.Prompt, ""
			}
		}
	}
	migrateSoundPreset(&s.Audio)
	dropRemovedProviders(&s)
	return normalize(s), nil
}

// presetSounds are the system sounds of Voxt's presets (macx.Presets
// before 10-20), start then stop: what migrateSoundPreset keeps of a
// chosen preset. Soft (Pop, Tink), the default, becomes the family's
// default sounds.
var presetSounds = map[string][2]string{
	"glass": {"Ping", "Ping"}, "funk": {"Morse", "Morse"}, "submarine": {"Submarine", "Submarine"},
	"basso": {"Basso", "Basso"}, "bottle": {"Bottle", "Bottle"}, "frog": {"Frog", "Frog"},
	"hero": {"Hero", "Hero"}, "purr": {"Purr", "Purr"}, "sosumi": {"Sosumi", "Sosumi"},
}

// migrateSoundPreset turns a Voxt preset into the start and stop cues it
// played, as macOS system sounds; Soft and unknown IDs into the defaults.
func migrateSoundPreset(a *Audio) {
	if p, ok := presetSounds[a.SoundPreset]; ok && a.StartSound == "" && a.StopSound == "" {
		a.StartSound, a.StopSound = "system:"+p[0], "system:"+p[1]
	}
	a.SoundPreset = ""
}

// migrateShortcuts moves version 3's default shortcuts, Auralink's (fn,
// fn+Shift, fn+Control, Control+Command+V), to the family's (version 4):
// each one that is still exactly its default; a shortcut the user
// changed, added or removed stays.
func migrateShortcuts(f *Features) {
	old := func(hs []Hotkey, keys string) bool {
		return len(hs) == 1 && oldDefault(hs[0], keys)
	}
	if old(f.Transcribe.Hotkeys, "Fn") {
		f.Transcribe.Hotkeys = []Hotkey{{Keys: DefaultTranscribe, Trigger: TriggerTap}}
	}
	if old(f.Translate.Hotkeys, "Fn+Shift") {
		f.Translate.Hotkeys = []Hotkey{{Keys: DefaultTranslate, Trigger: TriggerTap}}
	}
	if old(f.Rewrite.Hotkeys, "Fn+Control") {
		f.Rewrite.Hotkeys = []Hotkey{{Keys: DefaultRewrite, Trigger: TriggerTap}}
	}
	if oldDefault(f.PasteLast, "Control+Command+V") {
		f.PasteLast = Hotkey{Keys: DefaultPasteLast, Trigger: TriggerTap}
	}
}

// oldDefault reports whether h is keys tapped, as version 3 wrote it.
func oldDefault(h Hotkey, keys string) bool {
	return h.Keys == keys && (h.Trigger == "" || h.Trigger == TriggerTap)
}
