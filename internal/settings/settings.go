// Package settings is the user's preferences: one typed, versioned
// document (Settings), stored as JSON in the store's documents table under
// Key, read from memory by any goroutine, changed through Service.Update
// and announced with Changed on the core.Bus.
//
// Version 1 is VoxtMini's first: it owes nothing to Voxt's UserDefaults
// keys and has no migration code yet. A field added later reads as its
// zero value in an older document until Migrate fills it in, so zero
// values must be valid.
//
// Not settings: the installed models (internal/local); app enhancement
// rules are a document of their own ("appctx:rules");
// window geometry stays with MyGo (WindowOptions.StateKey).
//
// Imports: nothing internal (Changed satisfies core.Event structurally).
package settings

import (
	"context"
	"strings"
	"time"
)

// Version is the schema version Defaults writes. Bump it when a field's
// meaning changes, and migrate older documents in Migrate.
const Version = 5

// Settings is the whole document.
type Settings struct {
	Version        int            `json:"version"`
	General        General        `json:"general"`
	Appearance     Appearance     `json:"appearance"`
	Privacy        Privacy        `json:"privacy"`
	Audio          Audio          `json:"audio"`
	Overlay        Overlay        `json:"overlay"`
	Features       Features       `json:"features"`
	AppEnhancement AppEnhancement `json:"appEnhancement"`
	Dictionary     Dictionary     `json:"dictionary"`
	Setup          Setup          `json:"setup"`
	Updates        Updates        `json:"updates,omitzero"`
	Network        Network        `json:"network,omitzero"`
	Family         Family         `json:"family,omitzero"`
	Models         Models         `json:"models,omitzero"`  // models.go
	History        History        `json:"history,omitzero"` // history.go
	// Providers are the remote services set up on the Remote models page;
	// their keys are in the Keychain as "asr.<id>" and "llm.<id>".
	Providers Providers `json:"providers,omitzero"` // providers.go
	MCP       MCP       `json:"mcp,omitzero"`       // integrations.go
	Trigger   Trigger   `json:"trigger,omitzero"`   // integrations.go
}

// General: languages and how the app stays around.
type General struct {
	// Language is the UI language as a BCP-47 tag ("en", "zh-Hans"), or ""
	// to follow the system (its first preferred language, systemLanguage);
	// see i18n.Match.
	Language string `json:"language"`
	// MainLanguage is the language the user mostly speaks and writes (a
	// lang code, "zh"); OtherLanguages the ones they mix in. The prompt
	// composer fills {{USER_MAIN_LANGUAGE}} and {{USER_OTHER_LANGUAGES}}
	// with them, and translation defaults its target from them.
	// "" = from the UI language.
	MainLanguage   string   `json:"mainLanguage,omitempty"`
	OtherLanguages []string `json:"otherLanguages,omitempty"`
	// LaunchAtLogin opens VoxtMini when the user logs in.
	LaunchAtLogin bool `json:"launchAtLogin,omitempty"`
	// The icons and running in the background are independent. With both
	// icons off, opening VoxtMini again shows its window.
	MenuBar     bool `json:"menuBar"`
	CloseToTray bool `json:"closeToTray"`
	// ShowInDock also controls whether VoxtMini appears in ⌘Tab.
	ShowInDock bool `json:"showInDock,omitempty"`
	// RestoreClipboard puts the clipboard's earlier content back after a
	// result is pasted. Off (the default), the result stays on the
	// clipboard ("Keep the result on the clipboard", user 2026-11-14).
	RestoreClipboard bool `json:"restoreClipboard,omitempty"`
}

// Appearance: theme, scale and the sidebar.
type Appearance struct {
	Theme        string  `json:"theme"`        // "system" | "light" | "dark"
	Scale        float64 `json:"scale"`        // UI scale, 0.9–1.25 (1 = 100 %)
	ReduceMotion bool    `json:"reduceMotion"` // in addition to the system setting
	// Rail shows the sidebar as icons only. Without it the sidebar is
	// automatic (icons only in a narrow window) unless RailChosen: the
	// user chose names and icons. SidebarWidth is its width in DIPs at
	// 100 % (0 = the default); ClosedSections the sidebar sections the
	// user closed.
	Rail           bool     `json:"rail,omitempty"`
	RailChosen     bool     `json:"railChosen,omitempty"`
	SidebarWidth   float64  `json:"sidebarWidth,omitempty"`
	ClosedSections []string `json:"closedSections,omitempty"`
}

// Privacy: what VoxtMini keeps on this Mac and what it logs.
type Privacy struct {
	// KeepHistory saves each result in the history; KeepAudio also saves
	// its recording.
	KeepHistory bool `json:"keepHistory"`
	KeepAudio   bool `json:"keepAudio"`
	// LogText writes recognised and generated text to the log; off, the
	// log has only lengths and timings.
	LogText bool `json:"logText,omitempty"`
}

// Overlay: the recording overlay's place and look.
type Overlay struct {
	Position string  `json:"position"` // "bottom" | "top"
	Opacity  float64 `json:"opacity"`  // 0.5–1
	Radius   float64 `json:"radius"`   // DIPs
	Margin   float64 `json:"margin"`   // DIPs from the screen's edge
	// ShowTime shows the recording's time in the pill (off: Voxt's pill,
	// an icon and the waveform).
	ShowTime bool `json:"showTime,omitempty"`
	// HideLiveText shows no text in the pill (what the speech model heard
	// so far, the answer as it is written): the icon and the waveform
	// only. The answer card is not affected.
	HideLiveText bool `json:"hideLiveText,omitempty"`
}

// DefaultOpacity and DefaultRadius are the overlay face's: translucent
// over the blurred material behind it, its corners round (version 3,
// near Voxt's 82 % and 24; version 2's were 0.72 and 16, version 1's 1
// and 16).
const (
	DefaultOpacity = 0.8
	DefaultRadius  = 24
)

// Hotkey is one binding of a feature: the keys ("RightOption",
// "RightOption+Shift", "Control+Option+V") and how they trigger (internal/hotkey owns the
// grammar).
type Hotkey struct {
	Keys    string `json:"keys"`
	Trigger string `json:"trigger,omitempty"` // TriggerTap (default) | TriggerDouble | TriggerLong
}

// Hotkey triggers.
const (
	TriggerTap    = "tap"
	TriggerDouble = "double"
	TriggerLong   = "long"
)

// Features: the three features and the shared paste-last shortcut.
type Features struct {
	Transcribe Transcribe `json:"transcribe"`
	Translate  Translate  `json:"translate"`
	Rewrite    Rewrite    `json:"rewrite"`
	// PasteLast pastes the latest result again (⌃⌥V by default).
	PasteLast Hotkey `json:"pasteLast"`
	// EscapeOff: Escape no longer cancels a recording (nor closes the
	// answer card); it goes to the app in front. Off by default, so older
	// documents keep Escape.
	EscapeOff bool `json:"escapeOff,omitempty"`
	// EndCommand stops a recording when the user says a word.
	EndCommand EndCommand `json:"endCommand,omitzero"`
}

// EndCommand is the voice end command (Voxt's): with On, a recording whose
// live text ends with Word stops after a moment of silence, and Word is
// taken off the end of the result (internal/session, endcmd.go). Word ""
// is the main language's (session.EndWord: "over", "完毕", "以上").
type EndCommand struct {
	On   bool   `json:"on,omitempty"`
	Word string `json:"word,omitempty"`
}

// Feature is what every feature has: its shortcuts, the models it uses
// (internal/local's Model.ID; "" = the first local one installed, the
// recommended one; "remote:<id>" = a remote service the user chose,
// RemoteID) and its task prompt.
type Feature struct {
	Hotkeys []Hotkey `json:"hotkeys,omitempty"`
	ASR     string   `json:"asr,omitempty"`
	LLM     string   `json:"llm,omitempty"`
	// Prompt is the prompt's Task layer as the user edited it, which
	// replaces the built-in one (compose.DefaultPrompt); "" = the
	// built-in one. Before version 5 it held rules added to the built-in
	// prompt: Migrate moves them to Rules.
	Prompt string `json:"prompt,omitempty"`
	// Prompts are the other layers the user edited, by their key
	// (compose.LayerRole, LayerCleanup…); a missing one is the built-in
	// one, an unknown key means nothing.
	Prompts map[string]string `json:"prompts,omitempty"`
	// Rules are version 4's rules ("Your rules") until the app merges
	// them into Prompt at start (session.MergeRules); "" afterwards.
	Rules string `json:"rules,omitempty"`
}

// Transcribe: speech → text, inserted where the cursor is.
type Transcribe struct {
	Feature
	// Enhance runs the LLM over the transcript; Cleanup and Structure
	// are the composer's capability layers it uses.
	Enhance   bool `json:"enhance"`
	Cleanup   bool `json:"cleanup"`
	Structure bool `json:"structure,omitempty"`
}

// Translate: speech or selected text → a translation.
type Translate struct {
	Feature
	Cleanup bool `json:"cleanup"`
	// Target is the language to translate into: "en", "zh-Hans" or "ja"
	// (compose.TargetLanguages); "" = English, or Chinese when the main
	// language is English (session.TranslateTarget).
	Target string `json:"target,omitempty"`
	// ShowCard shows the result in a card instead of inserting it (speech
	// and selections alike).
	ShowCard bool `json:"showCard,omitempty"`
}

// Rewrite: a spoken instruction rewrites the selection, or writes new
// text when nothing is selected.
type Rewrite struct {
	Feature
	// Cleanup reads past fillers and self-corrections in the spoken
	// instruction (never applied to the selection). Every answer shows in
	// the answer card (Voxt's; the field cardChars of 0.1.0 is dropped).
	Cleanup bool `json:"cleanup"`
}

// AppEnhancement: scene rules by app and URL. The groups are the
// document "appctx:rules"; these are the switches around them.
type AppEnhancement struct {
	Enabled bool `json:"enabled"`
	// Browsers are browsers the user added to the built-in ones, whose
	// tab URL VoxtMini tries to read.
	Browsers []Browser `json:"browsers,omitempty"`
}

// Browser is a browser by bundle id.
type Browser struct {
	BundleID string `json:"bundleID"`
	Name     string `json:"name,omitempty"`
}

// Dictionary: the user's terms. The terms are a table of the store
// (dictionary_terms); these say where they go.
type Dictionary struct {
	Enabled bool `json:"enabled"`
	// ASRHints sends the terms to the speech model as hints; Glossary
	// adds them to the LLM prompt.
	ASRHints bool `json:"asrHints"`
	Glossary bool `json:"glossary"`
}

// Setup: the first-run guide.
type Setup struct {
	Done bool `json:"done,omitempty"`
	// Tried: a session (a try or a real one, any feature) has given a
	// result once, or the history had one: Home stops offering its Try
	// area. It stays when the history is cleared.
	Tried bool `json:"tried,omitempty"`
}

// Updates: what the updater offers (Settings → About → Updates). Its
// other preferences (automatic checks and installs) are the updater
// plugin's, in its own updater.json.
type Updates struct {
	// Beta offers beta versions (the feed's beta channel) too. Nil until the
	// user chooses: then on while the running version is a beta (BetaOn),
	// so that a beta's users get the next one. No migration: older
	// documents have none.
	Beta *bool `json:"beta,omitempty"`
}

// BetaOn reports whether updates include betas for the app of version
// running: the user's choice, else whether version is a pre-release
// (0.1.0-beta.1).
func (u Updates) BetaOn(running string) bool {
	if u.Beta != nil {
		return *u.Beta
	}
	return strings.Contains(running, "-")
}

// The default shortcuts: the ActNow family's assignment to VoxtMini
// (actnowkit shortcuts.DefaultsOf("voxtnew"): VoxtMini's row under its
// old id until actnowkit lists voxtmini; family spec §10.2), so
// that VoxtMini and Auralink (fn) can run together. Right Option tapped
// alone transcribes, with Shift translates, with Control rewrites;
// Control+Option+V pastes the last result.
const (
	DefaultTranscribe = "RightOption"
	DefaultTranslate  = "RightOption+Shift"
	DefaultRewrite    = "Control+RightOption"
	DefaultPasteLast  = "Control+Option+V"
)

// Defaults returns the settings of a fresh install.
func Defaults() Settings {
	return Settings{
		Version:    Version,
		General:    General{MenuBar: true, CloseToTray: true},
		Appearance: Appearance{Theme: "system", Scale: 1},
		Privacy:    Privacy{KeepHistory: true},
		Audio:      Audio{Sounds: true},
		Overlay:    Overlay{Position: "bottom", Opacity: DefaultOpacity, Radius: DefaultRadius, Margin: 96},
		Features: Features{
			Transcribe: Transcribe{Feature: Feature{Hotkeys: []Hotkey{{Keys: DefaultTranscribe, Trigger: TriggerTap}}}, Enhance: true, Cleanup: true},
			Translate:  Translate{Feature: Feature{Hotkeys: []Hotkey{{Keys: DefaultTranslate, Trigger: TriggerTap}}}, Cleanup: true},
			Rewrite:    Rewrite{Feature: Feature{Hotkeys: []Hotkey{{Keys: DefaultRewrite, Trigger: TriggerTap}}}, Cleanup: true},
			PasteLast:  Hotkey{Keys: DefaultPasteLast, Trigger: TriggerTap},
		},
		AppEnhancement: AppEnhancement{Enabled: true},
		Dictionary:     Dictionary{Enabled: true, ASRHints: true, Glossary: true},
	}
}

// Changed is published after an update is saved. Topic "settings.changed".
type Changed struct{ Old, New Settings }

func (Changed) Topic() string { return "settings.changed" }

// Service holds the current settings. Goroutine-safe.
type Service interface {
	// Get returns the current settings: a copy, from memory (no I/O), so
	// views may call it while building.
	Get() Settings
	// Update applies fn to a copy, saves it, swaps it in and publishes
	// Changed; a no-op change publishes nothing. fn must not block.
	Update(ctx context.Context, fn func(*Settings)) error
}

// Network: how model downloads reach the Hub, VoxtMini's own values (used
// while it does not follow the ActNow family's, Family.Follow). Proxy is
// "" (automatic: the environment's, else the Mac's), "direct" or a proxy
// URL; HFEndpoints "" or "auto" (the Hub and hf-mirror.com raced),
// "official", "mirror", or URLs (family spec §9.1).
type Network struct {
	Proxy       string `json:"proxy,omitempty"`
	HFEndpoints string `json:"hfEndpoints,omitempty"`
}

// Family is VoxtMini's part in the ActNow family (internal/actnow).
type Family struct {
	// Follow says, by shared key ("general.language", "network.proxy",
	// "network.hfEndpoints", "models.root"), whether VoxtMini uses the
	// family's value; a key that is missing follows (family spec §9.3).
	Follow map[string]bool `json:"follow,omitempty"`
	// Migrated: the first start with the family's protocol is done (the
	// models on disk claimed, the shared settings merged).
	Migrated bool `json:"migrated,omitempty"`
	// Conflicts are the shared keys the family had another value of at the
	// migration: their row says so once, until the user acts on it.
	Conflicts []string `json:"conflicts,omitempty"`
	// Prompted are the shortcut conflicts whose prompt was shown
	// (actnowkit shortcuts.Conflict.Key): each pair once.
	Prompted []string `json:"prompted,omitempty"`
	// KeysSince is when each declared shortcut got its keys (by the
	// manifest's shortcut id): the later of two conflicting apps prompts.
	KeysSince map[string]KeysSince `json:"keysSince,omitempty"`
}

// KeysSince is a shortcut's keys and when they were set.
type KeysSince struct {
	Keys  string    `json:"keys"`
	Since time.Time `json:"since"`
}

// Follows reports whether key follows the family.
func (f Family) Follows(key string) bool {
	v, ok := f.Follow[key]
	return !ok || v
}
