package main

// Settings → Permissions (/settings/permissions): what macOS lets
// VoxtMini do, why each permission matters, and how to grant it. The
// helper, which records and posts keys, reads and asks for them
// (permissions.*): macOS checks its permissions against the app, so they
// are VoxtMini's. Before the helper is ready the Microphone and
// Accessibility are read here (internal/permission). The section reads
// them again when it opens, when VoxtMini comes to the front and with
// Check again. Browser addresses are read through Accessibility only, so
// there is no Automation permission to ask for. Speech Recognition shows
// only while a feature uses Apple Speech (appleSpeechInUse), as a row
// like the others.

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/apple"
	"github.com/hehehai/VoxtMini/internal/helper/proto"
	"github.com/hehehai/VoxtMini/internal/hotkey"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/icons"
	"github.com/hehehai/VoxtMini/internal/local"
	"github.com/hehehai/VoxtMini/internal/permission"
	"github.com/hehehai/VoxtMini/internal/session"
	"github.com/hehehai/VoxtMini/internal/uitext"
)

// System Settings panes.
const (
	privacyMicrophone    = "x-apple.systempreferences:com.apple.preference.security?Privacy_Microphone"
	privacyAccessibility = "x-apple.systempreferences:com.apple.preference.security?Privacy_Accessibility"
	privacySpeech        = "x-apple.systempreferences:com.apple.preference.security?Privacy_SpeechRecognition"
)

// permissionsState is what the section last read.
type permissionsState struct {
	permSys permission.System
	perms   struct {
		mic     permission.State
		access  bool
		checked bool
		// asking: a permissions.status is on its way (one at a time).
		asking bool
		// speech is Speech Recognition (Apple Speech's), as the helper
		// reports it; Unknown from a helper without it.
		speech permission.State
	}
}

// micState is a permission.State from the helper's microphone state.
func micState(s string) permission.State {
	switch s {
	case proto.PermGranted:
		return permission.Granted
	case proto.PermDenied:
		return permission.Denied
	case proto.PermRestricted:
		return permission.Restricted
	case proto.PermNotDetermined:
		return permission.NotDetermined
	}
	return permission.Unknown
}

// helperPerms takes the helper's answer to permissions.*.
func (a *app) helperPerms(r proto.PermissionsResult, err error) {
	if err != nil {
		if !a.perms.checked {
			a.localPerms() // nothing to keep: the app's own read
		}
		return // else the last answer stays
	}
	a.perms.mic, a.perms.access, a.perms.checked = micState(r.Microphone), r.Accessibility, true
	a.perms.speech = micState(r.SpeechRecognition)
}

// micHeard notes that the microphone is allowed once a session got
// audio from it: macOS's prompt, if it asked, was answered yes (the next
// session does not say it asks).
func (a *app) micHeard(was, s session.Snapshot) {
	if was.HeardAt.IsZero() && !s.HeardAt.IsZero() && a.perms.mic == permission.NotDetermined {
		a.perms.mic = permission.Granted
	}
}

// localPerms reads the Microphone and Accessibility from the app's own
// process (cheap system calls).
func (a *app) localPerms() {
	a.perms.mic, a.perms.access, a.perms.checked = a.permSys.Microphone(), a.permSys.AccessibilityTrusted(), true
}

func (a *app) openPermissions() {
	if a.permSys == nil {
		a.permSys = permission.Native()
	}
}

// recheckPermissions reads the Microphone and Accessibility again: as
// the helper sees them when it can say (what showed stays until it
// answers), else here at once.
func (a *app) recheckPermissions() {
	if !a.hstatus.Has(proto.MethodPermissionsStatus) {
		a.localPerms()
		return
	}
	if a.perms.asking {
		return
	}
	a.perms.asking = true
	helperCall(a, proto.MethodPermissionsStatus, nil, 5*time.Second, func(r proto.PermissionsResult, err error) {
		a.perms.asking = false
		a.helperPerms(r, err)
	})
}

// askPermission shows macOS's prompt for the Microphone or Accessibility
// (proto.Permission*), through the helper, else from here.
func (a *app) askPermission(which string) {
	if a.hstatus.Has(proto.MethodPermissionsRequest) {
		helperCall(a, proto.MethodPermissionsRequest, proto.PermissionsRequestParams{Permission: which}, 5*time.Minute, a.helperPerms)
		return
	}
	sys := a.permSys
	if which == proto.PermissionSpeechRecognition {
		return // only the helper can ask
	}
	if which == proto.PermissionAccessibility {
		sys.PromptAccessibility()
		a.localPerms()
		return
	}
	a.async(func() { sys.RequestMicrophone(func(bool) { a.post(a.localPerms) }) })
}

// appleSpeechInUse says whether a feature's speech model is Apple Speech:
// chosen, or Automatic with no other model downloaded. Only then does
// VoxtMini need Speech Recognition, so only then does the section show it.
func (a *app) appleSpeechInUse() bool {
	for _, f := range []string{hotkey.Transcribe, hotkey.Translate, hotkey.Rewrite} {
		if m, ok := a.featureModel(local.ASR, f); ok && m.ID == apple.SpeechID {
			return true
		}
	}
	return false
}

// permissionsSettings is the Permissions section of the settings dialog.
func (a *app) permissionsSettings() {
	c := ui.Current()
	t := curTheme(c)
	if !a.perms.checked {
		a.recheckPermissions()
	}
	access := permission.Denied
	if a.perms.access {
		access = permission.Granted
	}
	a.permissionRow("perm-mic", i18n.T("Microphone"), "", a.perms.mic, proto.PermissionMicrophone, privacyMicrophone)
	a.permissionRow("perm-access", i18n.T("Accessibility"),
		i18n.T("Needed to type at your cursor, read the selection and use single-key shortcuts. Without it, results are only copied."),
		access, proto.PermissionAccessibility, privacyAccessibility)
	if a.perms.speech != permission.Unknown && a.appleSpeechInUse() {
		a.permissionRow("perm-speech", i18n.T("Speech Recognition"), i18n.T("Only Apple Speech needs it."),
			a.perms.speech, proto.PermissionSpeechRecognition, privacySpeech)
	}
	ui.Row().Style(style.Gap(px(t, sp2)), style.Align(style.Center), style.Margin(px(t, sp2), 0, 0, 0)).Children(func() {
		secondaryIconButton(icons.Refresh, i18n.T("Check again")).Label(i18n.T("Check again")).OnClick(a.recheckPermissions)
		infoTip(i18n.T("macOS may ask to reopen VoxtMini after a change. If Accessibility stops working after an update, turn it off and on again."))
	})
}

// Only Accessibility can be asked for again after a refusal.
func (a *app) permissionRow(key, title, tip string, state permission.State, which, pane string) {
	settingRow(key, title, tip, func() {
		text, allowed := uitext.PermissionText(state)
		if allowed {
			statusMark(icons.CheckCircle, style.Palette.Success, text)
			return
		}
		statusMark(icons.DangerTriangle, style.Palette.Warning, text)
		if state == permission.NotDetermined || which == proto.PermissionAccessibility {
			ask := ghostButton(i18n.T("Ask")).OnClick(func() { a.askPermission(which) })
			if which == proto.PermissionAccessibility {
				ask.Tooltip(i18n.T("Adds VoxtMini to the list in System Settings"))
			}
		}
		label := i18n.T("Open System Settings")
		ghostIconButton(icons.SquareArrowRightUp, label).Label(label).OnClick(func() { a.openLink(pane) })
	})
}
