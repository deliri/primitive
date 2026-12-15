package attest_test

import (
	"bytes"
	"crypto/mldsa"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json/v2"
	"errors"
	"fmt"
	"github.com/deliri/primitive/v2026/attest"
	"github.com/deliri/primitive/v2026/core"
	"testing"
)

func TestMLDSA87CanonicalAttestation(t *testing.T) {
	t.Parallel()
	seed := bytes.Repeat([]byte{7}, mldsa.PrivateKeySize)
	private, err := mldsa.NewPrivateKey(mldsa.MLDSA87(), seed)
	if err != nil {
		t.Fatal(err)
	}
	key, err := attest.AdoptMLDSA87Key(seed)
	clear(seed)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := key.Destroy(); err != nil {
			t.Errorf("key.Destroy() error = %v, want nil", err)
		}
	}()
	public, err := key.PublicKey()
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%#v", key); got != core.RedactedValueText {
		t.Fatal("signing key redaction = false, want true")
	}
	body := literalBody{domain: testDomainPrimary, value: []byte("receipt")}
	sig, err := attest.SignMLDSA87(body, key)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := sig.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	id := sha256.Sum256(private.PublicKey().Bytes())
	frame := binary.BigEndian.AppendUint64(id[:], uint64(len(body.value)))
	digest := sha256.Sum256(body.value)
	if err := mldsa.Verify(private.PublicKey(), append(frame, digest[:]...), raw, &mldsa.Options{Context: "primitive-attest-mldsa87-v1/test-primary-2026"}); err != nil {
		t.Fatalf("independent signature verification = %v, want nil", err)
	}
	encoded, err := json.Marshal(sig)
	if err != nil {
		t.Fatal(err)
	}
	var restored attest.MLDSA87Signature
	if err := json.Unmarshal(encoded, &restored); err != nil || restored != sig {
		t.Fatalf("signature round trip equal = %t, error = %v, want true, nil", restored == sig, err)
	}
	if err := attest.VerifyMLDSA87(body, restored, public); err != nil {
		t.Fatal(err)
	}
	other, err := attest.AdoptMLDSA87Key(bytes.Repeat([]byte{8}, mldsa.PrivateKeySize))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := other.Destroy(); err != nil {
			t.Errorf("other.Destroy() error = %v, want nil", err)
		}
	}()
	foreign, err := other.PublicKey()
	if err != nil {
		t.Fatal(err)
	}
	raw[0] ^= 1
	altered, err := attest.ParseMLDSA87Signature(raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		trusted attest.MLDSA87PublicKey
		name    string
		sig     attest.MLDSA87Signature
		body    literalBody
	}{
		{name: "body", body: literalBody{domain: testDomainPrimary, value: []byte("receipT")}, sig: sig, trusted: public},
		{name: "domain", body: literalBody{domain: testDomainAlternate, value: body.value}, sig: sig, trusted: public},
		{name: "signature", body: body, sig: altered, trusted: public}, {name: "public key", body: body, sig: sig, trusted: foreign},
	} {
		if err := attest.VerifyMLDSA87(tc.body, tc.sig, tc.trusted); !errors.Is(err, core.ErrAttestVerification) {
			t.Errorf("changed %s verification = %v, want refusal", tc.name, err)
		}
	}
	for _, bad := range [][]byte{nil, raw[:64], raw[:len(raw)-1], append(raw, 0)} {
		if _, err := attest.ParseMLDSA87Signature(bad); !errors.Is(err, core.ErrAttestContract) {
			t.Fatalf("signature length %d = %v, want contract refusal", len(bad), err)
		}
	}
	for _, bad := range [][]byte{nil, seed, seed[:31], append(seed, 1)} {
		if _, err := attest.AdoptMLDSA87Key(bad); !errors.Is(err, core.ErrAttestContract) {
			t.Fatalf("seed length %d = %v, want contract refusal", len(bad), err)
		}
	}
	alias := key
	if err := key.Destroy(); err != nil {
		t.Fatal(err)
	}
	if _, err := attest.SignMLDSA87(body, alias); !errors.Is(err, core.ErrAttestContract) {
		t.Fatalf("destroyed signer error = %v, want contract refusal", err)
	}
	if err := attest.VerifyMLDSA87(body, sig, public); err != nil {
		t.Fatalf("public verification after destruction = %v, want nil", err)
	}
}

func TestMLDSA87ContractExtents(t *testing.T) {
	t.Parallel()
	params := mldsa.MLDSA87()
	if params.SignatureSize() != attest.MLDSA87SignatureBytes || params.PublicKeySize() != attest.MLDSA87PublicKeyBytes {
		t.Fatalf("signature and public sizes = %d and %d, want %d and %d", params.SignatureSize(), params.PublicKeySize(), attest.MLDSA87SignatureBytes, attest.MLDSA87PublicKeyBytes)
	}
}
