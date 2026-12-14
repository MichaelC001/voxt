package main

// Settings → About (诊断与关于; AudioSmith's, for VoxtMini): versions
// and the machine, a self-check (library, helper, models, data folder,
// permissions), "Copy diagnostics", a diagnostic bundle (a ZIP
// of the logs, the settings and the diagnostics) and Report a bug, which
// opens a prefilled GitHub issue in the browser.

import (
	"archive/zip"
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/helper"
	"github.com/hehehai/VoxtMini/internal/helper/proto"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/icons"
	"github.com/hehehai/VoxtMini/internal/settings"
	"github.com/hehehai/VoxtMini/internal/uitext"
)

// The project's addresses: the product page and the downloads are on
// actnow.dev (the ActNow family's site, which also serves the updates);
// issuesURL is where bugs are reported; the licence, the source and the
// third-party notices are linked from Settings → About.
const (
	websiteURL  = "https://actnow.dev/voxtmini" // the product page, shown as the site's domain
	downloadURL = "https://actnow.dev/download/voxtmini"
	repoURL     = "https://github.com/hehehai/VoxtMini"
	sourceURL   = repoURL + "/tree/main"
	issuesURL   = repoURL + "/issues/new"
	licenceURL  = repoURL + "/blob/main/LICENSE"
	noticeURL   = repoURL + "/blob/main/NOTICE"
)

// websiteDomain is the website link's text: a name, the same in every
// language.
const websiteDomain = "actnow.dev"

// aboutState is the Diagnostics page's state.
type aboutState struct {
	sys        *sysInfo
	sysLoading bool

	checks       []selfCheck
	selfChecking bool
}

// selfCheck is one check's outcome.
type selfCheck struct {
	id     string
	title  string
	status string // "pass", "warn", "fail"
	detail string
}

// diagnosticsText describes this install, without anything the user
// said or wrote: for bug reports.
func (a *app) diagnosticsText() string {
	var b strings.Builder
	line := func(k, v string) { fmt.Fprintf(&b, "%s: %s\n", k, uitext.OrDash(v)) }
	ver := a.version
	if ver == "" {
		ver = "dev"
	}
	st := a.helperStatus()
	line("VoxtMini", ver)
	hv := string(st.State)
	if st.Hello != nil {
		hv = st.Hello.Version + " (" + hv + ")"
	}
	if st.Err != "" {
		hv += ": " + st.Err
	}
	line("Helper", hv)
	line("Helper protocol", fmt.Sprint(proto.Version))
	if s := a.sys; s != nil {
		line("System", s.OS)
		line("Chip", s.Chip+" · "+s.Arch+fmt.Sprintf(" · %d cores", s.Cores))
		line("Memory", fmt.Sprintf("%d GB", s.MemoryGB()))
	}
	line("Go", runtime.Version())
	line("MyGo", moduleVersion("github.com/egoist/mygo"))
	line("Data folder", fmt.Sprintf("%s (free %s)", a.dataDir(), uitext.HumanBytes(diskFree(a.dataDir()))))
	line("Language", i18n.Locale())
	a.modelDiagnostics(line) // settings_about_models.go
	for _, c := range a.checks {
		line("Check "+c.id, c.status+" "+c.detail)
	}
	return b.String()
}

// moduleVersion is a dependency's version from the build: that of the
// module go.mod replaces it with, when it has one (MyGo: ActNow's fork,
// v0.10.0-actnow.N).
func moduleVersion(path string) string {
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, m := range bi.Deps {
			if m.Path == path {
				if m.Replace != nil && m.Replace.Version != "" {
					return m.Replace.Version
				}
				return m.Version
			}
		}
	}
	return ""
}

// runSelfCheck checks what VoxtMini needs, in the background.
func (a *app) runSelfCheck() {
	if a.selfChecking {
		return
	}
	a.selfChecking = true
	st, hs, data := a.lib.store, a.helperStatus(), a.dataDir()
	a.recheckPermissions()
	perms := a.perms
	mods := a.modelCheckInput() // settings_about_models.go
	probe, hub := a.savedNetProbe(), ""
	if a.models != nil {
		hub = a.models.Hub()
	}
	a.async(func() {
		var out []selfCheck
		add := func(id, title, status, detail string) {
			out = append(out, selfCheck{id: id, title: title, status: status, detail: detail})
		}
		// The library.
		if s, err := st.Stats(context.Background()); err != nil {
			add("library", i18n.T("Library database"), "fail", err.Error())
		} else {
			add("library", i18n.T("Library database"), "pass", i18n.T("%d history entries, %d terms", s.History, s.Dictionary))
		}
		// The helper.
		switch hs.State {
		case helper.Ready:
			add("helper", i18n.T("Helper"), "pass", i18n.T("Ready (%s)", hs.Hello.Version))
		case helper.Starting:
			add("helper", i18n.T("Helper"), "warn", i18n.T("Starting…"))
		default:
			add("helper", i18n.T("Helper"), "fail", uitext.OrDash(hs.Err))
		}
		// The data folder.
		os.MkdirAll(data, 0o755)
		if tmp, err := os.CreateTemp(data, ".voxtmini-check-*"); err != nil {
			add("data", i18n.T("Data folder"), "fail", i18n.T("Cannot write in %s: %v", data, err))
		} else {
			tmp.Close()
			os.Remove(tmp.Name())
			if free := diskFree(data); free > 0 && free < 1<<30 {
				add("data", i18n.T("Data folder"), "warn", i18n.T("Only %s free.", uitext.HumanBytes(free)))
			} else {
				add("data", i18n.T("Data folder"), "pass", i18n.T("Writable · %s free", uitext.HumanBytes(free)))
			}
		}
		// The models, their runtimes and their disk.
		modelChecks(mods, add)
		modelsDiskCheck(hub, add)
		// The network, through the proxy, and the Keychain
		// (settings_about_net.go).
		netChecks(probe.run(), add)
		keychainCheck(add)
		// Permissions.
		if t, ok := uitext.PermissionText(perms.mic); ok {
			add("microphone", i18n.T("Microphone"), "pass", t)
		} else {
			add("microphone", i18n.T("Microphone"), "warn", t)
		}
		if perms.access {
			add("accessibility", i18n.T("Accessibility"), "pass", i18n.T("Allowed"))
		} else {
			add("accessibility", i18n.T("Accessibility"), "warn", i18n.T("Not allowed: results are copied instead of typed."))
		}
		a.post(func() { a.checks, a.selfChecking = out, false })
	})
}

// writeBundle writes the diagnostic bundle (a ZIP) to path: the
// diagnostics, the settings and the log files, scrubbed
// (settings_about_scrub.go).
func writeBundle(path, diag string, prefs settings.Settings, logDir string) error {
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(f)
	put := func(name string, data []byte) error {
		w, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}
	err = put("diagnostics.txt", []byte(diag))
	if err == nil {
		err = put("settings.json", scrubSettings(prefs))
	}
	if err == nil && logDir != "" {
		ents, _ := os.ReadDir(logDir)
		for _, e := range ents {
			if e.IsDir() || !strings.Contains(e.Name(), ".log") {
				continue
			}
			src, rerr := os.Open(filepath.Join(logDir, e.Name()))
			if rerr != nil {
				continue
			}
			w, cerr := zw.Create("logs/" + e.Name())
			if cerr == nil {
				cerr = copyRedacted(w, src)
			}
			src.Close()
			if cerr != nil {
				err = cerr
				break
			}
		}
	}
	if cerr := zw.Close(); err == nil {
		err = cerr
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

// bundleDir is where tests save the bundle (no dialog).
var bundleDir string

// saveBundle asks where, then writes the diagnostic bundle; then (nil:
// nothing) runs on the main thread once it is written or the user did
// not choose a place.
func (a *app) saveBundle(then func()) {
	if then == nil {
		then = func() {}
	}
	diag, prefs, logs := a.diagnosticsText(), a.prefs, a.logDir
	name := "VoxtMini diagnostics " + time.Now().Format("2006-01-02 1504") + ".zip"
	write := func(dst string) {
		a.async(func() {
			err := writeBundle(dst, diag, prefs, logs)
			a.post(func() {
				if err != nil {
					a.toast(i18n.T("Could not save the bundle: %v", err))
				} else {
					a.toast(i18n.T("Saved %s", filepath.Base(dst)))
				}
				then()
			})
		})
	}
	if a.win == nil {
		if bundleDir != "" {
			write(filepath.Join(bundleDir, name))
		} else {
			then()
		}
		return
	}
	go func() {
		dst, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: a.win, Title: i18n.T("Save a diagnostic bundle"), DefaultPath: name,
			Filters: []mygo.FileFilter{{Name: "ZIP", Extensions: []string{"zip"}}}})
		if err != nil || dst == "" {
			a.post(then)
			return
		}
		a.post(func() { write(dst) })
	}()
}

// bugReportURL is a new GitHub issue with the diagnostics filled in.
func (a *app) bugReportURL() string {
	diag := a.diagnosticsText()
	if len(diag) > 5000 {
		diag = diag[:5000]
	}
	body := "### What happened\n\n\n### What you expected\n\n\n### Steps to reproduce\n\n1. \n\n### Diagnostics\n\n```\n" + diag + "```\n"
	q := url.Values{"body": {body}, "labels": {"bug"}}
	return issuesURL + "?" + q.Encode()
}

// aboutSettings is Settings → About.
func (a *app) aboutSettings() {
	c := ui.Current()
	t := curTheme(c)
	a.loadSysInfo()
	// No "About" title: the section's own name says it, and its first
	// lines are the versions.
	ver := a.version
	if ver == "" {
		ver = i18n.T("development build")
	}
	hv := "—"
	if st := a.helperStatus(); st.Hello != nil {
		hv = st.Hello.Version
	}
	rows := [][2]string{
		{"VoxtMini", ver},
		{i18n.T("Helper"), hv},
		{i18n.T("Helper protocol"), fmt.Sprint(proto.Version)},
	}
	if s := a.sys; s != nil {
		rows = append(rows,
			[2]string{i18n.T("System"), uitext.OrDash(s.OS)},
			[2]string{i18n.T("Chip"), uitext.OrDash(s.Chip)},
			[2]string{i18n.T("Memory"), i18n.T("%d GB", s.MemoryGB())},
		)
	}
	ui.Box().Key("about-grid").Style(style.Columns(style.Tracks(style.Fixed(px(t, 150)), style.Fr(1))), style.GapX(px(t, sp3)), style.GapY(px(t, 6))).Children(func() {
		for _, r := range rows {
			ui.Text(r[0]).Style(style.TextColor(style.Palette.TextMuted))
			ui.Text(r[1]).Selectable()
		}
	})
	// The legal notices: the copyright, the licence (Apache-2.0), the
	// source, and NOTICE (where the code came from, third parties).
	caption(i18n.T("Copyright © 2026 ActNow and the SGLang-Omni Team."))
	caption(i18n.T("VoxtMini is licensed under the Apache License 2.0 and comes with no warranty."))
	ui.Row().Key("about-licence").Style(style.Gap(px(t, sp3)), style.Align(style.Center), style.Wrap(true)).Children(func() {
		ui.Link(websiteDomain, websiteURL).Key("about-website").Style(style.FontSize(px(t, fsCaption)))
		ui.Link(i18n.T("Download"), downloadURL).Key("about-download").Style(style.FontSize(px(t, fsCaption)))
		ui.Link(i18n.T("Licence"), licenceURL).Key("about-licence-apache").Style(style.FontSize(px(t, fsCaption)))
		ui.Link(i18n.T("Source code"), sourceURL).Key("about-licence-source").Style(style.FontSize(px(t, fsCaption)))
		ui.Link(i18n.T("Third-party notices"), noticeURL).Key("about-licence-notices").Style(style.FontSize(px(t, fsCaption)))
	})
	ui.Row().Key("about-icons").Style(style.Gap(px(t, 6)), style.Align(style.Center), style.Wrap(true)).Children(func() {
		caption(i18n.T("Icons: Solar by 480 Design, under CC BY 4.0 (@iconify-json/solar %s).", icons.SolarVersion))
		ui.Link(i18n.T("Licence"), "https://creativecommons.org/licenses/by/4.0/").Style(style.FontSize(px(t, fsCaption)))
	})

	a.updateSettingsSection() // updates.go

	sectionTitle(i18n.T("Self-check"))
	settingRow("about-check", i18n.T("Check VoxtMini"), "", func() {
		if a.selfChecking {
			ui.Spinner()
		}
		ui.Button(i18n.T("Run the check")).Key("about-check").Disabled(a.selfChecking).OnClick(a.runSelfCheck)
	})
	for _, ch := range a.checks {
		ui.Row().Key("check-"+ch.id).Style(style.Gap(px(t, sp2)), style.Align(style.Start)).Children(func() {
			mark, col := icons.CheckCircle, style.Palette.Success
			switch ch.status {
			case "warn":
				mark, col = icons.DangerTriangle, style.Palette.Warning
			case "fail":
				mark, col = icons.CloseCircle, style.Palette.Danger
			}
			ui.Icon(mark.Linear).Style(style.Width(px(t, 14)), style.Height(px(t, 14)), style.TextColor(col), style.NoShrink(true), style.Margin(px(t, 2), 0, 0))
			ui.Text(ch.title).Style(style.Width(px(t, 150)))
			ui.Text(ch.detail).Style(style.FontSize(px(t, fsCaption)), style.TextColor(style.Palette.TextMuted), style.Grow(1), style.MinWidth(0))
		})
	}

	sectionTitle(i18n.T("Report a problem"))
	buttonRow("about-copy", i18n.T("Copy diagnostics"), i18n.T("No text or audio."), i18n.T("Copy")).
		OnClick(func() {
			c.WriteClipboard(a.diagnosticsText())
			a.toast(i18n.T("Diagnostics copied"))
		})
	buttonRow("about-bundle", i18n.T("Save a diagnostic bundle"), i18n.T("Includes the logs and settings."), i18n.T("Save")).
		OnClick(func() {
			a.saveBundle(nil)
		})
	buttonRow("about-bug", i18n.T("Report a bug"),
		i18n.T("Opens GitHub with the diagnostics filled in. Nothing is sent until you submit it."), i18n.T("Report")).
		OnClick(func() { a.openLink(a.bugReportURL()) })
}
