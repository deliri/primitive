package runprotocol

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"iter"
	"math"
	"unicode"

	"github.com/deliri/primitive/v2026/contextstate"
	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/lineio"
)

// GoTestRecordSyntax reports independent lexical observations. It does not
// select an outcome, precedence, severity, or failure owner for a consumer.
type GoTestRecordSyntax struct {
	Record            lineio.RecordRange
	FailureHeader     bool
	PackageFailure    bool
	Panic             bool
	FoldedPanic       bool
	RuntimeError      bool
	FatalError        bool
	ContextDeadline   bool
	Signal            bool
	DataRace          bool
	NonZeroExitStatus bool
}

func (r GoTestRecordSyntax) Validate() error { return r.Record.Validate() }

type GoTestTranscriptStreamRequest struct{ Source io.Reader }

func (r GoTestTranscriptStreamRequest) Validate() error {
	if core.ReaderIsNil(r.Source) {
		return core.ErrGoToolchainContract
	}
	return nil
}

type GoTestTranscriptRequest struct{ Source lineio.RecordSource }

func (r GoTestTranscriptRequest) Validate() error {
	if core.ReaderIsNil(r.Source) {
		return core.ErrGoToolchainContract
	}
	return nil
}
func (GoTestTranscriptRequest) runProtocolInternalFlowCarrier() {}

// GoTestTranscriptRecords observes complete borrowed positional records.
// Both native framing and positional rereads must finish before an observation
// escapes. A truncated declared extent refuses even if its prefix has a marker.
func GoTestTranscriptRecords(ctx context.Context, request GoTestTranscriptRequest) iter.Seq2[GoTestRecordSyntax, error] {
	return func(yield func(GoTestRecordSyntax, error) bool) {
		if err := errors.Join(contextstate.Validate(ctx), request.Validate()); err != nil {
			yield(GoTestRecordSyntax{}, goFuzzSignalRefusal(ctx, err))
			return
		}
		window, err := core.NewByteCount(goFuzzRecordFrameBufferBytes)
		if err != nil {
			yield(GoTestRecordSyntax{}, err)
			return
		}
		for record, err := range lineio.RecordRanges(ctx, lineio.RecordRangeRequest{Source: request.Source, BufferBytes: window}) {
			if err != nil {
				yield(GoTestRecordSyntax{}, goFuzzSignalRefusal(ctx, err))
				return
			}
			length, extentErr := record.Bytes.Int64()
			if extentErr != nil {
				yield(GoTestRecordSyntax{}, extentErr)
				return
			}
			section := io.NewSectionReader(request.Source, int64(record.Offset), length)
			guard := &goFuzzFrameSource{ctx: ctx, source: section}
			observed, readErr := readGoTestPositionalSyntax(guard, section, length)
			consumed, positionErr := section.Seek(0, io.SeekCurrent)
			refusal := errors.Join(readErr, guard.readErr, positionErr, contextstate.Validate(ctx))
			if consumed != length {
				refusal = errors.Join(refusal, io.ErrUnexpectedEOF)
			}
			if refusal != nil {
				yield(GoTestRecordSyntax{}, goFuzzSignalRefusal(ctx, refusal))
				return
			}
			observed.Record = record
			if err := observed.Validate(); err != nil {
				yield(GoTestRecordSyntax{}, err)
				return
			}
			if !yield(observed, nil) {
				return
			}
		}
	}
}

// GoTestTranscriptStreamRecords owns native forward-only framing and buffered
// rune decoding. A physical source refusal withdraws that record. Earlier
// records remain provisional until the caller consumes clean source exhaustion.
func GoTestTranscriptStreamRecords(ctx context.Context, request GoTestTranscriptStreamRequest) iter.Seq2[GoTestRecordSyntax, error] {
	return func(yield func(GoTestRecordSyntax, error) bool) {
		if err := errors.Join(contextstate.Validate(ctx), request.Validate()); err != nil {
			yield(GoTestRecordSyntax{}, goFuzzSignalRefusal(ctx, err))
			return
		}
		window, err := core.NewByteCount(goFuzzRecordFrameBufferBytes)
		if err != nil {
			yield(GoTestRecordSyntax{}, err)
			return
		}
		source, err := lineio.New(lineio.Request{Source: request.Source, BufferBytes: window})
		if err != nil {
			yield(GoTestRecordSyntax{}, err)
			return
		}
		var offset int64
		for {
			var observed GoTestRecordSyntax
			extent, recordErr := source.WithRecord(ctx, lineio.RecordReadRequest{Use: func(ctx context.Context, record io.Reader) error {
				var syntaxErr error
				observed, syntaxErr = readGoTestRecordSyntax(bufio.NewReaderSize(record, 4096))
				return syntaxErr
			}})
			if recordErr == io.EOF {
				return
			}
			if recordErr != nil {
				yield(GoTestRecordSyntax{}, goFuzzSignalRefusal(ctx, recordErr))
				return
			}
			length, recordErr := extent.Bytes.Int64()
			if recordErr != nil || length > math.MaxInt64-offset {
				yield(GoTestRecordSyntax{}, errors.Join(core.ErrGoToolchainOutput, recordErr))
				return
			}
			observed.Record = lineio.RecordRange{Offset: lineio.SourceByteOffset(offset), Bytes: extent.Bytes, Framing: extent.Framing}
			if recordErr := errors.Join(observed.Validate(), contextstate.Validate(ctx)); recordErr != nil {
				yield(GoTestRecordSyntax{}, goFuzzSignalRefusal(ctx, recordErr))
				return
			}
			if !yield(observed, nil) {
				return
			}
			offset += length
		}
	}
}
func (GoTestRecordSyntax) runProtocolSealedProjection()               {}
func (GoTestTranscriptStreamRequest) runProtocolInternalFlowCarrier() {}

const (
	goTestSyntaxFuzzFailLinePrefix          = "--- FAIL:"
	goTestSyntaxPackageFailLinePrefix       = "FAIL\t"
	goTestSyntaxPanicDiagnosticFragment     = "panic:"
	goTestSyntaxGoRuntimeErrorFragment      = "runtime error:"
	goTestSyntaxGoFatalErrorFragment        = "fatal error:"
	goTestSyntaxContextDeadlineExceededText = "context deadline exceeded"
	goTestSyntaxGoSignalLinePrefix          = "signal: "
	goTestSyntaxGoDataRaceLinePrefix        = "warning: data race"
	goTestSyntaxExitStatusPrefix            = "exit status "
)

const goTestSyntaxWindowRunes = len(goTestSyntaxContextDeadlineExceededText)

func readGoTestPositionalSyntax(guard *goFuzzFrameSource, section *io.SectionReader, length int64) (GoTestRecordSyntax, error) {
	if length > goFuzzSpanReaderMaximumBytes {
		possible, err := goTestNativeSyntaxDelimiter(guard)
		if err != nil || !possible {
			return GoTestRecordSyntax{}, err
		}
		if _, err := section.Seek(0, io.SeekStart); err != nil {
			return GoTestRecordSyntax{}, err
		}
	}
	return readGoTestRecordSyntax(goFuzzSpanReader(guard, length))
}

// Every native syntax spells a colon, an ASCII space, or a tab. The
// complete positional extent is still checked by the owning reader.
func goTestNativeSyntaxDelimiter(reader *goFuzzFrameSource) (bool, error) {
	var window [goFuzzRecordFrameBufferBytes]byte
	empty := 0
	for {
		n, err := reader.Read(window[:])
		if err != nil && err != io.EOF {
			return false, err
		}
		if bytes.ContainsAny(window[:n], ": \t") {
			return true, nil
		}
		if err == io.EOF {
			return false, nil
		}
		if n > 0 {
			empty = 0
			continue
		}
		empty++
		if empty == core.ReaderConsecutiveEmptyReadMaximum {
			return false, io.ErrNoProgress
		}
	}
}

func readGoTestRecordSyntax(reader *bufio.Reader) (GoTestRecordSyntax, error) {
	var facts GoTestRecordSyntax
	var raw, lower [goTestSyntaxWindowRunes]rune
	var count int64
	var trimmedCount int64
	var exitPrefix bool
	var exit goTestExitToken
	for {
		value, _, err := reader.ReadRune()
		if err == io.EOF {
			break
		}
		if err != nil {
			return GoTestRecordSyntax{}, err
		}
		if count == 0 && unicode.IsSpace(value) {
			continue
		}
		slot := count % int64(goTestSyntaxWindowRunes)
		raw[slot], lower[slot] = value, unicode.ToLower(value)
		count++
		if !unicode.IsSpace(value) {
			trimmedCount = count
		}
		if count == int64(len(goTestSyntaxFuzzFailLinePrefix)) && goTestSyntaxSuffix(&raw, count, goTestSyntaxFuzzFailLinePrefix) {
			facts.FailureHeader = true
		}
		if count == int64(len(goTestSyntaxPackageFailLinePrefix)) && goTestSyntaxSuffix(&raw, count, goTestSyntaxPackageFailLinePrefix) {
			facts.PackageFailure = true
		}
		if goTestSyntaxSuffix(&lower, count, goTestSyntaxPanicDiagnosticFragment) {
			facts.FoldedPanic = true
		}
		if goTestSyntaxSuffix(&raw, count, goTestSyntaxPanicDiagnosticFragment) {
			facts.Panic = true
		}
		if goTestSyntaxSuffix(&lower, count, goTestSyntaxGoRuntimeErrorFragment) {
			facts.RuntimeError = true
		}
		if goTestSyntaxSuffix(&lower, count, goTestSyntaxGoFatalErrorFragment) {
			facts.FatalError = true
		}
		if goTestSyntaxSuffix(&lower, count, goTestSyntaxContextDeadlineExceededText) {
			facts.ContextDeadline = true
		}
		if count == int64(len(goTestSyntaxGoSignalLinePrefix)) && goTestSyntaxSuffix(&lower, count, goTestSyntaxGoSignalLinePrefix) {
			facts.Signal = true
		}
		if count == int64(len(goTestSyntaxGoDataRaceLinePrefix)) && goTestSyntaxSuffix(&lower, count, goTestSyntaxGoDataRaceLinePrefix) {
			facts.DataRace = true
		}
		if count == int64(len(goTestSyntaxExitStatusPrefix)) {
			exitPrefix = goTestSyntaxSuffix(&lower, count, goTestSyntaxExitStatusPrefix)
		}
		if exitPrefix && count > int64(len(goTestSyntaxExitStatusPrefix)) {
			exit.observe(value)
		}

	}
	// Native exit-status syntax cuts at the first ASCII space only. A leading space
	// leaves the entire nonempty remainder as the status token. Unicode space
	// at the record's end is trimmed; interior tabs remain token data.
	if exitPrefix && exit.nonzero() {
		facts.NonZeroExitStatus = true
	}

	if trimmedCount < int64(len(goTestSyntaxPackageFailLinePrefix)) {
		facts.PackageFailure = false
	}
	if trimmedCount < int64(len(goTestSyntaxGoSignalLinePrefix)) {
		facts.Signal = false
	}

	return facts, nil
}

func goTestSyntaxSuffix(window *[goTestSyntaxWindowRunes]rune, count int64, pattern string) bool {
	if count < int64(len(pattern)) {
		return false
	}
	start := count - int64(len(pattern))
	for index := range len(pattern) {
		if window[(start+int64(index))%int64(goTestSyntaxWindowRunes)] != rune(pattern[index]) {
			return false
		}
	}
	return true
}

// goTestExitToken retains only the currently streamed native status token.
type goTestExitToken struct {
	firstSpace, delimiter, restNonspace, afterDelimiterNonspace bool
	count, effective                                            int64
	first                                                       rune
}

func (s *goTestExitToken) observe(value rune) {
	if !unicode.IsSpace(value) {
		s.restNonspace = true
		if s.delimiter {
			s.afterDelimiterNonspace = true
		}
	}
	if s.delimiter {
		return
	}
	if value == ' ' {
		s.firstSpace = s.count == 0
		s.delimiter = true
		return
	}
	if s.count == 0 {
		s.first = value
	}
	s.count++
	if !unicode.IsSpace(value) {
		s.effective = s.count
	}
}
func (s goTestExitToken) nonzero() bool {
	count := s.effective
	if s.delimiter && s.afterDelimiterNonspace {
		count = s.count
	}
	return s.restNonspace && (s.firstSpace || count != 1 || s.first != '0')
}
func (goTestExitToken) runProtocolInternalFlowCarrier() {}
