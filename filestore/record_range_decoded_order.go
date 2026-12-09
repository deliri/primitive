package filestore

import (
	"context"
	"hash/maphash"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/lineio"
)

// RecordRangeDecodedOrder borrows the caller's decoder for one record range
// and the ordering of two decoded values. Decode must return the same value
// for the same range of the same immutable source and must have no external
// effect. Both functions keep their own product meaning.
type RecordRangeDecodedOrder[Value any] struct {
	Decode  func(context.Context, lineio.RecordSource, lineio.RecordRange) (Value, error)
	Compare func(Value, Value) (core.Comparison, error)
}

func (r RecordRangeDecodedOrder[Value]) Validate() error {
	if r.Decode == nil || r.Compare == nil {
		return core.ErrFilestoreContract
	}
	return nil
}

// CompareDecodedRecordRanges returns the comparison for one sort of one
// immutable source. The sort compares ranges inside one fixed run, then the
// heads of two runs, then neighbours. Remembering one run of decoded values
// therefore decodes a range once per run, merge pass and ordered walk instead
// of twice per comparison. Values are remembered by range alone, so another
// source or changed source bytes need their own comparison. A refused decode
// is returned with its cause and nothing is remembered for that range. Working
// memory grows with the ranges compared and stops at one run of values.
func CompareDecodedRecordRanges[Value any](r RecordRangeDecodedOrder[Value]) (func(context.Context, lineio.RecordSource, lineio.RecordRange, lineio.RecordRange) (core.Comparison, error), error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	window := newRecordRangeDecodedWindow[Value]()
	return func(ctx context.Context, source lineio.RecordSource, a, b lineio.RecordRange) (core.Comparison, error) {
		first, err := window.read(ctx, r, source, a)
		if err != nil {
			return core.ComparisonUnknown, err
		}
		second, err := window.read(ctx, r, source, b)
		if err != nil {
			return core.ComparisonUnknown, err
		}
		return r.Compare(first, second)
	}, nil
}

// A sort of a few ranges keeps a few slots. Doubling from here reaches exactly
// two slots per run entry.
const recordRangeDecodedInitialSlots = 16

type recordRangeDecodedSlot[Value any] struct {
	value   Value
	record  lineio.RecordRange
	present bool
}

// The slots are at most half full, so a probe from a range's own slot always
// ends at that range or at an empty slot. They double until they hold one run.
// A window holding one run forgets every value before it takes another.
type recordRangeDecodedWindow[Value any] struct {
	slots []recordRangeDecodedSlot[Value]
	seed  maphash.Seed
	held  int
}

func newRecordRangeDecodedWindow[Value any]() *recordRangeDecodedWindow[Value] {
	return &recordRangeDecodedWindow[Value]{slots: make([]recordRangeDecodedSlot[Value], recordRangeDecodedInitialSlots), seed: maphash.MakeSeed()}
}

func (w *recordRangeDecodedWindow[Value]) read(ctx context.Context, r RecordRangeDecodedOrder[Value], source lineio.RecordSource, record lineio.RecordRange) (Value, error) {
	slot, found := w.find(record)
	if found {
		return w.slots[slot].value, nil
	}
	value, err := r.Decode(ctx, source, record)
	if err != nil {
		var none Value
		return none, err
	}
	switch {
	case w.held == contentSortRunEntries:
		clear(w.slots)
		w.held = 0
		slot, _ = w.find(record)
	case 2*(w.held+1) > len(w.slots):
		held := w.slots
		w.slots = make([]recordRangeDecodedSlot[Value], 2*len(held))
		for _, entry := range held {
			if entry.present {
				moved, _ := w.find(entry.record)
				w.slots[moved] = entry
			}
		}
		slot, _ = w.find(record)
	}
	w.slots[slot] = recordRangeDecodedSlot[Value]{value: value, record: record, present: true}
	w.held++
	return value, nil
}

// find probes from the range's own slot to the range or the first empty slot.
// Records of one length start at evenly spaced offsets; Go's seeded hash
// spreads them over the slots as chance would.
func (w *recordRangeDecodedWindow[Value]) find(record lineio.RecordRange) (uint64, bool) {
	slot := maphash.Comparable(w.seed, record) % uint64(len(w.slots))
	for ; w.slots[slot].present; slot = (slot + 1) % uint64(len(w.slots)) {
		if w.slots[slot].record == record {
			return slot, true
		}
	}
	return slot, false
}
