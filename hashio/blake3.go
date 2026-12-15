package hashio

import "github.com/zeebo/blake3"

// BLAKE3Sum256 returns the 32-byte BLAKE3 digest of borrowed bytes. The
// caller owns the meaning of the bytes and of the digest.
func BLAKE3Sum256(data []byte) [32]byte {
	return blake3.Sum256(data)
}
