package hashio_test

import (
	"bytes"
	"crypto/sha256"
	"strings"
	"testing"

	"github.com/deliri/primitive/v2026/hashio"
)

// One reused state over a fixed 256-byte message: the pooled shape callers run.
func BenchmarkHMACSHA256Sum(b *testing.B) {
	key := bytes.Repeat([]byte{0x42}, 32)
	message := bytes.Repeat([]byte{0x6d}, 256)
	want := nativeHMACSHA256(key, message)
	state := hashio.NewHMACSHA256(key)
	var got [sha256.Size]byte
	b.ReportAllocs()
	b.SetBytes(int64(len(message)))
	for b.Loop() {
		tag, err := state.Sum(message)
		if err != nil {
			b.Fatalf("Sum() error = %v, want nil", err)
		}
		got = tag
	}
	if got != want {
		b.Fatalf("Sum() = %x, want native %x", got, want)
	}
}

// Three text parts of a fixed 256-byte total, the signed-token shape.
func BenchmarkHMACSHA256SumText(b *testing.B) {
	key := bytes.Repeat([]byte{0x42}, 32)
	parts := []string{strings.Repeat("h", 36), ".", strings.Repeat("p", 219)}
	want := nativeHMACSHA256(key, []byte(strings.Join(parts, "")))
	state := hashio.NewHMACSHA256(key)
	var got [sha256.Size]byte
	b.ReportAllocs()
	b.SetBytes(256)
	for b.Loop() {
		tag, err := state.SumText(parts...)
		if err != nil {
			b.Fatalf("SumText() error = %v, want nil", err)
		}
		got = tag
	}
	if got != want {
		b.Fatalf("SumText() = %x, want native %x", got, want)
	}
}

var benchmarkHOTPSink uint32

func BenchmarkHOTPSHA1(b *testing.B) {
	key := []byte(rfc4226Secret)
	b.ReportAllocs()
	for b.Loop() {
		benchmarkHOTPSink = hashio.HOTPSHA1(key, 1)
	}
	if benchmarkHOTPSink != 1094287082 {
		b.Fatalf("HOTPSHA1(counter 1) = %d, want RFC 4226 value 1094287082", benchmarkHOTPSink)
	}
}

func BenchmarkBLAKE3Sum256(b *testing.B) {
	data := blake3VectorInput(1024)
	var got [32]byte
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	for b.Loop() {
		got = hashio.BLAKE3Sum256(data)
	}
	if got[0] != 0x42 || got[31] != 0xf7 {
		b.Fatalf("BLAKE3Sum256(1024 bytes) = %x, want the reference vector 4221...5af7", got)
	}
}
