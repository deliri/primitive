package fontcmap_test

import (
	"encoding/binary"
	"errors"
	"testing"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/fontcmap"
)

type format4Segment struct{ first, last, delta uint16 }

// segmentedFormat4 writes segments exactly as given, valid or not.
func segmentedFormat4(segments []format4Segment) []byte {
	count := len(segments)
	out := make([]byte, 16+8*count)
	binary.BigEndian.PutUint16(out, 4)
	binary.BigEndian.PutUint16(out[2:], uint16(len(out))) // the reader does not use this field
	binary.BigEndian.PutUint16(out[6:], uint16(2*count))
	for i, segment := range segments {
		binary.BigEndian.PutUint16(out[14+2*i:], segment.last)
		binary.BigEndian.PutUint16(out[16+2*count+2*i:], segment.first)
		binary.BigEndian.PutUint16(out[16+4*count+2*i:], segment.delta)
	}
	return out
}

// segmentOracle states the format's own rule without the reader's loop: sorted
// disjoint segments, any number of 0xFFFF terminators, and one glyph per code.
func segmentOracle(segments []format4Segment) (map[rune]bool, bool) {
	covered := make(map[rune]bool)
	previous := -1
	for _, segment := range segments {
		first, last := int(segment.first), int(segment.last)
		if first > last || first <= previous && first != 0xFFFF {
			return nil, false
		}
		previous = last
		for code := first; code <= last && code < 0xFFFF; code++ {
			if (code+int(segment.delta))%0x10000 != 0 {
				covered[rune(code)] = true
			}
		}
	}
	return covered, true
}

func checkFormat4Segments(t *testing.T, segments []format4Segment) {
	t.Helper()
	coverage, err := fontcmap.ReadWOFF2(woff2(t, table{tag: 0, data: cmap(record(3, 1, segmentedFormat4(segments)))}))
	want, accepted := segmentOracle(segments)
	if !accepted {
		if !errors.Is(err, core.ErrFontContract) || len(coverage.Ranges()) != 0 {
			t.Fatalf("hostile segments = (%d ranges, %v), want contract refusal", len(coverage.Ranges()), err)
		}
		return
	}
	if err != nil {
		t.Fatalf("sorted segments = %v, want admitted", err)
	}
	count := 0
	for _, span := range coverage.Ranges() {
		for code := span.First; code <= span.Last; code++ {
			if count++; !want[code] {
				t.Fatalf("coverage invents %U", code)
			}
		}
	}
	if count != len(want) {
		t.Fatalf("coverage holds %d characters, want %d", count, len(want))
	}
}

// Overlap let a font of a few dozen compressed bytes demand billions of steps:
// each of up to 32767 segments could cover the whole 16-bit range again.
func TestFormat4SegmentOrderLayerTriad(t *testing.T) {
	t.Parallel()
	terminator := format4Segment{first: 0xFFFF, last: 0xFFFF, delta: 1}
	repeated := func(count int, segment format4Segment) []format4Segment {
		out := make([]format4Segment, count)
		for i := range out {
			out[i] = segment
		}
		return out
	}
	hidden := make([]format4Segment, 0, 2000)
	for range 1000 {
		hidden = append(hidden, format4Segment{first: 0, last: 0xFFFE, delta: 1}, format4Segment{first: 0xFFFF, last: 0, delta: 1})
	}
	singles := make([]format4Segment, 0, 0x7FFF)
	for code := range uint16(0x7FFE) {
		singles = append(singles, format4Segment{first: code, last: code, delta: 1})
	}
	for _, tc := range []struct {
		name     string
		segments []format4Segment
	}{
		{name: "positive adjacent segments", segments: []format4Segment{{10, 20, 1}, {21, 30, 1}, terminator}},
		{name: "positive complete range in one segment", segments: []format4Segment{{0, 0xFFFE, 1}, terminator}},
		{name: "positive final segment reaches the terminator code", segments: []format4Segment{{0xFF00, 0xFFFF, 1}}},
		{name: "positive maximum count of sorted single codes", segments: append(singles, terminator)},
		{name: "neutral repeated terminators cover nothing", segments: repeated(0x7FFF, terminator)},
		{name: "neutral missing glyph inside a segment", segments: []format4Segment{{10, 20, 0xFFF1}, terminator}},
		{name: "negative segment starting at the previous end", segments: []format4Segment{{10, 20, 1}, {20, 30, 1}, terminator}},
		{name: "negative exact duplicate", segments: []format4Segment{{10, 20, 1}, {10, 20, 1}, terminator}},
		{name: "negative nested segment", segments: []format4Segment{{10, 40, 1}, {20, 30, 1}, terminator}},
		{name: "negative descending segments", segments: []format4Segment{{30, 40, 1}, {10, 20, 1}, terminator}},
		{name: "negative inverted segment", segments: []format4Segment{{20, 10, 1}, terminator}},
		{name: "negative inverted first terminator", segments: []format4Segment{{0xFFFF, 0, 1}}},
		{name: "negative code after a terminator", segments: []format4Segment{terminator, {10, 20, 1}}},
		{name: "negative maximum count over the complete range", segments: repeated(0x7FFF, format4Segment{first: 0, last: 0xFFFE, delta: 1})},
		{name: "negative inverted terminators cannot hide repeated ranges", segments: hidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			checkFormat4Segments(t, tc.segments)
		})
	}
}

func FuzzFormat4SegmentsMatchIndependentOracle(f *testing.F) {
	f.Add([]byte{0, 10, 0, 20, 0, 1, 0, 21, 0, 30, 0, 1})
	f.Add([]byte{0, 10, 0, 20, 0, 1, 0, 20, 0, 30, 0, 1})
	f.Add([]byte{0xFF, 0xFF, 0, 0, 0, 1, 0, 1, 0xFF, 0xFE, 0, 1})
	f.Fuzz(func(t *testing.T, raw []byte) {
		if len(raw) > 6*64 {
			return
		}
		segments := make([]format4Segment, 0, len(raw)/6)
		for ; len(raw) >= 6; raw = raw[6:] {
			segments = append(segments, format4Segment{binary.BigEndian.Uint16(raw), binary.BigEndian.Uint16(raw[2:]), binary.BigEndian.Uint16(raw[4:])})
		}
		checkFormat4Segments(t, segments)
	})
}
