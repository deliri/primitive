package exchange

import (
	"bufio"
	"bytes"
	"context"
	"crypto"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"math"
	"math/big"
	"net"
	"net/http"
	"net/http/cookiejar"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/temporal"
)

func TestMLKEMNativeHandshake(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name                          string
		group                         tls.CurveID
		version                       uint16
		strict, mlDSA                 bool
		untrusted, wrongName, expired bool
		wantRefusal                   bool
	}{
		{name: "authenticated MLDSA87 and MLKEM768", group: tls.X25519MLKEM768, strict: true, mlDSA: true},
		{name: "authenticated refuses classical certificate", group: tls.X25519MLKEM768, strict: true, wantRefusal: true},
		{name: "authenticated refuses classical group", group: tls.X25519, strict: true, mlDSA: true, wantRefusal: true},
		{name: "authenticated refuses unknown CA", group: tls.X25519MLKEM768, strict: true, mlDSA: true, untrusted: true, wantRefusal: true},
		{name: "authenticated refuses wrong hostname", group: tls.X25519MLKEM768, strict: true, mlDSA: true, wrongName: true, wantRefusal: true},
		{name: "authenticated refuses expired", group: tls.X25519MLKEM768, strict: true, mlDSA: true, expired: true, wantRefusal: true},
		{name: "X25519 hybrid MLKEM768", group: tls.X25519MLKEM768},
		{name: "P256 hybrid MLKEM768", group: tls.SecP256r1MLKEM768},
		{name: "P384 hybrid MLKEM1024", group: tls.SecP384r1MLKEM1024},
		{name: "classical X25519 has no fallback", group: tls.X25519, wantRefusal: true},
		{name: "classical P256 has no fallback", group: tls.CurveP256, wantRefusal: true},
		{name: "classical P384 has no fallback", group: tls.CurveP384, wantRefusal: true},
		{name: "TLS12 cannot downgrade", group: tls.CurveP256, version: tls.VersionTLS12, wantRefusal: true},
		{name: "hybrid does not bypass unknown CA", group: tls.X25519MLKEM768, untrusted: true, wantRefusal: true},
		{name: "hybrid does not bypass hostname", group: tls.X25519MLKEM768, wrongName: true, wantRefusal: true},
		{name: "hybrid does not bypass certificate expiry", group: tls.X25519MLKEM768, expired: true, wantRefusal: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			constructor := NewPostQuantumKeyAgreementClient
			if tc.strict {
				constructor = NewPostQuantumClient
			}
			client, err := constructor(postQuantumAttemptTimeout(t))
			if err != nil {
				t.Fatal(err)
			}
			defer checkTransportClose(t, client.CloseIdleConnections)
			transport := client.http.Transport.(*http.Transport)
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			// Long test roots can exceed the Unix socket path limit.
			listener, err := net.Listen("tcp4", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer checkTransportClose(t, listener.Close)
			transport.Proxy = nil
			transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "tcp4", listener.Addr().String())
			}
			now := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
			var private crypto.Signer = ed25519.NewKeyFromSeed(bytes.Repeat([]byte{17}, ed25519.SeedSize))
			if tc.mlDSA {
				private, err = mldsa.NewPrivateKey(mldsa.MLDSA87(), bytes.Repeat([]byte{11}, mldsa.PrivateKeySize))
				if err != nil {
					t.Fatal(err)
				}
			}
			template := &x509.Certificate{SerialNumber: big.NewInt(1), DNSNames: []string{"example.test"}, NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
			if tc.wrongName {
				template.DNSNames = []string{"foreign.test"}
			}
			if tc.expired {
				template.NotAfter = now.Add(-time.Minute)
			}
			der, err := x509.CreateCertificate(bytes.NewReader(bytes.Repeat([]byte{19}, 4096)), template, template, private.Public(), private)
			if err != nil {
				t.Fatal(err)
			}
			certificate, err := x509.ParseCertificate(der)
			if err != nil {
				t.Fatal(err)
			}
			transport.TLSClientConfig.Time = func() time.Time { return now }
			transport.TLSClientConfig.RootCAs = x509.NewCertPool()
			if !tc.untrusted {
				transport.TLSClientConfig.RootCAs.AddCert(certificate)
			}
			version := tc.version
			if version == 0 {
				version = tls.VersionTLS13
			}
			serverConfig := &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: private}}, MinVersion: version, MaxVersion: version, CurvePreferences: []tls.CurveID{tc.group}}
			type peerResult struct {
				state tls.ConnectionState
				err   error
			}
			joined := make(chan peerResult, 1)
			go func() {
				remote, err := listener.Accept()
				if err != nil {
					joined <- peerResult{err: err}
					return
				}
				var result peerResult
				defer func() {
					result.err = errors.Join(result.err, remote.Close())
					joined <- result
				}()
				server := tls.Server(remote, serverConfig)
				if err := server.HandshakeContext(ctx); err != nil {
					result.err = err
					return
				}
				request, err := http.ReadRequest(bufio.NewReader(server))
				if err == nil {
					err = request.Body.Close()
				}
				if err == nil {
					_, err = io.WriteString(server, "HTTP/1.1 200 OK\r\nContent-Length: 0\r\nConnection: close\r\n\r\n")
				}
				result = peerResult{state: server.ConnectionState(), err: err}
			}()
			request, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://example.test/", nil)
			if err != nil {
				t.Fatal(err)
			}
			response, gotErr := client.http.Do(request)
			if response != nil {
				if err := response.Body.Close(); err != nil {
					t.Fatal(err)
				}
			}
			checkTransportClose(t, listener.Close)
			cancel()
			var peer peerResult
			select {
			case peer = <-joined:
			case <-time.After(10 * time.Second):
				t.Fatalf("native TLS peer join = absent after cancellation, want completion before %v backstop", 10*time.Second)
			}
			if tc.wantRefusal {
				if gotErr == nil || response != nil {
					t.Fatalf("HTTP result = (%v,%v), want refusal with no response", response, gotErr)
				}
				if tc.untrusted {
					if _, ok := errors.AsType[x509.UnknownAuthorityError](gotErr); !ok {
						t.Fatalf("trust refusal = %v, want UnknownAuthorityError", gotErr)
					}
				}
				if tc.wrongName {
					if _, ok := errors.AsType[x509.HostnameError](gotErr); !ok {
						t.Fatalf("name refusal = %v, want HostnameError", gotErr)
					}
				}
				if tc.expired {
					var cause x509.CertificateInvalidError
					if !errors.As(gotErr, &cause) || cause.Reason != x509.Expired {
						t.Fatalf("expiry refusal = %v, want expired CertificateInvalidError", gotErr)
					}
				}
				return
			}
			if gotErr != nil || peer.err != nil || response == nil || response.StatusCode != http.StatusOK {
				t.Fatalf("HTTP result = (%v,%v), peer = %v, want 200 and nil", response, gotErr, peer.err)
			}
			if response.TLS.CurveID != tc.group || peer.state.CurveID != tc.group || response.TLS.Version != tls.VersionTLS13 || len(response.TLS.VerifiedChains) == 0 {
				t.Fatalf("native TLS = client %v, peer %v, want verified TLS13 group %v", response.TLS, peer.state, tc.group)
			}
		})
	}
}

func TestPostQuantumClientPrivatePolicy(t *testing.T) {
	t.Parallel()
	original := http.DefaultTransport.(*http.Transport)
	got, err := NewPostQuantumKeyAgreementClient(postQuantumAttemptTimeout(t))
	if err != nil {
		t.Fatal(err)
	}
	defer checkTransportClose(t, got.CloseIdleConnections)
	second, err := NewPostQuantumKeyAgreementClient(postQuantumAttemptTimeout(t))
	if err != nil {
		t.Fatal(err)
	}
	defer checkTransportClose(t, second.CloseIdleConnections)
	owned := got.http.Transport.(*http.Transport)
	other := second.http.Transport.(*http.Transport)
	want := []tls.CurveID{tls.X25519MLKEM768, tls.SecP256r1MLKEM768, tls.SecP384r1MLKEM1024}
	if got.Validate() != nil || got.http.Timeout != 0 || owned.Proxy == nil || !owned.ForceAttemptHTTP2 || owned == original || owned == other || owned.TLSClientConfig == other.TLSClientConfig || owned.TLSClientConfig == original.TLSClientConfig || owned.TLSClientConfig.MinVersion != tls.VersionTLS13 || owned.TLSClientConfig.InsecureSkipVerify || !slices.Equal(owned.TLSClientConfig.CurvePreferences, want) {
		t.Fatalf("private client = %v, want independent TLS13 verified hybrid policy", got.http)
	}
	owned.TLSClientConfig.CurvePreferences[0] = tls.X25519
	if !slices.Equal(other.TLSClientConfig.CurvePreferences, want) {
		t.Fatalf("second client groups = %v, want unchanged %v", other.TLSClientConfig.CurvePreferences, want)
	}
}

func postQuantumAttemptTimeout(t testing.TB) temporal.Duration {
	t.Helper()
	timeout, err := temporal.DurationFromSeconds(10)
	if err != nil {
		t.Fatalf("DurationFromSeconds(10) error = %v, want nil", err)
	}
	return timeout
}

func TestPostQuantumClientTimeoutPolicy(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		wantErr     error
		name        string
		nanoseconds int64
	}{
		{name: "zero deadline refuses capability", wantErr: core.ErrExchangeContract},
		{name: "smallest positive native deadline", nanoseconds: 1},
		{name: "ordinary owning operation deadline", nanoseconds: int64(10 * time.Second)},
		{name: "maximum native duration cannot overflow", nanoseconds: math.MaxInt64},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			timeout, err := temporal.DurationFromNanoseconds(tc.nanoseconds)
			if err != nil {
				t.Fatal(err)
			}
			got, gotErr := NewPostQuantumKeyAgreementClient(timeout)
			if !errors.Is(gotErr, tc.wantErr) {
				t.Fatalf("constructor deadline %d error = %v, want %v", tc.nanoseconds, gotErr, tc.wantErr)
			}
			if tc.wantErr != nil {
				if got != (Client{}) {
					t.Fatalf("refused constructor = %v, want zero capability", got)
				}
				return
			}
			defer checkTransportClose(t, got.CloseIdleConnections)
			native := got.http.Transport.(*http.Transport)
			if int64(native.TLSHandshakeTimeout) != tc.nanoseconds || int64(native.ResponseHeaderTimeout) != tc.nanoseconds || got.http.Timeout != 0 {
				t.Fatalf("native handshake/header/client timeouts = %v/%v/%v, want owning %d/%d/0ns", native.TLSHandshakeTimeout, native.ResponseHeaderTimeout, got.http.Timeout, tc.nanoseconds, tc.nanoseconds)
			}
		})
	}
}

func TestPostQuantumClientCannotLosePolicy(t *testing.T) {
	t.Parallel()
	client, err := NewPostQuantumClient(postQuantumAttemptTimeout(t))
	if err != nil {
		t.Fatal(err)
	}
	cloned, err := client.CloneStandardTransport()
	if err != nil {
		t.Fatal(err)
	}
	direct, err := client.WithoutProxy()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []Client{client, cloned, direct} {
		transport, ok := c.http.Transport.(*http.Transport)
		if !ok || transport.TLSClientConfig.VerifyConnection == nil {
			t.Fatalf("strict transport preserved = %t, want true with chain verification", ok)
		}
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://example.test/", nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c.http.Do(req); !errors.Is(err, core.ErrExchangeContract) {
			t.Fatalf("HTTP result = %v, want refusal before dialing", err)
		}
		if err := c.CloseIdleConnections(); err != nil {
			t.Fatal(err)
		}
	}
	leaf := &x509.Certificate{PublicKeyAlgorithm: x509.MLDSA, SignatureAlgorithm: x509.MLDSA87}
	old := &x509.Certificate{PublicKeyAlgorithm: x509.Ed25519, SignatureAlgorithm: x509.PureEd25519}
	for _, chain := range [][][]*x509.Certificate{nil, {{}}, {{leaf, old}}, {{old, leaf}}, {{nil}}} {
		if err := verifyPostQuantumChain(tls.ConnectionState{VerifiedChains: chain}); !errors.Is(err, core.ErrExchangeContract) {
			t.Fatalf("unusable path error = %v, want refusal", err)
		}
	}
}

func TestHTTPPostQuantumCookieJar(t *testing.T) {
	t.Parallel()
	original, err := NewPostQuantumClient(postQuantumAttemptTimeout(t))
	if err != nil {
		t.Fatal(err)
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	session, err := original.WithCookieJar(jar)
	if err != nil || original.http.Jar != nil || session.http.Jar != jar || session.http.Transport != original.http.Transport || !session.requireHTTPS {
		t.Fatalf("derived session lost transport or jar isolation: %v", err)
	}
	for _, tc := range []struct {
		jar    *cookiejar.Jar
		client Client
	}{{client: original, jar: nil}, {client: Client{}, jar: jar}} {
		if got, err := tc.client.WithCookieJar(tc.jar); !errors.Is(err, core.ErrExchangeContract) || got.Validate() == nil {
			t.Fatalf("invalid session = %v, want exchange refusal", err)
		}
	}
}

func checkTransportClose(t *testing.T, closeTransport func() error) {
	t.Helper()
	if err := closeTransport(); err != nil && !errors.Is(err, net.ErrClosed) {
		t.Errorf("transport cleanup = %v, want nil or already closed", err)
	}
}

func TestPostQuantumPoolsReleaseIdleConnections(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		constructor func(temporal.Duration) (Client, error)
		name        string
	}{
		{name: "hybrid key agreement client", constructor: NewPostQuantumKeyAgreementClient},
		{name: "fully post-quantum client", constructor: NewPostQuantumClient},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				client, err := tc.constructor(postQuantumAttemptTimeout(t))
				if err != nil {
					t.Fatalf("constructor error = %v, want nil", err)
				}
				var peer net.Conn
				// Only the transport's dial is replaced; its pool policy is the
				// constructor's. The peer answers one request and keeps the
				// connection open.
				native := client.http.Transport.(*http.Transport)
				native.Proxy = nil
				dial := func(context.Context, string, string) (net.Conn, error) {
					local, remote := net.Pipe()
					peer = remote
					go func() {
						if request, readErr := http.ReadRequest(bufio.NewReader(remote)); readErr != nil || request.Method != http.MethodGet {
							t.Errorf("peer request = (%v, %v), want GET and nil", request, readErr)
							return
						}
						if _, writeErr := io.WriteString(remote, "HTTP/1.1 204 No Content\r\n\r\n"); writeErr != nil {
							t.Errorf("peer response error = %v, want nil", writeErr)
						}
					}()
					return local, nil
				}
				native.DialContext, native.DialTLSContext = dial, dial
				request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://peer.invalid/", nil)
				if err != nil {
					t.Fatalf("NewRequestWithContext() error = %v, want nil", err)
				}
				response, err := native.RoundTrip(request)
				if err != nil {
					t.Fatalf("RoundTrip() error = %v, want nil", err)
				}
				if err := response.Body.Close(); err != nil {
					t.Fatalf("Body.Close() error = %v, want nil", err)
				}
				defer checkTransportClose(t, client.CloseIdleConnections)

				started := time.Now()
				if err := peer.SetReadDeadline(started.Add(time.Hour)); err != nil {
					t.Fatalf("SetReadDeadline() error = %v, want nil", err)
				}
				var octet [1]byte
				count, readErr := peer.Read(octet[:])
				if got := time.Since(started); count != 0 || !errors.Is(readErr, io.EOF) || got != 90*time.Second {
					t.Fatalf("idle peer read = (%d, %v) after %v, want EOF at Go's 90s idle lifetime", count, readErr, got)
				}
			})
		})
	}
}
