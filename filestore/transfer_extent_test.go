package filestore

import (
	"errors"
	"testing"

	"github.com/deliri/primitive/v2026/core"
)

func TestNativeTransferExtent(t *testing.T) {
	t.Parallel()
	buffer := make([]byte, 4, 8)
	for _, n := range []int{-1, 0, 1, 4, 5, 8} {
		got, err := nativeTransferExtent(n, buffer)
		if n < 0 || n > len(buffer) {
			if !errors.Is(err, core.ErrFilestoreContract) || got.Uint64() != 0 {
				t.Fatalf("count %d returned %d, %v, want refusal without credit", n, got.Uint64(), err)
			}
		} else if err != nil || got.Uint64() != uint64(n) {
			t.Fatalf("count %d returned %d, %v, want exact extent", n, got.Uint64(), err)
		}
	}
}
