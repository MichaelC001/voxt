package main

// Settings → Shortcuts, "While recording" (settings_shortcuts.go): whether
// Escape cancels (settings.Features.EscapeOff) and the voice end command
// (settings.EndCommand: a word that stops the recording, internal/session
// endcmd.go): its switch, then its word, one of session.EndWords or typed.

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/session"
	"github.com/hehehai/VoxtMini/internal/settings"
)

// loadRecordingForm sets the section's controls from the settings. A word
// being typed (endCustom) stays so until a preset is chosen.
func (a *app) loadRecordingForm() {
	f := &a.settingsForm
	s := a.prefs
	f.escCancels = !s.Features.EscapeOff
	f.endCommand = s.Features.EndCommand.On
	word := session.EndWord(s, i18n.Locale())
	if !f.endCustom && !slices.Contains(session.EndWords, word) {
		f.endCustom = true
	}
	if !f.endCustom {
		f.endChoice = word
		return
	}
	f.endChoice, f.endWord = i18n.T("Custom"), word
}

// recordingSettings is the section.
func (a *app) recordingSettings() {
	c := ui.Current()
	t := curTheme(c)
	f := &a.settingsForm
	sectionTitle(i18n.T("While recording"))
	a.switchRow("esc-cancels", i18n.T("Escape cancels"), "",
		&f.escCancels, func(s *settings.Settings, on bool) { s.Features.EscapeOff = !on })
	a.switchRow("end-command", i18n.T("Voice end command"),
		i18n.T("Say it, then pause: the recording stops and the word is left out. Stopping by itself needs a speech model with live text (not Whisper)."),
		&f.endCommand, func(s *settings.Settings, on bool) { s.Features.EndCommand.On = on })
	if !f.endCommand {
		return
	}
	settingRow("end-word", i18n.T("End word"), "", func() {
		custom := i18n.T("Custom")
		opts := append(slices.Clone(session.EndWords), custom)
		choiceSig := bindSig(a, &f.endChoice)
		ui.Select(choiceSig, opts).Key("end-word-select").Label(i18n.T("End word")).Style(style.Width(px(t, 140))).OnChange(func() {
			f.endChoice = choiceSig.Peek()
			if f.endChoice == custom {
				f.endCustom = true
				f.endWord = session.EndWord(a.prefs, i18n.Locale())
				a.bump()
				return
			}
			f.endCustom = false
			word := f.endChoice
			a.updateSettings(func(s *settings.Settings) { s.Features.EndCommand.Word = word })
		})
		if !f.endCustom {
			return
		}
		wordSig := bindSig(a, &f.endWord)
		commit := func() {
			f.endWord = wordSig.Peek()
			word := strings.TrimSpace(f.endWord)
			a.updateSettings(func(s *settings.Settings) { s.Features.EndCommand.Word = word })
		}
		ui.TextInput(wordSig).Placeholder("over").OnSubmit(commit).OnChange(func() {
			f.endWord = wordSig.Peek()
		}).Key("end-word-input").Label(i18n.T("Your end word")).Style(style.Width(px(t, 140))).OnFocusLeave(commit)
	})
}
