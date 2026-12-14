package apple

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/hehehai/VoxtMini/internal/helper/proto"
	"github.com/hehehai/VoxtMini/internal/llm"
)

type chatCall func(func(proto.Message)) (json.RawMessage, error)

func (f chatCall) Call(_ context.Context, _, _ string, _ any, notify func(proto.Message)) (json.RawMessage, error) {
	return f(notify)
}

// While the caller is delivering one batch the reader fills the next.
// Even a cancelled call must drain the last one, but not later events.
func TestChatDrainOnCancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		next := make(chan struct{})
		var late func(proto.Message)
		first, _ := proto.NewNotification(proto.MethodAppleDelta, proto.AppleDeltaParams{Text: "a"})
		c := &Chat{h: chatCall(func(notify func(proto.Message)) (json.RawMessage, error) {
			late = notify
			notify(proto.Message{Method: proto.MethodAppleDelta, Params: json.RawMessage(`{"text":5}`)})
			notify(proto.Message{Method: proto.MethodApplePartial, Params: first.Params})
			notify(first)
			for _, batch := range []string{"bcd", "efg", "hij"} {
				<-next
				for _, ch := range batch {
					m, _ := proto.NewNotification(proto.MethodAppleDelta, proto.AppleDeltaParams{Text: string(ch)})
					notify(m)
				}
			}
			<-ctx.Done()
			return nil, ctx.Err()
		})}
		var got string
		_, err := c.Chat(ctx, llm.Request{
			Messages: []llm.Message{{Role: llm.User, Content: "hello"}},
			OnDelta: func(s string) {
				got += s
				switch s {
				case "a", "b", "e":
					next <- struct{}{}
					if s == "e" {
						cancel()
					}
					synctest.Wait() // the next batch is all queued
				}
			},
		})
		late(first)
		if err != context.Canceled || got != "abcdefghij" {
			t.Fatalf("streamed %q, err %v", got, err)
		}
	})
}

// Pace the simulated reader by delivery: each piece needs a fresh drain,
// as when the next token is still being generated.
func BenchmarkChatStream(b *testing.B) {
	const pieces = 500
	delta, _ := proto.NewNotification(proto.MethodAppleDelta, proto.AppleDeltaParams{Job: "chat", Text: "word"})
	answer, _ := json.Marshal(proto.AppleChatResult{Text: strings.Repeat("word", pieces), Finish: "stop"})
	delivered := make(chan struct{})
	c := &Chat{h: chatCall(func(notify func(proto.Message)) (json.RawMessage, error) {
		for range pieces {
			notify(delta)
			<-delivered
		}
		return answer, nil
	})}
	req := llm.Request{
		Messages: []llm.Message{{Role: llm.User, Content: "hello"}},
		OnDelta:  func(string) { delivered <- struct{}{} },
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := c.Chat(b.Context(), req); err != nil {
			b.Fatal(err)
		}
	}
}
