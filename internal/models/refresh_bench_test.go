package models_test

import (
	"testing"

	"github.com/hehehai/VoxtMini/internal/models"
	"github.com/hehehai/VoxtMini/internal/models/modelstest"
	"github.com/hehehai/actnowkit/conformance"
)

// The whole catalogue, first in a new library and then with the models
// of BenchmarkModelData installed. Only sparse files in a temporary hub.
func BenchmarkRefresh(b *testing.B) {
	fx := conformance.New(b)
	m := models.Open(models.Options{Store: fx.Peer("dev.hehehai.voxtmini")})
	defer m.Close()
	bench := func(b *testing.B) {
		for b.Loop() {
			m.Refresh()
		}
	}
	b.Run("Empty", bench)
	if err := modelstest.Seed(fx.Hub, models.ASRFast, models.VADSilero, models.LLMFast, models.LLMTranslate); err != nil {
		b.Fatal(err)
	}
	b.Run("Four", bench)
}
