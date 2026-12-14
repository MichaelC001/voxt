package session

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"

	"github.com/hehehai/VoxtMini/internal/asr"
)

// A whole number of 100 ms helper frames, so a feeder keeping up with
// capture can always read a frame in place.
const pcmBlockSize = 3 * asr.BytesPerSecond
const pcmSpillAt = 4 << 20

type pcmSpool interface {
	io.ReaderAt
	io.Writer
	io.Closer
}

// pcmBuffer is a session's recording. The helper only appends; a single
// feeder reads in order. With history, keep the original for a possible
// Retry, moving complete blocks to disk for long recordings. Without
// history, the feeder can simply drop the blocks it has consumed.
type pcmBuffer struct {
	mu     sync.Mutex
	blocks [][]byte // suffix starting at base; published bytes never change
	base   int
	n      int // total bytes captured, including the prefix
	closed bool
	signal chan struct{} // one pending wake-up for the single feeder

	open      func() (pcmSpool, error) // nil without history
	file      pcmSpool
	spillDone chan struct{}
	spillErr  error
}

func newPCMBuffer(history bool) *pcmBuffer {
	b := &pcmBuffer{signal: make(chan struct{}, 1)}
	if history {
		b.open = openPCMSpool
	}
	return b
}

func (b *pcmBuffer) append(p []byte) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed || len(p) == 0 {
		return
	}
	for len(p) > 0 {
		at := b.n % pcmBlockSize
		if at == 0 {
			b.blocks = append(b.blocks, make([]byte, pcmBlockSize))
		}
		wrote := copy(b.blocks[len(b.blocks)-1][at:], p)
		b.n += wrote
		p = p[wrote:]
	}
	select {
	case b.signal <- struct{}{}:
	default:
	}
	if b.open != nil && b.n >= pcmSpillAt && len(b.blocks) > 1 && b.spillDone == nil && b.spillErr == nil {
		b.spillDone = make(chan struct{})
		go b.spill()
	}
}

func openPCMSpool() (pcmSpool, error) {
	f, err := os.CreateTemp("", "voxtmini-pcm-*")
	if err != nil {
		return nil, err
	}
	// Unlink before the first write: even a crash leaves no audio behind.
	if err := os.Remove(f.Name()); err != nil {
		return nil, errors.Join(err, f.Close())
	}
	return f, nil
}

// spill leaves the current block hot for the feeder. Never hold mu over
// I/O. Only publish a whole block: on a short write or a full disk the
// complete suffix stays in memory, including all subsequent appends.
func (b *pcmBuffer) spill() {
	b.mu.Lock()
	defer b.mu.Unlock()
	for len(b.blocks) > 1 {
		block, file := b.blocks[0], b.file
		b.mu.Unlock()
		var err error
		if file == nil {
			file, err = b.open()
		}
		if err == nil {
			var n int
			n, err = file.Write(block)
			if err == nil && n != len(block) {
				err = io.ErrShortWrite
			}
		}
		b.mu.Lock()
		b.file, b.spillErr = file, err
		if err != nil || b.blocks == nil {
			break
		}
		b.dropFirst()
	}
	close(b.spillDone)
	b.spillDone = nil
}

func (b *pcmBuffer) dropFirst() {
	b.blocks[0] = nil
	b.blocks = b.blocks[1:]
	b.base += pcmBlockSize
}

// close ends the recording: nothing more is appended.
func (b *pcmBuffer) close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.closed {
		b.closed = true
		close(b.signal)
	}
}

// discard runs after history and publication, never on the capture path.
func (b *pcmBuffer) discard() error {
	b.close()
	b.mu.Lock()
	b.blocks = nil
	done := b.spillDone
	b.mu.Unlock()
	if done != nil {
		<-done
	}
	if b.file != nil {
		return errors.Join(b.spillErr, b.file.Close())
	}
	return b.spillErr
}

func (b *pcmBuffer) size() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.n
}

// next waits for audio after off. Return at most one block, read-only;
// a late stream can catch up without materializing the recording.
func (b *pcmBuffer) next(ctx context.Context, off int) ([]byte, bool, error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, false, err
		}
		b.mu.Lock()
		for b.open == nil && off >= b.base+pcmBlockSize && len(b.blocks) > 0 {
			b.dropFirst()
		}
		closed := b.closed
		if off < b.n {
			if b.blocks == nil || (off < b.base && b.file == nil) {
				b.mu.Unlock()
				return nil, false, io.ErrClosedPipe
			}
			if off < b.base {
				f := b.file
				b.mu.Unlock()
				buf := make([]byte, pcmBlockSize-off%pcmBlockSize)
				_, err := f.ReadAt(buf, int64(off))
				return buf, closed, err
			}
			block := b.blocks[(off-b.base)/pcmBlockSize]
			start := off % pcmBlockSize
			end := min(pcmBlockSize, start+b.n-off)
			b.mu.Unlock()
			return block[start:end:end], closed, nil
		}
		b.mu.Unlock()
		if closed {
			return nil, true, nil
		}
		select {
		case <-b.signal:
		case <-ctx.Done():
			return nil, false, ctx.Err()
		}
	}
}

// reader snapshots the disk prefix and the immutable part of each block.
// A failed partial write past base must never appear in the recording.
func (b *pcmBuffer) reader() (io.Reader, int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	parts := make([]io.Reader, 0, 1+len(b.blocks))
	if b.base > 0 && b.file != nil {
		parts = append(parts, io.NewSectionReader(b.file, 0, int64(b.base)))
	}
	left := b.n - b.base
	for _, block := range b.blocks {
		n := min(left, len(block))
		parts = append(parts, bytes.NewReader(block[:n]))
		left -= n
	}
	return io.MultiReader(parts...), b.n
}

// read makes a private, contiguous copy for in-place file processing.
func (b *pcmBuffer) read() ([]byte, error) {
	b.mu.Lock()
	if b.base == 0 && len(b.blocks) == 1 {
		data := bytes.Clone(b.blocks[0][:b.n])
		b.mu.Unlock()
		return data, nil
	}
	b.mu.Unlock()
	r, n := b.reader()
	data := make([]byte, n)
	_, err := io.ReadFull(r, data)
	return data, err
}

// save writes only a new recording. A failed write or close must not
// leave a partial WAV behind, or disturb an existing recording.
func (b *pcmBuffer) save(dir, name string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	path := filepath.Join(dir, name)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	pcm, size := b.reader()
	if err := errors.Join(asr.WriteWAV(f, pcm, size, asr.SampleRate), f.Close()); err != nil {
		return errors.Join(err, os.Remove(path))
	}
	return nil
}
