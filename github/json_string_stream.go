package github

import (
	"bufio"
	"errors"
	"io"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/deliri/primitive/v2026/core"
)

// jsonStringStream decodes one JSON string incrementally. The opening quote
// has already been consumed. Custody is one UTF-8 rune, independent of length.
type jsonStringStream struct {
	terminal   error
	facts      *treePathFacts
	source     *bufio.Reader
	begin, end int
	pending    [utf8.UTFMax]byte
}

func (s *jsonStringStream) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	written := 0
	for written < len(p) {
		if s.begin < s.end {
			n := copy(p[written:], s.pending[s.begin:s.end])
			s.begin += n
			written += n
			continue
		}
		if s.terminal != nil {
			return written, s.terminal
		}
		if n := s.readPlainRun(p[written:]); n != 0 || s.terminal != nil {
			written += n
			continue
		}
		value, err := readJSONStringRune(s.source)
		if err != nil {
			s.terminal = err
			return written, err
		}
		if s.facts != nil {
			if err := s.facts.admit(value); err != nil {
				s.terminal = err
				return written, err
			}
		}
		s.begin = 0
		s.end = utf8.EncodeRune(s.pending[:], value)
	}
	return written, nil
}

// readPlainRun copies already-buffered unescaped ASCII string bytes, each the
// exact rune readJSONStringRune would return, observing every rune in order.
// It never reads from the source, so I/O and refusals keep the rune path.
func (s *jsonStringStream) readPlainRun(p []byte) int {
	buffered, err := s.source.Peek(min(len(p), s.source.Buffered()))
	if err != nil {
		s.terminal = jsonStreamError(err)
		return 0
	}
	if len(buffered) == 0 {
		return 0
	}
	n := 0
	for ; n < len(buffered); n++ {
		value := buffered[n]
		if value < 0x20 || value >= utf8.RuneSelf || value == '"' || value == '\\' {
			break
		}
		if s.facts != nil {
			if err := s.facts.admit(rune(value)); err != nil {
				s.terminal = err
				break
			}
		}
	}
	copy(p, buffered[:n])
	consumed := n
	if s.terminal != nil {
		consumed++
	}
	if _, err := s.source.Discard(consumed); err != nil && s.terminal == nil {
		s.terminal = jsonStreamError(err)
	}
	return n
}

func readJSONStringRune(source *bufio.Reader) (rune, error) {
	first, err := source.ReadByte()
	if err != nil {
		return 0, jsonStreamError(err)
	}
	switch {
	case first == '"':
		return 0, io.EOF
	case first == '\\':
		return readJSONEscape(source)
	case first < 0x20:
		return 0, core.ErrGitHubResponse
	case first < utf8.RuneSelf:
		return rune(first), nil
	default:
		if err := source.UnreadByte(); err != nil {
			return 0, jsonStreamError(err)
		}
		value, width, runeErr := source.ReadRune()
		if runeErr != nil {
			return 0, jsonStreamError(runeErr)
		}
		if value == utf8.RuneError && width == 1 {
			return 0, core.ErrGitHubResponse
		}
		return value, nil
	}
}
func readJSONEscape(source *bufio.Reader) (rune, error) {
	value, err := source.ReadByte()
	if err != nil {
		return 0, jsonStreamError(err)
	}
	switch value {
	case '"', '\\', '/':
		return rune(value), nil
	case 'b':
		return '\b', nil
	case 'f':
		return '\f', nil
	case 'n':
		return '\n', nil
	case 'r':
		return '\r', nil
	case 't':
		return '\t', nil
	case 'u':
		return readJSONUnicodeEscape(source)
	default:
		return 0, core.ErrGitHubResponse
	}
}
func readJSONUnicodeEscape(source *bufio.Reader) (rune, error) {
	first, hexErr := readJSONHexRune(source)
	if hexErr != nil {
		return 0, hexErr
	}
	if first >= 0xdc00 && first <= 0xdfff {
		return 0, core.ErrGitHubResponse
	}
	if first < 0xd800 || first > 0xdbff {
		return first, nil
	}
	second, err := readJSONLowSurrogate(source)
	if err != nil {
		return 0, err
	}

	return utf16.DecodeRune(first, second), nil
}
func readJSONLowSurrogate(source *bufio.Reader) (rune, error) {
	slash, slashErr := source.ReadByte()
	if slashErr != nil {
		return 0, jsonStreamError(slashErr)
	}
	if slash != '\\' {
		return 0, core.ErrGitHubResponse
	}
	marker, markerErr := source.ReadByte()
	if markerErr != nil {
		return 0, jsonStreamError(markerErr)
	}
	if marker != 'u' {
		return 0, core.ErrGitHubResponse
	}
	second, secondErr := readJSONHexRune(source)
	if secondErr != nil {
		return 0, secondErr
	}
	if second < 0xdc00 || second > 0xdfff {
		return 0, core.ErrGitHubResponse
	}
	return second, nil
}
func readJSONHexRune(source *bufio.Reader) (rune, error) {
	var value rune
	for range 4 {
		digit, err := source.ReadByte()
		if err != nil {
			return 0, jsonStreamError(err)
		}
		value *= 16
		switch {
		case digit >= '0' && digit <= '9':
			value += rune(digit - '0')
		case digit >= 'a' && digit <= 'f':
			value += rune(digit - 'a' + 10)
		case digit >= 'A' && digit <= 'F':
			value += rune(digit - 'A' + 10)
		default:
			return 0, core.ErrGitHubResponse
		}
	}
	return value, nil
}

// EOF is reserved for a consumed closing delimiter. Truncation remains typed.
func jsonStreamError(err error) error {
	if errors.Is(err, io.EOF) {
		err = io.ErrUnexpectedEOF
	}
	return responseError(err)
}
