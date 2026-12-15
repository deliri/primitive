package exchange

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/temporal"
)

func TestPostQuantumLoopback(t *testing.T) {
	t.Parallel()
	duration, err := temporal.DurationFromMinutes(5)
	if err != nil {
		t.Fatal(err)
	}
	short, err := temporal.DurationFromMilliseconds(999)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, addr string
		life       temporal.Duration
	}{
		{"absent address", "", duration}, {"external", "192.0.2.1:0", duration}, {"zero lifetime", "127.0.0.1:0", temporal.Duration{}}, {"below certificate resolution", "127.0.0.1:0", short},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var addr ListenAddress
			if tc.addr != "" {
				parsed, parseErr := ParseListenAddress(tc.addr)
				if parseErr != nil {
					t.Fatal(parseErr)
				}
				addr = parsed
			}
			ln, anchor, openErr := ListenPostQuantumLoopback(addr, tc.life)
			if ln != nil {
				checkTransportClose(t, ln.Close)
			}
			if ln != nil || anchor != nil || !errors.Is(openErr, core.ErrExchangeContract) {
				t.Fatalf("acquired = %t, anchor bytes = %d, error = %v, want no listener, no identity, contract refusal", ln != nil, len(anchor), openErr)
			}
		})
	}
	for _, addr := range []string{"127.0.0.1:0", "[::1]:0"} {
		t.Run(addr, func(t *testing.T) {
			t.Parallel()
			intent, parseErr := ParseListenAddress(addr)
			if parseErr != nil {
				t.Fatal(parseErr)
			}
			ln, anchor, openErr := ListenPostQuantumLoopback(intent, duration)
			if openErr != nil {
				t.Fatal(openErr)
			}
			defer checkTransportClose(t, ln.Close)
			bound, boundErr := ln.Address()
			if boundErr != nil || !bound.value.Addr().IsLoopback() || bound.value.Port() == 0 {
				t.Fatalf("bound = %s, error = %v, want live loopback", bound.String(), boundErr)
			}
			block, rest := pem.Decode(anchor)
			if block == nil || block.Type != "CERTIFICATE" || len(rest) != 0 {
				t.Fatalf("anchor bytes = %d, want a single public certificate", len(anchor))
			}
			root, rootErr := x509.ParseCertificate(block.Bytes)
			if rootErr != nil || !root.IsCA || root.SignatureAlgorithm != x509.MLDSA87 || root.CheckSignatureFrom(root) != nil || root.NotAfter.Sub(root.NotBefore) != 5*time.Minute {
				t.Fatalf("root validation error = %v, want self-signed ML-DSA-87 for five minutes", rootErr)
			}
			other, foreign, otherErr := ListenPostQuantumLoopback(intent, duration)
			if otherErr != nil {
				t.Fatal(otherErr)
			}
			if closeErr := other.Close(); closeErr != nil || bytes.Equal(anchor, foreign) {
				t.Fatalf("close error = %v, shared root = %t, want nil and independent roots", closeErr, bytes.Equal(anchor, foreign))
			}
			var calls atomic.Int32
			runtime, buildErr := NewServerRuntime(ServerRuntimeConfiguration{Address: bound, Policy: runtimeAgreementPolicy(t)}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.TLS == nil || r.TLS.Version != tls.VersionTLS13 || r.TLS.DidResume {
					t.Errorf("request %s requires a fresh TLS 1.3 handshake", r.Method)
				}
				w.WriteHeader(http.StatusNoContent)
			}))
			if buildErr != nil {
				t.Fatal(buildErr)
			}
			ctx := runtimeAgreementContext(t)
			done := make(chan error, 1)
			go func() { done <- runtime.ServeListener(ln) }()
			defer func() {
				if closeErr := runtime.Close(); closeErr != nil {
					t.Error(closeErr)
				}
				select {
				case serveErr := <-done:
					if serveErr != nil {
						t.Error(serveErr)
					}
				case <-ctx.Done():
					t.Errorf("listener join = %v, want completed", ctx.Err())
				}
			}()
			select {
			case ready := <-runtime.Ready():
				if ready != nil {
					t.Fatal(ready)
				}
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			for _, test := range []struct {
				name  string
				group tls.CurveID
				allow bool
			}{
				{"untrusted", tls.X25519MLKEM768, false}, {"classical", tls.X25519, false}, {"old TLS", tls.CurveP256, false}, {"plaintext", 0, false},
				{"ML-KEM-768", tls.X25519MLKEM768, true}, {"P256 hybrid", tls.SecP256r1MLKEM768, true}, {"ML-KEM-1024", tls.SecP384r1MLKEM1024, true},
			} {
				cfg := PostQuantumTLSConfig()
				if !test.allow {
					// A permissive client leaves downgrade rejection to the listener.
					cfg = &tls.Config{MinVersion: tls.VersionTLS12}
				}
				cfg.RootCAs = x509.NewCertPool()
				trusted := anchor
				if test.name == "untrusted" {
					trusted = foreign
				}
				if !cfg.RootCAs.AppendCertsFromPEM(trusted) {
					t.Fatalf("%s decoded %d bytes without a root, want a public trust anchor", test.name, len(trusted))
				}
				cfg.CurvePreferences = []tls.CurveID{test.group}
				if test.name == "old TLS" {
					cfg.MinVersion = tls.VersionTLS12
					cfg.MaxVersion = tls.VersionTLS12
				}
				scheme := "https://"
				if test.name == "plaintext" {
					scheme = "http://"
				}
				tr := &http.Transport{TLSClientConfig: cfg, DisableKeepAlives: true}
				req, requestErr := http.NewRequestWithContext(ctx, http.MethodGet, scheme+bound.String(), nil)
				if requestErr != nil {
					t.Fatal(requestErr)
				}
				before := calls.Load()
				resp, sendErr := tr.RoundTrip(req)
				if resp != nil {
					if closeErr := resp.Body.Close(); closeErr != nil {
						t.Error(closeErr)
					}
				}
				if !test.allow {
					if calls.Load() != before || (sendErr == nil && (test.name != "plaintext" || resp.StatusCode != http.StatusBadRequest)) {
						t.Fatalf("%s calls = %d, error = %v, want refusal before handler", test.name, calls.Load()-before, sendErr)
					}
					continue
				}
				if sendErr != nil || resp.StatusCode != http.StatusNoContent || calls.Load() != before+1 {
					t.Fatalf("%s calls = %d, error = %v, want one successful request", test.name, calls.Load()-before, sendErr)
				}
				state := resp.TLS
				if state == nil || state.Version != tls.VersionTLS13 || state.CurveID != test.group || len(state.VerifiedChains) != 1 || len(state.VerifiedChains[0]) != 2 || state.PeerCertificates[0].SignatureAlgorithm != x509.MLDSA87 || !state.VerifiedChains[0][1].Equal(root) {
					t.Fatalf("%s requires a verified ML-DSA-87 chain and negotiated group %v", test.name, test.group)
				}
			}
		})
	}
}

func BenchmarkPostQuantumLoopback(b *testing.B) {
	address, err := ParseListenAddress("127.0.0.1:0")
	if err != nil {
		b.Fatal(err)
	}
	duration, err := temporal.DurationFromHours(1)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		ln, root, openErr := ListenPostQuantumLoopback(address, duration)
		if openErr != nil {
			b.Fatal(openErr)
		}
		if closeErr := ln.Close(); closeErr != nil || len(root) == 0 {
			b.Fatalf("close error = %v, root bytes = %d, want successful close and public certificate", closeErr, len(root))
		}
	}
}
