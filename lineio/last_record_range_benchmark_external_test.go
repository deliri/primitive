package lineio_test

import (
	"bytes"
	"testing"

	"github.com/deliri/primitive/v2027/core"
	"github.com/deliri/primitive/v2027/lineio"
)

func BenchmarkObserveLastRecordRange(b *testing.B) {
	data := append([]byte("first\n"), append(bytes.Repeat([]byte("x"), 64<<10), '\n')...)
	extent, err := core.NewByteLength(uint64(len(data)))
	if err != nil {
		b.Fatal(err)
	}
	window, err := core.NewByteCount(4096)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	for b.Loop() {
		got, err := lineio.ObserveLastRecordRange(b.Context(), lineio.LastRecordRangeRequest{Source: bytes.NewReader(data), Extent: extent, BufferBytes: window})
		if err != nil || !got.Present {
			b.Fatalf("ObserveLastRecordRange() = %+v/%v, want a record", got, err)
		}
	}
}
