package lineio

import (
	"context"
	"iter"
	"unicode"

	"github.com/deliri/primitive/v2026/contextstate"
	"github.com/deliri/primitive/v2026/core"
)

// RecordFields observes strings.Fields whitespace semantics through native
// ReadRune coordinates. It retains no field text or field population. Ranges
// name exact original bytes, including malformed UTF-8; source lifetime remains
// caller-owned. Every yielded range is provisional until clean source completion.
func RecordFields(ctx context.Context, request RecordFragmentRequest) iter.Seq2[RecordRange, error] {
	return func(yield func(RecordRange, error) bool) {
		var start, end SourceByteOffset
		emit := func() bool {
			if start == end {
				return true
			}
			length, err := core.NewByteLength(uint64(end - start))
			if err != nil {
				yield(RecordRange{}, err)
				return false
			}
			field := RecordRange{Offset: start, Bytes: length, Framing: RecordFramingOpaque}
			if err := field.Validate(); err != nil {
				yield(RecordRange{}, err)
				return false
			}
			start = end
			return yield(field, nil)
		}
		for character, err := range RecordCharacters(ctx, request) {
			if err != nil {
				yield(RecordRange{}, err)
				return
			}
			if unicode.IsSpace(rune(character.Value)) {
				if !emit() {
					return
				}
				continue
			}
			if start == end {
				start = character.Offset
			}
			width, err := character.Bytes.Uint64()
			if err != nil {
				yield(RecordRange{}, err)
				return
			}
			end = character.Offset + SourceByteOffset(width)
		}
		if start != end && emit() {
			if err := contextstate.Validate(ctx); err != nil {
				yield(RecordRange{}, err)
			}
		}
	}
}
