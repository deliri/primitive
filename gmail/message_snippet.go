package gmail

import (
	"html"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/deliri/primitive/v2026/core"
)

const (
	MessageSnippetMaximumRunes = 160
	MessageSnippetMaximumBytes = MessageSnippetMaximumRunes * utf8.UTFMax
)

// MessageSnippet is optional plain text, suitable for an escaped text sink.
type MessageSnippet string

func (s MessageSnippet) Validate() error {
	value := string(s)
	if len(value) > MessageSnippetMaximumBytes || !utf8.ValidString(value) ||
		utf8.RuneCountInString(value) > MessageSnippetMaximumRunes ||
		strings.TrimSpace(value) != value || strings.Contains(value, "  ") ||
		strings.ContainsFunc(value, func(r rune) bool {
			return r != ' ' && unicode.IsSpace(r) || snippetControl(r)
		}) {
		return core.ErrGmailResponse
	}
	return nil
}

func snippetControl(r rune) bool {
	return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r)
}

func projectSnippet(raw snippetWire) MessageSnippet {
	var text strings.Builder
	count := 0
	space := false
	for _, r := range html.UnescapeString(string(raw)) {
		if unicode.IsSpace(r) {
			space = count != 0
			continue
		}
		if snippetControl(r) {
			continue
		}
		if count == MessageSnippetMaximumRunes || space && count == MessageSnippetMaximumRunes-1 {
			break
		}
		if space {
			text.WriteByte(' ')
			count++
			space = false
		}
		text.WriteRune(r)
		count++
	}
	return MessageSnippet(text.String())
}
