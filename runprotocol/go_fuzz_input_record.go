package runprotocol

import (
	"context"
	"errors"
	"iter"
	"regexp"

	"github.com/deliri/primitive/v2026/contextstate"
	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/lineio"
)

// GoFuzzInputRecord retains source coordinates, never a path list or a copied
// physical record. The source remains borrowed from the caller's native scope.
type GoFuzzInputRecord struct {
	record lineio.RecordRange
	path   lineio.RecordRange
}

func (r GoFuzzInputRecord) Record() lineio.RecordRange { return r.record }
func (r GoFuzzInputRecord) Path() lineio.RecordRange   { return r.path }
func (r GoFuzzInputRecord) Validate() error {
	base, whole, recordErr := r.record.Coordinates()
	start, size, pathErr := r.path.Coordinates()
	if err := errors.Join(recordErr, pathErr); err != nil {
		return err
	}
	if r.path.Framing != lineio.RecordFramingOpaque || start < base || start-base > whole-size {
		return core.ErrGoToolchainContract
	}
	return nil
}

type GoFuzzInputSourceRequest struct{ Source lineio.RecordSource }

func (r GoFuzzInputSourceRequest) Validate() error {
	if core.ReaderIsNil(r.Source) {
		return core.ErrGoToolchainContract
	}
	return nil
}

// GoFuzzInputRecords reads every physical record without a flow quota. Go's
// regexp RuneReader supplies marker positions; native trims preserve exact
// path bytes. Empty markers are neutral. A late source refusal stays a refusal.
func GoFuzzInputRecords(ctx context.Context, request GoFuzzInputSourceRequest) iter.Seq2[GoFuzzInputRecord, error] {
	return func(yield func(GoFuzzInputRecord, error) bool) {
		if err := errors.Join(contextstate.Validate(ctx), request.Validate()); err != nil {
			yield(GoFuzzInputRecord{}, err)
			return
		}
		buffer, err := core.NewByteCount(goFuzzRecordFrameBufferBytes)
		if err != nil {
			yield(GoFuzzInputRecord{}, err)
			return
		}
		marker := regexp.MustCompile(`[fF][aA][iI][lL][iI][nN][gG] [iI][nN][pP][uU][tT]`)
		written := regexp.MustCompile(`[wW][rR][iI][tT][tT][eE][nN] [tT][oO]`)
		for record, err := range lineio.RecordRanges(ctx, lineio.RecordRangeRequest{Source: request.Source, BufferBytes: buffer}) {
			if err != nil {
				yield(GoFuzzInputRecord{}, err)
				return
			}
			offset, length, extentErr := record.Coordinates()
			if extentErr != nil {
				yield(GoFuzzInputRecord{}, extentErr)
				return
			}
			span := goFuzzMetricSpan{offset: offset, bytes: length}
			match, matchErr := matchGoFuzzInputMarker(ctx, request.Source, span, marker)
			if matchErr != nil {
				yield(GoFuzzInputRecord{}, matchErr)
				return
			}
			if len(match) == 0 {
				continue
			}
			span.offset += int64(match[1])
			span.bytes -= int64(match[1])
			match, matchErr = goFuzzMetricMatch(ctx, request.Source, span, written)
			if matchErr != nil {
				yield(GoFuzzInputRecord{}, matchErr)
				return
			}
			if len(match) > 0 {
				span.offset += int64(match[1])
				span.bytes -= int64(match[1])
			}
			span, matchErr = goFuzzMetricTrimmed(ctx, request.Source, span, goFuzzMetricTrimWhitespace)
			if matchErr != nil {
				yield(GoFuzzInputRecord{}, matchErr)
				return
			}
			if span.bytes == 0 {
				continue
			}
			path, matchErr := lineio.NewRecordRange(span.offset, span.bytes, lineio.RecordFramingOpaque)
			if matchErr != nil {
				yield(GoFuzzInputRecord{}, matchErr)
				return
			}
			observation := GoFuzzInputRecord{record: record, path: path}
			if validationErr := observation.Validate(); validationErr != nil {
				yield(GoFuzzInputRecord{}, validationErr)
				return
			}
			if !yield(observation, nil) {
				return
			}
		}
	}
}

func matchGoFuzzInputMarker(ctx context.Context, source lineio.RecordSource, span goFuzzMetricSpan, marker *regexp.Regexp) ([]int, error) {
	if span.bytes > goFuzzSpanReaderMaximumBytes {
		hints, err := goFuzzMetricRecordHints(ctx, source, span)
		if err != nil || !hints[goFuzzMetricHintFailing] {
			return nil, err
		}
	}
	return goFuzzMetricMatch(ctx, source, span, marker)
}

func (GoFuzzInputRecord) runProtocolSealedProjection()           {}
func (GoFuzzInputSourceRequest) runProtocolInternalFlowCarrier() {}
