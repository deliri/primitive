package runprotocol

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"iter"
	"unicode"

	"github.com/deliri/primitive/v2026/contextstate"
	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/lineio"
)

// GoFuzzSignalRecord observes independent native marker positions. Zero ranges
// mean absence. Consumers choose precedence; no rendered text is authority.
type GoFuzzSignalRecord struct {
	Record        lineio.RecordRange
	Panic         lineio.RecordRange
	Deadline      lineio.RecordRange
	FailureHeader lineio.RecordRange
	FailingInput  lineio.RecordRange
	RerunHeader   lineio.RecordRange
	ReplayCommand lineio.RecordRange
	BuildHeader   lineio.RecordRange
}

func (r GoFuzzSignalRecord) Validate() error {
	base, whole, err := r.Record.Coordinates()
	if err != nil {
		return err
	}

	lengths := [...]int64{int64(len("panic:")), int64(len("context deadline exceeded")), int64(len("--- FAIL:")), int64(len("failing input")), int64(len("to re-run:")), int64(len("go test ")), int64(len("# "))}
	for i, span := range [...]lineio.RecordRange{r.Panic, r.Deadline, r.FailureHeader, r.FailingInput, r.RerunHeader, r.ReplayCommand, r.BuildHeader} {
		if span == (lineio.RecordRange{}) {
			continue
		}
		start, size, spanErr := span.Coordinates()
		if spanErr != nil {
			return spanErr
		}

		if size != lengths[i] || span.Framing != lineio.RecordFramingOpaque || start < base || start-base > whole-size {
			return core.ErrGoToolchainContract
		}
	}
	return nil
}

type GoFuzzSignalSourceRequest struct{ Source lineio.RecordSource }

func (r GoFuzzSignalSourceRequest) Validate() error {
	if core.ReaderIsNil(r.Source) {
		return core.ErrGoToolchainContract
	}
	return nil
}

// GoFuzzSignalRecords consumes complete physical records with fixed working
// memory. Standard buffered reads and byte searches own marker observations.
// Native source completion is required before callers can seal facts.
func GoFuzzSignalRecords(ctx context.Context, request GoFuzzSignalSourceRequest) iter.Seq2[GoFuzzSignalRecord, error] {
	return func(yield func(GoFuzzSignalRecord, error) bool) {
		if err := errors.Join(contextstate.Validate(ctx), request.Validate()); err != nil {
			yield(GoFuzzSignalRecord{}, goFuzzSignalRefusal(ctx, err))
			return
		}
		buffer, err := core.NewByteCount(goFuzzRecordFrameBufferBytes)
		if err != nil {
			yield(GoFuzzSignalRecord{}, goFuzzSignalRefusal(ctx, err))
			return
		}
		for record, err := range lineio.RecordRanges(ctx, lineio.RecordRangeRequest{Source: request.Source, BufferBytes: buffer}) {
			if err != nil {
				yield(GoFuzzSignalRecord{}, goFuzzSignalRefusal(ctx, err))
				return
			}
			observation, observationErr := readGoFuzzSignalRecord(ctx, request.Source, record)
			if observationErr != nil {
				yield(GoFuzzSignalRecord{}, goFuzzSignalRefusal(ctx, observationErr))
				return
			}
			if err := errors.Join(observation.Validate(), contextstate.Validate(ctx)); err != nil {
				yield(GoFuzzSignalRecord{}, goFuzzSignalRefusal(ctx, err))
				return
			}
			if !yield(observation, nil) {
				return
			}
		}
	}
}
func (GoFuzzSignalRecord) runProtocolSealedProjection()           {}
func (GoFuzzSignalSourceRequest) runProtocolInternalFlowCarrier() {}

func goFuzzSignalRefusal(ctx context.Context, cause error) error {
	if ctx == nil {
		return errors.Join(cause, core.ErrNilContext)
	}
	return errors.Join(cause, context.Cause(ctx))
}

// Read the physical record once after framing. Leading whitespace contributes
// only its native offset. The fixed overlap preserves markers across reads.
func readGoFuzzSignalRecord(ctx context.Context, source lineio.RecordSource, record lineio.RecordRange) (GoFuzzSignalRecord, error) {
	offset, length, extentErr := record.Coordinates()
	if extentErr != nil {
		return GoFuzzSignalRecord{}, extentErr
	}
	guard := &goFuzzFrameSource{ctx: ctx, source: io.NewSectionReader(source, offset, length)}
	reader := goFuzzSpanReader(guard, length)
	consumed, err := skipGoFuzzWhitespace(reader)
	if err == io.EOF {
		if refusal := guard.finishSignalRecord(consumed, length); refusal != nil {
			return GoFuzzSignalRecord{}, refusal
		}
		return GoFuzzSignalRecord{Record: record}, nil
	}
	if err != nil {
		return GoFuzzSignalRecord{}, errors.Join(err, guard.readErr)
	}
	observation, prefixErr := readGoFuzzSignalPrefixes(reader, record, offset+consumed)
	if prefixErr != nil {
		return GoFuzzSignalRecord{}, errors.Join(prefixErr, guard.readErr)
	}
	if scanErr := guard.readSignalWindows(reader, &observation, goFuzzMetricSpan{offset: offset + consumed, bytes: length - consumed}); scanErr != nil {
		return GoFuzzSignalRecord{}, scanErr
	}
	return observation, nil
}

func skipGoFuzzWhitespace(reader *bufio.Reader) (int64, error) {
	var consumed int64
	for {
		value, width, err := reader.ReadRune()
		if err != nil {
			return consumed, err
		}
		if !unicode.IsSpace(value) {
			return consumed, reader.UnreadRune()
		}
		consumed += int64(width)
	}
}

func (guard *goFuzzFrameSource) finishSignalRecord(consumed, length int64) error {
	if refusal := errors.Join(guard.readErr, contextstate.Validate(guard.ctx)); refusal != nil {
		return refusal
	}
	if consumed != length {
		return io.ErrUnexpectedEOF
	}
	return nil
}

func (guard *goFuzzFrameSource) readSignalWindows(reader *bufio.Reader, observation *GoFuzzSignalRecord, span goFuzzMetricSpan) error {
	var consumed int64
	const overlap = len(goTestSyntaxContextDeadlineExceededText) - 1
	var buffer [32768 + overlap]byte
	carry, empty := 0, 0
	for {
		n, readErr := reader.Read(buffer[carry:])
		if n < 0 || int64(n) > min(int64(len(buffer)-carry), span.bytes-consumed) {
			return errors.Join(core.ErrGoToolchainOutput, readErr, guard.readErr)
		}
		if n > 0 {
			empty = 0
			window := buffer[:carry+n]
			if windowErr := observeGoFuzzSignalWindow(observation, window, span.offset+consumed-int64(carry)); windowErr != nil {
				return windowErr
			}

			consumed += int64(n)
			carry = min(overlap, len(window))
			copy(buffer[:carry], window[len(window)-carry:])
		} else if readErr == nil {
			empty++
			if empty == core.ReaderConsecutiveEmptyReadMaximum {
				return io.ErrNoProgress
			}
		}
		if readErr == io.EOF {
			return guard.finishSignalRecord(consumed, span.bytes)
		}
		if readErr != nil {
			return errors.Join(readErr, guard.readErr, contextstate.Validate(guard.ctx))
		}
	}
}

func readGoFuzzSignalPrefixes(reader *bufio.Reader, record lineio.RecordRange, prefixOffset int64) (GoFuzzSignalRecord, error) {
	observation := GoFuzzSignalRecord{Record: record}
	prefix, peekErr := reader.Peek(len("to re-run:"))
	if peekErr != nil && peekErr != io.EOF {
		return GoFuzzSignalRecord{}, peekErr
	}
	var foldedPrefix [len("to re-run:")]byte
	foldGoFuzzASCII(foldedPrefix[:], prefix)
	targets := [...]*lineio.RecordRange{&observation.FailureHeader, &observation.RerunHeader, &observation.ReplayCommand, &observation.BuildHeader}
	for index, literal := range [...]string{"--- FAIL:", "to re-run:", "go test ", "# "} {
		candidate := prefix
		if index == 1 {
			candidate = foldedPrefix[:len(prefix)]
		}
		if !bytes.HasPrefix(candidate, []byte(literal)) {
			continue
		}
		marker, err := lineio.NewRecordRange(prefixOffset, int64(len(literal)), lineio.RecordFramingOpaque)
		if err != nil {
			return GoFuzzSignalRecord{}, err
		}
		*targets[index] = marker
	}
	return observation, nil
}

func foldGoFuzzASCII(dst, src []byte) {
	for index, value := range src {
		if value >= 'A' && value <= 'Z' {
			value += 'a' - 'A'
		}
		dst[index] = value
	}
}

func neutralGoFuzzSignalWindow(window []byte) bool {
	return len(window) >= goFuzzSpanReaderMaximumBytes && !bytes.Contains(window, []byte("panic:")) &&
		bytes.IndexByte(window, 'c') < 0 && bytes.IndexByte(window, 'C') < 0 &&
		bytes.IndexByte(window, 'f') < 0 && bytes.IndexByte(window, 'F') < 0
}

func observeGoFuzzSignalWindow(observation *GoFuzzSignalRecord, window []byte, offset int64) error {
	if neutralGoFuzzSignalWindow(window) {
		return nil
	}
	var folded [32768 + len(goTestSyntaxContextDeadlineExceededText) - 1]byte
	foldGoFuzzASCII(folded[:], window)
	first := func(destination *lineio.RecordRange, data []byte, literal string) error {
		if *destination != (lineio.RecordRange{}) {
			return nil
		}
		position := bytes.Index(data, []byte(literal))
		if position < 0 {
			return nil
		}
		marker, err := lineio.NewRecordRange(offset+int64(position), int64(len(literal)), lineio.RecordFramingOpaque)
		if err != nil {
			return err
		}
		*destination = marker
		return nil
	}
	if err := first(&observation.Panic, window, "panic:"); err != nil {
		return err
	}
	if err := first(&observation.Deadline, folded[:len(window)], goTestSyntaxContextDeadlineExceededText); err != nil {
		return err
	}
	return first(&observation.FailingInput, folded[:len(window)], "failing input")
}
