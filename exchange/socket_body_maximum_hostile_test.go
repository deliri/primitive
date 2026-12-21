package exchange_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math"
	"net/http/httptest"
	"testing"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/exchange"
)

type hostileReadKind uint8

const (
	hostileReadOverlong hostileReadKind = iota // claims more bytes than the window holds
	hostileReadNegative
	hostileReadPanic
	hostileReadStalled // returns no bytes and no error forever
	hostileReadFailsWithLastByte
	hostileReadFailsPastPolicy
	hostileReadOneByte
)

// hostileBodyReader breaks io.Reader in one named way after serving a prefix.
type hostileBodyReader struct {
	prefix *bytes.Reader
	kind   hostileReadKind
}

func (r *hostileBodyReader) Read(p []byte) (int, error) {
	if r.kind == hostileReadOneByte {
		p = p[:1]
	}
	if r.prefix.Len() > 0 {
		n, err := r.prefix.Read(p)
		if r.kind == hostileReadFailsWithLastByte && r.prefix.Len() == 0 {
			return n, io.ErrClosedPipe
		}
		return n, err
	}
	switch r.kind {
	case hostileReadOverlong:
		return len(p) + 1, nil
	case hostileReadNegative:
		return -1, nil
	case hostileReadPanic:
		panic(core.ErrReportConflict)
	case hostileReadStalled:
		return 0, nil
	case hostileReadFailsPastPolicy:
		return 0, io.ErrUnexpectedEOF
	default:
		return 0, io.EOF
	}
}

// A policy must hold when the body itself lies. Each source breaks the reader
// contract; no door may publish a whole value, widen the policy, hide the
// native cause, or hang.
func TestSocketBodyMaximumHostileSourcesLayerTriad(t *testing.T) {
	t.Parallel()
	wire := []byte(`{"message":"candidate"}`)
	extent := uint64(len(wire))
	for _, tc := range []struct {
		wantErr      error
		absentErr    error
		name         string
		maximum      uint64
		wantStreamed int
		kind         hostileReadKind
	}{
		{name: "positive one byte at a time still completes at the policy", kind: hostileReadOneByte, maximum: extent, wantStreamed: len(wire)},
		{name: "negative one byte at a time cannot creep past the policy", kind: hostileReadOneByte, maximum: extent - 1, wantStreamed: len(wire) - 1, wantErr: core.ErrExchangeBodyLimit},
		{name: "negative overlong count below the policy is a broken reader", kind: hostileReadOverlong, maximum: math.MaxInt64, wantStreamed: len(wire), wantErr: core.ErrExchangeContract, absentErr: core.ErrExchangeBodyLimit},
		{name: "negative overlong count at the policy is still refused", kind: hostileReadOverlong, maximum: extent, wantStreamed: len(wire), wantErr: core.ErrExchangeRequest},
		{name: "negative count cannot refund the policy", kind: hostileReadNegative, maximum: extent, wantStreamed: len(wire), wantErr: core.ErrExchangeContract, absentErr: core.ErrExchangeBodyLimit},
		{name: "negative reader panic becomes a refusal", kind: hostileReadPanic, maximum: extent, wantStreamed: len(wire), wantErr: core.ErrExchangeContract},
		{name: "negative stalled reader ends without progress", kind: hostileReadStalled, maximum: extent, wantStreamed: len(wire), wantErr: io.ErrNoProgress},
		{name: "negative native failure beside the last admitted byte keeps its cause", kind: hostileReadFailsWithLastByte, maximum: extent, wantStreamed: len(wire), wantErr: io.ErrClosedPipe, absentErr: core.ErrExchangeBodyLimit},
		{name: "negative native failure beside the excess byte is still the policy's refusal", kind: hostileReadFailsWithLastByte, maximum: extent - 1, wantStreamed: len(wire) - 1, wantErr: core.ErrExchangeBodyLimit},
		{name: "negative truncation exactly at the policy is not a complete body", kind: hostileReadFailsPastPolicy, maximum: extent, wantStreamed: len(wire), wantErr: io.ErrUnexpectedEOF, absentErr: core.ErrExchangeBodyLimit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			for door := range bodyMaximumDoorLimit {
				source := &hostileBodyReader{prefix: bytes.NewReader(wire), kind: tc.kind}
				call, err := exchange.NewSocketServerCall(httptest.NewRecorder(), bodyMaximumRequest(source, -1))
				if err != nil {
					t.Fatal(err)
				}
				if call, err = call.WithBodyMaximum(mustByteCount(t, tc.maximum)); err != nil {
					t.Fatal(err)
				}
				got, gotErr := door.receive(call)
				if !errors.Is(gotErr, tc.wantErr) || tc.absentErr != nil && errors.Is(gotErr, tc.absentErr) {
					t.Fatalf("%v error = %v, want %v and not %v", door, gotErr, tc.wantErr, tc.absentErr)
				}
				want := wire[:tc.wantStreamed]
				if tc.wantErr != nil && door != bodyMaximumStream {
					want = nil
				}
				if !bytes.Equal(got, want) {
					t.Fatalf("%v published %q, want %q", door, got, want)
				}
			}
		})
	}
}

// Middleware may bind a policy before a route binds its own.
func TestSocketBodyMaximumNestedPoliciesOnlyTighten(t *testing.T) {
	t.Parallel()
	wire := []byte(`{"message":"candidate"}`)
	extent := uint64(len(wire))
	for _, tc := range []struct {
		wantErr  error
		name     string
		declared int64
		first    uint64
		second   uint64
	}{
		{name: "negative wider second policy cannot reopen a narrow declared body", declared: int64(extent), first: extent - 1, second: math.MaxInt64, wantErr: core.ErrExchangeBodyLimit},
		{name: "negative wider second policy cannot reopen a narrow undeclared body", declared: -1, first: extent - 1, second: math.MaxInt64, wantErr: core.ErrExchangeBodyLimit},
		{name: "negative narrower second policy applies", declared: -1, first: math.MaxInt64, second: extent - 1, wantErr: core.ErrExchangeBodyLimit},
		{name: "positive both policies admit the body", declared: int64(extent), first: extent, second: extent},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			call, err := exchange.NewSocketServerCall(httptest.NewRecorder(), bodyMaximumRequest(bytes.NewReader(wire), tc.declared))
			if err != nil {
				t.Fatal(err)
			}
			for _, maximum := range []uint64{tc.first, tc.second} {
				if call, err = call.WithBodyMaximum(mustByteCount(t, maximum)); err != nil {
					t.Fatal(err)
				}
			}
			got, gotErr := bodyMaximumBounded.receive(call)
			if !errors.Is(gotErr, tc.wantErr) || (tc.wantErr == nil) != bytes.Equal(got, wire) {
				t.Fatalf("nested policies = (%q, %v), want %v", got, gotErr, tc.wantErr)
			}
		})
	}
}

// cancelingBodyReader ends its body and its request at the same instant.
type cancelingBodyReader struct {
	source *bytes.Reader
	cancel context.CancelFunc
}

func (r cancelingBodyReader) Read(p []byte) (int, error) {
	n, _ := r.source.Read(p)
	r.cancel()
	return n, io.EOF
}

func TestWholeBodyCancelledWithItsLastByteIsNotPublished(t *testing.T) {
	t.Parallel()
	wire := []byte(`{"message":"candidate"}`)
	for _, door := range []bodyMaximumDoor{bodyMaximumJSON, bodyMaximumBounded} {
		ctx, cancel := context.WithCancel(t.Context())
		request := bodyMaximumRequest(cancelingBodyReader{source: bytes.NewReader(wire), cancel: cancel}, -1)
		got, gotErr := door.receive(socketServerCall(t, request.WithContext(ctx)))
		if !errors.Is(gotErr, context.Canceled) || !errors.Is(gotErr, core.ErrExchangeCancelled) || got != nil {
			t.Fatalf("%v = (%q, %v), want cancellation and no body", door, got, gotErr)
		}
	}
}
