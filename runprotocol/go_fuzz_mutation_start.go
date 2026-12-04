package runprotocol

import (
	"bytes"
	"io"
	"regexp"
	"strconv"

	"github.com/deliri/primitive/v2026/core"
)

const goFuzzProgressLineBytes = 192
const goFuzzElapsedRecord = `\Afuzz: elapsed: [0-9]+(?:h[0-9]+m[0-9]+s|m[0-9]+s|s), `

var goFuzzBaselineProgress = regexp.MustCompile(goFuzzElapsedRecord + `(?:gathering baseline coverage|testing seed corpus): ([0-9]+)/([0-9]+) completed(?:, now fuzzing with ([0-9]+) workers)?\z`)

var goFuzzEmptyProgress = regexp.MustCompile(goFuzzElapsedRecord + `execs: 0 \(0/sec\)(?:, new interesting: 0 \(total: 0\))?\z`)

// GoFuzzMutationStart observes cmd/go's transition from seeds to mutations.
// The callback fires at the transition. Check verifies it after stdout closes.
// A single caller owns Write and Check. The complete transcript belongs to the
// caller. Unrelated records do not accumulate in this observer.
type GoFuzzMutationStart struct {
	begin     func()
	line      [goFuzzProgressLineBytes]byte
	size      int
	total     uint64
	completed uint64
	overflow  bool
	empty     bool
	started   bool
	refused   bool
}

func NewGoFuzzMutationStart(begin func()) (*GoFuzzMutationStart, error) {
	if begin == nil {
		return nil, core.ErrGoToolchainContract
	}
	return &GoFuzzMutationStart{begin: begin}, nil
}

func (s *GoFuzzMutationStart) Write(data []byte) (int, error) {
	if s == nil || s.begin == nil {
		return 0, core.ErrGoToolchainContract
	}
	size := len(data)
	for len(data) > 0 {
		part, rest, terminated := bytes.Cut(data, []byte{'\n'})
		s.appendPart(part)
		if !terminated {
			break
		}
		if !s.overflow {
			s.observeLine(bytes.TrimSuffix(s.line[:s.size], []byte{'\r'}))
		}
		s.size, s.overflow = 0, false
		data = rest
	}
	return size, nil
}

func (s *GoFuzzMutationStart) appendPart(part []byte) {
	if len(part) > len(s.line)-s.size {
		s.overflow = true
	}
	if !s.overflow {
		s.size += copy(s.line[s.size:], part)
	}
}

func (s *GoFuzzMutationStart) observeLine(line []byte) {
	if bytes.Equal(line, []byte("warning: starting with empty corpus")) {
		s.refused = s.refused || s.empty || s.total != 0 || s.started
		s.empty = true
		return
	}
	if !bytes.HasPrefix(line, []byte("fuzz: elapsed: ")) {
		return
	}
	if fields := goFuzzBaselineProgress.FindSubmatch(line); fields != nil {
		s.observeBaseline(fields[1], fields[2], fields[3])
		return
	}
	if s.empty && !s.started && goFuzzEmptyProgress.Match(line) {
		s.start()
	}
}

func (s *GoFuzzMutationStart) observeBaseline(completedText, totalText, workersText []byte) {
	completed, completedErr := strconv.ParseUint(string(completedText), 10, 64)
	total, totalErr := strconv.ParseUint(string(totalText), 10, 64)
	if completedErr != nil || totalErr != nil {
		s.refused = true
		return
	}
	if !s.checkBaseline(completed, total) {
		return
	}
	if len(workersText) == 0 {
		return
	}
	workers, workersErr := strconv.ParseUint(string(workersText), 10, 64)
	if completed != total || workersErr != nil || workers == 0 {
		s.refused = true
		return
	}
	s.start()
}

func (s *GoFuzzMutationStart) checkBaseline(completed, total uint64) bool {
	if s.empty || s.started || total == 0 || completed > total {
		s.refused = true
		return false
	}
	if s.total == 0 && completed != 0 || s.total != 0 && s.total != total || completed < s.completed {
		s.refused = true
		return false
	}
	s.total, s.completed = total, completed
	return true
}

func (s *GoFuzzMutationStart) start() {
	if s.refused {
		return
	}
	s.started = true
	s.begin()
}

// Check requires one complete, coherent native transition. A missing or
// contradictory progress record cannot supply a mutation clock.
func (s *GoFuzzMutationStart) Check() error {
	if s == nil || s.begin == nil {
		return core.ErrGoToolchainContract
	}
	if !s.started || s.refused {
		return core.ErrGoToolchainOutput
	}
	return nil
}

var _ io.Writer = (*GoFuzzMutationStart)(nil)

func (GoFuzzMutationStart) runProtocolInternalFlowCarrier() {}
