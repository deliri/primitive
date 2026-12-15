package jsonio_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/jsonio"
	"github.com/deliri/primitive/v2026/temporal"
)

type streamDocument struct {
	Index uint64 `json:"index"`
	Value uint8  `json:"value"`
}

func (d streamDocument) Validate() error {
	if d.Index > 1000000 {
		return core.ErrPrimitiveContract
	}
	return nil
}

func TestJSONDocumentsHostileAdmissionMatrix(t *testing.T) {
	t.Parallel()
	const valid = `{"index":1,"value":2}`
	first := streamDocument{Index: 1, Value: 2}
	cases := []struct {
		name    string
		body    string
		want    []streamDocument
		maximum uint64
		refuse  bool
	}{
		{name: "empty", body: "", maximum: 128, want: nil, refuse: false},
		{name: "whitespace_only", body: " \r\n\t", maximum: 128, want: nil, refuse: false},
		{name: "canonical", body: valid, maximum: 128, want: []streamDocument{first}, refuse: false},
		{name: "adjacent_documents", body: valid + valid, maximum: 128, want: []streamDocument{first, first}, refuse: false},
		{name: "separated_documents", body: valid + "\n \t" + valid, maximum: 128, want: []streamDocument{first, first}, refuse: false},
		{name: "leading_whitespace", body: " \t" + valid, maximum: 128, want: []streamDocument{first}, refuse: false},
		{name: "trailing_whitespace", body: valid + " \n", maximum: 128, want: []streamDocument{first}, refuse: false},
		{name: "reordered_fields", body: `{"value":2,"index":1}`, maximum: 128, want: []streamDocument{first}, refuse: false},
		{name: "zero_fields", body: `{}`, maximum: 128, want: []streamDocument{{}}, refuse: false},
		{name: "maximum_byte", body: `{"value":255}`, maximum: 128, want: []streamDocument{{Value: 255}}, refuse: false},
		{name: "maximum_index", body: `{"index":1000000}`, maximum: 128, want: []streamDocument{{Index: 1000000}}, refuse: false},
		{name: "unknown_field", body: `{"extra":1}`, maximum: 128, want: nil, refuse: true},
		{name: "case_variant_unknown_field", body: `{"Index":1}`, maximum: 128, want: nil, refuse: true},
		{name: "duplicate_field", body: `{"index":1,"index":2}`, maximum: 128, want: nil, refuse: true},
		{name: "case_fold_duplicate", body: `{"index":1,"INDEX":2}`, maximum: 128, want: nil, refuse: true},
		{name: "escaped_duplicate", body: `{"index":1,"\u0069ndex":2}`, maximum: 128, want: nil, refuse: true},
		{name: "null_document", body: `null`, maximum: 128, want: nil, refuse: true},
		{name: "null_index_cannot_become_zero", body: `{"index":null}`, maximum: 128, want: nil, refuse: true},
		{name: "null_value_cannot_become_zero", body: `{"value":null}`, maximum: 128, want: nil, refuse: true},
		{name: "root_array", body: `[]`, maximum: 128, want: nil, refuse: true},
		{name: "root_string", body: `"text"`, maximum: 128, want: nil, refuse: true},
		{name: "root_boolean", body: `true`, maximum: 128, want: nil, refuse: true},
		{name: "root_number", body: `1`, maximum: 128, want: nil, refuse: true},
		{name: "negative_index", body: `{"index":-1}`, maximum: 128, want: nil, refuse: true},
		{name: "fractional_index", body: `{"index":1.5}`, maximum: 128, want: nil, refuse: true},
		{name: "index_overflow", body: `{"index":18446744073709551616}`, maximum: 128, want: nil, refuse: true},
		{name: "index_invariant_refusal", body: `{"index":1000001}`, maximum: 128, want: nil, refuse: true},
		{name: "byte_overflow", body: `{"value":256}`, maximum: 128, want: nil, refuse: true},
		{name: "negative_byte", body: `{"value":-1}`, maximum: 128, want: nil, refuse: true},
		{name: "fractional_byte", body: `{"value":0.5}`, maximum: 128, want: nil, refuse: true},
		{name: "quoted_number", body: `{"value":"2"}`, maximum: 128, want: nil, refuse: true},
		{name: "boolean_field", body: `{"value":true}`, maximum: 128, want: nil, refuse: true},
		{name: "array_field", body: `{"value":[]}`, maximum: 128, want: nil, refuse: true},
		{name: "object_field", body: `{"value":{}}`, maximum: 128, want: nil, refuse: true},
		{name: "trailing_comma", body: `{"index":1,}`, maximum: 128, want: nil, refuse: true},
		{name: "missing_value", body: `{"index":}`, maximum: 128, want: nil, refuse: true},
		{name: "missing_colon", body: `{"index" 1}`, maximum: 128, want: nil, refuse: true},
		{name: "missing_close", body: `{"index":1`, maximum: 128, want: nil, refuse: true},
		{name: "single_quoted_key", body: `{'index':1}`, maximum: 128, want: nil, refuse: true},
		{name: "unquoted_key", body: `{index:1}`, maximum: 128, want: nil, refuse: true},
		{name: "invalid_UTF8_key", body: "{\"\xff\":1}", maximum: 128, want: nil, refuse: true},
		{name: "unpaired_surrogate", body: `{"\ud800":1}`, maximum: 128, want: nil, refuse: true},
		{name: "NUL_after_prefix", body: valid + "\x00", maximum: 128, want: []streamDocument{first}, refuse: true},
		{name: "garbage_after_prefix", body: valid + "broken", maximum: 128, want: []streamDocument{first}, refuse: true},
		{name: "truncated_tail", body: valid + `{"index":`, maximum: 128, want: []streamDocument{first}, refuse: true},
		{name: "unknown_tail", body: valid + `{"extra":1}`, maximum: 128, want: []streamDocument{first}, refuse: true},
		{name: "invalid_tail_is_not_skipped", body: valid + `null` + valid, maximum: 128, want: []streamDocument{first}, refuse: true},
		{name: "exact_extent", body: valid, maximum: uint64(len(valid)), want: []streamDocument{first}, refuse: false},
		{name: "one_over_extent", body: valid, maximum: uint64(len(valid) - 1), want: nil, refuse: true},
		{name: "leading_whitespace_counts_toward_extent", body: " " + valid, maximum: uint64(len(valid)), want: nil, refuse: true},
		{name: "exact_extent_many_documents", body: strings.Repeat(valid, 17), maximum: uint64(len(valid)), want: slices.Repeat([]streamDocument{first}, 17), refuse: false},
		{name: "oversize_tail_preserves_prefix", body: valid + `{"index":1000000,"value":255}`, maximum: uint64(len(valid)), want: []streamDocument{first}, refuse: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			limits := core.DefaultStrictJSONLimits()
			var err error
			limits.DocumentMaximumBytes, err = core.NewByteCount(tc.maximum)
			if err != nil {
				t.Fatal(err)
			}
			var got []streamDocument
			refusals := 0
			for document, err := range jsonio.Documents[streamDocument](t.Context(), jsonio.Request{Source: strings.NewReader(tc.body), Limits: limits}) {
				if err != nil {
					if !errors.Is(err, core.ErrJSONContract) || document != (streamDocument{}) || refusals != 0 {
						t.Fatalf("refusal = %v/%v after %d refusals", document, err, refusals)
					}
					refusals++
					continue
				}
				if refusals != 0 {
					t.Fatal("admitted document after terminal refusal")
				}
				got = append(got, document)
			}
			if !slices.Equal(got, tc.want) || (refusals != 0) != tc.refuse {
				t.Fatalf("documents/refusals = %v/%d, want %v/%t", got, refusals, tc.want, tc.refuse)
			}
		})
	}
}

func TestJSONDocumentsReadLifetime(t *testing.T) {
	t.Parallel()
	const body = `{"index":1,"value":2}`
	for _, terminal := range []error{io.ErrUnexpectedEOF, io.ErrClosedPipe, context.Canceled, context.DeadlineExceeded, errors.Join(io.EOF, io.ErrClosedPipe)} {
		source := io.MultiReader(strings.NewReader(body), iotest.ErrReader(terminal))
		count, refusals := 0, 0
		for document, err := range jsonio.Documents[streamDocument](t.Context(), jsonio.Request{Source: source, Limits: core.DefaultStrictJSONLimits()}) {
			if err != nil {
				if !errors.Is(err, terminal) || document != (streamDocument{}) {
					t.Fatalf("terminal read = %v/%v, want cause %v", document, err, terminal)
				}
				refusals++
				continue
			}
			count++
		}
		if count != 1 || refusals != 1 {
			t.Fatalf("read observations = %d/%d, want prefix plus one refusal", count, refusals)
		}
	}
	source := &jsonStreamReadCounter{Reader: strings.NewReader(strings.Repeat(body, 100))}
	for document, err := range jsonio.Documents[streamDocument](t.Context(), jsonio.Request{Source: source, Limits: core.DefaultStrictJSONLimits()}) {
		if err != nil || document.Index != 1 {
			t.Fatalf("first document = %v/%v", document, err)
		}
		break
	}
	if source.calls != 1 {
		t.Fatalf("stopped consumer read calls = %d, want one", source.calls)
	}
	for _, cancelled := range []bool{false, true} {
		duration := temporal.Duration{}
		if cancelled {
			var err error
			duration, err = temporal.DurationFromSeconds(60)
			if err != nil {
				t.Fatal(err)
			}
		}
		ctx, cancel, err := temporal.WithTimeout(temporal.TimeoutRequest{Parent: t.Context(), Duration: duration})
		if err != nil {
			t.Fatal(err)
		}
		want := context.DeadlineExceeded
		if cancelled {
			cancel()
			want = context.Canceled
		}
		source := &jsonStreamReadCounter{Reader: strings.NewReader(body)}
		refusals := 0
		for document, err := range jsonio.Documents[streamDocument](ctx, jsonio.Request{Source: source, Limits: core.DefaultStrictJSONLimits()}) {
			if document != (streamDocument{}) || !errors.Is(err, want) {
				t.Fatalf("terminal context = %v/%v, want %v", document, err, want)
			}
			refusals++
		}
		cancel()
		if source.calls != 0 || refusals != 1 {
			t.Fatalf("terminal context reads/refusals = %d/%d", source.calls, refusals)
		}
	}
}

type jsonStreamReadCounter struct {
	io.Reader
	calls int
}

func (r *jsonStreamReadCounter) Read(p []byte) (int, error) { r.calls++; return r.Reader.Read(p) }

func FuzzJSONDocumentsByteConservation(f *testing.F) {
	f.Add([]byte{0, 1, 127, 255}, uint8(1))
	f.Add([]byte{}, uint8(17))
	f.Add(bytes.Repeat([]byte{42}, 4096), uint8(7))
	f.Fuzz(func(t *testing.T, data []byte, chunk uint8) {
		source := &generatedJSONDocumentReader{data: data, chunk: int(chunk) + 1}
		seen := 0
		for document, err := range jsonio.Documents[streamDocument](t.Context(), jsonio.Request{Source: source, Limits: core.DefaultStrictJSONLimits()}) {
			if err != nil {
				t.Fatal(err)
			}
			if seen >= len(data) || document.Index != uint64(seen%1000001) || document.Value != data[seen] {
				t.Fatalf("document %d = %+v differs from source", seen, document)
			}
			seen++
		}
		if seen != len(data) {
			t.Fatalf("documents = %d, want %d", seen, len(data))
		}
	})
}

type generatedJSONDocumentReader struct {
	data         []byte
	pending      []byte
	index, chunk int
}

func (r *generatedJSONDocumentReader) Read(p []byte) (int, error) {
	if len(r.pending) == 0 {
		if r.index == len(r.data) {
			return 0, io.EOF
		}
		encoded, err := core.MarshalCanonicalJSONDocument(streamDocument{Index: uint64(r.index % 1000001), Value: r.data[r.index]})
		if err != nil {
			return 0, err
		}
		r.pending = encoded
		r.index++
	}
	n := copy(p[:min(len(p), r.chunk)], r.pending)
	r.pending = r.pending[n:]
	return n, nil
}
