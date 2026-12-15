package lineio_test

import (
	"errors"
	"math"
	"testing"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/lineio"
)

func TestRecordCoordinatesPreserveNativeEndpoints(t *testing.T) {
	t.Parallel()
	for _, frame := range []lineio.RecordFraming{lineio.RecordFramingLF, lineio.RecordFramingEOF, lineio.RecordFramingOpaque} {
		for _, pair := range [][2]int64{{0, 1}, {7, 19}, {0, math.MaxInt64}, {math.MaxInt64 - 1, 1}} {
			r, err := lineio.NewRecordRange(pair[0], pair[1], frame)
			if err != nil || r.Framing != frame || uint64(r.Offset) != uint64(pair[0]) || r.Bytes.Uint64() != uint64(pair[1]) {
				t.Fatalf("range %v framing %d = %+v, %v", pair, frame, r, err)
			}
			offset, length, err := r.Coordinates()
			if offset != pair[0] || length != pair[1] || err != nil {
				t.Fatalf("coordinates %v = %d, %d, %v", pair, offset, length, err)
			}
		}
	}
	for _, row := range []struct {
		want   error
		offset int64
		length int64
	}{
		{offset: -1, length: 1, want: core.ErrNumericOverflow}, {offset: 0, length: -1, want: core.ErrNumericOverflow}, {offset: 0, length: 0, want: core.ErrLineIOContract},
		{offset: 1, length: math.MaxInt64, want: core.ErrLineIOContract}, {offset: math.MaxInt64, length: 1, want: core.ErrLineIOContract},
	} {
		r, err := lineio.NewRecordRange(row.offset, row.length, lineio.RecordFramingOpaque)
		if !errors.Is(err, row.want) || r != (lineio.RecordRange{}) {
			t.Errorf("%d+%d produced %+v, %v, want empty and %v", row.offset, row.length, r, err, row.want)
		}
	}
	one, err := core.NewByteLength(1)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range []lineio.RecordRange{
		{Offset: math.MaxUint64, Bytes: one, Framing: lineio.RecordFramingEOF},
		{Offset: math.MaxInt64, Bytes: one, Framing: lineio.RecordFramingLF},
		{Offset: 1, Framing: lineio.RecordFramingOpaque},
		{Offset: 1, Bytes: one, Framing: lineio.RecordFramingUnknown},
	} {
		offset, length, err := r.Coordinates()
		if err == nil || offset != 0 || length != 0 || r.Validate() == nil {
			t.Errorf("forged range %+v returned %d, %d, %v", r, offset, length, err)
		}
	}
}
