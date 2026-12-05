package timeproof

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"testing"

	"github.com/deliri/primitive/v2026/core"
)

func TestTimestampSourcePreservesIndependentVerification(t *testing.T) {
	t.Parallel()
	fixture := loadAuthenticFixture(t)
	requestJSON, err := fixture.request.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	source := TimestampSource{Request: fixture.request, Response: fixture.response}
	canonical, err := source.MarshalJSON()
	expected := fmt.Appendf(nil, `{"request":%s,"response":%q}`, requestJSON, base64.StdEncoding.EncodeToString(fixture.response))
	if err != nil || !bytes.Equal(canonical, expected) {
		t.Fatalf("source document differs from the captured request and response: %v", err)
	}
	var decoded TimestampSource
	if err := decoded.UnmarshalJSON(canonical); err != nil {
		t.Fatal(err)
	}
	proof, err := Verify(VerifyRequest{Request: decoded.Request, Response: decoded.Response, ExpectedDigest: fixture.digest})
	if err != nil || proof.Validate() != nil || proof.Evidence().ResponseDigest() != core.SHA256Of(fixture.response) {
		t.Fatalf("retained source failed independent verification: %v", err)
	}
	foreign := core.SHA256Of([]byte("different ledger commitment"))
	if proof, err := Verify(VerifyRequest{Request: decoded.Request, Response: decoded.Response, ExpectedDigest: foreign}); !errors.Is(err, core.ErrTimeProofInvalid) || proof.Validate() == nil {
		t.Fatalf("retained source verified for a foreign digest: %v", err)
	}
}

func TestTimestampSourceRefusalsPreserveReceiver(t *testing.T) {
	t.Parallel()
	fixture := loadAuthenticFixture(t)
	original := TimestampSource{Request: fixture.request, Response: fixture.response}
	canonical, err := original.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	for _, trial := range []struct {
		name string
		data []byte
		want error
	}{
		{"empty", nil, core.ErrTimeProofContract},
		{"null", []byte("null"), core.ErrJSONContract},
		{"extra field", append(append([]byte{}, canonical[:len(canonical)-1]...), []byte(`,"verified":true}`)...), core.ErrJSONContract},
		{"alternate formatting", append([]byte(" "), canonical...), core.ErrJSONContract},
	} {
		t.Run(trial.name, func(t *testing.T) {
			candidate := original
			err := candidate.UnmarshalJSON(trial.data)
			observed, marshalErr := candidate.MarshalJSON()
			if !errors.Is(err, trial.want) || marshalErr != nil || !bytes.Equal(observed, canonical) {
				t.Fatalf("source refusal changed the existing document: %v, %v", err, marshalErr)
			}
		})
	}
}
