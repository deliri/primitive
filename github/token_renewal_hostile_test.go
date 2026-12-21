package github

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/deliri/primitive/v2027/core"
	"github.com/deliri/primitive/v2027/exchange"
	"github.com/deliri/primitive/v2027/temporal"
)

// stalledProvider holds every token request until release is closed.
type stalledProvider struct {
	client  Client
	started chan struct{}
	release chan struct{}
	tokens  atomic.Uint32
}

func newStalledProvider(t *testing.T) *stalledProvider {
	t.Helper()
	now := time.Date(2026, time.September, 3, 10, 0, 0, 0, time.UTC)
	provider := &stalledProvider{started: make(chan struct{}, 64), release: make(chan struct{})}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, incoming *http.Request) {
		if incoming.URL.Path != "/app/installations/2/access_tokens" {
			if got := incoming.Header.Get("Authorization"); got != "Bearer ghs_fixed" {
				t.Errorf("Authorization = %q, want the renewed token", got)
			}
			writeJSON(t, writer, []headWire{{SHA: parsedCommit(t).String()}}, http.StatusOK)
			return
		}
		provider.tokens.Add(1)
		provider.started <- struct{}{}
		<-provider.release
		writeJSON(t, writer, struct {
			Token     string `json:"token"`
			ExpiresAt string `json:"expires_at"`
		}{Token: "ghs_fixed", ExpiresAt: now.Add(time.Hour).Format(time.RFC3339)}, http.StatusCreated)
	}))
	t.Cleanup(server.Close)
	observation, observationErr := temporal.NewObservation(now)
	transport, transportErr := exchange.NewStandardClient()
	userAgent, userAgentErr := ParseUserAgent("primitive-test")
	app, appErr := NewAppID(1)
	installation, installationErr := NewInstallationID(2)
	credential, credentialErr := NewAppCredential(app, installation, []byte(fixedRSAPrivateKey))
	authority, authorityErr := core.ParseHTTPEndpoint(server.URL)
	if err := errors.Join(observationErr, transportErr, userAgentErr, appErr, installationErr, credentialErr, authorityErr); err != nil {
		t.Fatalf("provider fixture error = %v, want nil", err)
	}
	client, err := newClient(clientConstruction{client: transport, authority: authority, userAgent: userAgent, credential: credential, observe: func() (temporal.Observation, error) { return observation, nil }})
	if err != nil {
		t.Fatalf("newClient() error = %v, want nil", err)
	}
	provider.client = client
	return provider
}

func (p *stalledProvider) readHead(ctx context.Context, t *testing.T) <-chan error {
	t.Helper()
	request := HeadRequest{Repository: parsedRepository(t, "owner/repository")}
	done := make(chan error, 1)
	go func() {
		_, err := p.client.ReadHead(ctx, request)
		done <- err
	}()
	return done
}

func awaitRenewal[T any](t *testing.T, what string, done <-chan T) T {
	t.Helper()
	select {
	case value := <-done:
		return value
	case <-time.After(5 * time.Second):
		t.Fatalf("%s is stuck behind another caller's token renewal", what)
		panic("unreachable")
	}
}

func TestStalledTokenRenewalHoldsUpNobodyElse(t *testing.T) {
	t.Parallel()
	provider := newStalledProvider(t)
	release := sync.OnceFunc(func() { close(provider.release) })
	defer release()
	renewing := provider.readHead(t.Context(), t)
	awaitRenewal(t, "first renewal", provider.started)

	gaveUp := errors.New("caller gave up")
	ctx, cancel := context.WithCancelCause(t.Context())
	waiting := provider.readHead(ctx, t)
	cancel(gaveUp)
	if err := awaitRenewal(t, "a cancelled caller", waiting); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled caller error = %v, want %v", err, context.Canceled)
	}
	valid := make(chan error, 1)
	go func() { valid <- provider.client.Validate() }()
	if err := awaitRenewal(t, "Validate", valid); err != nil {
		t.Fatalf("Validate() during renewal = %v, want nil", err)
	}

	release()
	if err := awaitRenewal(t, "the renewing caller", renewing); err != nil {
		t.Fatalf("renewing caller error = %v, want nil", err)
	}
	if got := provider.tokens.Load(); got != 1 {
		t.Fatalf("token requests = %d, want 1", got)
	}
}

func TestConcurrentCallersShareOneTokenRenewal(t *testing.T) {
	t.Parallel()
	provider := newStalledProvider(t)
	var callers []<-chan error
	for range 16 {
		callers = append(callers, provider.readHead(t.Context(), t))
	}
	awaitRenewal(t, "first renewal", provider.started)
	close(provider.release)
	for _, caller := range callers {
		if err := awaitRenewal(t, "a sharing caller", caller); err != nil {
			t.Fatalf("sharing caller error = %v, want nil", err)
		}
	}
	if got := provider.tokens.Load(); got != 1 {
		t.Fatalf("token requests = %d, want 1 for 16 callers", got)
	}
}

// Close must win over a renewal already in flight: the late token is dropped.
func TestCloseDuringTokenRenewalLeavesNoToken(t *testing.T) {
	t.Parallel()
	provider := newStalledProvider(t)
	release := sync.OnceFunc(func() { close(provider.release) })
	defer release()
	renewing := provider.readHead(t.Context(), t)
	awaitRenewal(t, "first renewal", provider.started)
	state := provider.client.state
	owner := provider.client
	closed := make(chan error, 1)
	go func() { closed <- owner.Close() }()
	if err := awaitRenewal(t, "Close", closed); err != nil {
		t.Fatalf("Close() during renewal = %v, want nil", err)
	}
	release()
	if err := awaitRenewal(t, "the renewing caller", renewing); !errors.Is(err, core.ErrGitHubContract) {
		t.Fatalf("renewal finishing after Close = %v, want %v", err, core.ErrGitHubContract)
	}
	state.mutex.Lock()
	defer state.mutex.Unlock()
	if state.token != (installationToken{}) {
		t.Fatal("a closed client kept the token its renewal returned")
	}
}
