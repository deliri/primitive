package exchange

import (
	"bytes"
	"fmt"
	"io"
	"testing"

	"github.com/deliri/primitive/v2026/core"
)

// BenchmarkReadWholeBody measures only the retained read. The exact powers of
// two are the extents where a buffer that must see EOF past its last byte
// would double once more.
func BenchmarkReadWholeBody(b *testing.B) {
	for _, extent := range []int{2 << 10, 40 << 10, 512 << 10, 1 << 20} {
		for _, declared := range []bool{false, true} {
			b.Run(fmt.Sprintf("bytes=%d/declared=%t", extent, declared), func(b *testing.B) {
				body := bytes.Repeat([]byte{0x5a}, extent)
				length, err := core.NewByteLength(uint64(extent))
				if err != nil {
					b.Fatalf("NewByteLength(%d) error = %v, want nil", extent, err)
				}
				input := wholeBodyRead{context: b.Context()}
				if declared {
					input.declared = declaredBodyLength{length: length, present: true}
				}
				b.ReportAllocs()
				b.SetBytes(int64(extent))
				source := bytes.NewReader(nil)
				input.source = struct{ io.Reader }{source}
				for b.Loop() {
					source.Reset(body)
					got, readErr := readWholeBody(input)
					if readErr != nil || len(got) != extent {
						b.Fatalf("readWholeBody() = (%d bytes, %v), want %d and nil", len(got), readErr, extent)
					}
				}
			})
		}
	}
}
