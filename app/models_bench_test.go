package main

import (
	"testing"

	"github.com/hehehai/VoxtMini/internal/local"
	"github.com/hehehai/VoxtMini/internal/models"
	"github.com/hehehai/VoxtMini/internal/models/modelstest"
	"github.com/hehehai/VoxtMini/internal/settings"
	"github.com/hehehai/VoxtMini/internal/uitext"
	"github.com/hehehai/actnowkit/conformance"
)

// Measure the data for the Models and feature pages separately from layout.
func BenchmarkModelData(b *testing.B) {
	fx := conformance.New(b)
	if err := modelstest.Seed(fx.Hub, models.ASRFast, models.VADSilero, models.LLMFast, models.LLMTranslate); err != nil {
		b.Fatal(err)
	}
	m := models.Open(models.Options{Store: fx.Peer("dev.hehehai.voxtmini")})
	defer m.Close()
	a := &app{prefs: settings.Defaults()}
	a.models = m
	a.local = local.NewLibrary(m, local.Openers{}, uitext.ModelName)
	a.mdTab = 1
	a.readModelStatus()
	b.Run("Refresh", func(b *testing.B) {
		for b.Loop() {
			m.Refresh()
		}
	})
	b.Run("Status", func(b *testing.B) {
		for b.Loop() {
			a.readModelStatus()
		}
	})
	b.Run("LanguageTab", func(b *testing.B) {
		for b.Loop() {
			a.listModels()
		}
	})
	b.Run("Rewrite", func(b *testing.B) {
		for b.Loop() {
			a.featureModel(local.LLM, "rewrite")
		}
	})
	b.Run("Shortcut", func(b *testing.B) {
		for b.Loop() {
			keyOptions("Control+RightOption", false)
		}
	})
}
