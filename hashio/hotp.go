package hashio

import (
	"crypto/hmac"
	"crypto/sha1" // #nosec G505 -- RFC 4226 fixes HOTP to HMAC-SHA-1, which does not rest on SHA-1 collision resistance.
	"encoding/binary"
)

// hotpValueMask keeps RFC 4226's 31-bit value: the top bit is dropped so
// signed and unsigned readers agree.
const hotpValueMask = 0x7fffffff

// HOTPSHA1 returns RFC 4226's dynamically truncated HMAC-SHA-1 value for one
// counter: the 31-bit number before any decimal reduction. The key is
// borrowed. Counter derivation, digit count, acceptance window and comparison
// are caller policy.
func HOTPSHA1(key []byte, counter uint64) uint32 {
	var message [8]byte
	binary.BigEndian.PutUint64(message[:], counter)
	native := hmac.New(sha1.New, key) // #nosec G401 -- the RFC fixes the algorithm.
	_, _ = native.Write(message[:])
	var sum [sha1.Size]byte
	native.Sum(sum[:0])
	offset := int(sum[sha1.Size-1] & 0x0f)
	return binary.BigEndian.Uint32(sum[offset:offset+4]) & hotpValueMask
}
