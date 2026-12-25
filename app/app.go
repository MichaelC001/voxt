package main

import (
	"context"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// app is VoxtMini's UI state: the view state of every page, and handles
// to the domain (the library, the helper). Every field is read and
// written on the main thread: work on other goroutines reaches it through
// post or dispatch.
//
// Each area keeps its fields in a struct of its own, embedded here, in the
// file of its area (docs/architecture.md):
//
//	shellState        shell.go        window chrome, navigation, notifications, logs
//	settingsState     shell_settings.go  the settings dialog's sections
//	helperLink        helperlink.go   the Swift helper's supervisor and status
//	trayState         tray.go         the menu bar icon
//	sysNoteState      models_notify.go  macOS notifications (downloads that ended)
//	permissionsState  permissions.go  Settings → Permissions
//	familyState       family.go       the ActNow family (internal/actnow): the other apps, shared settings
//	modelsState       models_page.go  the Local models page, the local models (internal/local)
//	remoteState       remote_page.go  the Remote models page, the remote services' keys (internal/remote)
//	memoryState       models_memory.go  the loaded models' memory (the Local models page)
//	omniState         models_omni.go  the speech models' runtime (internal/omni)
//	llmState          llm_link.go     the language models' runtime (internal/llmrt)
//	sessionState      session_link.go  sessions, shortcuts, the answer card
//	overlayState      overlay.go      the recording overlay
//	transcribeState   feature_page.go  the feature pages (Transcribe, Translate, Rewrite)
//	historyState      history_page.go the History page
//	appEnhanceState   appenhance.go   App enhancement: the groups, address reads, the page
//	dictionaryState   dictionary_page.go  the Dictionary page
//	homeState         home_page.go    Home: readiness, today, recent results
//	onboardingState   onboarding.go   the setup guide
//	scPromptState     settings_shortcuts_family.go  a shortcut another ActNow app uses too: the prompt
//	audioState        settings_audio.go   Settings → Audio, the recording's sounds
//	soundsState       settings_sounds.go  the sounds' presets and previews
//	muteState         mute_link.go    the system's output, muted while recording
//	updateState       updates.go      the updater, an update installed while running
//	crashState        crash_report.go the last run's crash, its report
//
// Add fields to your area's struct, not here.
type app struct {
	win    *mygo.Window // nil in tests
	toasts []string     // shown by the next build of the view
	lib    *library
	// rev bumps whenever main-window UI state changes so reactive
	// views update; ovRev does the same for the floating overlay.
	rev      *ui.Signal[uint64]
	ovRev    *ui.Signal[uint64]
	toastRev *ui.Signal[uint64]
	// liveRev bumps as a session's live parts change (its levels, its
	// live text, its draft, the time it shows), minuteRev every minute
	// (the times history shows are relative): the window is not made anew
	// for them, only what shows them (live.go).
	liveRev   *ui.Signal[uint64]
	minuteRev *ui.Signal[uint64]
	// liveOnlyPost: the function post runs changed only live parts.
	liveOnlyPost bool
	inView       bool        // true while a.view()'s Dynamic is building
	uiCtx        *ui.Context // main window's UI context (for thread-safe Post in tests)
	ovCtx        *ui.Context // overlay window's UI context (for thread-safe Post in tests)
	// sigs caches persistent signals bound to struct fields by pointer.
	sigs     map[any]any
	syncSigs []func()
	// postQueue replaces the window's queue in tests that run real
	// goroutines (the helper's supervisor): they pump it on the test's
	// goroutine. nil: post runs fn at once (other tests).
	postQueue func(func())
	events    // events.go: the observers of sessions and the history

	shellState
	settingsState
	helperLink
	trayState
	sysNoteState
	permissionsState
	familyState
	modelsState
	remoteState
	memoryState
	omniState
	llmState
	sessionState
	shortMemoryState
	overlayState
	transcribeState
	historyState
	appEnhanceState
	appIconsState
	dictionaryState
	homeState
	onboardingState
	scPromptState
	audioState
	soundsState
	muteState
	updateState
	crashState
	announceState
	integrationsState
}

// newApp keeps logs in memory for tests, smoke runs and screenshots.
func newApp(lib *library, h *helperHost) *app {
	return newAppWithLogs(lib, h, "")
}

func newAppWithLogs(lib *library, h *helperHost, logDir string) *app {
	a := &app{
		lib:        lib,
		rev:        ui.NewSignal[uint64](0),
		ovRev:      ui.NewSignal[uint64](0),
		liveRev:    ui.NewSignal[uint64](0),
		minuteRev:  ui.NewSignal[uint64](0),
		toastRev:   ui.NewSignal[uint64](0),
		sigs:       map[any]any{},
		shellState: newShellState(),
	}
	a.connectEvents() // events.go: who hears of sessions and the history
	a.helperLink.host = h
	a.openShell(lib, logDir)
	a.openPermissions()
	a.openFamily()          // family.go: before the models, whose library is the family's
	a.openModels()          // models_page.go
	a.openAppEnhancement()  // appenhance.go
	a.openAudio()           // settings_audio.go
	a.openHistorySettings() // history_settings_ops.go: the recordings folder, the clean-up
	return a
}

// bump notifies reactive main-window views that app state changed,
// after syncing any pointer-backed signals whose underlying field changed.
func (a *app) bump() {
	if a == nil {
		return
	}
	a.syncSignals()
	// A hidden window still runs reactive updates, even without frames
	// to reclaim their styles. windowBack rebuilds from the latest state.
	if a.inView || a.winAway {
		return
	}
	if a.rev != nil {
		a.rev.Set(a.rev.Peek() + 1)
	}
}

// bumpOverlay notifies the floating overlay view that its state changed.
func (a *app) bumpOverlay() {
	if a != nil && a.ovRev != nil {
		a.ovRev.Set(a.ovRev.Peek() + 1)
	}
}

// syncSignals pushes any direct struct-field mutations into their bound signals.
func (a *app) syncSignals() {
	for _, fn := range a.syncSigs {
		fn()
	}
}

// bindSig returns a persistent signal bound to ptr. Direct writes to *ptr
// are synced into the signal on bump(); UI writes to the signal are synced
// back to *ptr without being overwritten.
func bindSig[T comparable](a *app, ptr *T) *ui.Signal[T] {
	if a.sigs == nil {
		a.sigs = map[any]any{}
	}
	if existing, ok := a.sigs[ptr]; ok {
		return existing.(*ui.Signal[T])
	}
	last := *ptr
	sig := ui.NewSignal(last)
	a.sigs[ptr] = sig
	a.syncSigs = append(a.syncSigs, func() {
		v, sv := *ptr, sig.Peek()
		if v == sv {
			last = v
			return
		}
		if v != last {
			last = v
			sig.Set(v)
			return
		}
		last = sv
		*ptr = sv
	})
	return sig
}

// dispatch runs fn on the main thread without bumping either view.
// Use post unless fn handles its own redraws.
func (a *app) dispatch(fn func()) {
	switch {
	case a.win != nil:
		a.win.Update(fn)
	case a.postQueue != nil:
		a.postQueue(fn)
	default:
		fn()
	}
}

// post runs fn on the main thread and redraws; directly in tests.
// fn may set liveOnlyPost: it changed only live parts, so liveRev
// redraws them, not the window (live.go).
func (a *app) post(fn func()) {
	redraw := func() {
		if a.liveOnlyPost {
			a.liveOnlyPost = false
			a.bumpLive()
			return
		}
		a.bump()
	}
	if a.win != nil || a.postQueue != nil {
		a.dispatch(func() {
			fn()
			redraw()
		})
		return
	}
	fn()
	if a.uiCtx != nil {
		a.uiCtx.Post(redraw)
	}
	if a.ovCtx != nil {
		a.ovCtx.Post(a.bumpOverlay)
	}
}

// async runs fn on a goroutine; in tests (no window) at once, so that
// views see its results without waiting.
func (a *app) async(fn func()) {
	if a.win == nil {
		fn()
		return
	}
	go fn()
}

// toast shows msg (already translated) as a toast.
func (a *app) toast(msg string) {
	a.toasts = append(a.toasts, msg)
	bumpToast := func() {
		if a.toastRev != nil {
			a.toastRev.Set(a.toastRev.Peek() + 1)
		}
	}
	if a.win == nil && a.uiCtx != nil {
		a.uiCtx.Post(bumpToast)
		return
	}
	bumpToast()
}

// quit releases what the app holds; it runs in App.OnQuit, before the
// library closes.
func (a *app) quit() {
	if fn := a.takePrompts(); fn != nil { // feature_prompts.go: typed just now; saved here, before the store closes
		a.settings.Update(context.Background(), fn)
	}
	a.memWatch.Store(nil)
	a.closeIntegrations() // integrations_link.go
	a.closeSessions()     // session_link.go
	a.closeOverlay()      // overlay.go
	a.closeTray()
	a.closeMute() // mute_link.go: the output back before the helper goes
	a.stopHelper()
	a.stopLLM() // llm_link.go
	if a.models != nil {
		a.models.Close() // a download stops; what came is kept
	}
	a.closeOmni()         // models_omni.go: the speech models' servers
	a.closeFamily()       // family.go: the runtime file goes
	a.stopAnnouncements() // announcements.go: before the store closes
	a.closeFeedback()     // feedback.go: the outbox stays
	a.closeShell()
}
