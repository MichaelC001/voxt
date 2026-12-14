package asr

import (
	"testing"
	"time"
)

// A fast final response can end the reader before Finish arms the timers.
func TestWSStreamFinalBeforeDeadline(t *testing.T) {
	s := NewWSStream(t.Context(), nil, "provider", "model", SampleRate, BytesPerSecond/10)
	if err := s.Start(func() {
		s.Ready()
		s.Partial("a")
		s.Partial("a")
		s.Fail(&Error{Kind: KindProtocol})
	}, nil, "no setup"); err != nil {
		t.Fatal(err)
	}
	if e := <-s.Events(); e.Kind != EventPartial || e.Text != "a" {
		t.Fatalf("partial: %+v", e)
	}
	if e := <-s.Events(); e.Kind != EventError {
		t.Fatalf("last event: %+v", e)
	}
	if _, ok := <-s.Events(); ok {
		t.Fatal("events still open")
	}
	s.SetLimit(time.Hour, func() {})
	s.ArmQuiet(time.Hour, func() {})
	if s.limit != nil || s.quiet != nil {
		t.Fatal("timer outlived the reader")
	}
}
