package filestore

import (
	"context"
	"hash/maphash"
	"strconv"
	"testing"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/lineio"
)

func decodedWindowRangeForTest(t *testing.T, ordinal, spacing int) lineio.RecordRange {
	t.Helper()
	return lineio.RecordRange{Offset: lineio.SourceByteOffset(ordinal * spacing), Bytes: mustByteLengthForTest(t, 173), Framing: lineio.RecordFramingLF}
}

// Fixed-width records start at evenly spaced offsets. One run of them must
// spread over the slots about as chance would (3223 of 8192 expected), or the
// probes between a range's slot and its value grow with the run.
func TestRecordRangeDecodedWindowSpreadsEvenlySpacedRanges(t *testing.T) {
	t.Parallel()
	for _, spacing := range []int{1, 64, 100, 173, 256, 4096, 65536} {
		t.Run(strconv.Itoa(spacing), func(t *testing.T) {
			t.Parallel()
			window := &recordRangeDecodedWindow[struct{}]{slots: make([]recordRangeDecodedSlot[struct{}], 2*contentSortRunEntries), seed: maphash.MakeSeed()}
			used := make([]bool, len(window.slots))
			distinct := 0
			for ordinal := range contentSortRunEntries {
				slot, found := window.find(decodedWindowRangeForTest(t, ordinal, spacing))
				if found {
					t.Fatalf("an empty window found record %d", ordinal)
				}
				if !used[slot] {
					used[slot] = true
					distinct++
				}
			}
			if distinct < 3000 {
				t.Fatalf("%d records spaced %d bytes apart use %d of %d slots, want at least 3000", contentSortRunEntries, spacing, distinct, len(window.slots))
			}
		})
	}
}

// A sort of a few ranges must not pay for a whole run of slots, and no sort
// may keep more than two slots per run entry.
func TestRecordRangeDecodedWindowGrowsWithTheRunAndNoFurther(t *testing.T) {
	t.Parallel()
	order := RecordRangeDecodedOrder[int]{
		Decode: func(_ context.Context, _ lineio.RecordSource, record lineio.RecordRange) (int, error) {
			return int(record.Offset), nil
		},
		Compare: func(int, int) (core.Comparison, error) { return core.ComparisonEqual, nil },
	}
	window := newRecordRangeDecodedWindow[int]()
	if len(window.slots) != 16 {
		t.Fatalf("a new window has %d slots, want 16", len(window.slots))
	}
	for ordinal := range 3*4096 + 5 {
		record := decodedWindowRangeForTest(t, ordinal, 173)
		value, err := window.read(t.Context(), order, nil, record)
		if err != nil || value != ordinal*173 {
			t.Fatalf("read record %d = %d with error %v, want %d", ordinal, value, err, ordinal*173)
		}
		held := ordinal%4096 + 1
		if window.held != held {
			t.Fatalf("the window holds %d values after record %d, want %d", window.held, ordinal, held)
		}
		want := 2 * 4096
		if ordinal < 4096 {
			// The smallest doubling from sixteen slots that stays at most half full.
			want = 16
			for want < 2*held {
				want *= 2
			}
		}
		if len(window.slots) != want {
			t.Fatalf("the window has %d slots after record %d, want %d", len(window.slots), ordinal, want)
		}
	}
}
