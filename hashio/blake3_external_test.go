package hashio_test

import (
	"encoding/hex"
	"testing"

	"github.com/zeebo/blake3"

	"github.com/deliri/primitive/v2026/hashio"
)

// blake3VectorInput is the input of the BLAKE3 reference test vectors: byte i
// is i modulo 251.
func blake3VectorInput(length int) []byte {
	out := make([]byte, length)
	for index := range out {
		out[index] = byte(index % 251)
	}
	return out
}

// The lengths sit around BLAKE3's 1024-byte chunk, where the tree gains its
// first parent node, and around the second chunk boundary.
func TestBLAKE3Sum256MatchesReferenceVectors(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		wantHex string
		length  int
	}{
		{name: "empty input", length: 0, wantHex: "af1349b9f5f9a1a6a0404dea36dcc9499bcb25c9adc112b7cc9a93cae41f3262"},
		{name: "one byte", length: 1, wantHex: "2d3adedff11b61f14c886e35afa036736dcd87a74d27b5c1510225d0f592e213"},
		{name: "one below a chunk", length: 1023, wantHex: "10108970eeda3eb932baac1428c7a2163b0e924c9a9e25b35bba72b28f70bd11"},
		{name: "exactly one chunk", length: 1024, wantHex: "42214739f095a406f3fc83deb889744ac00df831c10daa55189b5d121c855af7"},
		{name: "one above a chunk", length: 1025, wantHex: "d00278ae47eb27b34faecf67b4fe263f82d5412916c1ffd97c8cb7fb814b8444"},
		{name: "exactly two chunks", length: 2048, wantHex: "e776b6028c7cd22a4d0ba182a8bf62205d2ef576467e838ed6f2529b85fba24a"},
		{name: "one above two chunks", length: 2049, wantHex: "5f4d72f40d7a5f82b15ca2b2e44b1de3c2ef86c426c95c1af0b6879522563030"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := hashio.BLAKE3Sum256(blake3VectorInput(tc.length))
			if hex.EncodeToString(got[:]) != tc.wantHex {
				t.Fatalf("BLAKE3Sum256(%d bytes) = %x, want %s", tc.length, got, tc.wantHex)
			}
		})
	}
}

func FuzzBLAKE3Sum256MatchesStreamingAtAnyCut(f *testing.F) {
	f.Add([]byte{}, uint16(0))
	f.Add(blake3VectorInput(1025), uint16(1024))
	f.Add([]byte("abc"), uint16(1))
	f.Fuzz(func(t *testing.T, data []byte, cut uint16) {
		split := int(cut) % (len(data) + 1)
		stream := blake3.New()
		_, _ = stream.Write(data[:split])
		_, _ = stream.Write(data[split:])
		var want [32]byte
		stream.Sum(want[:0])
		if got := hashio.BLAKE3Sum256(data); got != want {
			t.Fatalf("BLAKE3Sum256(%d bytes) = %x, want streaming %x", len(data), got, want)
		}
	})
}
