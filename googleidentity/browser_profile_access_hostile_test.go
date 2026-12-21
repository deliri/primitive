package googleidentity

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"testing/synctest"

	"github.com/deliri/primitive/v2027/core"
	"github.com/deliri/primitive/v2027/exchange"
	"github.com/deliri/primitive/v2027/temporal"
)

// The caller's policy names two bounds. A provider that never answers must be
// abandoned at the attempt bound, not held for the whole operation.
func TestReadBrowserProfileAppliesAttemptDeadline(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name          string
		attempt       uint64
		parent        uint64
		want          uint64
		wantCalls     int
		cancelIngress bool
	}{
		{name: "positive/shorter attempt reaches provider", attempt: 1, want: 1, wantCalls: 1},
		{name: "boundary/attempt equal to operation", attempt: 5, want: 5, wantCalls: 1},
		{name: "boundary/stricter caller deadline wins", attempt: 3, parent: 2, want: 2, wantCalls: 1},
		{name: "neutral/cancelled ingress never reaches provider", attempt: 1, cancelIngress: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				transport := &googleDeadlineTransport{}
				client, err := exchange.NewClient(&http.Client{Transport: transport})
				if err != nil {
					t.Fatal(err)
				}
				credential := peopleCredential(t, nil)
				authorization, err := core.ParseHTTPHeaderName("Authorization")
				if err != nil {
					t.Fatal(err)
				}
				request := BrowserProfileReadRequest{
					Client: client, Subject: credential.Subject,
					AccessToken: exchange.SecretHeader{Scheme: exchange.SecretHeaderBearer, Name: authorization, Value: []byte("public-test-people-bearer")},
					Profile:     BrowserProfileRequest{Name: true},
					Policy:      browserProfileReadPolicy(t, tc.attempt),
				}
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				if tc.parent != 0 {
					parent, stop, parentErr := temporal.WithTimeout(temporal.TimeoutRequest{Parent: ctx, Duration: browserProfileSeconds(t, tc.parent)})
					if parentErr != nil {
						t.Fatal(parentErr)
					}
					defer stop()
					ctx = parent
				}
				if tc.cancelIngress {
					cancel()
				}
				observed, err := temporal.Observe()
				if err != nil {
					t.Fatal(err)
				}
				start, err := observed.Instant()
				if err != nil {
					t.Fatal(err)
				}
				got, gotErr := ReadBrowserProfile(ctx, request)
				if transport.calls != tc.wantCalls {
					t.Fatalf("ReadBrowserProfile() = (%+v, %v) after %d provider calls, want %d", got, gotErr, transport.calls, tc.wantCalls)
				}
				if tc.wantCalls == 0 {
					if !errors.Is(gotErr, context.Canceled) || got != (BrowserProfile{}) {
						t.Fatalf("ReadBrowserProfile(cancelled) = (%+v, %v), want zero and %v", got, gotErr, context.Canceled)
					}
					return
				}
				want, err := start.Add(browserProfileSeconds(t, tc.want))
				if err != nil {
					t.Fatal(err)
				}
				if transport.deadline != want {
					t.Fatalf("provider request deadline = %v, want %v", transport.deadline, want)
				}
			})
		})
	}
}

func browserProfileSeconds(t *testing.T, seconds uint64) temporal.Duration {
	t.Helper()
	duration, err := temporal.DurationFromSeconds(seconds)
	if err != nil {
		t.Fatal(err)
	}
	return duration
}

func browserProfileReadPolicy(t *testing.T, attempt uint64) exchange.OperationPolicy {
	t.Helper()
	policy := exchange.OperationPolicy{
		OperationTimeout: browserProfileSeconds(t, 5), AttemptTimeout: browserProfileSeconds(t, attempt),
		Retry: exchange.RetryPolicy{MaximumAttempts: 1}, Redirect: exchange.RedirectPolicy{Mode: exchange.RedirectReject},
	}
	if err := policy.Validate(); err != nil {
		t.Fatal(err)
	}
	return policy
}
