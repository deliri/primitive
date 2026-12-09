package filestore_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/bits"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/filestore"
	"github.com/deliri/primitive/v2026/lineio"
)

const decodedOrderRecordBytes = 9

// decodedOrderFixture writes one fixed-width key per line and counts every
// decode by the record's arrival ordinal.
type decodedOrderFixture struct {
	source  *os.File
	keys    []int
	decodes []int
}

func newDecodedOrderFixture(t testing.TB, keys []int) *decodedOrderFixture {
	t.Helper()
	source, err := os.Create(filepath.Join(t.TempDir(), "source"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := source.Close(); err != nil {
			t.Errorf("close source: %v", err)
		}
	})
	var text []byte
	for _, key := range keys {
		text = fmt.Appendf(text, "%08d\n", key)
	}
	if _, err := source.Write(text); err != nil {
		t.Fatal(err)
	}
	if _, err := source.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	return &decodedOrderFixture{source: source, keys: keys, decodes: make([]int, len(keys))}
}

func (f *decodedOrderFixture) decode(_ context.Context, source lineio.RecordSource, record lineio.RecordRange) (int, error) {
	var text [decodedOrderRecordBytes - 1]byte
	if _, err := source.ReadAt(text[:], int64(record.Offset)); err != nil {
		return 0, err
	}
	f.decodes[int(record.Offset)/decodedOrderRecordBytes]++
	return strconv.Atoi(string(text[:]))
}

func (f *decodedOrderFixture) total() int {
	total := 0
	for _, count := range f.decodes {
		total += count
	}
	return total
}

func (f *decodedOrderFixture) record(t testing.TB, ordinal int) lineio.RecordRange {
	t.Helper()
	length, err := core.NewByteLength(decodedOrderRecordBytes)
	if err != nil {
		t.Fatal(err)
	}
	return lineio.RecordRange{Offset: lineio.SourceByteOffset(ordinal * decodedOrderRecordBytes), Bytes: length, Framing: lineio.RecordFramingLF}
}

func compareDecodedOrderKeys(a, b int) (core.Comparison, error) {
	switch {
	case a < b:
		return core.ComparisonLess, nil
	case a > b:
		return core.ComparisonGreater, nil
	}
	return core.ComparisonEqual, nil
}

func TestDecodedRecordOrderSortsStablyAndDecodesEachRangeOncePerPass(t *testing.T) {
	t.Parallel()
	const run = 4096
	for _, count := range []int{0, 1, 2, run - 1, run, run + 1, 2 * run, 2*run + 1, 5 * run, 5*run + 17} {
		t.Run(strconv.Itoa(count), func(t *testing.T) {
			t.Parallel()
			keys := make([]int, count)
			for arrival := range keys {
				// Every key arrives three times, far apart, so ties cross runs.
				keys[arrival] = arrival * 7919 % max(count, 1) / 3
			}
			fixture := newDecodedOrderFixture(t, keys)
			compare, err := filestore.CompareDecodedRecordRanges(filestore.RecordRangeDecodedOrder[int]{Decode: fixture.decode, Compare: compareDecodedOrderKeys})
			if err != nil {
				t.Fatal(err)
			}
			parent, err := core.ParseAbsolutePath(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			var got []int
			observation, err := filestore.SortRecordStream(t.Context(), filestore.RecordRangeStreamRequest{Parent: parent, Source: fixture.source, Compare: compare, Visit: func(record lineio.RecordRange) error {
				got = append(got, int(record.Offset)/decodedOrderRecordBytes)
				return nil
			}})
			if err != nil || observation.Records != uint64(count) {
				t.Fatalf("sort observed %+v with error %v, want %d records", observation, err, count)
			}
			// The oracle orders the authored keys and pins ties to arrival.
			want := make([]int, count)
			for arrival := range want {
				want[arrival] = arrival
			}
			slices.SortStableFunc(want, func(a, b int) int { return keys[a] - keys[b] })
			if !slices.Equal(got, want) {
				t.Fatalf("sorted arrivals differ from the stable key order for %d records", count)
			}
			runs := (count + run - 1) / run
			merges := 0
			if runs > 1 {
				merges = bits.Len(uint(runs - 1))
			}
			// One decode per record in its run, in every merge pass and in both
			// ordered walks. A merge pass may decode one waiting head again
			// each time a full window forgets.
			limit := count*(3+merges) + merges*(count/run+1)
			if total := fixture.total(); total > limit {
				t.Fatalf("the sort decoded %d times for %d records, want at most %d", total, count, limit)
			}
		})
	}
}

func TestDecodedRecordOrderDecodesEachRangeOnceHoweverItIsPaired(t *testing.T) {
	t.Parallel()
	fixture := newDecodedOrderFixture(t, []int{30, 10, 20})
	compare, err := filestore.CompareDecodedRecordRanges(filestore.RecordRangeDecodedOrder[int]{Decode: fixture.decode, Compare: compareDecodedOrderKeys})
	if err != nil {
		t.Fatal(err)
	}
	for _, pair := range []struct {
		a, b int
		want core.Comparison
	}{
		{a: 0, b: 1, want: core.ComparisonGreater},
		{a: 1, b: 2, want: core.ComparisonLess},
		{a: 2, b: 0, want: core.ComparisonLess},
		{a: 0, b: 2, want: core.ComparisonGreater},
		{a: 1, b: 1, want: core.ComparisonEqual},
	} {
		got, err := compare(t.Context(), fixture.source, fixture.record(t, pair.a), fixture.record(t, pair.b))
		if err != nil || got != pair.want {
			t.Fatalf("compare(%d, %d) = %v with error %v, want %v", pair.a, pair.b, got, err, pair.want)
		}
	}
	if want := []int{1, 1, 1}; !slices.Equal(fixture.decodes, want) {
		t.Fatalf("decodes per record = %v, want %v", fixture.decodes, want)
	}
}

// A range compared with itself is decoded once, also when it is the range that
// makes a full window forget. Thirty-two full windows pass through here.
func TestDecodedRecordOrderRemembersTheRangeThatFillsTheWindow(t *testing.T) {
	t.Parallel()
	const run = 4096
	fixture := newDecodedOrderFixture(t, make([]int, 32*run+1))
	compare, err := filestore.CompareDecodedRecordRanges(filestore.RecordRangeDecodedOrder[int]{Decode: fixture.decode, Compare: compareDecodedOrderKeys})
	if err != nil {
		t.Fatal(err)
	}
	for ordinal := range fixture.keys {
		record := fixture.record(t, ordinal)
		if got, err := compare(t.Context(), fixture.source, record, record); err != nil || got != core.ComparisonEqual {
			t.Fatalf("compare(%d, %d) = %v with error %v, want equal", ordinal, ordinal, got, err)
		}
		if fixture.decodes[ordinal] != 1 {
			t.Fatalf("record %d was decoded %d times in one comparison with itself, want once", ordinal, fixture.decodes[ordinal])
		}
	}
}

// Every growth of the window must carry the values it already holds: one
// whole run compared twice is decoded once.
func TestDecodedRecordOrderRemembersOneWholeRun(t *testing.T) {
	t.Parallel()
	const run = 4096
	fixture := newDecodedOrderFixture(t, make([]int, run))
	compare, err := filestore.CompareDecodedRecordRanges(filestore.RecordRangeDecodedOrder[int]{Decode: fixture.decode, Compare: compareDecodedOrderKeys})
	if err != nil {
		t.Fatal(err)
	}
	for pass := range 2 {
		for ordinal := range fixture.keys {
			record := fixture.record(t, ordinal)
			if got, err := compare(t.Context(), fixture.source, record, record); err != nil || got != core.ComparisonEqual {
				t.Fatalf("pass %d compare(%d, %d) = %v with error %v, want equal", pass, ordinal, ordinal, got, err)
			}
		}
	}
	for ordinal, count := range fixture.decodes {
		if count != 1 {
			t.Fatalf("record %d was decoded %d times in two passes over one run, want once", ordinal, count)
		}
	}
}

func TestDecodedRecordOrderReturnsADecodeRefusalAndRemembersNothingForThatRange(t *testing.T) {
	t.Parallel()
	fixture := newDecodedOrderFixture(t, []int{30, 10, 20})
	refusal := errors.New("authored decode refusal")
	refused := 1
	attempts := make([]int, len(fixture.keys))
	compare, err := filestore.CompareDecodedRecordRanges(filestore.RecordRangeDecodedOrder[int]{
		Decode: func(ctx context.Context, source lineio.RecordSource, record lineio.RecordRange) (int, error) {
			ordinal := int(record.Offset) / decodedOrderRecordBytes
			attempts[ordinal]++
			if ordinal == refused {
				return 77, refusal
			}
			return fixture.decode(ctx, source, record)
		},
		Compare: compareDecodedOrderKeys,
	})
	if err != nil {
		t.Fatal(err)
	}
	// The second operand refuses after the first was decoded.
	if got, err := compare(t.Context(), fixture.source, fixture.record(t, 0), fixture.record(t, 1)); !errors.Is(err, refusal) || got != core.ComparisonUnknown {
		t.Fatalf("compare with a refused second range = %v with error %v, want unknown with the refusal", got, err)
	}
	// The first operand refuses, so the second is never decoded.
	if got, err := compare(t.Context(), fixture.source, fixture.record(t, 1), fixture.record(t, 2)); !errors.Is(err, refusal) || got != core.ComparisonUnknown {
		t.Fatalf("compare with a refused first range = %v with error %v, want unknown with the refusal", got, err)
	}
	if want := []int{1, 2, 0}; !slices.Equal(attempts, want) {
		t.Fatalf("decode attempts after two refusals = %v, want %v", attempts, want)
	}
	// Once the range decodes, its own value is compared, never the refused one.
	refused = -1
	if got, err := compare(t.Context(), fixture.source, fixture.record(t, 0), fixture.record(t, 1)); err != nil || got != core.ComparisonGreater {
		t.Fatalf("compare after the refusal ended = %v with error %v, want greater", got, err)
	}
	if want := []int{1, 3, 0}; !slices.Equal(attempts, want) {
		t.Fatalf("decode attempts after the refusal ended = %v, want %v", attempts, want)
	}
}

func TestDecodedRecordOrderReturnsTheComparisonRefusal(t *testing.T) {
	t.Parallel()
	fixture := newDecodedOrderFixture(t, []int{30, 10})
	refusal := errors.New("authored comparison refusal")
	compare, err := filestore.CompareDecodedRecordRanges(filestore.RecordRangeDecodedOrder[int]{Decode: fixture.decode, Compare: func(a, b int) (core.Comparison, error) {
		if a != 30 || b != 10 {
			t.Errorf("compared %d and %d, want the decoded 30 and 10", a, b)
		}
		return core.ComparisonUnknown, refusal
	}})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := compare(t.Context(), fixture.source, fixture.record(t, 0), fixture.record(t, 1)); !errors.Is(err, refusal) || got != core.ComparisonUnknown {
		t.Fatalf("compare = %v with error %v, want unknown with the refusal", got, err)
	}
}

func TestDecodedRecordOrderRefusesAMissingFunction(t *testing.T) {
	t.Parallel()
	fixture := newDecodedOrderFixture(t, nil)
	for _, order := range []filestore.RecordRangeDecodedOrder[int]{
		{},
		{Decode: fixture.decode},
		{Compare: compareDecodedOrderKeys},
	} {
		compare, err := filestore.CompareDecodedRecordRanges(order)
		if !errors.Is(err, core.ErrFilestoreContract) || compare != nil {
			t.Fatalf("order with decode %t and compare %t returned comparison %t with error %v, want the filestore contract refusal", order.Decode != nil, order.Compare != nil, compare != nil, err)
		}
	}
}
