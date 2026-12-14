package main

// App enhancement as the app holds it: the groups
// (internal/appctx), kept in the store's document appctx:rules and in a
// rule book sessions read from their goroutines; the reads of browser
// addresses (the helper's browser.url, Accessibility only), what they
// told about each browser; and the live preview of the App enhancement
// page (the app in front, its address, the group it falls in).

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/hehehai/VoxtMini/internal/actnow"
	"github.com/hehehai/VoxtMini/internal/appctx"
	"github.com/hehehai/VoxtMini/internal/core"
	"github.com/hehehai/VoxtMini/internal/helper"
	"github.com/hehehai/VoxtMini/internal/helper/proto"
	"github.com/hehehai/VoxtMini/internal/session"
	"github.com/hehehai/VoxtMini/internal/store"
)

// selfBundleID is VoxtMini's bundle id (mygo.json).
const selfBundleID = actnow.BundleID

// urlTimeout is how long a session waits for a browser's address.
const urlTimeout = 800 * time.Millisecond

// ruleBook is the groups as sessions read them: a copy, swapped whole.
// Goroutine-safe.
type ruleBook struct {
	mu    sync.Mutex
	rules appctx.Rules
	// saveMu orders the writes to the store: each writes the newest rules.
	saveMu sync.Mutex
}

func (b *ruleBook) get() appctx.Rules {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.rules
}

func (b *ruleBook) set(r appctx.Rules) {
	b.mu.Lock()
	b.rules = cloneRules(r)
	b.mu.Unlock()
}

// save writes the newest rules to docs.
func (b *ruleBook) save(ctx context.Context, docs store.Documents) error {
	b.saveMu.Lock()
	defer b.saveMu.Unlock()
	data, err := b.get().Marshal()
	if err != nil {
		return err
	}
	return docs.Put(ctx, appctx.Key, data)
}

// cloneRules copies the groups and their lists.
func cloneRules(r appctx.Rules) appctx.Rules {
	out := appctx.Rules{Version: r.Version}
	for _, g := range r.Groups {
		g.Apps = append([]appctx.App(nil), g.Apps...)
		g.URLs = append([]string(nil), g.URLs...)
		out.Groups = append(out.Groups, g)
	}
	return out
}

// aePreview is the App enhancement page's preview: an address read of
// the app in front (or the last app before VoxtMini).
type aePreview struct {
	appctx.Context
	reading bool
}

// appEnhanceState is App enhancement's state.
type appEnhanceState struct {
	aeBook  *ruleBook
	aeRules appctx.Rules // the page's copy (main thread)
	aeErr   string       // the document could not be read
	// lastOther is the last app in front that is not VoxtMini: the
	// preview's app while VoxtMini's window is in front.
	lastOther proto.App
	// urlReads records whether each browser gave an address at the last shortcut.
	urlReads  map[string]bool
	aePrev    *aePreview
	aeSaveSeq int
	aePage    aePageState // appenhance_page.go
	// treesSent is the app.configure last sent (its bundle ids), so the
	// same list is not sent twice; "" after a helper (re)start.
	treesSent string
}

// openAppEnhancement reads the groups (once, while the app starts).
func (a *app) openAppEnhancement() {
	a.aeBook = &ruleBook{}
	a.aePrev = &aePreview{}
	a.urlReads = map[string]bool{}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	data, ok, err := a.lib.store.Documents().Get(ctx, appctx.Key)
	r := appctx.Rules{Version: appctx.Version}
	if err == nil && ok {
		r, err = appctx.Parse(data)
	}
	if err != nil {
		log.Printf("app enhancement: %v", err)
		a.aeErr = err.Error()
	}
	a.aeRules = r
	a.aeBook.set(r)
}

// setRules changes the groups: the page's copy and the sessions' at once,
// the store after a moment (typing in a field saves once it pauses).
func (a *app) setRules(r appctx.Rules) {
	a.aeRules = r.Normalized()
	a.aeRules.Version = appctx.Version
	a.aeBook.set(a.aeRules)
	a.bump()
	a.aeSaveSeq++
	seq := a.aeSaveSeq
	save := func() {
		book, docs := a.aeBook, a.lib.store.Documents()
		a.async(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := book.save(ctx, docs); err != nil {
				a.post(func() { a.toast(errText(err)) })
			}
		})
	}
	if a.win == nil {
		save()
		return
	}
	time.AfterFunc(400*time.Millisecond, func() {
		a.post(func() {
			if a.aeSaveSeq == seq {
				save()
			}
		})
	})
}

// sceneConfig supplies the live groups and browser.url through the helper.
// The switch and custom browsers come from the session's settings snapshot.
func (a *app) sceneConfig() *session.SceneConfig {
	sup := a.host.sup
	return &session.SceneConfig{
		Rules: a.aeBook.get,
		URL: func(ctx context.Context, app proto.App) (string, error) {
			res, err := readURL(ctx, sup, app)
			ok := err == nil && res.URL != ""
			a.post(func() { a.urlReads[app.BundleID] = ok })
			if err == nil && res.URL == "" && res.Error != "" {
				err = errors.New(res.Error)
			}
			return res.URL, err
		},
		URLTimeout: urlTimeout,
	}
}

// readURL is browser.url for app.
func readURL(ctx context.Context, sup interface {
	Call(context.Context, string, string, any, func(proto.Message)) (json.RawMessage, error)
}, app proto.App) (proto.BrowserURLResult, error) {
	var out proto.BrowserURLResult
	raw, err := sup.Call(ctx, "", proto.MethodBrowserURL, proto.BrowserURLParams{BundleID: app.BundleID, PID: app.PID}, nil)
	if err == nil {
		err = json.Unmarshal(raw, &out)
	}
	return out, err
}

// syncTrees tells the helper which browsers need Chromium's accessibility
// tree turned on (app.configure): the Chromium ones while app
// enhancement is on, so browser.url finds the tab's web area; none while
// it is off (a tree costs the browser memory and time).
func (a *app) syncTrees() {
	// A custom browser may have been added or removed, or the helper restarted.
	if a.currentPage() == "app-enhancement" {
		a.refreshPreview(a.treesSent == "")
	}
	if !a.helperReady() {
		a.treesSent = ""
		return
	}
	var ids []string
	if a.prefs.AppEnhancement.Enabled {
		ids = appctx.TreeOnDemand(a.prefs.AppEnhancement.Browsers)
	}
	key := "[" + strings.Join(ids, ",") + "]"
	if key == a.treesSent {
		return
	}
	a.treesSent = key
	helperCall(a, proto.MethodAppConfigure, proto.AppConfigureParams{ManualAccessibility: ids}, 5*time.Second,
		func(_ proto.Empty, err error) {
			if err != nil {
				a.treesSent = ""
				a.logs.Append(core.LogEntry{Time: time.Now(), Level: core.SeverityWarning, Source: helper.LogSource, Message: "app.configure: " + err.Error()})
			}
		})
}

// isSelf reports whether app is VoxtMini.
func isSelf(app proto.App) bool {
	return app.PID != 0 && app.PID == os.Getpid() || strings.EqualFold(app.BundleID, selfBundleID)
}

// frontChanged follows app.activated (helperlink.go): the last app that
// is not VoxtMini, and the preview while the page shows.
func (a *app) frontChanged(front proto.App) {
	if isSelf(front) || front.PID == 0 {
		return
	}
	a.lastOther = front
	if a.currentPage() == "app-enhancement" {
		a.refreshPreview(false)
	}
}

// previewApp is the app the preview shows: the app in front, or the last
// one before VoxtMini.
func (a *app) previewApp() proto.App {
	if a.front.PID != 0 && !isSelf(a.front) {
		return a.front
	}
	return a.lastOther
}

// refreshPreview reads the preview app's address (a browser's), unless
// it was read already (force: again).
func (a *app) refreshPreview(force bool) {
	app := a.previewApp()
	browser := appctx.IsBrowser(app.BundleID, a.prefs.AppEnhancement.Browsers)
	if !force && a.aePrev.App == app && a.aePrev.Browser == browser {
		return
	}
	// Each callback owns its preview. A late reply can only update the
	// old one, even when Read again asked about the very same app.
	p := &aePreview{Context: appctx.Context{App: app, Browser: browser}, reading: browser && a.helperReady()}
	a.aePrev = p
	a.bump()
	if !p.reading {
		return
	}
	helperCall(a, proto.MethodBrowserURL, proto.BrowserURLParams{BundleID: app.BundleID, PID: app.PID}, 2*time.Second,
		func(res proto.BrowserURLResult, _ error) {
			p.reading, p.URL = false, res.URL
		})
}

// previewMatch is the group the preview app falls in, for Transcribe.
func (a *app) previewMatch() appctx.Match {
	return appctx.Resolve(a.aeRules, a.aePrev.Context, appctx.Transcribe)
}

// newGroupID makes a group's id.
func newGroupID() string { return "g-" + strings.ToLower(core.NewID(time.Now())) }
