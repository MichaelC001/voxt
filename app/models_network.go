package main

// The Local models page's Network… dialog (voxtmini://models/network):
// how model downloads reach the Hub, two of the ActNow family's shared
// settings (family spec §9.1): the proxy (automatic: the environment's,
// else the Mac's; none; or a proxy's URL) and the download source
// (Hugging Face and hf-mirror.com raced, or one of them). While VoxtMini
// follows the family (the default), a change applies to every ActNow app
// (family.go writes it to the family); "Use a different setting for this
// app" keeps it to VoxtMini. A key whose value differed from the family's
// at the first start shows "Use theirs" once (spec §9.4).

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/actnow"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/icons"
	"github.com/hehehai/VoxtMini/internal/netcheck"
	"github.com/hehehai/VoxtMini/internal/settings"
	famsettings "github.com/hehehai/actnowkit/settings"
)

// networkPath is the Network dialog's deep link (actnow.Links).
const networkPath = modelsPath + "/network"

// The proxy's modes, as the dialog's segments.
const (
	proxyAuto = iota
	proxyNone
	proxyCustom
)

// The download sources, as the dialog's segments (a list of URLs another
// app set is a fourth, shown while it is the value).
var networkSources = []string{famsettings.EndpointsAuto, famsettings.EndpointsOfficial, famsettings.EndpointsMirror}

// networkForm is the Network dialog's fields.
type networkForm struct {
	proxyMode int
	proxyURL  string
	proxyErr  string
	source    int    // index in networkSources, or len(networkSources): sourceURLs
	sourceURL string // a list of endpoints another app set ("" none); settings.json does not say which app
	// testing: a connection test runs; tested are its results, for
	// testedFor (the proxy and the source tested: a change hides them).
	testing   bool
	tested    []netcheck.Result
	testedFor [2]string
}

// openNetwork opens the Network dialog with the values VoxtMini uses.
func (a *app) openNetwork() {
	a.netForm = networkForm{}
	a.fillNetwork(actnow.KeyProxy)
	a.fillNetwork(actnow.KeyHFEndpoints)
	a.netOpen = true
	a.bump()
}

// fillNetwork sets the form's fields of key to the value VoxtMini uses.
func (a *app) fillNetwork(key string) {
	f := &a.netForm
	v := a.fam.Effective(a.prefs, key)
	switch key {
	case actnow.KeyProxy:
		f.proxyErr = ""
		switch v {
		case famsettings.ProxyAuto:
			f.proxyMode, f.proxyURL = proxyAuto, ""
		case famsettings.ProxyDirect:
			f.proxyMode, f.proxyURL = proxyNone, ""
		default:
			f.proxyMode, f.proxyURL = proxyCustom, v
		}
	case actnow.KeyHFEndpoints:
		if v == "" {
			v = famsettings.EndpointsAuto
		}
		f.source, f.sourceURL = slices.Index(networkSources, v), ""
		if f.source < 0 {
			f.source, f.sourceURL = len(networkSources), v
		}
	}
}

// values are the form's proxy and download source (network.proxy and
// network.hfEndpoints values); false for a custom proxy that is not one.
func (f *networkForm) values() (proxy, source string, ok bool) {
	proxy = famsettings.ProxyAuto
	switch f.proxyMode {
	case proxyNone:
		proxy = famsettings.ProxyDirect
	case proxyCustom:
		v, err := famsettings.Normalize(actnow.KeyProxy, f.proxyURL)
		if err != nil || v == famsettings.ProxyAuto || v == famsettings.ProxyDirect {
			return "", "", false
		}
		proxy = v
	}
	source = f.sourceURL
	if f.source < len(networkSources) {
		source = networkSources[f.source]
	}
	return proxy, source, true
}

// formNetwork is the form's values, showing the proxy's error when it
// is not one.
func (a *app) formNetwork() (proxy, source string, ok bool) {
	proxy, source, ok = a.netForm.values()
	a.netForm.proxyErr = ""
	if !ok {
		a.netForm.proxyErr = i18n.T("Enter a proxy's address that starts with http://, https:// or socks5://, like http://127.0.0.1:7890.")
	}
	return proxy, source, ok
}

// saveNetwork checks the form and makes it VoxtMini's settings (the
// family's, for the keys VoxtMini follows); it reports whether it did.
func (a *app) saveNetwork() bool {
	proxy, source, ok := a.formNetwork()
	if !ok {
		return false
	}
	a.updateSettings(func(s *settings.Settings) {
		actnow.SetOwn(s, actnow.KeyProxy, proxy)
		actnow.SetOwn(s, actnow.KeyHFEndpoints, source)
	})
	return true
}

// testNetwork asks the update server and the form's download source
// through the form's proxy, before it is saved (settings_about_net.go,
// as the self-check).
func (a *app) testNetwork() {
	proxy, source, ok := a.formNetwork()
	if !ok || a.netForm.testing {
		a.bump()
		return
	}
	a.netProbeSeq++
	seq, probe := a.netProbeSeq, newNetProbe(proxy, source)
	a.netForm.testing, a.netForm.tested = true, nil
	a.bump()
	a.async(func() {
		rs := probe.run()
		a.post(func() {
			if seq != a.netProbeSeq || !a.netOpen {
				return // the dialog closed, or opened again
			}
			a.netForm.testing, a.netForm.tested, a.netForm.testedFor = false, rs, [2]string{proxy, source}
		})
	})
}

// netTestRows are the connection test's results while the form is what
// was tested: a mark, the host, the time or why it did not answer.
func (a *app) netTestRows() {
	c := ui.Current()
	t := curTheme(c)
	f := &a.netForm
	ui.Row().Key("net-test").Style(style.Gap(px(t, sp2)), style.Align(style.Center)).Children(func() {
		ui.Button(i18n.T("Test connection")).Key("net-test-run").Disabled(f.testing).OnClick(func() {
			a.testNetwork()
		})
		if f.testing {
			ui.Spinner()
		}
	})
	if f.testing || len(f.tested) == 0 {
		return
	}
	if proxy, source, ok := f.values(); !ok || [2]string{proxy, source} != f.testedFor {
		return
	}
	for _, r := range f.tested {
		mark, col, detail := icons.CheckCircle, style.Palette.Success, i18n.T("%d ms", r.Latency.Milliseconds())
		if !r.OK {
			mark, col, detail = icons.CloseCircle, style.Palette.Danger, netReason(r)
		}
		ui.Row().Key("net-test-"+r.Host).Style(style.Gap(px(t, sp2)), style.Align(style.Center)).Children(func() {
			ui.Icon(mark.Linear).Style(style.Width(px(t, 14)), style.Height(px(t, 14)), style.TextColor(col), style.NoShrink(true))
			ui.Text(r.Host).Style(style.Width(px(t, 160)), style.SingleLine(true))
			caption(detail).Style(style.Grow(1), style.MinWidth(0))
		})
	}
}

// followNetwork makes VoxtMini follow the family for key (on: "Use
// theirs", "Use the same setting…"), or keep its own value (off).
func (a *app) followNetwork(key string, on bool) {
	fam := a.fam
	a.updateSettings(func(s *settings.Settings) { fam.Follow(s, key, on) })
	a.fillNetwork(key)
}

// closeNetwork closes the dialog; the one-time notices of a different
// value were seen, so they go.
func (a *app) closeNetwork() {
	a.netOpen = false
	if slices.ContainsFunc(a.prefs.Family.Conflicts, isNetworkKey) {
		a.updateSettings(func(s *settings.Settings) {
			s.Family.Conflicts = slices.DeleteFunc(slices.Clone(s.Family.Conflicts), isNetworkKey)
		})
	}
	a.bump()
}

func isNetworkKey(key string) bool { return key == actnow.KeyProxy || key == actnow.KeyHFEndpoints }

// networkDialog is the Network dialog.
// netHeading is a heading of the Network dialog with a ⓘ telling what
// the choice below it does.
func netHeading(title, tip string) {
	c := ui.Current()
	t := curTheme(c)
	ui.Row().Key("net-h-"+title).Style(style.Gap(px(t, 6)), style.Align(style.Start)).Children(func() {
		labelTip(ui.Text(title).Style(style.FontWeight(600)), title, t.FontSize, 600, tip)
	})
}

func (a *app) networkDialog() {
	c := ui.Current()
	if !a.netOpen {
		return
	}
	t := curTheme(c)
	f := &a.netForm
	openSig := ui.NewSignal(true)
	ui.Watch(openSig.Get, func(v, _ bool) {
		if !v && a.netOpen {
			a.closeNetwork()
		}
	})
	a.dialogFrame("net-dlg", openSig, i18n.T("Network"), i18n.T("How model downloads reach Hugging Face"), 540, func() {
		proxyTip := i18n.T("Automatic: the proxy in the Mac's network settings.")
		if f.proxyMode == proxyNone {
			proxyTip = ""
		}
		netHeading(i18n.T("Proxy"), proxyTip)
		proxyModeSig := bindSig(a, &f.proxyMode)
		segmentedFit(proxyModeSig, i18n.T("Automatic"), i18n.T("No proxy"), i18n.T("Custom")).Key("net-proxy").Label(i18n.T("Proxy")).OnChange(func() {
			f.proxyMode = proxyModeSig.Get()
			a.bump()
		})
		if f.proxyMode != proxyAuto && f.proxyMode != proxyNone {
			a.formInput(&f.proxyURL).Placeholder("http://127.0.0.1:7890").Key("net-proxy-url").Label(i18n.T("Proxy address")).
				Style(style.Font("monospace"), style.Width(px(t, 320)))
			if f.proxyErr != "" {
				caption(f.proxyErr).Style(style.TextColor(style.Palette.Danger))
			}
		}
		a.familyLine(actnow.KeyProxy, i18n.T("Other ActNow apps use a different proxy."), a.followNetwork, nil)

		ui.Box().Style(style.Height(px(t, sp2)), style.NoShrink(true))
		sourceTip := i18n.T("Automatic: Hugging Face or hf-mirror.com, whichever answers first. Every file is checked.")
		if f.source > 0 && f.source < len(networkSources) {
			sourceTip = ""
		}
		netHeading(i18n.T("Download source"), sourceTip)
		labels := []string{i18n.T("Automatic"), i18n.T("Hugging Face only"), i18n.T("hf-mirror.com only")}
		if f.sourceURL != "" {
			labels = append(labels, i18n.T("Other"))
		}
		sourceSig := bindSig(a, &f.source)
		segmentedFit(sourceSig, labels...).Key("net-source").Label(i18n.T("Download source")).OnChange(func() {
			f.source = sourceSig.Get()
			a.bump()
		})
		if f.source >= len(networkSources) {
			caption(i18n.T("Custom servers: %s", f.sourceURL))
		}
		a.familyLine(actnow.KeyHFEndpoints, i18n.T("Other ActNow apps use a different download source."), a.followNetwork, nil)

		ui.Box().Style(style.Height(px(t, sp2)), style.NoShrink(true))
		a.netTestRows()
	}, func() {
		ui.Spacer()
		ui.Button(i18n.T("Cancel")).Key("net-cancel").OnClick(func() {
			a.closeNetwork()
		})
		primaryButton(i18n.T("Save")).Key("net-save").OnClick(func() {
			if a.saveNetwork() {
				a.closeNetwork()
			} else {
				a.bump()
			}
		})
	})
}

// keySuffix is a shared key as a part of an element key.
func keySuffix(key string) string { return strings.ReplaceAll(key, ".", "-") }
