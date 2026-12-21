package fontcmap

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"unicode/utf8"

	"github.com/andybalholm/brotli"
	"github.com/deliri/primitive/v2027/core"
)

const (
	// FontMaximumBytes bounds one WOFF2 font.
	FontMaximumBytes = 4 << 20
	// StreamMaximumBytes bounds the decompressed WOFF2 table stream.
	StreamMaximumBytes = 32 << 20
	// RangeMaximum bounds the character ranges one font may declare.
	RangeMaximum = 1 << 16

	woff2HeaderLength = 48
	woff2Signature    = 0x774F4632 // "wOF2"
	woff2Collection   = 0x74746366 // "ttcf"
	woff2TagCmap      = 0
	woff2TagGlyf      = 10
	woff2TagLoca      = 11
	woff2ArbitraryTag = 63
	woff2TableMaximum = 1 << 10
)

// Range is one inclusive run of mapped characters.
type Range struct {
	First rune
	Last  rune
}

// Coverage is the set of characters a font maps to a glyph other than the
// missing glyph.
type Coverage struct {
	ranges []Range
}

// Has reports whether the font maps r to a glyph.
func (c Coverage) Has(r rune) bool {
	for _, span := range c.ranges {
		if r >= span.First && r <= span.Last {
			return true
		}
	}
	return false
}

// Ranges returns a copy of the mapped character runs in table order.
func (c Coverage) Ranges() []Range {
	return append([]Range(nil), c.ranges...)
}

// CmapFormatError names the format of the font's Unicode cmap subtable when
// that format is not read here.
type CmapFormatError struct {
	Format uint16
}

func (e CmapFormatError) Error() string {
	return fmt.Sprintf("%v: Unicode cmap format %d", core.ErrFontCmapUnsupported, e.Format)
}

func (e CmapFormatError) Unwrap() error { return core.ErrFontCmapUnsupported }

// ReadWOFF2 reads the Unicode coverage of one WOFF2 font.
func ReadWOFF2(font []byte) (Coverage, error) {
	if len(font) > FontMaximumBytes {
		return Coverage{}, core.ErrFontContract
	}
	cmap, err := woff2Cmap(font)
	if err != nil {
		return Coverage{}, err
	}
	return parseCmap(cmap)
}

func woff2Cmap(font []byte) ([]byte, error) {
	if len(font) < woff2HeaderLength || binary.BigEndian.Uint32(font) != woff2Signature ||
		binary.BigEndian.Uint32(font[4:]) == woff2Collection || int(binary.BigEndian.Uint32(font[8:])) != len(font) {
		return nil, core.ErrFontContract
	}
	tables := int(binary.BigEndian.Uint16(font[12:]))
	compressed := int(binary.BigEndian.Uint32(font[20:]))
	if tables == 0 || tables > woff2TableMaximum {
		return nil, core.ErrFontContract
	}
	at := woff2HeaderLength
	var start, length, total int
	found := false
	for range tables {
		if at >= len(font) {
			return nil, core.ErrFontContract
		}
		flags := font[at]
		at++
		tag, version := int(flags&0x3f), flags>>6
		if tag == woff2ArbitraryTag {
			at += 4
		}
		original, n, err := uintBase128(font, at)
		if err != nil {
			return nil, err
		}
		at += n
		stored := original
		// glyf and loca are transformed unless version 3; others only when nonzero.
		glyfOrLoca := tag == woff2TagGlyf || tag == woff2TagLoca
		if glyfOrLoca && version != 3 || !glyfOrLoca && version != 0 {
			if stored, n, err = uintBase128(font, at); err != nil {
				return nil, err
			}
			at += n
		}
		if tag == woff2TagCmap {
			if found || version != 0 {
				return nil, core.ErrFontContract
			}
			start, length, found = total, int(original), true
		}
		if uint64(stored) > uint64(StreamMaximumBytes-total) {
			return nil, core.ErrFontContract
		}
		total += int(stored)
	}
	if !found || compressed <= 0 || compressed > len(font)-at {
		return nil, core.ErrFontContract
	}
	stream, err := io.ReadAll(io.LimitReader(brotli.NewReader(bytes.NewReader(font[at:at+compressed])), int64(total)+1))
	if err != nil || len(stream) != total || start+length > total {
		return nil, core.ErrFontContract
	}
	return stream[start : start+length], nil
}

// uintBase128 decodes the WOFF2 variable-length integer.
func uintBase128(data []byte, at int) (uint32, int, error) {
	var value uint32
	for i := range 5 {
		if at+i >= len(data) {
			return 0, 0, core.ErrFontContract
		}
		b := data[at+i]
		if i == 0 && b == 0x80 || value&0xFE000000 != 0 {
			return 0, 0, core.ErrFontContract
		}
		value = value<<7 | uint32(b&0x7f)
		if b&0x80 == 0 {
			return value, i + 1, nil
		}
	}
	return 0, 0, core.ErrFontContract
}

func parseCmap(cmap []byte) (Coverage, error) {
	if len(cmap) < 4 {
		return Coverage{}, core.ErrFontContract
	}
	records := int(binary.BigEndian.Uint16(cmap[2:]))
	if len(cmap) < 4+8*records {
		return Coverage{}, core.ErrFontContract
	}
	var full, basic []byte
	unicodeFormat, sawUnicode := uint16(0), false
	for i := range records {
		record := cmap[4+8*i:]
		platform, encoding := binary.BigEndian.Uint16(record), binary.BigEndian.Uint16(record[2:])
		offset := int(binary.BigEndian.Uint32(record[4:]))
		if offset < 0 || offset > len(cmap)-2 {
			return Coverage{}, core.ErrFontContract
		}
		table := cmap[offset:]
		format := binary.BigEndian.Uint16(table)
		unicode := platform == 0 || platform == 3 && (encoding == 1 || encoding == 10)
		if unicode && !sawUnicode {
			unicodeFormat, sawUnicode = format, true
		}
		switch {
		case format == 12 && unicode:
			full = table
		case format == 4 && unicode:
			basic = table
		}
	}
	switch {
	case full != nil:
		return parseFormat12(full)
	case basic != nil:
		return parseFormat4(basic)
	case sawUnicode:
		return Coverage{}, CmapFormatError{Format: unicodeFormat}
	default:
		return Coverage{}, core.ErrFontCmapUnsupported
	}
}

func parseFormat12(table []byte) (Coverage, error) {
	if len(table) < 16 {
		return Coverage{}, core.ErrFontContract
	}
	groups := binary.BigEndian.Uint32(table[12:])
	if groups > RangeMaximum || int(groups) > (len(table)-16)/12 {
		return Coverage{}, core.ErrFontContract
	}
	var c Coverage
	for i := range groups {
		group := table[16+12*i:]
		first, last := binary.BigEndian.Uint32(group), binary.BigEndian.Uint32(group[4:])
		if first > utf8.MaxRune || last > utf8.MaxRune || first > last {
			return Coverage{}, core.ErrFontContract
		}
		if binary.BigEndian.Uint32(group[8:]) == 0 {
			if first == last {
				continue
			}
			first++ // the first character maps to the missing glyph
		}
		c.ranges = append(c.ranges, Range{rune(first), rune(last)})
	}
	return c, nil
}

func parseFormat4(table []byte) (Coverage, error) {
	if len(table) < 14 {
		return Coverage{}, core.ErrFontContract
	}
	segments := int(binary.BigEndian.Uint16(table[6:])) / 2
	ends, starts := 14, 16+2*segments
	deltas, offsets := starts+2*segments, starts+4*segments
	if len(table) < offsets+2*segments {
		return Coverage{}, core.ErrFontContract
	}
	word := func(at int) uint16 { return binary.BigEndian.Uint16(table[at:]) }
	var c Coverage
	for s := range segments {
		first, last := word(starts+2*s), word(ends+2*s)
		// Segments are sorted and disjoint, so all of them together visit each
		// 16-bit code once. Some fonts repeat the 0xFFFF terminator.
		if first > last || s > 0 && first != 0xFFFF && first <= word(ends+2*(s-1)) {
			return Coverage{}, core.ErrFontContract
		}
		delta, rangeOffset := word(deltas+2*s), int(word(offsets+2*s))
		for code := first; code <= last; code++ {
			glyph := code + delta
			if rangeOffset != 0 {
				at := offsets + 2*s + rangeOffset + 2*int(code-first)
				if at+2 > len(table) {
					return Coverage{}, core.ErrFontContract
				}
				if glyph = word(at); glyph != 0 {
					glyph += delta
				}
			}
			if code == 0xFFFF {
				break // Format 4 sentinel. Do not wrap the 16-bit code.
			}
			if glyph == 0 {
				continue
			}
			r := rune(code)
			if n := len(c.ranges); n > 0 && c.ranges[n-1].Last == r-1 {
				c.ranges[n-1].Last = r
			} else if len(c.ranges) == RangeMaximum {
				return Coverage{}, core.ErrFontContract
			} else {
				c.ranges = append(c.ranges, Range{r, r})
			}
		}
	}
	return c, nil
}
