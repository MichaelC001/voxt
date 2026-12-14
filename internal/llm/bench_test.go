package llm

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

func BenchmarkOpenAIStream(b *testing.B) {
	body := strings.Repeat("data: {\"choices\":[{\"delta\":{\"content\":\"word\"}}]}\n\n", 500) + "data: [DONE]\n\n"
	o := &httpTransport{preset: Preset{Transport: TransportOpenAI}}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := o.readStream(b.Context(), strings.NewReader(body), func(string) {}, 0); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkThinkFilter(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		f := thinkFilter{emit: func(string) {}}
		f.write("<think>")
		for range 4000 {
			f.write("word ")
		}
		f.write("</think>answer")
	}
}

// Use the real client, stream parser, reasoning filter and deadlines, but
// feed the transport from memory to exclude server and socket timing.
type recordedStream struct {
	*httpTransport
	body string
}

func (s recordedStream) Chat(ctx context.Context, req Request) (Response, error) {
	return s.readStream(ctx, strings.NewReader(s.body), req.OnDelta, req.Timeout)
}

func BenchmarkClientStream(b *testing.B) {
	for _, n := range []int{20, 2000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			const word = "word"
			body := strings.Repeat("data: {\"choices\":[{\"delta\":{\"content\":\"word\"}}]}\n\n", n) + "data: [DONE]\n\n"
			client := Client{Backend: recordedStream{&httpTransport{preset: Preset{Transport: TransportOpenAI}}, body}}
			var got int
			req := Request{FirstTokenTimeout: time.Second * 5, StallTimeout: time.Second * 5, OnDelta: func(s string) { got += len(s) }}
			b.ReportAllocs()
			for b.Loop() {
				got = 0
				resp, err := client.Chat(b.Context(), req)
				if err != nil || got != n*len(word) || len(resp.Text) != got {
					b.Fatalf("%d bytes: %v", got, err)
				}
			}
		})
	}
}

func BenchmarkThinkOpening(b *testing.B) {
	for _, n := range []int{1, 4096} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				f := thinkFilter{emit: func(string) {}}
				for range n {
					f.write(" ")
				}
				f.write("<think>plan</think>answer")
			}
		})
	}
}
