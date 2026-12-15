package hashio_test

import (
	"crypto/hmac"
	"crypto/sha1" // #nosec G505 -- the independent RFC 4226 oracle must use the algorithm the RFC fixes.
	"testing"

	"github.com/deliri/primitive/v2026/hashio"
)

// rfc4226Secret is the shared secret of RFC 4226 Appendix D and of the SHA-1
// rows of RFC 6238 Appendix B.
const rfc4226Secret = "12345678901234567890"

// RFC 4226 Appendix D publishes the truncated value and the six-digit code
// for counters zero through nine. Counter zero has its top bit set before
// masking, so it proves the 31-bit mask.
func TestHOTPSHA1MatchesRFC4226AppendixD(t *testing.T) {
	t.Parallel()
	for counter, want := range [...]struct{ value, code uint32 }{
		{value: 1284755224, code: 755224},
		{value: 1094287082, code: 287082},
		{value: 137359152, code: 359152},
		{value: 1726969429, code: 969429},
		{value: 1640338314, code: 338314},
		{value: 868254676, code: 254676},
		{value: 1918287922, code: 287922},
		{value: 82162583, code: 162583},
		{value: 673399871, code: 399871},
		{value: 645520489, code: 520489},
	} {
		got := hashio.HOTPSHA1([]byte(rfc4226Secret), uint64(counter))
		if got != want.value || got%1_000_000 != want.code {
			t.Errorf("HOTPSHA1(counter %d) = %d with code %06d, want %d with code %06d", counter, got, got%1_000_000, want.value, want.code)
		}
	}
}

// RFC 6238 Appendix B publishes eight-digit SHA-1 codes for time steps whose
// counters span several bytes, which the single-byte counters above cannot
// prove.
func TestHOTPSHA1MatchesRFC6238MultiByteCounters(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		counter uint64
		want    uint32
	}{
		{name: "time 1111111109", counter: 0x23523EC, want: 7081804},
		{name: "time 1111111111", counter: 0x23523ED, want: 14050471},
		{name: "time 1234567890", counter: 0x273EF07, want: 89005924},
		{name: "time 2000000000", counter: 0x3F940AA, want: 69279037},
		{name: "time 20000000000", counter: 0x27BC86AA, want: 65353130},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := hashio.HOTPSHA1([]byte(rfc4226Secret), tc.counter) % 100_000_000; got != tc.want {
				t.Fatalf("HOTPSHA1(counter %#x) eight-digit code = %08d, want %08d", tc.counter, got, tc.want)
			}
		})
	}
}

// independentHOTPSHA1 restates RFC 4226 section 5.3 with shifts over a fresh
// native MAC, sharing no code with the capability.
func independentHOTPSHA1(key []byte, counter uint64) uint32 {
	message := make([]byte, 0, 8)
	for shift := 56; shift >= 0; shift -= 8 {
		message = append(message, byte(counter>>shift))
	}
	native := hmac.New(sha1.New, key) // #nosec G401 -- the RFC fixes the algorithm.
	_, _ = native.Write(message)
	sum := native.Sum(nil)
	offset := sum[19] & 0xf
	return uint32(sum[offset]&0x7f)<<24 | uint32(sum[offset+1])<<16 | uint32(sum[offset+2])<<8 | uint32(sum[offset+3])
}

func FuzzHOTPSHA1MatchesIndependentTruncation(f *testing.F) {
	f.Add([]byte(rfc4226Secret), uint64(0))
	f.Add([]byte(rfc4226Secret), uint64(1)<<32)
	f.Add([]byte{}, ^uint64(0))
	f.Add(make([]byte, 65), uint64(1)<<63)
	f.Fuzz(func(t *testing.T, key []byte, counter uint64) {
		got := hashio.HOTPSHA1(key, counter)
		if got > 0x7fffffff {
			t.Fatalf("HOTPSHA1() = %#x, want at most 31 bits", got)
		}
		if want := independentHOTPSHA1(key, counter); got != want {
			t.Fatalf("HOTPSHA1(counter %#x) = %d, want %d", counter, got, want)
		}
		if again := hashio.HOTPSHA1(key, counter); again != got {
			t.Fatalf("HOTPSHA1() repeated = %d, want %d", again, got)
		}
	})
}
