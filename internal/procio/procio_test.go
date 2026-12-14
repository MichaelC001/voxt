package procio

import (
	"bufio"
	"io"
	"strings"
	"testing"

	"github.com/hehehai/VoxtMini/internal/core"
)

// TestReadLine: lines up to max come back whole, across the reader's
// buffer; a longer one comes back empty and the next one is whole.
func TestReadLine(t *testing.T) {
	long := strings.Repeat("x", 100)
	r := bufio.NewReaderSize(strings.NewReader("short\n"+long+"\n"+strings.Repeat("y", 40)+"\nlast"), 16)
	var got []string
	for {
		line, err := ReadLine(r, 50)
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, string(line))
	}
	want := []string{"short", "", strings.Repeat("y", 40), "last"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("got %q", got)
	}
}

func TestTail(t *testing.T) {
	tl := NewTail(2)
	for _, l := range []string{"a", "b", "c"} {
		tl.Add(l)
	}
	if tl.String() != "b\nc" {
		t.Errorf("%q", tl.String())
	}
}

func TestStderrLevel(t *testing.T) {
	for line, want := range map[string]core.Severity{
		"Fatal error: x": core.SeverityError, "an ERROR": core.SeverityError,
		"warning: slow": core.SeverityWarning, "loaded": core.SeverityInfo,
	} {
		if got := StderrLevel(line); got != want {
			t.Errorf("%q: %v, want %v", line, got, want)
		}
	}
}

// Complete lines need no copy: both protocols decode them before reading again.
func TestReadLineBorrowed(t *testing.T) {
	r := bufio.NewReader(strings.NewReader("hello\r\n"))
	buf, err := r.Peek(5)
	if err != nil {
		t.Fatal(err)
	}
	first := &buf[0]
	line, err := ReadLine(r, 5)
	if err != nil || string(line) != "hello" || &line[0] != first {
		t.Fatalf("expected a borrowed line, got %q, %v", line, err)
	}
}

func BenchmarkReadLine(b *testing.B) {
	for name, size := range map[string]int{"delta": 128, "audio": 4096} {
		b.Run(name, func(b *testing.B) {
			data := strings.Repeat(strings.Repeat("x", size-1)+"\n", 64*1024/size)
			src := strings.NewReader(data)
			r := bufio.NewReaderSize(src, len(data))
			b.ReportAllocs()
			for b.Loop() {
				if r.Buffered() == 0 {
					src.Reset(data)
				}
				line, err := ReadLine(r, 4<<20)
				if err != nil || len(line) != size-1 {
					b.Fatal(len(line), err)
				}
			}
		})
	}
}
