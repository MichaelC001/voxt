package llmrt

import (
	"encoding/json"
	"testing"
	"testing/synctest"
	"time"

	"github.com/hehehai/VoxtMini/internal/llm"
	"github.com/hehehai/VoxtMini/internal/llmrt/wire"
)

func TestDeltaTimingWithoutCallback(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := streamStats{start: time.Now()}
		piece, _ := wire.NewNotification(wire.MethodChatDelta, wire.DeltaParams{Text: "word"})
		var late func(wire.Message)
		llm.StreamDeltas(nil, s.delta, func(notify func(wire.Message)) (json.RawMessage, error) {
			late = notify
			time.Sleep(time.Second)
			notify(piece)
			time.Sleep(time.Second)
			notify(wire.Message{Method: wire.MethodLog, Params: piece.Params})
			notify(wire.Message{Method: wire.MethodChatDelta, Params: json.RawMessage(`{"text":""}`)})
			time.Sleep(time.Second)
			notify(piece)
			return nil, nil
		})
		late(piece)
		if s.deltas != 2 || s.first != time.Second || s.last != 3*time.Second || s.longestGap != 2*time.Second {
			t.Fatalf("stream timing %+v", s)
		}
	})
}
