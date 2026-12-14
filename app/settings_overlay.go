package main

// Settings → Overlay style (/settings/overlay): where the recording
// overlay shows (the bottom or the top of the display), whether it shows
// the recording's time and the live text, then how far from the edge it
// is, how opaque its face is, how round its corners are
// (settings.Overlay), under a preview of the overlay in the state chosen
// (settings_overlay_preview.go). The switches come before the sliders: in
// the dialog's default size they show without scrolling.
// A change moves the overlay at once when it shows; it is saved once the
// sliders rest.

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/settings"
)

// overlayForm is the section's controls.
type overlayForm struct {
	position                int // 0 bottom, 1 top
	opacity, radius, margin float64
	showTime, liveText      bool
	// saveAt is when the last change waits to be saved (zero: saved).
	saveAt time.Time
	// preview is the state the preview shows (ovPreviewRecording…);
	// previewW its width as last laid out (0: not yet).
	preview  int
	previewW float32
}

// Bounds of the sliders (settings.normalize keeps wider ones).
const (
	ovMaxRadius = 26 // the pill's half height: rounder changes nothing
	ovMaxMargin = 240
	ovSaveDelay = 400 * time.Millisecond
)

// overlayPositions are the values of Overlay.Position, by segment.
var overlayPositions = []string{"bottom", "top"}

// loadOverlayForm sets the controls from the settings, unless a change
// waits to be saved (the sliders move).
func (a *app) loadOverlayForm() {
	f := &a.settingsForm.ovStyle
	if !f.saveAt.IsZero() {
		return
	}
	o := a.prefs.Overlay
	f.position = 0
	if o.Position == "top" {
		f.position = 1
	}
	f.opacity, f.radius, f.margin, f.showTime = o.Opacity, o.Radius, o.Margin, o.ShowTime
	f.liveText = !o.HideLiveText
}

// overlayEdited applies the controls: at once to the overlay and the
// preview, to the settings after ovSaveDelay without another change.
func (a *app) overlayEdited() {
	f := &a.settingsForm.ovStyle
	o := settings.Overlay{
		Position: overlayPositions[min(max(f.position, 0), 1)],
		Opacity:  math.Round(f.opacity*100) / 100,
		Radius:   math.Round(f.radius),
		Margin:   math.Round(f.margin),
		ShowTime: f.showTime,
		// HideLiveText: the overlay's look aside, the section's too.
		HideLiveText: !f.liveText,
	}
	a.prefs.Overlay = o
	a.overlayRestyle() // overlay.go
	if a.win == nil {
		a.updateSettings(func(s *settings.Settings) { s.Overlay = o })
		return
	}
	at := time.Now()
	f.saveAt = at
	time.AfterFunc(ovSaveDelay, func() {
		a.post(func() {
			if f.saveAt != at {
				return // a later change saves
			}
			f.saveAt = time.Time{}
			o := a.prefs.Overlay
			a.updateSettings(func(s *settings.Settings) { s.Overlay = o })
		})
	})
}

// overlaySettings is the Overlay style section of the settings dialog.
func (a *app) overlaySettings() {
	c := ui.Current()
	t := curTheme(c)
	f := &a.settingsForm.ovStyle
	a.overlayPreview() // settings_overlay_preview.go
	edited := func() {
		a.overlayEdited()
		a.bump()
	}
	a.segmentRow("ov-position", i18n.T("Position"), i18n.T("On the display under the pointer."),
		&f.position, i18n.T("Bottom centre"), i18n.T("Top centre")).OnChange(edited)
	a.switchRow("ov-time", i18n.T("Show the recording time"), "", &f.showTime, nil).OnChange(edited)
	a.switchRow("ov-live", i18n.T("Show live text"), "", &f.liveText, nil).OnChange(edited)

	slider := func(key, label string, value *float64, lo, hi, step float64, text string) {
		settingRow(key, label, "", func() {
			ui.Row().Style(style.Gap(px(t, sp3)), style.Align(style.Center)).Children(func() {
				sig := bindSig(a, value)
				ui.Slider(sig, lo, hi).Step(step).Key(key+"-slider").Label(label).Style(style.Width(px(t, 160)), style.Shrink(1), style.MinWidth(px(t, 100))).OnChange(func() {
					*value = sig.Peek()
					edited()
				})
				ui.Text(text).Style(style.FontSize(px(t, fsCaption)), style.TextColor(tok(t).Text2), style.Font("monospace"), style.Width(px(t, 40)), style.NoShrink(true), style.SingleLine(true))
			})
		})
	}
	slider("ov-margin", i18n.T("Distance from the edge"), &f.margin, 0, ovMaxMargin, 4, fmt.Sprintf("%.0f", f.margin))
	slider("ov-opacity", i18n.T("Opacity"), &f.opacity, 0.5, 1, 0.05, fmt.Sprintf("%.0f%%", f.opacity*100))
	slider("ov-radius", i18n.T("Corner radius"), &f.radius, 0, ovMaxRadius, 1, fmt.Sprintf("%.0f", f.radius))
}
