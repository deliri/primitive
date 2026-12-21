package attest_test

import (
	"crypto/ed25519"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"testing"

	"github.com/deliri/primitive/v2027/attest"
	"github.com/deliri/primitive/v2027/core"
)

// smallOrderKeyEncodings is every 32-byte text that Go decodes to one of the
// eight Ed25519 points whose order divides the cofactor, including the
// encodings whose y coordinate is not reduced and the ones whose sign bit is
// set on a zero x coordinate.
func smallOrderKeyEncodings() []struct{ name, text string } {
	return []struct{ name, text string }{
		{"order four, y is zero", "0000000000000000000000000000000000000000000000000000000000000000"},
		{"order four, y is zero, sign set", "0000000000000000000000000000000000000000000000000000000000000080"},
		{"identity", "0100000000000000000000000000000000000000000000000000000000000000"},
		{"identity, sign set", "0100000000000000000000000000000000000000000000000000000000000080"},
		{"order two", "ecffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff7f"},
		{"order two, sign set", "ecffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff"},
		{"order eight, first y", "26e8958fc2b227b045c3f489f2ef98f0d5dfac05d3c63339b13802886d53fc05"},
		{"order eight, first y, sign set", "26e8958fc2b227b045c3f489f2ef98f0d5dfac05d3c63339b13802886d53fc85"},
		{"order eight, second y", "c7176a703d4dd84fba3c0b760d10670f2a2053fa2c39ccc64ec7fd7792ac037a"},
		{"order eight, second y, sign set", "c7176a703d4dd84fba3c0b760d10670f2a2053fa2c39ccc64ec7fd7792ac03fa"},
		{"unreduced zero", "edffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff7f"},
		{"unreduced zero, sign set", "edffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff"},
		{"unreduced identity", "eeffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff7f"},
		{"unreduced identity, sign set", "eeffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff"},
	}
}

func smallOrderKey(t *testing.T, text string) (core.Ed25519PublicKey, ed25519.PublicKey) {
	t.Helper()
	raw, err := hex.DecodeString(text)
	if err != nil || len(raw) != ed25519.PublicKeySize {
		t.Fatalf("hex.DecodeString(%q) = (%d bytes, %v), want %d and nil", text, len(raw), err, ed25519.PublicKeySize)
	}
	key, err := core.NewEd25519PublicKey(raw)
	if err != nil {
		t.Fatalf("NewEd25519PublicKey(%q) error = %v, want nil: core admits every 32-byte key", text, err)
	}
	return key, raw
}

// forgeWithoutPrivateKey builds a signature nobody signed: S is zero and R is
// one of the same small-order points. Changing a message counter is enough to
// find a message the key accepts.
func forgeWithoutPrivateKey(t *testing.T, public ed25519.PublicKey) (message, signature []byte, found bool) {
	t.Helper()
	for counter := range uint64(64) {
		message = binary.LittleEndian.AppendUint64([]byte("release approved "), counter)
		for _, candidate := range smallOrderKeyEncodings() {
			point, err := hex.DecodeString(candidate.text)
			if err != nil {
				t.Fatal(err)
			}
			signature = append(point, make([]byte, ed25519.SignatureSize-len(point))...)
			if ed25519.Verify(public, message, signature) {
				return message, signature, true
			}
		}
	}
	return nil, nil, false
}

func TestNewTrustedKeysRefusesEveryForgeableAnchor(t *testing.T) {
	t.Parallel()
	for _, tc := range smallOrderKeyEncodings() {
		t.Run("negative/"+tc.name, func(t *testing.T) {
			t.Parallel()
			key, public := smallOrderKey(t, tc.text)
			if _, _, forged := forgeWithoutPrivateKey(t, public); !forged {
				t.Fatalf("no forgery verifies under %s, so refusing it proves nothing", tc.text)
			}
			got, gotErr := attest.NewTrustedKeys(attest.TrustedKeysRequest{Keys: []core.Ed25519PublicKey{key}})
			if !errors.Is(gotErr, core.ErrAttestContract) || got != (attest.TrustedKeys{}) {
				t.Fatalf("NewTrustedKeys(%s) = (%v, %v), want zero and errors.Is %v", tc.text, got, gotErr, core.ErrAttestContract)
			}
		})
	}
}

func TestNewTrustedKeysRefusesForgeableAnchorBesideGenuineKey(t *testing.T) {
	t.Parallel()
	public, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	genuine, err := core.NewEd25519PublicKey(public)
	if err != nil {
		t.Fatal(err)
	}
	forgeable, _ := smallOrderKey(t, "0100000000000000000000000000000000000000000000000000000000000000")
	if _, gotErr := attest.NewTrustedKeys(attest.TrustedKeysRequest{Keys: []core.Ed25519PublicKey{genuine, forgeable}}); !errors.Is(gotErr, core.ErrAttestContract) {
		t.Fatalf("NewTrustedKeys(genuine, identity) error = %v, want errors.Is %v", gotErr, core.ErrAttestContract)
	}
}

// A key one byte away from a refused encoding is an ordinary 32-byte key.
// Refusing it would lock out a legitimate authority.
func TestNewTrustedKeysAdmitsNeighboursOfRefusedAnchors(t *testing.T) {
	t.Parallel()
	for _, tc := range smallOrderKeyEncodings() {
		t.Run("boundary/"+tc.name, func(t *testing.T) {
			t.Parallel()
			_, raw := smallOrderKey(t, tc.text)
			for _, index := range []int{0, 15, 30} {
				neighbour := append([]byte(nil), raw...)
				neighbour[index] ^= 0x20
				key, err := core.NewEd25519PublicKey(neighbour)
				if err != nil {
					t.Fatal(err)
				}
				if _, gotErr := attest.NewTrustedKeys(attest.TrustedKeysRequest{Keys: []core.Ed25519PublicKey{key}}); gotErr != nil {
					t.Fatalf("NewTrustedKeys(%x) error = %v, want nil", neighbour, gotErr)
				}
			}
		})
	}
}
