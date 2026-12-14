package asr

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"mime/multipart"
	"net/textproto"
	"time"
)

// BytesPerSecond is the size of a second of VoxtMini's PCM.
const BytesPerSecond = SampleRate * 2

// Duration is how long pcm (PCM16 mono at rate Hz; 0: SampleRate) plays.
func Duration(pcm []byte, rate int) time.Duration {
	if rate <= 0 {
		rate = SampleRate
	}
	return time.Duration(len(pcm)/2) * time.Second / time.Duration(rate)
}

// Silence is d of silent PCM at SampleRate.
func Silence(d time.Duration) []byte {
	n := int(d.Seconds()*SampleRate) * 2
	return make([]byte, n)
}

const wavHeaderSize = 44

// WAV wraps PCM16 mono at rate Hz (0: SampleRate) in a WAV header.
func WAV(pcm []byte, rate int) []byte {
	b := make([]byte, wavHeaderSize+len(pcm))
	wavHeader(b, len(pcm), rate)
	copy(b[wavHeaderSize:], pcm)
	return b
}

// WriteWAV streams size bytes of PCM16 mono as one WAV.
func WriteWAV(w io.Writer, pcm io.Reader, size, rate int) error {
	if uint64(size) > math.MaxUint32-36 {
		return errors.New("audio too large for WAV")
	}
	var header [wavHeaderSize]byte
	wavHeader(header[:], size, rate)
	if n, err := w.Write(header[:]); err != nil {
		return err
	} else if n != len(header) {
		return io.ErrShortWrite
	}
	_, err := io.CopyN(w, pcm, int64(size))
	return err
}

func wavHeader(b []byte, size, rate int) {
	if rate <= 0 {
		rate = SampleRate
	}
	le := binary.LittleEndian
	copy(b, "RIFF")
	le.PutUint32(b[4:], uint32(36+size))
	copy(b[8:], "WAVEfmt ")
	le.PutUint32(b[16:], 16)
	le.PutUint16(b[20:], 1) // PCM
	le.PutUint16(b[22:], 1) // mono
	le.PutUint32(b[24:], uint32(rate))
	le.PutUint32(b[28:], uint32(rate*2))
	le.PutUint16(b[32:], 2)
	le.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	le.PutUint32(b[40:], uint32(size))
}

// FileSize counts the WAV header for raw PCM without allocating the file.
func (r FileRequest) FileSize() int {
	if r.Format == "pcm" {
		return wavHeaderSize + len(r.Audio)
	}
	return len(r.Audio)
}

// Multipart builds a replayable upload with fields before or after the file.
// The body owns its bytes: HTTP may still read them after cancellation.
func (r FileRequest) Multipart(name, mediaType string, before, after [][2]string) ([]byte, string) {
	head, tail, ctype := r.MultipartParts(name, mediaType, before, after)
	return bytes.Join([][]byte{head, r.Audio, tail}, nil), ctype
}

// MultipartParts builds just the bytes around r.Audio, including the WAV
// header for raw PCM. A streaming caller must keep r.Audio unchanged until
// all readers (including HTTP replays) have stopped using it.
func (r FileRequest) MultipartParts(name, mediaType string, before, after [][2]string) (head, tail []byte, contentType string) {
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	fields := func(pairs [][2]string) {
		for _, f := range pairs {
			_ = w.WriteField(f[0], f[1])
		}
	}
	// All writes go to a bytes.Buffer and cannot fail.
	fields(before)
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename=%q`, name))
	h.Set("Content-Type", mediaType)
	file, _ := w.CreatePart(h)
	r.writeHeader(file)
	split := b.Len()
	fields(after)
	_ = w.Close()
	return b.Bytes()[:split:split], b.Bytes()[split:], w.FormDataContentType()
}

// InlineJSON inserts the file between two parts of a JSON string value.
// Standard base64 needs no JSON escaping. One encoder spans the WAV header
// and PCM so padding occurs only at the end, without a copy of the WAV.
func (r FileRequest) InlineJSON(prefix, suffix string) []byte {
	var b bytes.Buffer
	b.Grow(len(prefix) + base64.StdEncoding.EncodedLen(r.FileSize()) + len(suffix))
	b.WriteString(prefix)
	enc := base64.NewEncoder(base64.StdEncoding, &b)
	r.writeHeader(enc)
	_, _ = enc.Write(r.Audio)
	_ = enc.Close()
	b.WriteString(suffix)
	return b.Bytes()
}

// Both upload builders write to a bytes.Buffer and cannot fail.
func (r FileRequest) writeHeader(file io.Writer) {
	if r.Format == "pcm" {
		var header [wavHeaderSize]byte
		wavHeader(header[:], len(r.Audio), r.SampleRate)
		_, _ = file.Write(header[:])
	}
}

// ReadWAV returns the PCM of a 16-bit PCM WAV file and its rate and
// channels. Callers that need VoxtMini's format check them (16 kHz mono).
func ReadWAV(data []byte) (pcm []byte, rate, channels int, err error) {
	if len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		return nil, 0, 0, errors.New("not a WAV file")
	}
	bits := 0
	for p := 12; p+8 <= len(data); {
		id, size := string(data[p:p+4]), int(binary.LittleEndian.Uint32(data[p+4:p+8]))
		body := data[p+8:]
		if size > len(body) {
			size = len(body)
		}
		switch id {
		case "fmt ":
			if size < 16 {
				return nil, 0, 0, errors.New("short fmt chunk")
			}
			if f := binary.LittleEndian.Uint16(body[0:2]); f != 1 && f != 0xFFFE {
				return nil, 0, 0, errors.New("not PCM")
			}
			channels = int(binary.LittleEndian.Uint16(body[2:4]))
			rate = int(binary.LittleEndian.Uint32(body[4:8]))
			bits = int(binary.LittleEndian.Uint16(body[14:16]))
		case "data":
			if bits != 16 {
				return nil, 0, 0, errors.New("not 16-bit PCM")
			}
			return body[:size], rate, channels, nil
		}
		p += 8 + size + size%2
	}
	return nil, 0, 0, errors.New("no data chunk")
}

// Frames splits pcm into frames of d (the last one shorter), at rate Hz
// (0: SampleRate).
func Frames(pcm []byte, d time.Duration, rate int) [][]byte {
	if rate <= 0 {
		rate = SampleRate
	}
	n := int(d.Seconds()*float64(rate)) * 2
	if n <= 0 {
		n = len(pcm)
	}
	var out [][]byte
	for len(pcm) > 0 {
		k := min(n, len(pcm))
		out = append(out, pcm[:k])
		pcm = pcm[k:]
	}
	return out
}

// Rechunk collects what Send gets into frames of exactly size bytes, for
// streams that want fixed frames: Add returns the full frames so far,
// Rest what is left at Finish.
type Rechunk struct {
	Size int
	buf  []byte
}

// Add appends pcm and returns the full frames it completes.
func (r *Rechunk) Add(pcm []byte) [][]byte {
	r.buf = append(r.buf, pcm...)
	var out [][]byte
	for r.Size > 0 && len(r.buf) >= r.Size {
		// Transfer each frame to the caller. Limit its capacity so an
		// append can't overwrite the next frame or the remaining audio.
		out = append(out, r.buf[:r.Size:r.Size])
		r.buf = r.buf[r.Size:]
	}
	return out
}

// Rest returns what is left (shorter than Size) and empties the buffer.
func (r *Rechunk) Rest() []byte {
	f := r.buf
	r.buf = nil
	return f
}
