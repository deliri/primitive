package attest

import (
	"crypto/mldsa"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"github.com/deliri/primitive/v2026/core"
)

var _ [MLDSA87SeedBytes]byte = [mldsa.PrivateKeySize]byte{}

// MLDSA87Key keeps only the 32-byte seed under revocable custody. Copies
// share destruction. Signing never exports the seed or retains an expanded key.
type MLDSA87Key struct {
	seed   core.SecretMaterial
	public MLDSA87PublicKey
}

type MLDSA87PublicKey struct{ key *mldsa.PublicKey }

// MLDSA87Signature contains the exact detached FIPS 204 bytes. The protocol
// chooses the algorithm and trusted public key independently of the wire.
type MLDSA87Signature struct{ raw string }

// Fixed FIPS 204 encodings. Callers can refuse unbounded input before decoding.
const (
	MLDSA87SeedBytes      = 32
	MLDSA87PublicKeyBytes = 2592
	MLDSA87SignatureBytes = 4627
)

const mlDSA87Context = "primitive-attest-mldsa87-v1/"

func AdoptMLDSA87Key(seed []byte) (MLDSA87Key, error) {
	if len(seed) != MLDSA87SeedBytes {
		return MLDSA87Key{}, contractError()
	}
	material, err := core.NewSecretMaterial(seed)
	if err != nil {
		return MLDSA87Key{}, contractError(err)
	}
	key := MLDSA87Key{seed: material}
	private, err := key.privateKey()
	if err != nil {
		return MLDSA87Key{}, errors.Join(err, material.Destroy())
	}
	key.public = MLDSA87PublicKey{key: private.PublicKey()}
	return key, nil
}

func (k MLDSA87Key) privateKey() (*mldsa.PrivateKey, error) {
	seed, err := k.seed.CopyBytes()
	if err != nil {
		return nil, contractError(err)
	}
	defer clear(seed)
	private, err := mldsa.NewPrivateKey(mldsa.MLDSA87(), seed)
	if err != nil {
		return nil, contractError(err)
	}
	return private, nil
}

func (k MLDSA87Key) Validate() error {
	if err := k.seed.Validate(); err != nil {
		return contractError(err)
	}
	return k.public.Validate()
}
func (k MLDSA87Key) Destroy() error { return k.seed.Destroy() }
func (k MLDSA87Key) Format(state fmt.State, _ rune) {
	_, _ = io.WriteString(state, core.RedactedValueText)
}
func (k MLDSA87Key) PublicKey() (MLDSA87PublicKey, error) {
	if err := k.Validate(); err != nil {
		return MLDSA87PublicKey{}, err
	}
	return k.public, nil
}
func (p MLDSA87PublicKey) Validate() error {
	if p.key == nil || p.key.Parameters() != mldsa.MLDSA87() {
		return contractError()
	}
	return nil
}
func (p MLDSA87PublicKey) Bytes() ([]byte, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	return p.key.Bytes(), nil
}
func (p MLDSA87PublicKey) ID() (core.SHA256Digest, error) {
	raw, err := p.Bytes()
	if err != nil {
		return core.SHA256Digest{}, err
	}
	return core.SHA256Of(raw), nil
}
func ParseMLDSA87Signature(raw []byte) (MLDSA87Signature, error) {
	if len(raw) != mldsa.MLDSA87().SignatureSize() {
		return MLDSA87Signature{}, contractError()
	}
	return MLDSA87Signature{raw: string(raw)}, nil
}
func (s MLDSA87Signature) Validate() error {
	if len(s.raw) != mldsa.MLDSA87().SignatureSize() {
		return contractError()
	}
	return nil
}
func (s MLDSA87Signature) Bytes() ([]byte, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}
	return []byte(s.raw), nil
}
func (s MLDSA87Signature) MarshalJSON() ([]byte, error) {
	raw, err := s.Bytes()
	if err != nil {
		return nil, envelopeJSONError(err)
	}
	return core.MarshalCanonicalJSONString(base64.StdEncoding.EncodeToString(raw))
}
func (s *MLDSA87Signature) UnmarshalJSON(data []byte) error {
	if s == nil || len(data) != base64.StdEncoding.EncodedLen(mldsa.MLDSA87().SignatureSize())+2 || data[0] != '"' || data[len(data)-1] != '"' {
		return envelopeJSONError()
	}
	raw, err := base64.StdEncoding.Strict().DecodeString(string(data[1 : len(data)-1]))
	if err != nil {
		return envelopeJSONError(err)
	}
	candidate, err := ParseMLDSA87Signature(raw)
	if err != nil {
		return envelopeJSONError(err)
	}
	*s = candidate
	return nil
}

// The signed frame binds the trusted key, byte count and digest of the
// streamed canonical body. FIPS 204 context separates protocols and domains.
func mlDSA87Frame[D SigningDomain[D]](body CanonicalBody[D], public MLDSA87PublicKey) ([]byte, *mldsa.Options, error) {
	id, err := public.ID()
	if err != nil {
		return nil, nil, err
	}
	signer, err := id.Bytes()
	if err != nil {
		return nil, nil, err
	}
	facts, err := canonicalizeBody(body)
	if err != nil {
		return nil, nil, err
	}
	length, err := facts.length.Uint64()
	if err != nil {
		return nil, nil, err
	}
	digest, err := facts.digest.Bytes()
	if err != nil {
		return nil, nil, err
	}
	frame := make([]byte, 0, len(signer)+8+len(digest))
	frame = append(frame, signer[:]...)
	frame = binary.BigEndian.AppendUint64(frame, length)
	frame = append(frame, digest[:]...)
	return frame, &mldsa.Options{Context: mlDSA87Context + string(facts.token.bytes())}, nil
}

func SignMLDSA87[D SigningDomain[D]](body CanonicalBody[D], key MLDSA87Key) (MLDSA87Signature, error) {
	public, err := key.PublicKey()
	if err != nil {
		return MLDSA87Signature{}, err
	}
	frame, options, err := mlDSA87Frame(body, public)
	if err != nil {
		return MLDSA87Signature{}, err
	}
	signer, err := key.privateKey()
	if err != nil {
		return MLDSA87Signature{}, err
	}
	signature, err := signer.Sign(nil, frame, options)
	if err != nil {
		return MLDSA87Signature{}, contractError(err)
	}
	if err := mldsa.Verify(public.key, frame, signature, options); err != nil {
		return MLDSA87Signature{}, contractError(err)
	}
	return ParseMLDSA87Signature(signature)
}

func VerifyMLDSA87[D SigningDomain[D]](body CanonicalBody[D], signature MLDSA87Signature, public MLDSA87PublicKey) error {
	raw, err := signature.Bytes()
	if err != nil {
		return err
	}
	frame, options, err := mlDSA87Frame(body, public)
	if err != nil {
		return err
	}
	if err := mldsa.Verify(public.key, frame, raw, options); err != nil {
		return verificationError(err)
	}
	return nil
}
