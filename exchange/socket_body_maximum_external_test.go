package exchange_test

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/exchange"
)

type bodyMaximumDoor uint8

const (
	bodyMaximumJSON bodyMaximumDoor = iota
	bodyMaximumBounded
	bodyMaximumStream
	bodyMaximumDoorLimit
)

func (d bodyMaximumDoor) String() string {
	return [...]string{"whole JSON", "whole bytes", "stream"}[d]
}

// receive returns the bytes one door published beside its error.
func (d bodyMaximumDoor) receive(call exchange.SocketServerCall) ([]byte, error) {
	route := exchange.RouteSemantics{Method: exchange.MethodPost, Replay: exchange.ReplaySingleAttempt}
	switch d {
	case bodyMaximumJSON:
		received, err := exchange.ReceiveJSON[transportDocument, *transportDocument](exchange.JSONReceiveCall{Call: call, Route: route})
		if err != nil {
			return nil, err
		}
		return received.Body.MarshalJSON()
	case bodyMaximumBounded:
		received, err := exchange.ReceiveBounded(exchange.BoundedReceiveCall{Call: call, Route: route})
		return received.Body, err
	default:
		var destination bytes.Buffer
		_, err := exchange.ReceiveStream(exchange.StreamReceiveCall{Call: call, Destination: &destination, Route: route})
		return destination.Bytes(), err
	}
}

func bodyMaximumRequest(source io.Reader, declared int64) *http.Request {
	request := httptest.NewRequest(http.MethodPost, "/", nil)
	request.Body, request.ContentLength = io.NopCloser(source), declared
	request.Header.Set(core.HTTPHeaderContentType().String(), core.HTTPMediaTypeJSON().String())
	return request
}

func TestSocketBodyMaximumLayerTriad(t *testing.T) {
	t.Parallel()
	document := transportDocument{Message: "candidate"}
	wire, err := document.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	extent := uint64(len(wire))
	const undeclared = int64(-1)
	for _, tc := range []struct {
		wantErr      error
		name         string
		declared     int64
		maximum      uint64
		wantRead     int
		wantStreamed int
	}{
		{name: "positive body exactly at the policy is complete", declared: int64(extent), maximum: extent, wantRead: len(wire), wantStreamed: len(wire)},
		{name: "positive undeclared body exactly at the policy is complete", declared: undeclared, maximum: extent, wantRead: len(wire), wantStreamed: len(wire)},
		{name: "positive policy one byte above the body changes nothing", declared: undeclared, maximum: extent + 1, wantRead: len(wire), wantStreamed: len(wire)},
		{name: "negative declaration one byte above the policy is refused unread", declared: int64(extent), maximum: extent - 1, wantErr: core.ErrExchangeBodyLimit},
		{name: "negative overstated declaration is refused unread", declared: 1 << 40, maximum: extent, wantErr: core.ErrExchangeBodyLimit},
		{name: "negative undeclared body stops at the first byte beyond", declared: undeclared, maximum: extent - 1, wantRead: len(wire), wantStreamed: len(wire) - 1, wantErr: core.ErrExchangeBodyLimit},
		{name: "negative understated declaration cannot widen the policy", declared: 1, maximum: extent - 1, wantRead: len(wire), wantStreamed: len(wire) - 1, wantErr: core.ErrExchangeBodyLimit},
		{name: "negative smallest policy retains one streamed byte", declared: undeclared, maximum: 1, wantRead: 2, wantStreamed: 1, wantErr: core.ErrExchangeBodyLimit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			for door := range bodyMaximumDoorLimit {
				source := &bindingObservedBody{reader: bytes.NewReader(wire)}
				request := bodyMaximumRequest(source, tc.declared)
				request.Body = source
				call, err := exchange.NewSocketServerCall(httptest.NewRecorder(), request)
				if err != nil {
					t.Fatal(err)
				}
				if call, err = call.WithBodyMaximum(mustByteCount(t, tc.maximum)); err != nil {
					t.Fatal(err)
				}
				got, gotErr := door.receive(call)
				if !errors.Is(gotErr, tc.wantErr) || tc.wantErr != nil && !errors.Is(gotErr, core.ErrExchangeRequest) {
					t.Fatalf("%v error = %v, want request refusal %v", door, gotErr, tc.wantErr)
				}
				want := wire[:tc.wantStreamed]
				if tc.wantErr != nil && door != bodyMaximumStream {
					want = nil // a refused whole value publishes nothing
				}
				if !bytes.Equal(got, want) || source.reads != tc.wantRead || source.closes != 1 {
					t.Fatalf("%v = %q after %d bytes and %d closes, want %q after %d bytes and one close", door, got, source.reads, source.closes, want, tc.wantRead)
				}
			}
		})
	}
}

func TestSocketBodyMaximumCustodyLayerTriad(t *testing.T) {
	t.Parallel()
	wire := []byte(`{"message":"candidate"}`)
	t.Run("negative whole values refuse a call without a policy before reading", func(t *testing.T) {
		t.Parallel()
		for _, door := range []bodyMaximumDoor{bodyMaximumJSON, bodyMaximumBounded} {
			source := bytes.NewReader(wire)
			call, err := exchange.NewSocketServerCall(httptest.NewRecorder(), bodyMaximumRequest(source, int64(len(wire))))
			if err != nil {
				t.Fatal(err)
			}
			got, gotErr := door.receive(call)
			if !errors.Is(gotErr, core.ErrExchangeContract) || got != nil || source.Len() != len(wire) {
				t.Fatalf("%v = (%q, %v) with %d bytes left, want contract refusal and all %d", door, got, gotErr, source.Len(), len(wire))
			}
		}
	})
	t.Run("neutral stream without a policy keeps every byte", func(t *testing.T) {
		t.Parallel()
		call, err := exchange.NewSocketServerCall(httptest.NewRecorder(), bodyMaximumRequest(bytes.NewReader(wire), -1))
		if err != nil {
			t.Fatal(err)
		}
		if got, gotErr := bodyMaximumStream.receive(call); gotErr != nil || !bytes.Equal(got, wire) {
			t.Fatalf("stream = (%q, %v), want %q", got, gotErr, wire)
		}
	})
	t.Run("negative unset policy and unset call are refused", func(t *testing.T) {
		t.Parallel()
		bound := socketServerCall(t, bodyMaximumRequest(bytes.NewReader(wire), -1))
		if got, gotErr := bound.WithBodyMaximum(core.ByteCount{}); !errors.Is(gotErr, core.ErrExchangeContract) || got != (exchange.SocketServerCall{}) {
			t.Fatalf("zero policy = (%+v, %v), want refusal", got, gotErr)
		}
		if got, gotErr := (exchange.SocketServerCall{}).WithBodyMaximum(mustByteCount(t, 1)); !errors.Is(gotErr, core.ErrExchangeContract) || got != (exchange.SocketServerCall{}) {
			t.Fatalf("unset call = (%+v, %v), want refusal", got, gotErr)
		}
	})
	t.Run("positive derived context keeps the policy", func(t *testing.T) {
		t.Parallel()
		call, err := exchange.NewSocketServerCall(httptest.NewRecorder(), bodyMaximumRequest(bytes.NewReader(wire), int64(len(wire))))
		if err != nil {
			t.Fatal(err)
		}
		if call, err = call.WithBodyMaximum(mustByteCount(t, uint64(len(wire)-1))); err != nil {
			t.Fatal(err)
		}
		derived, err := call.WithContext(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if got, gotErr := bodyMaximumBounded.receive(derived); !errors.Is(gotErr, core.ErrExchangeBodyLimit) || got != nil {
			t.Fatalf("derived call = (%q, %v), want the bound policy's refusal", got, gotErr)
		}
	})
	t.Run("neutral caller request keeps its own body", func(t *testing.T) {
		t.Parallel()
		request := bodyMaximumRequest(bytes.NewReader(wire), int64(len(wire)))
		body := request.Body
		call, err := exchange.NewSocketServerCall(httptest.NewRecorder(), request)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := call.WithBodyMaximum(mustByteCount(t, 1)); err != nil || request.Body != body {
			t.Fatalf("caller request body changed = %t, error %v, want unchanged", request.Body != body, err)
		}
	})
}

func FuzzSocketBodyMaximumExtent(f *testing.F) {
	wire := []byte(`{"message":"candidate"}`)
	for _, maximum := range []uint16{1, uint16(len(wire) - 1), uint16(len(wire)), uint16(len(wire) + 1)} {
		f.Add(wire, maximum, false)
		f.Add(wire, maximum, true)
	}
	f.Fuzz(func(t *testing.T, data []byte, maximum uint16, declare bool) {
		if maximum == 0 {
			return
		}
		declared := int64(-1)
		if declare {
			declared = int64(len(data))
		}
		call, err := exchange.NewSocketServerCall(httptest.NewRecorder(), bodyMaximumRequest(bytes.NewReader(data), declared))
		if err != nil {
			t.Fatal(err)
		}
		if call, err = call.WithBodyMaximum(mustByteCount(t, uint64(maximum))); err != nil {
			t.Fatal(err)
		}
		got, gotErr := bodyMaximumBounded.receive(call)
		if len(data) > int(maximum) {
			if !errors.Is(gotErr, core.ErrExchangeBodyLimit) || got != nil {
				t.Fatalf("%d bytes under %d = (%d bytes, %v), want body-limit refusal", len(data), maximum, len(got), gotErr)
			}
			return
		}
		if gotErr != nil || !bytes.Equal(got, data) {
			t.Fatalf("%d bytes under %d = (%q, %v), want exact bytes", len(data), maximum, got, gotErr)
		}
	})
}
