package llmrt

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/hehehai/VoxtMini/internal/llm"
	"github.com/hehehai/VoxtMini/internal/llmrt/wire"
)

func TestRepeatWarm(t *testing.T) {
	var h heard
	rt, _ := newRuntime(t, "", func(c *Config) { h.tune(c); c.IdleTimeout = time.Hour })
	ctx, dir := context.Background(), mlxDir(t)
	b, _ := NewModel(rt, Fast, dir)
	if err := b.Warm(ctx); err != nil {
		t.Fatal(err)
	}
	p, idle := rt.proc, rt.idle
	n := p.ids.Load()
	if err := b.Warm(ctx); err != nil || rt.idle == idle {
		t.Fatalf("repeat warm: %v, idle not rearmed: %t", err, rt.idle == idle)
	}
	if _, err := Open(ctx, rt, Fast, dir); err != nil {
		t.Fatal(err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err := b.Warm(cancelled); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled Warm: %v", err)
	}
	h.wait(t, "loaded llm.fast", "idle llm.fast", "busy llm.fast", "idle llm.fast", "busy llm.fast", "idle llm.fast")
	if p.ids.Load() != n {
		t.Fatal("repeat warm sent a request")
	}
	if res, err := rt.Load(ctx, b.model); err != nil || !res.Cached || p.ids.Load() != n+1 {
		t.Fatalf("explicit Load must still ask the process: %+v %v", res, err)
	}
}

func TestWarmNeedsExactModel(t *testing.T) {
	rt, _ := newRuntime(t, "", nil)
	ctx := context.Background()
	b, _ := NewModel(rt, Fast, mlxDir(t))
	if _, err := b.Chat(ctx, llm.Request{Messages: hi}); err != nil {
		t.Fatal(err)
	}
	p := rt.proc
	warm := func(want int64) {
		t.Helper()
		n := p.ids.Load()
		if err := b.Warm(ctx); err != nil || p.ids.Load()-n != want {
			t.Fatalf("Warm sent %d requests, want %d: %v", p.ids.Load()-n, want, err)
		}
	}
	warm(0) // chat also confirmed the model
	b.model.Path = mlxDir(t)
	warm(1)
	b.model.Format = wire.FormatGGUF
	warm(1)
	b.model.ID = Translate
	warm(1)
	// Raw calls leave Held and Status untouched.
	if _, err := rt.Call(ctx, wire.MethodUnload, nil, nil); err != nil {
		t.Fatal(err)
	}
	warm(1)
	other := b.model
	other.Path += ".other"
	if _, err := rt.Call(ctx, wire.MethodLoad, wire.LoadParams{Model: other}, nil); err != nil {
		t.Fatal(err)
	}
	warm(1)
	if _, err := rt.Call(ctx, "unknown", nil, nil); err == nil {
		t.Fatal("expected a wire error")
	}
	warm(1)
	warm(0)
}
