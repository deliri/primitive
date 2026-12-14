package attest

import (
	"bytes"
	"encoding/base64"
	"errors"
	"testing"

	"github.com/deliri/primitive/v2026/core"
)

func FuzzMLDSA87SignatureExternalJSONDoor(f *testing.F) {
	survivor, err := ParseMLDSA87Signature(bytes.Repeat([]byte{0x5a}, MLDSA87SignatureBytes))
	if err != nil {
		f.Fatal(err)
	}
	wire := func(n int) []byte {
		return []byte(`"` + base64.StdEncoding.EncodeToString(make([]byte, n)) + `"`)
	}
	canonical := wire(MLDSA87SignatureBytes)
	badPadding := bytes.Clone(canonical)
	badPadding[len(badPadding)-4] = 'B'
	for _, seed := range [][]byte{nil, []byte("null"), []byte(`""`), canonical, badPadding, wire(MLDSA87SignatureBytes - 1), wire(MLDSA87SignatureBytes + 1), canonical[1:], canonical[:len(canonical)-1]} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		decode := attestExternalJSONDoors.MLDSA87Signature
		var fresh MLDSA87Signature
		prior := survivor
		freshErr := decode(&fresh, data)
		priorErr := decode(&prior, data)
		if nilErr := decode(nil, data); !errors.Is(nilErr, core.ErrJSONContract) {
			t.Fatalf("nil receiver error = %v, want %v", nilErr, core.ErrJSONContract)
		}
		// Re-encoding catches alternate padding bits and ignored line breaks.
		var raw []byte
		valid := false
		if len(data) == len(canonical) && data[0] == '"' && data[len(data)-1] == '"' {
			text := string(data[1 : len(data)-1])
			decoded, err := base64.StdEncoding.DecodeString(text)
			valid = err == nil && len(decoded) == MLDSA87SignatureBytes && base64.StdEncoding.EncodeToString(decoded) == text
			raw = decoded
		}
		if !valid {
			if !errors.Is(freshErr, core.ErrJSONContract) || !errors.Is(priorErr, core.ErrJSONContract) || fresh != (MLDSA87Signature{}) || prior != survivor {
				t.Fatalf("invalid encoding errors = (%v, %v), changed signatures = (%t, %t), want two JSON refusals and no changes", freshErr, priorErr, fresh != (MLDSA87Signature{}), prior != survivor)
			}
			return
		}
		if freshErr != nil || priorErr != nil || fresh != prior {
			t.Fatalf("canonical signature decode failed or depended on prior value: %v, %v", freshErr, priorErr)
		}
		got, err := fresh.Bytes()
		encoded, encodeErr := fresh.MarshalJSON()
		if err != nil || encodeErr != nil || !bytes.Equal(got, raw) || !bytes.Equal(encoded, data) {
			t.Fatalf("signature bytes or canonical JSON changed: %v, %v", err, encodeErr)
		}
	})
}
