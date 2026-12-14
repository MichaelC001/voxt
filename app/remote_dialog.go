package main

// The Remote models page's dialog (remote_page.go; Auralink's service
// dialog): a service's key, endpoint and model, its advanced parameters
// (Voxt's: the speech services' language and dictionary hints, the
// language models' temperature, top-p, output budget and extra body),
// with a connection test before saving.

import (
	"net/url"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/icons"
	"github.com/hehehai/VoxtMini/internal/lang"
	"github.com/hehehai/VoxtMini/internal/privnet"
	"github.com/hehehai/VoxtMini/internal/providers"
	"github.com/hehehai/VoxtMini/internal/uitext"
)

func (a *app) providerDialogView() {
	c := ui.Current()
	d := &a.rmDlg
	if d.preset == nil {
		return
	}
	t := curTheme(c)
	pr := *d.preset
	acc := providers.Account(pr.Kind, pr.ID)
	name := uitext.PresetName(pr)
	sub := i18n.T("Speech recognition · %s", uitext.ModeLabel(pr))
	if pr.Kind == providers.LLM {
		sub = i18n.T("Language model · %s", uitext.ModeLabel(pr))
	}
	openSig := draftDialogOpen(func() {
		if !d.saving { // an in-flight save handles its own cleanup
			a.dialogClosed(d.fam)
		}
		a.syncSignals() // finish the last edit before clearing the draft
		*d = providerDialog{}
		a.bump()
	})
	endpointSig := bindSig(a, &d.endpoint)
	modelSig := bindSig(a, &d.model)
	a.dialogFrame("rm-dialog", openSig, name, sub, 560, func() {
		ui.Row().Style(style.Gap(px(t, sp2)), style.Align(style.Center), style.Wrap(true)).Children(func() {
			what := i18n.T("When a feature uses it, your recordings are sent to %s to be recognised.", name)
			switch {
			case pr.Kind == providers.LLM && pr.Custom:
				what = i18n.T("When a feature uses it, recognised and selected text is sent to the server at the endpoint below.")
			case pr.Kind == providers.LLM:
				what = i18n.T("When a feature uses it, recognised and selected text is sent to %s.", name)
			}
			caption(what).Style(style.Grow(1), style.Basis(px(t, 240)))
			if pr.KeyURL != "" {
				ui.Link(i18n.T("Get a key"), pr.KeyURL).Key("rm-keyurl").Style(style.FontSize(px(t, fsCaption)))
			}
		})
		a.switchRow("rm-enabled", i18n.T("Use this service"), i18n.T("Off keeps its setup and key."), &d.enabled, nil)
		if pr.Custom {
			fieldInfo(i18n.T("Name"), "", func() {
				a.formInput(&d.name).Placeholder(name).Key("rm-name").Label(i18n.T("Name"))
			})
		}
		if pr.AppID {
			fieldInfo(i18n.T("App ID"), i18n.T("From the app in the Volcengine speech console, with its Access Token below. A key of the newer console needs no App ID."), func() {
				a.formInput(&d.appID).Placeholder(i18n.T("Optional")).Key("rm-appid").Label(i18n.T("App ID"))
			})
		}
		if e := a.rmKeyErr[acc]; e != "" && d.key == "" {
			notice("rm-key-err", noticeWarn, i18n.T("Could not read the key from the Keychain. Check that VoxtMini may use the login Keychain, then open this again."), e, nil, nil)
		}
		mask, _ := a.keyMask(acc)
		if a.offerShown(mask) {
			a.sharedKeyOffer(name)
		} else {
			a.keyField(name, mask, pr.KeyOptional)
			keySig := bindSig(a, &d.key)
			ui.Dynamic(func() {
				_ = keySig.Get()
				a.sharedKeyNotes(mask)
			})
		}
		fieldInfo(i18n.T("Endpoint"), i18n.T("Leave empty for the service's own. https:// (wss:// for streaming); http:// only to this Mac or a private network (LAN, Tailscale)."), func() {
			ph := pr.Endpoint
			if ph == "" {
				ph = "https://…/v1"
			}
			a.formInput(&d.endpoint).Placeholder(ph).Key("rm-endpoint").Label(i18n.T("Endpoint"))
			ui.Show(func() bool { return plainOverNetwork(endpointSig.Get()) }, func() {
				note := i18n.T("Not encrypted: your key and text cross the network in plain text.")
				statusMark(icons.DangerTriangle, tok(t).Warning, note).Tooltip(note)
			})
		})
		fieldInfo(i18n.T("Model"), "", func() {
			opts := append(slices.Clone(pr.Models), otherModel())
			if !slices.Contains(opts, d.model) {
				opts = append([]string{d.model}, opts...)
			}
			ui.Select(modelSig, opts).Key("rm-model").Label(i18n.T("Model")).Style(style.Width(px(t, 320))).OnChange(func() {
				d.model = modelSig.Get()
			})
			ui.Show(func() bool { return modelSig.Get() == otherModel() }, func() {
				a.formInput(&d.customModel).Placeholder(i18n.T("Model id")).Key("rm-model-custom").Label(i18n.T("Model id"))
			})
		})
		collapsible(i18n.T("Advanced"), bindSig(a, &d.advanced), nil, func() {
			if pr.Kind == providers.ASR {
				a.speechAdvanced(pr)
			} else {
				a.chatAdvanced(pr)
			}
		}).Key("rm-advanced")
		if d.err != "" {
			notice("rm-dlg-err", noticeError, d.err, d.errMore, nil, func() {
				d.err, d.errMore = "", ""
				a.bump()
			})
		}
	}, func() {
		ui.Button(i18n.T("Test connection")).Key("rm-dlg-test").Disabled(d.test.running() || d.saving).Style(style.NoShrink(true)).OnClick(a.testDialog)
		// The test's state, beside its button; a long reason is cut, its
		// ⓘ tells the whole of it.
		ui.Row().Key("rm-dlg-status").Style(style.Gap(px(t, sp1)), style.Align(style.Center), style.Grow(1), style.Shrink(1), style.Basis(0), style.MinWidth(0)).Children(func() {
			testStatus(d.test, true)
		})
		ghostButton(i18n.T("Cancel")).Key("rm-dlg-cancel").Style(style.NoShrink(true)).OnClick(func() { openSig.Set(false) })
		primaryButton(i18n.T("Save")).Key("rm-dlg-save").Disabled(d.saving).Style(style.NoShrink(true)).OnClick(a.saveProviderDialog)
	})
}

// speechAdvanced are a speech service's advanced parameters.
func (a *app) speechAdvanced(pr providers.Preset) {
	c := ui.Current()
	t := curTheme(c)
	d := &a.rmDlg
	codes := []string{"", providers.LanguageAuto}
	labels := []string{i18n.T("Main language (as local models)"), i18n.T("Detect automatically")}
	for _, code := range append([]string{a.prefs.General.MainLanguage}, a.prefs.General.OtherLanguages...) {
		if l, ok := lang.Lookup(code); ok && !slices.Contains(codes, l.Code) {
			codes, labels = append(codes, l.Code), append(labels, l.NameIn(i18n.Locale()))
		}
	}
	if !slices.Contains(codes, d.language) { // a language no longer spoken: the main one
		d.language = ""
	}
	selSig := ui.NewSignal(labels[slices.Index(codes, d.language)])
	fieldInfo(i18n.T("Language"), "", func() {
		ui.Select(selSig, labels).Key("rm-lang").Label(i18n.T("Language")).Style(style.Width(px(t, 320))).OnChange(func() {
			if idx := slices.Index(labels, selSig.Get()); idx >= 0 {
				d.language = codes[idx]
			}
		})
	})
	a.switchRow("rm-hints", i18n.T("Send the dictionary"), i18n.T("Your dictionary's terms go to the service with each recording."), &d.hints, nil)
	if pr.Prompt {
		fieldInfo(i18n.T("Recognition prompt"), i18n.T("Topics and names that help recognition. Your dictionary's terms are added."), func() {
			sig := bindSig(a, &d.prompt)
			ui.TextArea(sig).Placeholder(i18n.T("Optional")).OnChange(func() {
				d.prompt = sig.Get()
			}).Key("rm-prompt").Label(i18n.T("Recognition prompt")).Style(style.MinHeight(px(t, 64)))
		})
	}
}

// chatAdvanced are a language model's advanced parameters.
func (a *app) chatAdvanced(pr providers.Preset) {
	c := ui.Current()
	t := curTheme(c)
	d := &a.rmDlg
	a.chatAPI(pr) // remote_dialog_api.go
	def := i18n.T("Default")
	ui.Row().Style(style.Gap(px(t, sp3)), style.Wrap(true)).Children(func() {
		for _, f := range []struct {
			key, label, info string
			v                *string
		}{
			{"rm-temp", i18n.T("Temperature"), i18n.T("0–2. Default: VoxtMini's, low for clean-up and translation."), &d.temp},
			{"rm-topp", i18n.T("Top-p"), i18n.T("0–1. Default: the service's."), &d.topP},
			{"rm-maxtok", i18n.T("Max output tokens"), i18n.T("Default: the service's."), &d.maxTok},
		} {
			ui.Column().Style(style.Grow(1), style.Basis(px(t, 140))).Children(func() {
				fieldInfo(f.label, f.info, func() {
					a.formInput(f.v).Placeholder(def).Key(f.key).Label(f.label)
				})
			})
		}
	})
	fieldInfo(i18n.T("Extra body (JSON)"), i18n.T("Merged into every request, over the service's defaults: for example {\"thinking\": {\"type\": \"enabled\"}} turns thinking on where VoxtMini turns it off."), func() {
		sig := bindSig(a, &d.body)
		ui.TextArea(sig).Placeholder("{}").OnChange(func() {
			d.body = sig.Get()
		}).Key("rm-body").Label(i18n.T("Extra body (JSON)")).Style(style.MinHeight(px(t, 56)))
	})
}

// testStatus is a connection test's state: a spinner while it runs, a
// green tick and its time once it works, a red mark and a short reason
// when it failed, with the long one and what the service said in a
// tooltip (and an ⓘ, when long is set: the dialog's).
func testStatus(tr *providerTest, long bool) {
	if tr == nil {
		return
	}
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	switch {
	case tr.running():
		ui.Spinner().Style(style.Width(px(t, 14)), style.Height(px(t, 14)), style.NoShrink(true))
		if long {
			caption(i18n.T("Testing…")).Style(style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0))
		}
	case tr.res.Err == nil:
		text := i18n.T("%d ms", tr.res.Latency.Milliseconds())
		if long {
			text = i18n.T("Connection OK · %d ms", tr.res.Latency.Milliseconds())
		}
		statusMark(icons.CheckCircle, k.Success, text).Style(style.Shrink(1)).Tooltip(text)
	default:
		short := uitext.ProviderErrorShort(tr.res.Err)
		msg, _ := uitext.ProviderErrorText(tr.res.Err)
		tip := msg + "\n\n" + uitext.ProviderErrorDetail(tr.res.Err)
		if !long {
			statusMark(icons.CloseCircle, k.Danger, i18n.T("Failed")).Style(style.NoShrink(true)).Tooltip(short + "\n" + tip)
			return
		}
		statusMark(icons.CloseCircle, k.Danger, short).Style(style.Shrink(1)).Tooltip(tip)
		infoTip(tip).Style(style.NoShrink(true))
	}
}

// keyField is the dialog's key: a password field over the saved key's
// mask, and Remove.
func (a *app) keyField(name, mask string, optional bool) {
	c := ui.Current()
	t := curTheme(c)
	d := &a.rmDlg
	info := i18n.T("Saved only in this Mac's Keychain.")
	if optional {
		info = i18n.T("Optional. Saved only in this Mac's Keychain.")
	}
	fieldInfo(uitext.KeyLabel(d.preset.Kind, d.preset.ID), info, func() {
		ui.Row().Style(style.Gap(px(t, sp2)), style.Align(style.Center)).Children(func() {
			ph := i18n.T("Paste the key")
			if mask != "" && !d.removeKey {
				ph = i18n.T("Saved: %s · paste a new one to replace it", mask)
			}
			a.formInput(&d.key).Password(true).Placeholder(ph).Key("rm-key").Label(i18n.T("Key for %s", name)).Style(style.Grow(1), style.MinWidth(0))
			if mask != "" && !d.removeKey {
				ghostButton(i18n.T("Remove")).Key("rm-key-rm").Label(i18n.T("Remove the saved key")).OnClick(func() {
					d.removeKey, d.key = true, ""
					a.bump()
				})
			}
		})
		if d.removeKey {
			caption(i18n.T("The saved key is removed when you save."))
		}
	})
}

// plainOverNetwork says whether endpoint is plain (http, ws) to another
// machine (a private network's: privnet), where the key and the text
// cross the network unencrypted.
func plainOverNetwork(endpoint string) bool {
	u, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil || u.Host == "" {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "ws":
		return !privnet.IsLoopback(u.Hostname())
	}
	return false
}
