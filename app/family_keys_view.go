package main

// The service dialog's parts about the ActNow family's keys
// (family_keys.go; spec §8.3): the family's key offered in place of the
// key field, and the checkbox that shares a key.

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/actnow"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/icons"
	"github.com/hehehai/VoxtMini/internal/uitext"
)

// sharedKeyOffer is "Use the DeepSeek key from AudioSmith (sk-…a1b2)"
// with Use this key and Enter another key, in place of the key field: the
// key is read only when the user clicks.
func (a *app) sharedKeyOffer(name string) {
	c := ui.Current()
	t := curTheme(c)
	d := &a.rmDlg
	e := d.fam.offer
	text := i18n.T("Use the %s key from %s (%s)", name, actnow.AppName(e.AddedBy), e.Hint)
	fieldInfo(uitext.KeyLabel(d.preset.Kind, d.preset.ID), "", func() {
		banner(icons.KeyMinimalisticSquare, tok(t).Text2, text, func() {
			ui.Button(i18n.T("Use this key")).Key("rm-shared-use").Style(s.NoShrink(true)).OnClick(func() {
				a.useSharedKey()
			})
			ghostButton(i18n.T("Enter another key")).Key("rm-shared-other").Style(s.NoShrink(true)).OnClick(func() {
				d.fam.other = true
				a.bump()
			})
		}).Style(s.NoShrink(true))
	})
}

// sharedKeyNotes go under the key field: the key chosen from the family,
// and the checkbox that shares the key with the other ActNow apps.
func (a *app) sharedKeyNotes(mask string) {
	c := ui.Current()
	t := c.Theme()
	d := &a.rmDlg
	f := &d.fam
	if f.chosen && strings.TrimSpace(d.key) == "" && f.offer != nil {
		caption(i18n.T("Uses the key from %s (%s).", actnow.AppName(f.offer.AddedBy), f.offer.Hint))
	}
	if !a.shareShown(mask) {
		return
	}
	ui.Row().Key("rm-share").Style(s.Gap(px(t, 6)), s.Align(s.Center)).Children(func() {
		shareSig := bindSig(a, &f.share)
		ui.Checkbox(shareSig, i18n.T("Let other ActNow apps on this Mac use this key")).Key("rm-share-box").Style(s.Shrink(1)).OnChange(func() {
			f.share = shareSig.Get()
			a.bump()
		})
		infoTip(i18n.T("Changing it here changes it in every ActNow app that uses it.")).Style(s.NoShrink(true))
	})
	if f.share && f.ref != "" && strings.TrimSpace(d.key) != "" && len(f.others) > 0 {
		caption(i18n.T("Also updates it in %s.", strings.Join(f.others, ", ")))
	}
}

// sharedKeyError is the dialog's error when the family's key cannot be
// read.
func sharedKeyError() string {
	return i18n.T("Could not read the shared key: enter the key instead.")
}
