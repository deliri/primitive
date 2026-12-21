package lineio

import (
	"bytes"
	"context"
	"errors"
	"io"

	"github.com/deliri/primitive/v2027/contextstate"
	"github.com/deliri/primitive/v2027/core"
)

// LastRecordRangeRequest borrows one stable native byte window. Positional
// reads preserve the source's sequential cursor. BufferBytes controls working
// memory, not record length or total input. The caller owns source lifetime.
type LastRecordRangeRequest struct {
	Source      io.ReaderAt
	Extent      core.ByteLength
	BufferBytes core.ByteCount
}

func (r LastRecordRangeRequest) Validate() error {
	if core.IsNil(r.Source) {
		return core.ErrLineIOContract
	}
	return errors.Join(r.Extent.Validate(), r.BufferBytes.Validate())
}

// RecordRangeObservation distinguishes an observed empty window from refusal.
// An absent observation has no coordinates; a physical record is LF- or
// EOF-framed. Native read errors never manufacture an empty observation.
type RecordRangeObservation struct {
	Record  RecordRange
	Present bool
}

func (o RecordRangeObservation) Validate() error {
	if !o.Present {
		if o.Record != (RecordRange{}) {
			return core.ErrLineIOContract
		}
		return nil
	}
	if o.Record.Framing != RecordFramingLF && o.Record.Framing != RecordFramingEOF {
		return core.ErrLineIOContract
	}
	return o.Record.Validate()
}

// ObserveLastRecordRange scans backwards only as far as the preceding LF.
// It retains one fixed Go byte window and returns original byte coordinates,
// including a final LF when present. No record text or preceding population is
// copied. A file truncated beneath the admitted extent is a native refusal.
func ObserveLastRecordRange(ctx context.Context, request LastRecordRangeRequest) (observation RecordRangeObservation, resultErr error) {
	defer func() {
		if ctx != nil && (errors.Is(resultErr, context.Canceled) || errors.Is(resultErr, context.DeadlineExceeded)) {
			resultErr = errors.Join(resultErr, context.Cause(ctx))
		}
		if resultErr != nil {
			observation = RecordRangeObservation{}
		}
	}()
	if err := errors.Join(contextstate.Validate(ctx), request.Validate()); err != nil {
		return observation, err
	}
	extent, err := request.Extent.Int64()
	if err != nil {
		return observation, err
	}
	if extent == 0 {
		return RecordRangeObservation{}, nil
	}
	width, err := request.BufferBytes.Int64()
	if err != nil {
		return observation, err
	}
	window := make([]byte, min(width, extent))
	framing := RecordFramingEOF
	for end := extent; end > 0; {
		if err := contextstate.Validate(ctx); err != nil {
			return observation, err
		}
		start := max(int64(0), end-int64(len(window)))
		want := int(end - start)
		n, readErr := request.Source.ReadAt(window[:want], start)
		if err := contextstate.Validate(ctx); err != nil {
			return observation, errors.Join(err, readErr)
		}
		if n != want {
			return observation, errors.Join(core.ErrLineIOScan, readErr, io.ErrUnexpectedEOF)
		}
		if readErr != nil && readErr != io.EOF {
			return observation, errors.Join(core.ErrLineIOScan, readErr)
		}
		if end == extent && window[n-1] == '\n' {
			framing = RecordFramingLF
		}
		// The extent's own last byte ends the record; it never precedes one.
		preceding := window[:min(int64(n), extent-1-start)]
		if index := bytes.LastIndexByte(preceding, '\n'); index >= 0 {
			offset := start + int64(index)
			record, err := NewRecordRange(offset+1, extent-offset-1, framing)
			if err != nil {
				return observation, err
			}
			observation = RecordRangeObservation{Record: record, Present: true}
			return observation, errors.Join(observation.Validate(), contextstate.Validate(ctx))
		}
		end = start
	}
	record, err := NewRecordRange(0, extent, framing)
	if err != nil {
		return observation, err
	}
	observation = RecordRangeObservation{Record: record, Present: true}
	return observation, errors.Join(observation.Validate(), contextstate.Validate(ctx))
}

var _ core.Validatable = LastRecordRangeRequest{}
var _ core.Validatable = RecordRangeObservation{}
