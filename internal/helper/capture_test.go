package helper

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/hehehai/VoxtMini/internal/helper/proto"
	"github.com/hehehai/VoxtMini/internal/procio"
	"github.com/hehehai/VoxtMini/internal/session"
)

// frameSource feeds stdout lines through the real supervisor dispatch and
// session callback, without a child process or a microphone's clock.
type frameSource struct {
	read func(*proc)
}

func (s frameSource) Call(ctx context.Context, id, _ string, _ any, notify func(proto.Message)) (json.RawMessage, error) {
	return s.CallCapture(ctx, id, proto.CaptureParams{}, notify, nil)
}

func (s frameSource) CallCapture(_ context.Context, id string, _ proto.CaptureParams, notify func(proto.Message), pcm func(*proto.PCMParams)) (json.RawMessage, error) {
	p := &proc{s: &supervisor{}, pending: map[string]*call{id: {method: proto.MethodCaptureStart, notify: notify, pcm: pcm}}}
	if pcm != nil {
		p.pcmCalls.Add(1)
	}
	s.read(p)
	return json.RawMessage(`{}`), nil
}

// BenchmarkCaptureFrame measures one 100 ms, 16 kHz mono PCM16 frame,
// from the JSON line in the read buffer to the session's AudioEvent.
func BenchmarkCaptureFrame(b *testing.B) {
	const id = "01JDRMZMD68TYGNGJQGE31QWJY"
	data := make([]byte, 3200)
	for i := range data {
		data[i] = byte(i)
	}
	m, err := proto.NewNotification(proto.MethodCapturePCM, proto.PCMParams{Job: id, Seq: 32, Offset: 51200, Data: data})
	if err != nil {
		b.Fatal(err)
	}
	line, err := proto.Encode(m)
	if err != nil {
		b.Fatal(err)
	}
	line = bytes.TrimSuffix(line, []byte("\n"))
	// A Caller exposing only Call takes the original RawMessage path.
	for _, path := range []string{"raw", "direct"} {
		b.Run(path, func(b *testing.B) {
			source := frameSource{read: func(p *proc) {
				b.ReportAllocs()
				b.SetBytes(int64(len(data)))
				for b.Loop() {
					p.handleLine(line)
				}
			}}
			var caller session.Caller = source
			if path == "raw" {
				caller = struct{ session.Caller }{source}
			}
			var frames int
			var last *proto.PCMParams
			_, err = (session.HelperAudio{H: caller}).Record(b.Context(), id, proto.CaptureParams{}, func(ev session.AudioEvent) {
				frames++
				last = ev.PCM
			})
			if err != nil || frames != b.N || last == nil || !bytes.Equal(last.Data, data) {
				b.Fatalf("got %d/%d frames, err %v", frames, b.N, err)
			}
		})
	}
}

func TestCaptureFrameDispatch(t *testing.T) {
	var events []session.AudioEvent
	var jobless, raw []proto.Message
	source := frameSource{read: func(p *proc) {
		p.Tail = procio.NewTail(2)
		var direct int
		pcm := p.pending["S"].pcm
		p.pending["S"].pcm = func(f *proto.PCMParams) { direct++; pcm(f) }
		p.s.cfg.OnNotify = func(m proto.Message) { jobless = append(jobless, m) }
		p.pending["other"] = &call{notify: func(m proto.Message) { raw = append(raw, m) }}
		for _, line := range []string{
			`{"params":{"job":"S","seq":1,"data":"AAE="},"method":"capture.pcm"}`,
			`{"method":"capture.level","params":{"job":"S","peak":-5}}`,
			`{"method":"capture.pcm","params":{"job":"S","data":"invalid!"}}`,
			`{"method":"capture.pcm","params":{"job":"S","offset":{},"data":"AAE="}}`,
			`{"method":"capture.pcm","params":{"job":"late","data":"AgM="}}`,
			`{"method":"capture.pcm","params":{"job":"other","data":"BAU="}}`,
			`{"method":"capture.pcm","params":{"data":"Bgc="}}`,
			`{"method":"capture.pcm","params":{"job":"S","seq":2,"offset":1,"data":"CAk="},"future":true}`,
			// A repeated params replaces (not merges with) the first RawMessage.
			`{"method":"capture.pcm","params":{"job":"S"},"params":{"data":"Cgs="}}`,
			`{"method":"capture.pcm","id":"request","params":{"job":"S","data":"DA0="}}`,
			`{"method":"capture.pcm","params":{"job":"S","seq":3,"offset":2,"data":"Dg8="}}`,
		} {
			buf := []byte(line)
			p.handleLine(buf)
			clear(buf) // the stdout reader can immediately reuse this memory
		}
		if direct != 2 {
			t.Errorf("got %d directly decoded frames, want 2", direct)
		}
		if p.Tail.String() != "" {
			t.Error("unexpected stdout diagnostic")
		}
		// A malformed envelope must still reach the ordinary diagnostic path.
		const invalid = `{"method":"capture.pcm","params":{"job":"S"},"result":{}}`
		p.handleLine([]byte(invalid))
		if p.Tail.String() != "stdout: "+invalid {
			t.Error("missing stdout diagnostic")
		}
	}}
	_, err := (session.HelperAudio{H: source}).Record(t.Context(), "S", proto.CaptureParams{}, func(ev session.AudioEvent) { events = append(events, ev) })
	want := []session.AudioEvent{
		{PCM: &proto.PCMParams{Job: "S", Seq: 1, Data: []byte{0, 1}}},
		{Level: &proto.LevelParams{Job: "S", Peak: -5}},
		{PCM: &proto.PCMParams{Job: "S", Seq: 2, Offset: 1, Data: []byte{8, 9}}},
		{PCM: &proto.PCMParams{Job: "S", Seq: 3, Offset: 2, Data: []byte{14, 15}}},
	}
	if err != nil || !reflect.DeepEqual(events, want) {
		t.Errorf("wrong session events (%d), err %v", len(events), err)
	}
	if len(raw) != 1 || string(raw[0].Params) != `{"job":"other","data":"BAU="}` {
		t.Error("raw notification lost or changed")
	}
	if len(jobless) != 2 || string(jobless[0].Params) != `{"data":"Bgc="}` || string(jobless[1].Params) != `{"data":"Cgs="}` {
		t.Error("wrong jobless notifications")
	}
}

func TestCaptureSession(t *testing.T) {
	h := start(t, "frame-ms=5")
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	var frames int
	res, err := (session.HelperAudio{H: h.sup}).Record(ctx, "S", proto.CaptureParams{MaxSeconds: 0.3}, func(ev session.AudioEvent) {
		if f := ev.PCM; f != nil {
			if f.Job != "S" || f.Seq != frames || f.Offset != frames*1600 || len(f.Data) != 3200 {
				t.Error("wrong frame")
			}
			frames++
		}
	})
	if err != nil || res.Frames != 3 || frames != res.Frames {
		t.Fatalf("got %d frames, result %+v, err %v", frames, res, err)
	}
}
