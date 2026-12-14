package runprotocol

import (
	"bufio"
	"context"
	"errors"
	"io"
	"iter"
	"math"
	"unicode"
	"unicode/utf8"

	"github.com/deliri/primitive/v2026/contextstate"
	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/lineio"
)

// GoBenchmarkRecordSource lends a seekable native source. ReaderAt admits
// individual field ranges without retaining a line; the caller owns lifetime.
// A source must present the same bytes through Read and ReadAt.
type GoBenchmarkRecordSource interface {
	io.ReadSeeker
	io.ReaderAt
}

// GoBenchmarkSourceRequest selects a source from its current native offset.
// No line, token, record-count or stream-size quota applies.
type GoBenchmarkSourceRequest struct{ Source GoBenchmarkRecordSource }

// Validate refuses a missing source.
func (r GoBenchmarkSourceRequest) Validate() error {
	if core.ReaderIsNil(r.Source) {
		return core.ErrGoToolchainContract
	}
	return nil
}

// GoBenchmarkSourceExtent is the exact original record range, including its
// framing bytes. Native ranges can be copied or replayed without line buffers.
type GoBenchmarkSourceExtent struct {
	Offset lineio.SourceByteOffset
	Bytes  core.ByteLength
}

func newGoBenchmarkSourceExtent(offset, size int64) (GoBenchmarkSourceExtent, error) {
	if offset < 0 || size < 0 || offset > math.MaxInt64-size {
		return GoBenchmarkSourceExtent{}, core.ErrGoToolchainOutput
	}
	length, err := core.NewByteLength(uint64(size))
	if err != nil {
		return GoBenchmarkSourceExtent{}, err
	}
	return GoBenchmarkSourceExtent{Offset: lineio.SourceByteOffset(offset), Bytes: length}, nil
}

// Validate checks native source-coordinate representability.
func (s GoBenchmarkSourceExtent) Validate() error {
	_, _, err := s.coordinates()
	return err
}

// A benchmark may describe an empty span. Physical line records may not.
func (s GoBenchmarkSourceExtent) coordinates() (int64, int64, error) {
	offset, err := core.CheckedInt64FromUint64(uint64(s.Offset))
	if err != nil {
		return 0, 0, err
	}
	size, err := s.Bytes.Int64()
	if err != nil {
		return 0, 0, err
	}
	if offset > math.MaxInt64-size {
		return 0, 0, core.ErrGoToolchainOutput
	}
	return offset, size, nil
}

// GoBenchmarkRecords scans native Go rows with fixed working buffers. Names
// remain exact source ranges. No admitted name, numeric field or unknown unit
// retains source-sized text.
// Complete malformed rows yield Refused observations and preserve their exact
// range. Read failures return errors and end the sequence. Each source range
// remains readable inside the caller's native scope.
func GoBenchmarkRecords(ctx context.Context, request GoBenchmarkSourceRequest) iter.Seq2[GoBenchmarkSourceRecord, error] {
	return func(yield func(GoBenchmarkSourceRecord, error) bool) {
		if err := errors.Join(contextstate.Validate(ctx), request.Validate()); err != nil {
			yield(GoBenchmarkSourceRecord{}, err)
			return
		}
		offset, err := request.Source.Seek(0, io.SeekCurrent)
		if err != nil || offset < 0 {
			yield(GoBenchmarkSourceRecord{}, errors.Join(core.ErrGoToolchainOutput, err))
			return
		}
		input := goBenchmarkSourceReader{ctx: ctx, source: request.Source}
		cursor := goBenchmarkFieldCursor{ctx: ctx, source: request.Source, buffer: bufio.NewReader(&input), offset: offset}
		for {
			start := cursor.offset
			record, recordErr := readGoBenchmarkSourceRecord(&cursor)
			if recordErr == nil && record.Presence == GoBenchmarkRecordRefused {
				for !cursor.ended {
					if _, _, drainErr := cursor.nextField(); drainErr != nil {
						recordErr = drainErr
						break
					}
				}
				if recordErr == nil {
					record, recordErr = sourceGoBenchmarkRecord(&cursor, start, GoBenchmarkSourceRecord{Presence: GoBenchmarkRecordRefused})
				}
			}
			if recordErr == io.EOF {
				return
			}
			if recordErr != nil {
				yield(GoBenchmarkSourceRecord{}, recordErr)
				return
			}
			// A buffered read can supply the complete row and a simultaneous
			// native failure. The observed error owns admission even before
			// bufio needs another read to expose its deferred error.
			if refusal := errors.Join(input.readErr, contextstate.Validate(ctx), context.Cause(ctx)); refusal != nil {
				yield(GoBenchmarkSourceRecord{}, refusal)
				return
			}
			if !yield(record, nil) {
				return
			}
		}
	}
}

type goBenchmarkSourceReader struct {
	ctx     context.Context
	source  io.Reader
	readErr error
}

func (r *goBenchmarkSourceReader) Read(destination []byte) (int, error) {
	if err := contextstate.Validate(r.ctx); err != nil {
		r.readErr = errors.Join(r.readErr, err)
		return 0, err
	}
	n, err := r.source.Read(destination)
	if n < 0 || n > len(destination) {
		r.readErr = errors.Join(core.ErrGoToolchainOutput, bufio.ErrBadReadCount, err)
		return 0, r.readErr
	}
	if observed := contextstate.Validate(r.ctx); observed != nil {
		r.readErr = errors.Join(observed, err)
		return n, r.readErr
	}
	if err != nil && err != io.EOF {
		err = errors.Join(core.ErrGoToolchainOutput, err)
		r.readErr = err
	}
	return n, err
}

type goBenchmarkFieldCursor struct {
	ctx    context.Context
	source GoBenchmarkRecordSource
	buffer *bufio.Reader
	offset int64
	ended  bool
}
type goBenchmarkFieldSpan struct{ offset, length int64 }

func (c *goBenchmarkFieldCursor) readRune() (rune, int, error) {
	if err := contextstate.Validate(c.ctx); err != nil {
		return 0, 0, err
	}
	value, size, err := c.buffer.ReadRune()
	if observed := contextstate.Validate(c.ctx); observed != nil {
		return 0, 0, errors.Join(observed, err)
	}
	if err != nil && err != io.EOF {
		return 0, 0, errors.Join(core.ErrGoToolchainOutput, err)
	}
	if size < 0 || c.offset > math.MaxInt64-int64(size) {
		return 0, 0, core.ErrGoToolchainOutput
	}
	c.offset += int64(size)
	return value, size, err
}

func (c *goBenchmarkFieldCursor) nextField() (goBenchmarkFieldSpan, bool, error) {
	if c.ended {
		return goBenchmarkFieldSpan{}, false, nil
	}
	var field goBenchmarkFieldSpan
	for {
		value, size, err := c.readRune()
		if err == io.EOF {
			c.ended = true
			return field, field.length > 0, nil
		}
		if err != nil {
			return goBenchmarkFieldSpan{}, false, err
		}
		if value == '\n' {
			c.ended = true
			return field, field.length > 0, nil
		}
		if unicode.IsSpace(value) {
			if field.length != 0 {
				return field, true, nil
			}
			continue
		}
		if field.length == 0 {
			field.offset = c.offset - int64(size)
		}
		field.length += int64(size)
	}
}

func (c *goBenchmarkFieldCursor) fieldReader(field goBenchmarkFieldSpan) *goBenchmarkSourceReader {
	return &goBenchmarkSourceReader{ctx: c.ctx, source: io.NewSectionReader(c.source, field.offset, field.length)}
}

func (c *goBenchmarkFieldCursor) smallField(field goBenchmarkFieldSpan) ([9]byte, error) {
	var text [9]byte
	if field.length < 0 || field.length > int64(len(text)) {
		return text, core.ErrGoToolchainOutput
	}
	source := c.fieldReader(field)
	_, err := io.ReadFull(source, text[:int(field.length)])
	if err = errors.Join(err, source.readErr); err != nil {
		return [9]byte{}, errors.Join(core.ErrGoToolchainOutput, err)
	}
	return text, nil
}

func (c *goBenchmarkFieldCursor) metricUnit(field goBenchmarkFieldSpan) (GoBenchmarkMetricFields, error) {
	if field.length != 4 && field.length != 5 && field.length != 9 {
		return GoBenchmarkMetricFieldsNone, nil
	}
	text, err := c.smallField(field)
	if err != nil {
		return GoBenchmarkMetricFieldsNone, err
	}
	return goBenchmarkUnit(text[:int(field.length)]), nil
}

func (c *goBenchmarkFieldCursor) admittedName(field goBenchmarkFieldSpan) (GoBenchmarkRecordPresence, error) {
	if field.length < 9 {
		return GoBenchmarkRecordAbsent, nil
	}
	var prefix [9]byte
	prefixSource := c.fieldReader(goBenchmarkFieldSpan{offset: field.offset, length: 9})
	_, err := io.ReadFull(prefixSource, prefix[:])
	if err = errors.Join(err, prefixSource.readErr); err != nil {
		return GoBenchmarkRecordUnknown, errors.Join(core.ErrGoToolchainOutput, err)
	}
	if string(prefix[:9]) != "Benchmark" {
		return GoBenchmarkRecordAbsent, nil
	}
	nameSource := c.fieldReader(field)
	source := bufio.NewReader(nameSource)
	for {
		value, size, runeErr := source.ReadRune()
		if runeErr == io.EOF {
			return GoBenchmarkRecordPresent, nil
		}
		if runeErr != nil {
			return GoBenchmarkRecordUnknown, errors.Join(core.ErrGoToolchainOutput, runeErr)
		}
		if value == utf8.RuneError && size == 1 || unicode.IsSpace(value) || unicode.IsControl(value) {
			if nameSource.readErr != nil {
				return GoBenchmarkRecordUnknown, errors.Join(core.ErrGoToolchainOutput, nameSource.readErr)
			}
			return GoBenchmarkRecordRefused, nil
		}
	}
}

func readGoBenchmarkSourceRecord(c *goBenchmarkFieldCursor) (GoBenchmarkSourceRecord, error) {
	start := c.offset
	c.ended = false
	name, found, err := c.nextField()
	if err != nil {
		return GoBenchmarkSourceRecord{}, err
	}
	if !found {
		if c.offset == start {
			return GoBenchmarkSourceRecord{}, io.EOF
		}
		return sourceGoBenchmarkRecord(c, start, GoBenchmarkSourceRecord{Presence: GoBenchmarkRecordAbsent})
	}
	presence, err := c.admittedName(name)
	if err != nil {
		return GoBenchmarkSourceRecord{}, err
	}
	if presence == GoBenchmarkRecordRefused {
		return GoBenchmarkSourceRecord{Presence: GoBenchmarkRecordRefused}, nil
	}
	if presence == GoBenchmarkRecordAbsent {
		for !c.ended {
			if _, _, err := c.nextField(); err != nil {
				return GoBenchmarkSourceRecord{}, err
			}
		}
		return sourceGoBenchmarkRecord(c, start, GoBenchmarkSourceRecord{Presence: GoBenchmarkRecordAbsent})
	}
	count, found, err := c.nextField()
	if err != nil {
		return GoBenchmarkSourceRecord{}, err
	}
	if !found {
		return GoBenchmarkSourceRecord{Presence: GoBenchmarkRecordRefused}, nil
	}
	countSource := c.fieldReader(count)
	iterations, err := goBenchmarkInteger(countSource)
	if countSource.readErr != nil {
		return GoBenchmarkSourceRecord{}, errors.Join(err, countSource.readErr)
	}
	if err != nil {
		return GoBenchmarkSourceRecord{Presence: GoBenchmarkRecordRefused}, nil
	}
	record := goBenchmarkMeasurements{Iterations: iterations}
	pairs := false
	for {
		value, found, fieldErr := c.nextField()
		if fieldErr != nil {
			return GoBenchmarkSourceRecord{}, fieldErr
		}
		if !found {
			break
		}
		unit, found, fieldErr := c.nextField()
		if fieldErr != nil {
			return GoBenchmarkSourceRecord{}, fieldErr
		}
		if !found {
			return GoBenchmarkSourceRecord{Presence: GoBenchmarkRecordRefused}, nil
		}
		pairs = true
		kind, fieldErr := c.metricUnit(unit)
		if fieldErr != nil {
			return GoBenchmarkSourceRecord{}, fieldErr
		}
		valueSource := c.fieldReader(value)
		fieldErr = projectGoBenchmarkMetric(&record, valueSource, kind)
		if valueSource.readErr != nil {
			return GoBenchmarkSourceRecord{}, errors.Join(fieldErr, valueSource.readErr)
		}
		if fieldErr != nil {
			return GoBenchmarkSourceRecord{Presence: GoBenchmarkRecordRefused}, nil
		}
	}
	if !pairs {
		return GoBenchmarkSourceRecord{Presence: GoBenchmarkRecordRefused}, nil
	}
	nameRange, err := newGoBenchmarkSourceExtent(name.offset, name.length)
	if err != nil {
		return GoBenchmarkSourceRecord{}, err
	}
	return sourceGoBenchmarkRecord(c, start, GoBenchmarkSourceRecord{
		name:       GoBenchmarkNameExtent{extent: nameRange},
		Iterations: record.Iterations, Nanoseconds: record.Nanoseconds, Bytes: record.Bytes, Allocations: record.Allocations, Presence: GoBenchmarkRecordPresent, Fields: record.Fields,
	})
}

func sourceGoBenchmarkRecord(c *goBenchmarkFieldCursor, start int64, record GoBenchmarkSourceRecord) (GoBenchmarkSourceRecord, error) {
	extent, err := newGoBenchmarkSourceExtent(start, c.offset-start)
	if err != nil {
		return GoBenchmarkSourceRecord{}, err
	}
	record.source = extent
	if err := record.Validate(); err != nil {
		return GoBenchmarkSourceRecord{}, err
	}
	if err := contextstate.Validate(c.ctx); err != nil {
		return GoBenchmarkSourceRecord{}, err
	}
	return record, nil
}

func (GoBenchmarkSourceRequest) runProtocolFact()               {}
func (GoBenchmarkSourceExtent) runProtocolFact()                {}
func (goBenchmarkSourceReader) runProtocolInternalFlowCarrier() {}
func (goBenchmarkFieldCursor) runProtocolInternalFlowCarrier()  {}
func (goBenchmarkFieldSpan) runProtocolInternalFlowCarrier()    {}
