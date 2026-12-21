package runnercontrol

import (
	"bytes"
	"fmt"
	"testing"
)

// wantJSONStringRun is an independent oracle: the first byte RFC 8259 does not
// let a JSON string hold as itself.
func wantJSONStringRun(data []byte) int {
	if n := bytes.IndexFunc(data, func(r rune) bool { return r < 0x20 || r == '"' || r == '\\' }); n >= 0 {
		return n
	}
	return len(data)
}

func TestJSONStringRunStopsAtEveryStopByteAndOffset(t *testing.T) {
	t.Parallel()
	const extent = 200 // Past three of the widest vectors and the scalar lead.
	for value := range 256 {
		for at := range extent {
			data := bytes.Repeat([]byte{'a'}, extent)
			data[at] = byte(value)
			if got, want := jsonStringRun(data), wantJSONStringRun(data); got != want {
				t.Fatalf("byte %#02x at %d: run = %d, want %d", value, at, got, want)
			}
		}
	}
}

func TestJSONStringRunStaysInsideItsInput(t *testing.T) {
	t.Parallel()
	backing := bytes.Repeat([]byte{0x7f}, 200)
	for start := range 70 {
		for end := start; end <= len(backing); end++ {
			if got, want := jsonStringRun(backing[start:end:end]), end-start; got != want {
				t.Fatalf("clean input [%d:%d]: run = %d, want %d", start, end, got, want)
			}
		}
	}
	// A stop byte just past the input belongs to the next read.
	backing[100] = '"'
	if got, want := jsonStringRun(backing[:100]), 100; got != want {
		t.Fatalf("stop past the input: run = %d, want %d", got, want)
	}
}

func FuzzJSONStringRun(f *testing.F) {
	f.Add([]byte(nil))
	f.Add([]byte("ok  \tpackage\t0.1s\\n\""))
	f.Add(append(bytes.Repeat([]byte("\xff\x80é"), 40), 0x1f, '"'))
	f.Fuzz(func(t *testing.T, data []byte) {
		if got, want := jsonStringRun(data), wantJSONStringRun(data); got != want {
			t.Fatalf("run = %d, want %d", got, want)
		}
	})
}

func BenchmarkJSONStringRun(b *testing.B) {
	for _, extent := range []int{0, 8, 32, 128, 4096, 32768} {
		data := append(bytes.Repeat([]byte("a"), extent), '"')
		b.Run(fmt.Sprintf("bytes-%d", extent), func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(data)))
			for b.Loop() {
				if got := jsonStringRun(data); got != extent {
					b.Fatalf("run = %d, want %d", got, extent)
				}
			}
		})
	}
}
