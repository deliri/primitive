package timeproof

import (
	"bytes"
	"encoding/asn1"
	"errors"
	"testing"

	"github.com/deliri/primitive/v2026/core"
)

// Decode the RFC 3161 fields in sequence order. The standard library permits
// trailing elements in a decoded struct, so check both sequence boundaries
// explicitly. A refusal has exactly one PKIStatusInfo and no response token.
func refusalStatusContents(response []byte) []byte {
	var entries []asn1.RawValue
	trailing, err := asn1.Unmarshal(response, &entries)
	if err != nil || len(trailing) != 0 || len(entries) != 1 {
		return nil
	}
	info := entries[0]
	if info.Class != asn1.ClassUniversal || info.Tag != asn1.TagSequence || !info.IsCompound {
		return nil
	}
	return info.Bytes
}

func decodeRefusalSource(response []byte) (int, asn1.BitString, bool) {
	var status int
	fields, err := asn1.Unmarshal(refusalStatusContents(response), &status)
	if err != nil {
		return 0, asn1.BitString{}, false
	}
	// Decode PKIFreeText as strings to check its contents independently
	// of the production parser, which walks encoded spans.
	var text []string
	fields, err = asn1.UnmarshalWithParams(fields, &text, "optional")
	if err != nil || text != nil && len(text) == 0 {
		return 0, asn1.BitString{}, false
	}
	var failure asn1.BitString
	fields, err = asn1.UnmarshalWithParams(fields, &failure, "optional")
	return status, failure, err == nil && len(fields) == 0
}

func fuzzRefusalSource(t *testing.T, response []byte, refusal Refusal) {
	t.Helper()
	status, failure, ok := decodeRefusalSource(response)
	if !ok {
		t.Fatalf("decodeRefusalSource rejected %d bytes, want one complete status and no token", len(response))
	}
	wantStatus, err := refusal.Status().rfcValue()
	if err != nil || status != wantStatus {
		t.Fatalf("refusal source status = %d, typed status = %d (%v), want equality", status, wantStatus, err)
	}
	codes := refusal.Codes()
	for _, code := range codes {
		bit, err := code.rfcBit()
		if err != nil || failure.At(int(bit)) != 1 {
			t.Fatalf("refusal code %v bit = %d (%v), want a set source bit", code, bit, err)
		}
	}
	setCount := 0
	for bit := 0; bit < failure.BitLength; bit++ {
		setCount += failure.At(bit)
	}
	if setCount != len(codes) {
		t.Fatalf("refusal source set bits = %d, want %d retained typed codes", setCount, len(codes))
	}
}

func addRefusalResponseSeeds(f *testing.F, fixture authenticFixture) {
	f.Helper()
	status, err := RefusalStatusRejection.rfcValue()
	if err != nil {
		f.Fatalf("RefusalStatus.rfcValue() error = %v, want nil", err)
	}
	response := encodeSequence(encodeSequence(encodeStatusInteger(f, status), encodeStatusText(f, "refused")))
	canonical := response
	proof, err := Verify(VerifyRequest{Response: canonical, Request: fixture.request, ExpectedDigest: fixture.digest})
	if !errors.Is(err, core.ErrTimeProofRefused) || !timestampHasNoProof(proof) {
		f.Fatalf("Verify(refusal seed) = (%+v, %v), want zero and typed refusal", proof, err)
	}
	f.Add(canonical)
	malformed := bytes.Clone(canonical)
	index := bytes.Index(malformed, []byte("refused"))
	if index < 0 {
		f.Fatalf("refusal text offset = %d, want present typed fixture text", index)
	}
	malformed[index] = 0xff
	f.Add(malformed)
}

func TestRefusalSourceSequenceOrder(t *testing.T) {
	t.Parallel()
	status := encodeStatusInteger(t, 2)
	text := encodeStatusText(t, "refused")
	failure := encodeFailInfo(t, 1, 0)
	complete := encodeSequence(status, text, failure)
	invalidText := bytes.Replace(text, []byte("refused"), []byte("\xffefused"), 1)
	for _, tc := range []struct {
		name     string
		response []byte
		valid    bool
		hasBit   bool
	}{
		{name: "status alone", response: encodeSequence(encodeSequence(status)), valid: true},
		{name: "text only", response: encodeSequence(encodeSequence(status, text)), valid: true},
		{name: "failure only", response: encodeSequence(encodeSequence(status, failure)), valid: true, hasBit: true},
		{name: "both optional fields", response: encodeSequence(complete), valid: true, hasBit: true},
		{name: "missing status", response: encodeSequence(encodeSequence(text))},
		{name: "swapped optional fields", response: encodeSequence(encodeSequence(status, failure, text))},
		{name: "extra status field", response: encodeSequence(encodeSequence(status, text, failure, failure))},
		{name: "unexpected token", response: encodeSequence(complete, encodeSequence())},
		{name: "trailing bytes", response: append(encodeSequence(complete), 0)},
		{name: "invalid UTF-8", response: encodeSequence(encodeSequence(status, invalidText))},
		{name: "empty text sequence", response: encodeSequence(encodeSequence(status, encodeSequence()))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			code, bits, ok := decodeRefusalSource(tc.response)
			if ok != tc.valid || ok && (code != 2 || (bits.At(0) == 1) != tc.hasBit) {
				t.Fatalf("decodeRefusalSource = (%d, %v, %t), want valid=%t, bit zero set=%t", code, bits, ok, tc.valid, tc.hasBit)
			}
		})
	}
}
