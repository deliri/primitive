package exchange_test

import (
	"math"
	"net/http"
	"net/http/httptest"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/exchange"
)

type socketTestScope interface {
	Helper()
	Fatalf(string, ...any)
}

func socketServerCall(t socketTestScope, request *http.Request) exchange.SocketServerCall {
	t.Helper()
	if request == nil {
		return exchange.SocketServerCall{}
	}
	return socketServerCallFrom(t, httptest.NewRecorder(), request)
}

func socketServerCallFrom(t socketTestScope, writer http.ResponseWriter, request *http.Request) exchange.SocketServerCall {
	t.Helper()
	if writer == nil || request == nil {
		return exchange.SocketServerCall{}
	}
	call, err := exchange.NewSocketServerCall(writer, request)
	if err != nil {
		t.Fatalf("NewSocketServerCall() error = %v, want nil", err)
	}
	return withWidestBodyPolicy(t, call)
}

// withWidestBodyPolicy keeps a policy wider than any fixture, so each test
// observes its own refusal rather than the policy's.
func withWidestBodyPolicy(t socketTestScope, call exchange.SocketServerCall) exchange.SocketServerCall {
	t.Helper()
	maximum, err := core.NewByteCount(math.MaxInt64)
	if err != nil {
		t.Fatalf("core.NewByteCount(max int64) error = %v, want nil", err)
	}
	bounded, err := call.WithBodyMaximum(maximum)
	if err != nil {
		t.Fatalf("WithBodyMaximum() error = %v, want nil", err)
	}
	return bounded
}
