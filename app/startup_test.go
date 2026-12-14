package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hehehai/VoxtMini/internal/core"
	"github.com/hehehai/VoxtMini/internal/models"
	"github.com/hehehai/VoxtMini/internal/models/modelstest"
)

// BenchmarkStartup reopens an existing installation, from opening SQLite
// through the synchronous family work before App.Run. Fresh app and store
// each time, warm filesystem; no native window, helper or runtime process.
func BenchmarkStartup(b *testing.B) {
	for _, name := range []string{"Empty", "Installed"} {
		b.Run(name, func(b *testing.B) {
			dir := b.TempDir()
			b.Setenv("HOME", dir) // LegacyHubs includes ~/.cache/huggingface/hub
			if name == "Installed" {
				if err := modelstest.Seed(filepath.Join(dir, "hub"), models.ASRFast, models.VADSilero, models.LLMBalanced); err != nil {
					b.Fatal(err)
				}
			}
			var libraryTime, appTime, familyTime time.Duration
			launch := func() {
				start := time.Now()
				lib, err := openLibrary(dir)
				if err != nil {
					b.Fatal(err)
				}
				opened := time.Now()
				a := newApp(lib, &helperHost{sup: newFakeSupervisor(lib.bus)})
				wired := time.Now()
				a.startFamily()
				familyTime += time.Since(wired)
				appTime += wired.Sub(opened)
				libraryTime += opened.Sub(start)
				b.StopTimer()
				if !a.prefs.Family.Migrated || a.modelStatus[models.ASRFast].Installed != (name == "Installed") {
					b.Fatal("unexpected family or model state at launch")
				}
				a.quit()
				lib.close()
				b.StartTimer()
			}
			launch() // first-run migrations
			libraryTime, appTime, familyTime = 0, 0, 0
			for b.Loop() {
				launch()
			}
			b.ReportMetric(float64(libraryTime.Microseconds())/float64(b.N), "µs/library")
			b.ReportMetric(float64(appTime.Microseconds())/float64(b.N), "µs/app")
			b.ReportMetric(float64(familyTime.Microseconds())/float64(b.N), "µs/family")
		})
	}
}

func TestStartupShell(t *testing.T) {
	lib, err := openLibrary(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer lib.close()
	a := newAppWithLogs(lib, &helperHost{sup: newFakeSupervisor(lib.bus)}, t.TempDir())
	if a.menuLocale != "" {
		t.Error("before the window is ready the native menu is not built yet")
	}
	a.logs.Append(core.LogEntry{Message: "startup line"})
	a.quit()
	if data, err := os.ReadFile(a.logs.Path()); err != nil || !strings.Contains(string(data), "startup line") {
		t.Fatalf("startup log not flushed: %q, %v", data, err)
	}
}
