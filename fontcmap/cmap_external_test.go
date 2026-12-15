package fontcmap_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"testing"

	"github.com/andybalholm/brotli"
	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/fontcmap"
)

func interFont(t testing.TB) []byte {
	t.Helper()
	font, err := os.ReadFile("testdata/inter-latin-400.woff2")
	if err != nil {
		t.Fatal(err)
	}
	return font
}

// table is one WOFF2 table with a null transform.
type table struct {
	tag    byte // known-tag index
	data   []byte
	length int // declared original length; zero means len(data)
}

// woff2 builds a font from tables, with a Brotli stream of their bytes.
func woff2(t testing.TB, tables ...table) []byte {
	t.Helper()
	var directory, stream bytes.Buffer
	for _, tb := range tables {
		directory.WriteByte(tb.tag)
		length := tb.length
		if length == 0 {
			length = len(tb.data)
		}
		directory.Write(base128(uint32(length)))
		stream.Write(tb.data)
	}
	var compressed bytes.Buffer
	writer := brotli.NewWriter(&compressed)
	if _, err := writer.Write(stream.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	header := make([]byte, 48)
	binary.BigEndian.PutUint32(header, 0x774F4632)
	binary.BigEndian.PutUint32(header[4:], 0x00010000)
	binary.BigEndian.PutUint16(header[12:], uint16(len(tables)))
	binary.BigEndian.PutUint32(header[20:], uint32(compressed.Len()))
	font := append(append(header, directory.Bytes()...), compressed.Bytes()...)
	binary.BigEndian.PutUint32(font[8:], uint32(len(font)))
	return font
}

func base128(v uint32) []byte {
	out := []byte{byte(v & 0x7f)}
	for v >>= 7; v > 0; v >>= 7 {
		out = append([]byte{byte(v&0x7f) | 0x80}, out...)
	}
	return out
}

// cmap builds a cmap table holding one subtable per record.
func cmap(records ...struct {
	platform, encoding uint16
	sub                []byte
}) []byte {
	out := make([]byte, 4+8*len(records))
	binary.BigEndian.PutUint16(out[2:], uint16(len(records)))
	for i, r := range records {
		binary.BigEndian.PutUint16(out[4+8*i:], r.platform)
		binary.BigEndian.PutUint16(out[6+8*i:], r.encoding)
		binary.BigEndian.PutUint32(out[8+8*i:], uint32(len(out)))
		out = append(out, r.sub...)
	}
	return out
}

func record(platform, encoding uint16, sub []byte) struct {
	platform, encoding uint16
	sub                []byte
} {
	return struct {
		platform, encoding uint16
		sub                []byte
	}{platform, encoding, sub}
}

// format12 builds groups of (first, last, first glyph).
func format12(groups ...[3]uint32) []byte {
	out := make([]byte, 16+12*len(groups))
	binary.BigEndian.PutUint16(out, 12)
	binary.BigEndian.PutUint32(out[4:], uint32(len(out)))
	binary.BigEndian.PutUint32(out[12:], uint32(len(groups)))
	for i, g := range groups {
		for j, v := range g {
			binary.BigEndian.PutUint32(out[16+12*i+4*j:], v)
		}
	}
	return out
}

// format4 builds one segment first..last mapped by delta, plus the 0xFFFF end segment.
func format4(first, last, delta uint16) []byte {
	ends, starts, deltas := []uint16{last, 0xFFFF}, []uint16{first, 0xFFFF}, []uint16{delta, 1}
	out := make([]byte, 16+8*2)
	binary.BigEndian.PutUint16(out, 4)
	binary.BigEndian.PutUint16(out[2:], uint16(len(out)))
	binary.BigEndian.PutUint16(out[6:], 4)
	for i := range 2 {
		binary.BigEndian.PutUint16(out[14+2*i:], ends[i])
		binary.BigEndian.PutUint16(out[20+2*i:], starts[i])
		binary.BigEndian.PutUint16(out[24+2*i:], deltas[i])
	}
	return out
}

func TestReadWOFF2InterLatin(t *testing.T) {
	t.Parallel()
	coverage, err := fontcmap.ReadWOFF2(interFont(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		r    rune
		want bool
	}{
		{'A', true}, {'z', true}, {' ', true}, {'é', true}, {'’', true}, {'—', true}, {'€', true},
		{'ÿ', true}, {'Ā', false}, {'م', false}, {'▪', false}, {'中', false}, {'😀', false},
	} {
		if got := coverage.Has(tc.r); got != tc.want {
			t.Errorf("Has(%U) = %v, want %v", tc.r, got, tc.want)
		}
	}
	if len(coverage.Ranges()) == 0 {
		t.Fatal("no ranges")
	}
}

func TestReadWOFF2Subtables(t *testing.T) {
	t.Parallel()
	other := table{tag: 1, data: []byte("head table bytes")}
	for _, tc := range []struct {
		name     string
		font     []byte
		has, not []rune
	}{
		{"format 12", woff2(t, table{tag: 0, data: cmap(record(3, 10, format12([3]uint32{0x41, 0x43, 5}, [3]uint32{0x1F600, 0x1F600, 9})))}, other),
			[]rune{'A', 'C', '😀'}, []rune{'@', 'D', '😁'}},
		{"format 12 missing glyph first", woff2(t, table{tag: 0, data: cmap(record(0, 4, format12([3]uint32{0x41, 0x42, 0})))}),
			[]rune{'B'}, []rune{'A'}},
		{"format 4 after another table", woff2(t, other, table{tag: 0, data: cmap(record(3, 1, format4('a', 'c', 7)))}),
			[]rune{'a', 'c'}, []rune{'d', 0xFFFF}},
		{"format 12 preferred over 4", woff2(t, table{tag: 0, data: cmap(record(3, 1, format4('a', 'a', 7)), record(3, 10, format12([3]uint32{'b', 'b', 3})))}),
			[]rune{'b'}, []rune{'a'}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			coverage, err := fontcmap.ReadWOFF2(tc.font)
			if err != nil {
				t.Fatal(err)
			}
			for _, r := range tc.has {
				if !coverage.Has(r) {
					t.Errorf("missing %U", r)
				}
			}
			for _, r := range tc.not {
				if coverage.Has(r) {
					t.Errorf("unexpected %U", r)
				}
			}
		})
	}
}

func TestReadWOFF2RefusesHostileFonts(t *testing.T) {
	t.Parallel()
	inter := interFont(t)
	good := cmap(record(3, 10, format12([3]uint32{0x41, 0x43, 5})))
	mutate := func(font []byte, change func([]byte)) []byte {
		out := append([]byte(nil), font...)
		change(out)
		return out
	}
	shortFormat4 := format4('a', 'c', 7)
	binary.BigEndian.PutUint16(shortFormat4[6:], 400)
	rangeOffset := format4('a', 'c', 0)
	binary.BigEndian.PutUint16(rangeOffset[28:], 4000)
	badOffset := append([]byte(nil), good...)
	binary.BigEndian.PutUint32(badOffset[8:], 4000)
	manyGroups := format12([3]uint32{0x41, 0x43, 5})
	binary.BigEndian.PutUint32(manyGroups[12:], 1000)
	inverted := format12([3]uint32{0x43, 0x41, 5})
	for _, tc := range []struct {
		want error
		name string
		font []byte
	}{
		{name: "empty", font: nil, want: core.ErrFontContract},
		{name: "header only", font: inter[:48], want: core.ErrFontContract},
		{name: "truncated directory", font: inter[:52], want: core.ErrFontContract},
		{name: "truncated stream", font: inter[:len(inter)/2], want: core.ErrFontContract},
		{name: "lying file length", font: mutate(inter, func(f []byte) { binary.BigEndian.PutUint32(f[8:], uint32(len(f)+1)) }), want: core.ErrFontContract},
		{name: "compressed size past the end", font: mutate(inter, func(f []byte) { binary.BigEndian.PutUint32(f[20:], uint32(len(f))) }), want: core.ErrFontContract},
		{name: "WOFF1 signature", font: mutate(inter, func(f []byte) { copy(f, "wOFF") }), want: core.ErrFontContract},
		{name: "font collection", font: mutate(inter, func(f []byte) { copy(f[4:], "ttcf") }), want: core.ErrFontContract},
		{name: "over the font bound", font: make([]byte, fontcmap.FontMaximumBytes+1), want: core.ErrFontContract},
		{name: "table longer than the stream", font: woff2(t, table{tag: 0, data: good, length: len(good) + 10}), want: core.ErrFontContract},
		{name: "no cmap table", font: woff2(t, table{tag: 1, data: good}), want: core.ErrFontContract},
		{name: "two cmap tables", font: woff2(t, table{tag: 0, data: good}, table{tag: 0, data: good}), want: core.ErrFontContract},
		{name: "cmap offset past the end", font: woff2(t, table{tag: 0, data: badOffset}), want: core.ErrFontContract},
		{name: "format 4 segments past the end", font: woff2(t, table{tag: 0, data: cmap(record(3, 1, shortFormat4))}), want: core.ErrFontContract},
		{name: "format 4 glyph index past the end", font: woff2(t, table{tag: 0, data: cmap(record(3, 1, rangeOffset))}), want: core.ErrFontContract},
		{name: "format 12 groups past the end", font: woff2(t, table{tag: 0, data: cmap(record(3, 10, manyGroups))}), want: core.ErrFontContract},
		{name: "format 12 group count exceeds native signed width", font: woff2(t, table{tag: 0, data: cmap(record(3, 10, append(format12()[:12:12], 0xff, 0xff, 0xff, 0xff)))}), want: core.ErrFontContract},
		{name: "format 12 high endpoint past Unicode", font: woff2(t, table{tag: 0, data: cmap(record(3, 10, format12([3]uint32{0x41, 0x110000, 2})))}), want: core.ErrFontContract},
		{name: "format 12 inverted group", font: woff2(t, table{tag: 0, data: cmap(record(3, 10, inverted))}), want: core.ErrFontContract},
		{name: "only a Macintosh subtable", font: woff2(t, table{tag: 0, data: cmap(record(1, 0, format4('a', 'c', 7)))}), want: core.ErrFontCmapUnsupported},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			coverage, err := fontcmap.ReadWOFF2(tc.font)
			if !errors.Is(err, tc.want) || !errors.Is(err, core.ErrFontContract) || len(coverage.Ranges()) != 0 {
				t.Fatalf("error %v, ranges %d, want %v", err, len(coverage.Ranges()), tc.want)
			}
		})
	}
}

func TestReadWOFF2NamesAnUnsupportedFormat(t *testing.T) {
	t.Parallel()
	format6 := []byte{0, 6, 0, 12, 0, 0, 0, 0x41, 0, 1, 0, 5}
	_, err := fontcmap.ReadWOFF2(woff2(t, table{tag: 0, data: cmap(record(3, 1, format6))}))
	var unsupported fontcmap.CmapFormatError
	if !errors.As(err, &unsupported) || unsupported.Format != 6 ||
		!errors.Is(err, core.ErrFontCmapUnsupported) || !errors.Is(err, core.ErrFontContract) || !errors.Is(err, core.ErrPrimitiveContract) {
		t.Fatalf("error %v, want format 6 named", err)
	}
	if got := err.Error(); !bytes.Contains([]byte(got), []byte("format 6")) {
		t.Fatalf("message %q does not name the format", got)
	}
}

func FuzzReadWOFF2(f *testing.F) {
	f.Add(interFont(f))
	f.Add(woff2(f, table{tag: 0, data: cmap(record(3, 10, format12([3]uint32{0x41, 0x43, 5})))}))
	f.Add(woff2(f, table{tag: 0, data: cmap(record(3, 1, format4('a', 'c', 7)))}))
	f.Fuzz(func(t *testing.T, raw []byte) {
		coverage, err := fontcmap.ReadWOFF2(raw)
		if err != nil {
			if !errors.Is(err, core.ErrFontContract) || len(coverage.Ranges()) != 0 {
				t.Fatalf("refusal %v returned coverage", err)
			}
			return
		}
		ranges := coverage.Ranges()
		if len(ranges) > fontcmap.RangeMaximum {
			t.Fatalf("%d ranges", len(ranges))
		}
		for _, span := range ranges {
			if span.First > span.Last || span.First < 0 || span.Last > 0x10FFFF {
				t.Fatalf("bad range %v", span)
			}
		}
	})
}
