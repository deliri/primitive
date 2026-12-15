package hashio_test

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/hashio"
	"github.com/deliri/primitive/v2026/testserial"
)

// nativeHMACSHA256 is the independent oracle: Go's engine over one joined
// message, with no reuse and no part boundaries.
func nativeHMACSHA256(key, message []byte) [sha256.Size]byte {
	native := hmac.New(sha256.New, key)
	_, _ = native.Write(message)
	var tag [sha256.Size]byte
	native.Sum(tag[:0])
	return tag
}

// RFC 4231 publishes these HMAC-SHA-256 results. Test case 5 is a truncated
// tag and is outside this capability.
func TestHMACSHA256MatchesRFC4231Vectors(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		wantHex string
		key     []byte
		message []byte
	}{
		{
			name: "twenty byte key", key: bytes.Repeat([]byte{0x0b}, 20), message: []byte("Hi There"),
			wantHex: "b0344c61d8db38535ca8afceaf0bf12b881dc200c9833da726e9376c2e32cff7",
		},
		{
			name: "key shorter than the tag", key: []byte("Jefe"), message: []byte("what do ya want for nothing?"),
			wantHex: "5bdcc146bf60754e6a042426089575c75a003f089d2739839dec58b964ec3843",
		},
		{
			name: "key and message of high bytes", key: bytes.Repeat([]byte{0xaa}, 20), message: bytes.Repeat([]byte{0xdd}, 50),
			wantHex: "773ea91e36800e46854db8ebd09181a72959098b3ef8c122d9635514ced565fe",
		},
		{
			name: "twenty five byte counting key", key: countingBytes(1, 25), message: bytes.Repeat([]byte{0xcd}, 50),
			wantHex: "82558a389a443c0ea4cc819899f2083a85f0faa3e578f8077a2e3ff46729665b",
		},
		{
			name: "key longer than one block is hashed first", key: bytes.Repeat([]byte{0xaa}, 131),
			message: []byte("Test Using Larger Than Block-Size Key - Hash Key First"),
			wantHex: "60e431591ee0b67f0d8a26aacbf5b77f8e0bc6213728c5140546040f0ee37f54",
		},
		{
			name: "key and message both longer than one block", key: bytes.Repeat([]byte{0xaa}, 131),
			message: []byte("This is a test using a larger than block-size key and a larger than block-size data. The key needs to be hashed before being used by the HMAC algorithm."),
			wantHex: "9b09ffa71b942fcb27635fbcd5b0e944bfdc63644f0713938a7f51535c3a35e2",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := hashio.NewHMACSHA256(tc.key).Sum(tc.message)
			if err != nil {
				t.Fatalf("Sum() error = %v, want nil", err)
			}
			if hex.EncodeToString(got[:]) != tc.wantHex {
				t.Fatalf("Sum() = %x, want %s", got, tc.wantHex)
			}
		})
	}
}

func countingBytes(first byte, count int) []byte {
	out := make([]byte, count)
	for index := range out {
		out[index] = first + byte(index)
	}
	return out
}

// Widths sit below, at and above SHA-256's 64-byte block, where a framing
// error in the part loop would move bytes across a block boundary.
func TestHMACSHA256PartBoundariesAddNoBytes(t *testing.T) {
	t.Parallel()
	key := bytes.Repeat([]byte{0x5c}, 32)
	for _, width := range []int{0, 1, 63, 64, 65, 127, 128, 129} {
		t.Run(strconv.Itoa(width)+" bytes", func(t *testing.T) {
			t.Parallel()
			message := countingBytes(0x20, width)
			want := nativeHMACSHA256(key, message)
			state := hashio.NewHMACSHA256(key)
			for split := 0; split <= width; split++ {
				got, err := state.Sum(message[:split], nil, message[split:])
				if err != nil || got != want {
					t.Fatalf("Sum(split %d) = (%x, %v), want (%x, nil)", split, got, err, want)
				}
				gotText, err := state.SumText(string(message[:split]), "", string(message[split:]))
				if err != nil || gotText != want {
					t.Fatalf("SumText(split %d) = (%x, %v), want (%x, nil)", split, gotText, err, want)
				}
			}
		})
	}
}

func TestHMACSHA256ReusedStateLeavesNoTrace(t *testing.T) {
	t.Parallel()
	key := bytes.Repeat([]byte{0x36}, 32)
	long := []byte(strings.Repeat("earlier message ", 40))
	short := []byte("later")
	state := hashio.NewHMACSHA256(key)
	for _, step := range []struct {
		name    string
		message []byte
		text    bool
	}{
		{name: "long bytes first", message: long},
		{name: "short bytes after long", message: short},
		{name: "short text after bytes", message: short, text: true},
		{name: "empty message after text", message: nil},
		{name: "long text after empty", message: long, text: true},
		{name: "short bytes after text", message: short},
	} {
		want := nativeHMACSHA256(key, step.message)
		var got [sha256.Size]byte
		var err error
		if step.text {
			got, err = state.SumText(string(step.message))
		} else {
			got, err = state.Sum(step.message)
		}
		if err != nil || got != want {
			t.Fatalf("%s: tag = (%x, %v), want (%x, nil)", step.name, got, err, want)
		}
	}
}

// A signer on a request path computes one tag per request from a pooled
// state. The tag buffer lives in the state, so that work allocates nothing;
// a buffer made per call would cost every request one allocation.
func TestHMACSHA256ReusedStateSumAllocatesNothing(t *testing.T) {
	// AllocsPerRun observes process-wide allocation and sets GOMAXPROCS to 1,
	// so this test runs serially under the declared isolation hazard.
	testserial.Declare(t, core.TestIsolationDeclaration{
		Hazard: core.TestIsolationHazardRuntimeAllocation,
		Scope:  core.TestIsolationScopePackageProcess,
	})
	key := bytes.Repeat([]byte{0x5c}, 32)
	head, tail := []byte("session-bound nonce "), bytes.Repeat([]byte{0x11}, 96)
	want := nativeHMACSHA256(key, slices.Concat(head, tail))
	state := hashio.NewHMACSHA256(key)
	var got [sha256.Size]byte
	var err error
	allocations := testing.AllocsPerRun(200, func() { got, err = state.Sum(head, tail) })
	if err != nil || got != want {
		t.Fatalf("Sum on a reused state = (%x, %v), want (%x, nil)", got, err, want)
	}
	if allocations != 0 {
		t.Fatalf("Sum on a reused state allocated %v objects per call, want 0", allocations)
	}
	first, err := state.Sum(head)
	if err != nil {
		t.Fatalf("Sum(head) error = %v, want nil", err)
	}
	if _, err := state.Sum(tail); err != nil {
		t.Fatalf("Sum(tail) error = %v, want nil", err)
	}
	if wantFirst := nativeHMACSHA256(key, head); first != wantFirst {
		t.Fatalf("a returned tag changed after a later Sum: %x, want %x", first, wantFirst)
	}
}

func TestHMACSHA256KeyLayerTriad(t *testing.T) {
	t.Parallel()
	message := []byte("bound message")
	t.Run("positive key is copied at construction", func(t *testing.T) {
		t.Parallel()
		key := bytes.Repeat([]byte{0x11}, 32)
		original := slices.Clone(key)
		state := hashio.NewHMACSHA256(key)
		for index := range key {
			key[index] ^= 0xff
		}
		got, err := state.Sum(message)
		if want := nativeHMACSHA256(original, message); err != nil || got != want {
			t.Fatalf("Sum() after caller mutation = (%x, %v), want (%x, nil)", got, err, want)
		}
		if later := nativeHMACSHA256(key, message); got == later {
			t.Fatalf("Sum() = %x, the tag under the caller's later key bytes; want the key at construction", got)
		}
	})
	t.Run("negative zero state is refused", func(t *testing.T) {
		t.Parallel()
		var state hashio.HMACSHA256
		got, err := state.Sum(message)
		if !errors.Is(err, core.ErrPrimitiveContract) || got != ([sha256.Size]byte{}) {
			t.Fatalf("zero state Sum() = (%x, %v), want (zero, %v)", got, err, core.ErrPrimitiveContract)
		}
		gotText, err := state.SumText(string(message))
		if !errors.Is(err, core.ErrPrimitiveContract) || gotText != ([sha256.Size]byte{}) {
			t.Fatalf("zero state SumText() = (%x, %v), want (zero, %v)", gotText, err, core.ErrPrimitiveContract)
		}
	})
	t.Run("neutral empty key and absent parts stay native", func(t *testing.T) {
		t.Parallel()
		state := hashio.NewHMACSHA256(nil)
		want := nativeHMACSHA256(nil, nil)
		got, err := state.Sum()
		if err != nil || got != want {
			t.Fatalf("Sum() with no parts = (%x, %v), want (%x, nil)", got, err, want)
		}
		gotText, err := state.SumText()
		if err != nil || gotText != want {
			t.Fatalf("SumText() with no parts = (%x, %v), want (%x, nil)", gotText, err, want)
		}
	})
}

func FuzzHMACSHA256MatchesNativeAtAnyCut(f *testing.F) {
	f.Add([]byte("Jefe"), []byte("what do ya want for nothing?"), uint16(7))
	f.Add([]byte{}, []byte{}, uint16(0))
	f.Add(bytes.Repeat([]byte{0xaa}, 131), bytes.Repeat([]byte{0xdd}, 129), uint16(64))
	f.Fuzz(func(t *testing.T, key, message []byte, cut uint16) {
		split := int(cut) % (len(message) + 1)
		want := nativeHMACSHA256(key, message)
		state := hashio.NewHMACSHA256(key)
		got, err := state.Sum(message[:split], message[split:])
		if err != nil || got != want {
			t.Fatalf("Sum(split %d) = (%x, %v), want (%x, nil)", split, got, err, want)
		}
		gotText, err := state.SumText(string(message[:split]), string(message[split:]))
		if err != nil || gotText != want {
			t.Fatalf("SumText(split %d) = (%x, %v), want (%x, nil)", split, gotText, err, want)
		}
	})
}
