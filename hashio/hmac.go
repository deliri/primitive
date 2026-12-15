package hashio

import (
	"crypto/hmac"
	"crypto/sha256"
	"hash"

	"github.com/deliri/primitive/v2026/core"
)

// HMACSHA256 owns one reusable native HMAC-SHA256 state bound to one key.
// A state serves one operation at a time: the caller owns serialization or
// pooling, and copies share the same native state. The zero value is refused.
type HMACSHA256 struct{ native hash.Hash }

// NewHMACSHA256 binds Go's native HMAC-SHA256 to the caller's key. The key is
// borrowed only during construction. Every byte string is a native-valid key;
// key strength is caller policy.
func NewHMACSHA256(key []byte) HMACSHA256 {
	return HMACSHA256{native: hmac.New(sha256.New, key)}
}

// Sum returns the tag of the exact concatenation of borrowed byte parts.
// Part boundaries add no bytes; the caller owns framing. Earlier operations on
// the same state leave no trace in the result.
func (h HMACSHA256) Sum(parts ...[]byte) ([sha256.Size]byte, error) {
	var tag [sha256.Size]byte
	if h.native == nil {
		return tag, core.ErrPrimitiveContract
	}
	h.native.Reset()
	for _, part := range parts {
		_, _ = h.native.Write(part)
	}
	h.native.Sum(tag[:0])
	return tag, nil
}

// SumText returns the tag of the exact concatenation of borrowed text parts
// without joining them. It is Sum over the same bytes.
func (h HMACSHA256) SumText(parts ...string) ([sha256.Size]byte, error) {
	var tag [sha256.Size]byte
	if h.native == nil {
		return tag, core.ErrPrimitiveContract
	}
	h.native.Reset()
	for _, part := range parts {
		_, _ = h.native.Write([]byte(part))
	}
	h.native.Sum(tag[:0])
	return tag, nil
}
