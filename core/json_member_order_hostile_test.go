package core

import (
	"bytes"
	jsonv2 "encoding/json/v2"
	"errors"
	"sync"
	"testing"
)

// The ordered fixtures keep their Go fields in a different order from their
// wire order. Each twin declares the same fields in wire order and carries no
// declaration, so Go's own encoding of the twin is the independent oracle: an
// ordered struct may move its fields, never its bytes.

type memberOrderLeaf struct {
	JSONMemberOrder `members:"Label,Unit,Weight"`
	Unit            string `json:"unit"`
	Label           string `json:"label"`
	Weight          int64  `json:"weight,omitzero"`
}

type memberOrderLeafTwin struct {
	Label  string `json:"label"`
	Unit   string `json:"unit"`
	Weight int64  `json:"weight,omitzero"`
}

type memberOrderRecord struct {
	JSONMemberOrder `members:"Next,Opaque,ByName,Tenant,Note,Leaf,Leaves,Count,Kind"`
	Opaque          any                        `json:"opaque"`
	ByName          map[string]memberOrderLeaf `json:"by_name"`
	Next            *memberOrderLeaf           `json:"next"`
	Note            string                     `json:"note,omitempty"`
	Tenant          string                     `json:"tenant"`
	Hidden          string                     `json:"-"`
	Leaves          []memberOrderLeaf          `json:"leaves"`
	Leaf            memberOrderLeaf            `json:"leaf"`
	scratch         int
	Count           int64 `json:"count,string"`
	Kind            uint8 `json:"kind"`
}

type memberOrderRecordTwin struct {
	Next    *memberOrderLeafTwin           `json:"next"`
	Opaque  any                            `json:"opaque"`
	ByName  map[string]memberOrderLeafTwin `json:"by_name"`
	Tenant  string                         `json:"tenant"`
	Note    string                         `json:"note,omitempty"`
	Hidden  string                         `json:"-"`
	Leaf    memberOrderLeafTwin            `json:"leaf"`
	Leaves  []memberOrderLeafTwin          `json:"leaves"`
	Count   int64                          `json:"count,string"`
	scratch int
	Kind    uint8 `json:"kind"`
}

// memberOrderScalarFirst writes its scalar first, where no layout would put it.
type memberOrderScalarFirst struct {
	JSONMemberOrder `members:"First,Second"`
	Second          string
	First           uint64
}

type memberOrderEmpty struct {
	JSONMemberOrder `members:""`
	scratch         int
}

// memberOrderOwnedValue owns its codec and lends its fields to the shared door.
type memberOrderOwnedValue struct {
	JSONMemberOrder `members:"First,Second"`
	Second          string `json:"second"`
	First           uint64 `json:"first"`
}

func (v memberOrderOwnedValue) MarshalJSON() ([]byte, error) {
	type wire memberOrderOwnedValue
	return MarshalCanonicalJSONDocument(wire(v))
}

// memberOrderOwnedPointer owns a spelling its fields never produce.
type memberOrderOwnedPointer struct {
	JSONMemberOrder `members:"First,Second"`
	Second          string `json:"second"`
	First           uint64 `json:"first"`
}

func (*memberOrderOwnedPointer) MarshalJSON() ([]byte, error) { return []byte(`"owned"`), nil }

type memberOrderOwnedText struct {
	JSONMemberOrder `members:"First,Second"`
	Second          string `json:"second"`
	First           uint64 `json:"first"`
}

func (v memberOrderOwnedText) MarshalText() ([]byte, error) { return []byte(v.Second), nil }

func memberOrderRecordFixture() (memberOrderRecord, memberOrderRecordTwin) {
	record := memberOrderRecord{
		Opaque:  memberOrderLeaf{Label: "opaque", Weight: 9},
		ByName:  map[string]memberOrderLeaf{"a": {Label: "ay", Weight: 1}},
		Next:    &memberOrderLeaf{Unit: "kg", Label: "next", Weight: 3},
		Tenant:  "tenant-1",
		Hidden:  "never written",
		Leaves:  []memberOrderLeaf{{Label: "zero weight"}, {Label: "quote \" and é", Weight: -7}},
		Leaf:    memberOrderLeaf{Unit: "m", Label: "leaf", Weight: 2},
		scratch: 4,
		Count:   1 << 53,
		Kind:    7,
	}
	twin := memberOrderRecordTwin{
		Next:    &memberOrderLeafTwin{Label: "next", Unit: "kg", Weight: 3},
		Opaque:  memberOrderLeafTwin{Label: "opaque", Weight: 9},
		ByName:  map[string]memberOrderLeafTwin{"a": {Label: "ay", Weight: 1}},
		Tenant:  "tenant-1",
		Hidden:  "never written",
		Leaf:    memberOrderLeafTwin{Label: "leaf", Unit: "m", Weight: 2},
		Leaves:  []memberOrderLeafTwin{{Label: "zero weight"}, {Label: "quote \" and é", Weight: -7}},
		Count:   1 << 53,
		scratch: 4,
		Kind:    7,
	}
	return record, twin
}

func TestJSONMemberOrderWritesTheDeclaredOrderLayerTriad(t *testing.T) {
	t.Parallel()

	record, twin := memberOrderRecordFixture()
	absent, absentTwin := record, twin
	absent.Next, absentTwin.Next = nil, nil
	absent.Opaque, absentTwin.Opaque = nil, nil
	absent.Note, absentTwin.Note = "kept when present", "kept when present"

	cases := []struct {
		name    string
		ordered func() ([]byte, error)
		oracle  func() ([]byte, error)
		want    string
	}{
		{
			name:    "moved fields with nested value, slice, pointer, interface and map members keep the wire order",
			ordered: func() ([]byte, error) { return MarshalCanonicalJSONDocument(record) },
			oracle:  func() ([]byte, error) { return jsonv2.Marshal(twin) },
			want:    `{"next":{"label":"next","unit":"kg","weight":3},"opaque":{"label":"opaque","unit":"","weight":9},"by_name":{"a":{"label":"ay","unit":"","weight":1}},"tenant":"tenant-1","leaf":{"label":"leaf","unit":"m","weight":2},"leaves":[{"label":"zero weight","unit":""},{"label":"quote \" and é","unit":"","weight":-7}],"count":"9007199254740992","kind":7}`,
		},
		{
			name:    "pointer root follows the same declaration",
			ordered: func() ([]byte, error) { return MarshalCanonicalJSONDocument(&record) },
			oracle:  func() ([]byte, error) { return jsonv2.Marshal(&twin) },
		},
		{
			name:    "nil pointer and nil interface members stay null and a present optional member keeps its place",
			ordered: func() ([]byte, error) { return MarshalCanonicalJSONDocument(absent) },
			oracle:  func() ([]byte, error) { return jsonv2.Marshal(absentTwin) },
		},
		{
			name: "a scalar is written first and untagged fields keep their Go names",
			ordered: func() ([]byte, error) {
				return MarshalCanonicalJSONDocument(memberOrderScalarFirst{Second: "two", First: 1})
			},
			want: `{"First":1,"Second":"two"}`,
		},
		{
			name:    "a struct with no encoded field declares the empty order",
			ordered: func() ([]byte, error) { return MarshalCanonicalJSONDocument(memberOrderEmpty{scratch: 1}) },
			want:    `{}`,
		},
		{
			name: "a value codec that lends its fields to the door writes the declared order",
			ordered: func() ([]byte, error) {
				return MarshalCanonicalJSONDocument(memberOrderOwnedValue{Second: "two", First: 1})
			},
			want: `{"first":1,"second":"two"}`,
		},
		{
			name: "a pointer codec keeps the spelling its owner chose",
			ordered: func() ([]byte, error) {
				return MarshalCanonicalJSONDocument([]memberOrderOwnedPointer{{Second: "two", First: 1}})
			},
			want: `["owned"]`,
		},
		{
			name: "a text codec keeps its string spelling",
			ordered: func() ([]byte, error) {
				return MarshalCanonicalJSONDocument(memberOrderOwnedText{Second: "two", First: 1})
			},
			want: `"two"`,
		},
		{
			name:    "the declaration itself encodes as an empty object and orders nothing",
			ordered: func() ([]byte, error) { return MarshalCanonicalJSONDocument(JSONMemberOrder{}) },
			want:    `{}`,
		},
		{
			name:    "a struct without a declaration keeps Go's field order",
			ordered: func() ([]byte, error) { return MarshalCanonicalJSONDocument(twin) },
			oracle:  func() ([]byte, error) { return jsonv2.Marshal(twin) },
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			want := []byte(tc.want)
			if tc.oracle != nil {
				twinEncoding, err := tc.oracle()
				if err != nil || (tc.want != "" && string(twinEncoding) != tc.want) {
					t.Fatalf("wire-order twin = %s, %v; want pinned %s and nil", twinEncoding, err, tc.want)
				}
				want = twinEncoding
			}
			got, err := tc.ordered()
			if err != nil || !bytes.Equal(got, want) {
				t.Fatalf("ordered encoding = %s, %v; want %s, nil", got, err, want)
			}
		})
	}
}

// Go's encoder alone follows field order, which is why the door owns the
// declaration: this pins that the fixture's fields really moved.
func TestJSONMemberOrderFixtureFieldsMovedAwayFromTheWireOrder(t *testing.T) {
	t.Parallel()

	record, twin := memberOrderRecordFixture()
	moved, err := jsonv2.Marshal(record)
	if err != nil {
		t.Fatalf("plain encoding error = %v, want nil", err)
	}
	wire, err := jsonv2.Marshal(twin)
	if err != nil {
		t.Fatalf("twin encoding error = %v, want nil", err)
	}
	if bytes.Equal(moved, wire) {
		t.Fatalf("plain encoding of the moved struct = wire order %s, want a different order", wire)
	}
}

func TestJSONMemberOrderDecodesWithoutTheDeclaration(t *testing.T) {
	t.Parallel()

	want := memberOrderLeaf{Unit: "kg", Label: "decoded", Weight: 5}
	encoded, err := MarshalCanonicalJSONDocument(want)
	if err != nil {
		t.Fatalf("MarshalCanonicalJSONDocument() error = %v, want nil", err)
	}
	var got memberOrderLeaf
	if err := jsonv2.Unmarshal(encoded, &got, jsonv2.RejectUnknownMembers(true)); err != nil || got != want {
		t.Fatalf("strict decoding of %s = %+v, %v; want %+v, nil", encoded, got, err, want)
	}
	reversed := []byte(`{"weight":5,"unit":"kg","label":"decoded"}`)
	if err := jsonv2.Unmarshal(reversed, &got, jsonv2.RejectUnknownMembers(true)); err != nil || got != want {
		t.Fatalf("strict decoding of %s = %+v, %v; want %+v, nil", reversed, got, err, want)
	}
}

type memberOrderMissing struct {
	JSONMemberOrder `members:"First"`
	Second          string
	First           uint64
}

type memberOrderExtra struct {
	JSONMemberOrder `members:"First,Second,Third"`
	Second          string
	First           uint64
}

type memberOrderRepeated struct {
	JSONMemberOrder `members:"First,First"`
	Second          string
	First           uint64
}

type memberOrderWireName struct {
	JSONMemberOrder `members:"first,Second"`
	Second          string
	First           uint64 `json:"first"`
}

type memberOrderNamesOmitted struct {
	JSONMemberOrder `members:"First,Second"`
	Second          string `json:"-"`
	Third           string
	First           uint64
}

type memberOrderNamesUnexported struct {
	JSONMemberOrder `members:"First,second"`
	second          string
	Third           string
	First           uint64
}

type memberOrderUndeclared struct {
	JSONMemberOrder
	First uint64
}

type memberOrderSecondEmbedded struct {
	JSONMemberOrder `members:"First"`
	memberOrderLeafTwin
	First uint64
}

type memberOrderInherited struct {
	memberOrderLeaf
	First uint64
}

type memberOrderPointerEmbedded struct {
	*JSONMemberOrder `members:"First"`
	First            uint64
}

type memberOrderNamedBeside struct {
	JSONMemberOrder `members:"First,Other"`
	Other           JSONMemberOrder
	First           uint64
}

func TestJSONMemberOrderRefusesEveryIncompleteDeclaration(t *testing.T) {
	t.Parallel()

	cases := []struct {
		document any
		name     string
	}{
		{name: "one encoded field is left out", document: memberOrderMissing{Second: "two", First: 1}},
		{name: "one name beyond the encoded fields", document: memberOrderExtra{Second: "two", First: 1}},
		{name: "one field named twice in place of another", document: memberOrderRepeated{Second: "two", First: 1}},
		{name: "the JSON member name in place of the Go field name", document: memberOrderWireName{Second: "two", First: 1}},
		{name: "a field tagged out of the encoding is named", document: memberOrderNamesOmitted{Second: "two", Third: "three", First: 1}},
		{name: "an unexported field is named", document: memberOrderNamesUnexported{second: "two", Third: "three", First: 1}},
		{name: "encoded fields without any declared order", document: memberOrderUndeclared{First: 1}},
		{name: "a second embedded struct would be inlined", document: memberOrderSecondEmbedded{First: 1}},
		{name: "the order is inherited through an embedded struct", document: memberOrderInherited{First: 1}},
		{name: "the declaration is embedded by pointer", document: memberOrderPointerEmbedded{JSONMemberOrder: &JSONMemberOrder{}, First: 1}},
		{name: "a named declaration field beside the embedded one", document: memberOrderNamedBeside{First: 1}},
		{name: "a refused struct nested below a sound root", document: []any{memberOrderLeaf{Label: "sound"}, &memberOrderMissing{First: 1}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// The second attempt reads the retained decision for the type.
			for attempt := range 2 {
				got, err := MarshalCanonicalJSONDocument(tc.document)
				if !errors.Is(err, ErrJSONContract) || got != nil {
					t.Fatalf("MarshalCanonicalJSONDocument(%T) attempt %d = %s, %v; want nil, %v", tc.document, attempt, got, err, ErrJSONContract)
				}
			}
		})
	}
}

type memberOrderShared struct {
	JSONMemberOrder `members:"First,Second"`
	Second          string `json:"second"`
	First           uint64 `json:"first"`
}

func TestJSONMemberOrderFirstEncodingsOfOneTypeAgreeAcrossGoroutines(t *testing.T) {
	t.Parallel()

	const workers = 16
	const want = `{"first":1,"second":"two"}`
	results := make([]string, workers)
	failures := make([]error, workers)
	var start, done sync.WaitGroup
	start.Add(1)
	for worker := range workers {
		done.Go(func() {
			start.Wait()
			encoded, err := MarshalCanonicalJSONDocument(memberOrderShared{Second: "two", First: 1})
			results[worker], failures[worker] = string(encoded), err
		})
	}
	start.Done()
	done.Wait()
	for worker := range workers {
		if failures[worker] != nil || results[worker] != want {
			t.Fatalf("worker %d encoding = %s, %v; want %s, nil", worker, results[worker], failures[worker], want)
		}
	}
}

// FuzzJSONMemberOrderMatchesTheWireOrderTwin holds the ordered encoding
// byte-identical to Go's encoding of the wire-order twin for every value the
// members can carry, including escapes, omission and invalid UTF-8 refusal.
func FuzzJSONMemberOrderMatchesTheWireOrderTwin(f *testing.F) {
	f.Add("label", int64(0), "tenant", "", uint8(0), int64(1))
	f.Add("", int64(-1), "", "note", uint8(255), int64(-1<<63))
	f.Add("quote \" slash \\ <html>", int64(1<<62), " é\U0001f600", "\x00\x1f", uint8(7), int64(1<<53))
	f.Add("invalid \xff", int64(3), "truncated \xe2\x82", "ok", uint8(1), int64(0))
	f.Fuzz(func(t *testing.T, label string, weight int64, tenant, note string, kind uint8, count int64) {
		leaf, leafTwin := memberOrderLeaf{Unit: note, Label: label, Weight: weight}, memberOrderLeafTwin{Label: label, Unit: note, Weight: weight}
		record := memberOrderRecord{
			Opaque: leaf, ByName: map[string]memberOrderLeaf{tenant: leaf}, Next: &leaf, Note: note, Tenant: tenant,
			Hidden: label, Leaves: []memberOrderLeaf{leaf, {}}, Leaf: leaf, Count: count, Kind: kind,
		}
		twin := memberOrderRecordTwin{
			Next: &leafTwin, Opaque: leafTwin, ByName: map[string]memberOrderLeafTwin{tenant: leafTwin}, Tenant: tenant,
			Note: note, Hidden: label, Leaf: leafTwin, Leaves: []memberOrderLeafTwin{leafTwin, {}}, Count: count, Kind: kind,
		}
		want, wantErr := jsonv2.Marshal(twin)
		got, gotErr := MarshalCanonicalJSONDocument(record)
		if wantErr != nil {
			if !errors.Is(gotErr, ErrJSONContract) || got != nil {
				t.Fatalf("ordered encoding = %s, %v; want nil, %v because the twin refused with %v", got, gotErr, ErrJSONContract, wantErr)
			}
			return
		}
		if gotErr != nil || !bytes.Equal(got, want) {
			t.Fatalf("ordered encoding = %s, %v; want %s, nil", got, gotErr, want)
		}
		// The ordered bytes still decode to the typed facts that were encoded.
		var decoded memberOrderRecord
		if err := jsonv2.Unmarshal(got, &decoded, jsonv2.RejectUnknownMembers(true)); err != nil {
			t.Fatalf("strict decoding of %s error = %v, want nil", got, err)
		}
		if decoded.Next == nil || *decoded.Next != leaf || decoded.Leaf != leaf || decoded.Tenant != tenant || decoded.Note != note || decoded.Kind != kind || decoded.Count != count || decoded.Hidden != "" {
			t.Fatalf("strict decoding of %s = %+v, want the encoded leaf %+v, tenant %q, note %q, kind %d and count %d", got, decoded, leaf, tenant, note, kind, count)
		}
	})
}

func BenchmarkMarshalCanonicalJSONDocumentDeclaredMemberOrder(b *testing.B) {
	b.ReportAllocs()
	record, twin := memberOrderRecordFixture()
	benchmarkMemberOrderDocument(b, record, twin)
}

// BenchmarkMarshalCanonicalJSONDocumentGoFieldOrder is the same document
// through the same door without a declaration.
func BenchmarkMarshalCanonicalJSONDocumentGoFieldOrder(b *testing.B) {
	b.ReportAllocs()
	_, twin := memberOrderRecordFixture()
	benchmarkMemberOrderDocument(b, twin, twin)
}

func benchmarkMemberOrderDocument[Document any](b *testing.B, document Document, twin memberOrderRecordTwin) {
	b.Helper()
	want, err := jsonv2.Marshal(twin)
	if err != nil || len(want) == 0 {
		b.Fatalf("twin encoding = %d bytes, %v; want a non-empty document", len(want), err)
	}
	var got []byte
	for b.Loop() {
		encoded, err := MarshalCanonicalJSONDocument(document)
		if err != nil {
			b.Fatalf("MarshalCanonicalJSONDocument() error = %v, want nil", err)
		}
		got = encoded
	}
	if !bytes.Equal(got, want) {
		b.Fatalf("encoded document = %s, want %s", got, want)
	}
}
