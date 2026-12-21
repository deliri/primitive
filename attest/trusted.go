package attest

import (
	"crypto/ed25519"
	"errors"
	"slices"

	"github.com/deliri/primitive/v2027/core"
)

// TrustedKeys is an immutable bounded caller-selected authority set.
type TrustedKeys struct {
	keys  [TrustedKeyMaximumCount]core.Ed25519PublicKey
	count int
}

// NewTrustedKeys validates and copies one caller-selected authority set.
func NewTrustedKeys(request TrustedKeysRequest) (TrustedKeys, error) {
	if err := request.Validate(); err != nil {
		return TrustedKeys{}, err
	}
	var trusted TrustedKeys
	copy(trusted.keys[:], request.Keys)
	trusted.count = len(request.Keys)
	return trusted, nil
}

func validateTrustedKeyInput(keys []core.Ed25519PublicKey) error {
	if len(keys) == 0 || len(keys) > TrustedKeyMaximumCount {
		return contractError(errors.New(trustedKeyCountErrorText))
	}
	for index, key := range keys {
		if err := validateTrustAnchor(key); err != nil {
			return err
		}
		if slices.Contains(keys[:index], key) {
			return contractError(errors.New(trustedKeyDuplicateErrorText))
		}
	}
	return nil
}

// validateTrustAnchor refuses a key that may be well-formed but must never be
// trusted: one that decodes to a small-order Ed25519 point. No keypair
// generates such a key, and anyone can produce a signature that verifies under
// it without holding a private half.
//
// The all-zero key is the common accident, because it is what a blank,
// truncated or default-initialised configuration decodes to. The others only
// arrive by intent, through a key an installation or a document supplied.
//
// Core admits these values deliberately, because a public key is thirty-two
// bytes and derivations over it are total. Trust is the narrower question, and
// it is this package's to answer.
func validateTrustAnchor(key core.Ed25519PublicKey) error {
	if err := key.Validate(); err != nil {
		return contractError(err)
	}
	raw, err := key.Bytes()
	if err != nil {
		return contractError(err)
	}
	if smallOrderPoint(raw) {
		return contractError(errors.New(trustedKeySmallOrderErrorText))
	}
	return nil
}

// smallOrderPoint reports whether one encoded key decodes to a point whose
// order divides the curve cofactor. Eight such points exist. Go also decodes
// their unreduced y coordinates and accepts the sign bit on either x, so the
// comparison covers each y once and ignores the sign.
func smallOrderPoint(raw []byte) bool {
	var y [ed25519.PublicKeySize]byte
	if copy(y[:], raw) != len(y) {
		return false
	}
	y[len(y)-1] &= 0x7f
	return slices.Contains(smallOrderY[:], y)
}

// smallOrderY holds, in little-endian order: 0, 1, p-1, p, p+1, and the two y
// coordinates of the order-eight points, for p = 2^255 - 19.
var smallOrderY = [...][ed25519.PublicKeySize]byte{
	{},
	{0x01},
	{0xec, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x7f},
	{0xed, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x7f},
	{0xee, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x7f},
	{0x26, 0xe8, 0x95, 0x8f, 0xc2, 0xb2, 0x27, 0xb0, 0x45, 0xc3, 0xf4, 0x89, 0xf2, 0xef, 0x98, 0xf0, 0xd5, 0xdf, 0xac, 0x05, 0xd3, 0xc6, 0x33, 0x39, 0xb1, 0x38, 0x02, 0x88, 0x6d, 0x53, 0xfc, 0x05},
	{0xc7, 0x17, 0x6a, 0x70, 0x3d, 0x4d, 0xd8, 0x4f, 0xba, 0x3c, 0x0b, 0x76, 0x0d, 0x10, 0x67, 0x0f, 0x2a, 0x20, 0x53, 0xfa, 0x2c, 0x39, 0xcc, 0xc6, 0x4e, 0xc7, 0xfd, 0x77, 0x92, 0xac, 0x03, 0x7a},
}

// Validate proves private fixed storage is populated, distinct, and closed.
func (t TrustedKeys) Validate() error {
	count := t.count
	if count <= 0 || count > len(t.keys) {
		return contractError(errors.New(trustedKeyCountErrorText))
	}
	if err := validateTrustedKeyInput(t.keys[:count]); err != nil {
		return err
	}
	for _, key := range t.keys[count:] {
		if key != (core.Ed25519PublicKey{}) {
			return contractError(errors.New(trustedKeyStorageErrorText))
		}
	}
	return nil
}

func (t TrustedKeys) contains(key core.Ed25519PublicKey) bool {
	return slices.Contains(t.keys[:t.count], key)
}
