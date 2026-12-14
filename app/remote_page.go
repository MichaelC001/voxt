package main

// The remote services on the Models page (models_view.go;
// docs/remote-models.md; Auralink's Model services page): the speech
// (ASR) and language (LLM) services the user may send audio and text to,
// instead of a local model. A card per service (its state, model, saved
// key and a connection test), below the local models of the same kind;
// a card opens the service's dialog (remote_dialog.go), its context menu
// hides it (models_hide.go). A feature uses a remote service only when
// the user picks it on the feature's page (feature_models.go): automatic
// is always a local model. /remote, the Remote models page's path until
// 2026-11-12, opens the Models page on its Remote filter.
//
// Keys live in the Keychain only (internal/secrets, behind remote.Keys):
// the page reads their masks ("sk-…wxyz") in the background, never a key.
// What to build and test is internal/providers'.

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/actnow"
	"github.com/hehehai/VoxtMini/internal/core"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/icons"
	"github.com/hehehai/VoxtMini/internal/logs"
	"github.com/hehehai/VoxtMini/internal/models"
	"github.com/hehehai/VoxtMini/internal/providers"
	"github.com/hehehai/VoxtMini/internal/remote"
	"github.com/hehehai/VoxtMini/internal/secrets"
	"github.com/hehehai/VoxtMini/internal/settings"
	"github.com/hehehai/VoxtMini/internal/uitext"
)

// remotePath was the Remote models page's path: the Models page's Remote
// filter now (modelsRoute).
const remotePath = "/remote"

// keychain is the macOS Keychain (internal/secrets).
type keychain struct{}

func (keychain) Get(account string) (string, error) { return secrets.Secret(account, "").Get() }
func (keychain) Set(account, label, value string) error {
	return secrets.Secret(account, label).Set(value)
}

// newKeyring is the keyring a new app uses; tests swap in a memory one.
var newKeyring = func() remote.Keyring { return keychain{} }

// remoteState is the remote services' state on the Models page.
type remoteState struct {
	// rkeys are the services' keys (also a.local's, internal/remote).
	rkeys *remote.Keys
	// rmKeyErr are the accounts whose key could not be read, and why.
	rmKeyErr map[string]string
	// rmTests are the last connection tests, by account.
	rmTests map[string]*providerTest
	rmDlg   providerDialog
}

// The card and dialog share one test. A late completion only fills its
// own result, never a later test or a reopened dialog.
type providerTest struct {
	res *providers.TestResult
}

func (t *providerTest) running() bool { return t != nil && t.res == nil }

// remoteAccounts are the Keychain accounts of every service set up.
func remoteAccounts(s settings.Settings) []string {
	var out []string
	for _, p := range s.Providers.ASR {
		out = append(out, providers.Account(providers.ASR, p.ID))
	}
	for _, p := range s.Providers.LLM {
		out = append(out, providers.Account(providers.LLM, p.ID))
	}
	return out
}

// loadRemoteKeys reads accounts' keys in the background (their masks
// and whether one is saved: a service is ready once its key is read).
func (a *app) loadRemoteKeys(accounts []string) {
	if len(accounts) == 0 || a.rkeys == nil {
		return
	}
	keys := a.rkeys
	a.async(func() {
		errs := map[string]string{}
		for _, acc := range accounts {
			if _, err := keys.Get(acc); err != nil {
				errs[acc] = err.Error()
			}
		}
		a.post(func() {
			if a.rmKeyErr == nil {
				a.rmKeyErr = map[string]string{}
			}
			for _, acc := range accounts {
				delete(a.rmKeyErr, acc)
				if e, ok := errs[acc]; ok {
					a.rmKeyErr[acc] = e
				}
			}
			a.checkModels() // shell_notices.go: a remote service may be ready now
		})
	})
}

// keyMask is account's key's mask ("" none) and whether it was read.
func (a *app) keyMask(account string) (string, bool) {
	if a.rkeys == nil {
		return "", true
	}
	return a.rkeys.Mask(account)
}

// hasKey says whether account holds a key, as last read (memory only).
func (a *app) hasKey(account string) bool { return a.rkeys != nil && a.rkeys.Has(account) }

// ---- The cards ----

// providerCards lists kind's services: those set up (mine) first, then
// the rest, in a grid of cards.
func (a *app) providerCards(kind providers.Kind, mine, rest []providers.Preset) {
	// The cards fill the page's width: they follow the window's size
	// here, in a Dynamic of their own (not the whole window).
	ui.Dynamic(func() {
		c := ui.Current()
		t := curTheme(c)
		room := min(a.pageWidth(), px(t, 880)) - px(t, 2*sp6) - 1 // the column's padding
		// Cards at least 260 wide: two columns in the default window (800
		// wide) and the smallest.
		cols := max(1, int((room+px(t, sp3))/(px(t, 260)+px(t, sp3))))
		cardW := (room - px(t, sp3)*float32(cols-1)) / float32(cols)
		grid := func(key string, list []providers.Preset) {
			ui.Row().Key(key).Style(style.Wrap(true), style.Gap(px(t, sp3)), style.Align(style.Start)).Children(func() {
				for _, pr := range list {
					a.providerCard(kind, pr, cardW)
				}
			})
		}
		tip := i18n.T("A service gets your recordings or text only when a feature uses it.")
		if len(mine) > 0 {
			sectionTitleTip(i18n.T("Remote services you set up"), tip)
			grid("rm-mine-"+string(kind), mine)
		}
		if len(rest) > 0 {
			title := i18n.T("More remote services")
			if len(mine) == 0 {
				title = i18n.T("Remote services")
			}
			sectionTitleTip(title, tip)
			grid("rm-rest-"+string(kind), rest)
		}
	})
}

// providerState is a card's state line: its dot's colour and text.
func providerState(missing string, checking bool, tr *providerTest) (style.Color, string) {
	k := tok(curTheme(ui.Current()))
	if checking {
		return k.G[5], i18n.T("Checking…")
	}
	switch missing {
	case providers.MissingSetup:
		return k.G[5], i18n.T("Not set up")
	case providers.MissingOff:
		return k.G[5], i18n.T("Off")
	case providers.MissingKey:
		return k.Warning, i18n.T("No key")
	case providers.MissingEndpoint:
		return k.Warning, i18n.T("No endpoint")
	}
	if tr != nil && tr.res != nil && tr.res.Err != nil {
		return k.Danger, i18n.T("Test failed")
	}
	return k.Success, i18n.T("Ready")
}

// providerCard is a service's card: its state dot, name and model; once
// set up, its key's mask, its last test and a Test button. A click opens
// its dialog.
func (a *app) providerCard(kind providers.Kind, pr providers.Preset, w float32) {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	p, configured := providers.Setup(a.prefs, kind, pr.ID)
	name := uitext.ProviderName(kind, p)
	acc := providers.Account(kind, p.ID)
	mask, read := a.keyMask(acc)
	missing := providers.Missing(kind, p, configured, mask != "")
	dot, state := providerState(missing, configured && !read, a.rmTests[acc])
	hideKey := settings.HiddenRemote(string(kind), pr.ID)
	hidden := a.prefs.Models.IsHidden(hideKey)
	attrs := []style.Attr{
		style.Width(w),
		style.Padding(px(t, sp3), px(t, sp4)),
		style.Radius(px(t, radiusCard)),
		style.BorderWidth(1),
		style.BorderColor(k.Line),
		style.Align(style.Stretch),
		style.NoShrink(true),
		style.Hover(style.Background(k.Subtle)),
	}
	if hidden {
		attrs = append(attrs, style.Opacity(0.6))
	}
	open := func() { a.openProviderDialog(kind, pr.ID) }
	menu := func(m *ui.Menu) {
		label := i18n.T("Set up")
		if configured {
			label = i18n.T("Settings")
		}
		m.Item(label).OnClick(open)
		if configured && missing == "" {
			m.Item(i18n.T("Test")).Disabled(a.rmTests[acc].running()).OnClick(func() {
				a.testProvider(kind, p, nil)
			})
		}
		a.hideMenu(m, hideKey, name)
	}
	b := ui.ButtonBase().Key("rm-card-" + acc).Style(attrs...).Label(name).Tooltip(i18n.T("Set up %s", name)).ContextMenu(a.popupMenu(menu))
	b.Children(func() {
		ui.Column().Style(style.Gap(px(t, 6)), style.Grow(1), style.MinWidth(0)).Children(func() {
			// The name on one line (all of it in the tooltip), then ⋯.
			ui.Row().Style(style.Gap(px(t, sp2)), style.Align(style.Center), style.MinHeight(px(t, 22))).Children(func() {
				statusDot(dot)
				truncText(name).Style(style.FontWeight(600), style.Grow(1), style.Shrink(1))
				if hidden {
					tagChip(i18n.T("Hidden"))
				}
				a.moreMenu(i18n.T("More actions for %s", name), menu).Key("rm-more-" + acc)
			})
			model := providers.Model(kind, p)
			if model == "" {
				model = i18n.T("Model not chosen")
			}
			// One caption line: the mode, the model, then (set up) its key
			// (an icon; its mask in the tooltip, a problem in words) and its
			// test's result or what is missing.
			ui.Row().Style(style.Gap(px(t, sp2)), style.Align(style.Center), style.MinHeight(px(t, 20))).Children(func() {
				tagChip(uitext.ModeLabel(pr))
				truncText(model).Style(style.FontSize(px(t, fsCaption)), style.TextColor(k.Text2), style.Shrink(1))
				ui.Box().Style(style.Grow(1))
				if !configured {
					return // the rest shows once it is set up
				}
				switch {
				case mask != "":
					iconMark(icons.KeyMinimalisticSquare, k.Text2, mask)
				case !read:
				case a.rmKeyErr[acc] != "":
					statusMark(icons.KeyMinimalisticSquare, k.Warning, i18n.T("Could not read the key")).Style(style.Shrink(1))
				case missing == providers.MissingKey:
					statusMark(icons.KeyMinimalisticSquare, k.Warning, i18n.T("No key")).Style(style.NoShrink(true))
				default:
					iconMark(icons.KeyMinimalisticSquare, k.Text3, i18n.T("No key needed"))
				}
				switch missing {
				case "":
					testStatus(a.rmTests[acc], false)
				case providers.MissingKey:
				default:
					ui.Text(state).Style(style.FontSize(px(t, fsCaption)), style.TextColor(k.Text3), style.SingleLine(true), style.NoShrink(true))
				}
			})
		})
	})
	b.OnClick(open)
}

// remoteProxy is the family's network.proxy rule now (any goroutine:
// the settings and the family's shared settings are read from memory).
func (a *app) remoteProxy() func() func(*http.Request) (*url.URL, error) {
	fam, st := a.fam, a.settings
	return func() func(*http.Request) (*url.URL, error) {
		if fam == nil || st == nil {
			return models.ProxyFor("", systemProxy)
		}
		return models.ProxyFor(fam.Effective(st.Get(), actnow.KeyProxy), systemProxy)
	}
}

// testProvider tests a card's setup (d nil) or a draft. An unsaved
// key choice takes precedence over the saved key, read off the UI thread.
func (a *app) testProvider(kind providers.Kind, p settings.Provider, d *providerDialog) {
	acc := providers.Account(kind, p.ID)
	if a.rmTests == nil {
		a.rmTests = map[string]*providerTest{}
	}
	tr := &providerTest{}
	a.rmTests[acc] = tr
	keys, proxy, logs := a.rkeys, a.remoteProxy(), a.logs
	getKey := func() (string, error) { return keys.Get(acc) }
	if d != nil {
		d.test = tr
		if typed := strings.TrimSpace(d.key); typed != "" || d.removeKey {
			getKey = func() (string, error) { return typed, nil }
		} else if cs := a.famKeys.Load(); d.fam.chosen && d.fam.vendor != "" && cs != nil {
			vendor := d.fam.vendor
			getKey = func() (string, error) { return cs.Secret(context.Background(), vendor) }
		}
	}
	a.bump()
	a.async(func() {
		key, err := getKey()
		res := providers.TestResult{Err: err, At: time.Now()}
		if err == nil {
			res = runProviderTest(context.Background(), kind, p, providers.Env{Key: key, Proxy: proxy()})
		}
		logTest(logs, kind, p, res, key)
		a.post(func() { tr.res = &res })
	})
}

// logTest writes a connection test's outcome to the app log (any
// goroutine): the service, model, time and error, never the key.
func logTest(r *logs.Ring, kind providers.Kind, p settings.Provider, res providers.TestResult, key string) {
	if r == nil {
		return
	}
	level, msg := providers.TestLog(kind, p, res, key)
	r.Append(core.LogEntry{Time: time.Now(), Level: core.Severity(level), Source: "app", Message: msg})
}

// runProviderTest is providers.Test; tests swap it for a fake.
var runProviderTest = providers.Test
