package exchange

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net/http"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/temporal"
)

// NewPostQuantumKeyAgreementClient creates a private native Go transport
// whose TLS connections require TLS 1.3 with hybrid ML-KEM key agreement.
// Callers retain responsibility for choosing HTTPS endpoints. A TLS peer without a supported
// hybrid group fails the handshake; there is no classical fallback. Go retains
// certificate and hostname verification. Certificate signatures are a separate
// authentication mechanism and are not made post-quantum by this policy.
// attemptTimeout is the owning operation policy's positive attempt deadline.
func NewPostQuantumKeyAgreementClient(attemptTimeout temporal.Duration) (Client, error) {
	deadline, err := attemptTimeout.Stdlib()
	if err != nil || deadline <= 0 {
		return Client{}, core.ErrExchangeContract
	}
	// Own a fresh native transport rather than inheriting ambient TLS dial
	// callbacks. The caller passes its existing Exchange attempt budget.
	transport := &http.Transport{Proxy: http.ProxyFromEnvironment, ForceAttemptHTTP2: true, TLSHandshakeTimeout: deadline, ResponseHeaderTimeout: deadline}
	transport.TLSClientConfig = &tls.Config{
		MinVersion: tls.VersionTLS13,
		CurvePreferences: []tls.CurveID{
			tls.X25519MLKEM768,
			tls.SecP256r1MLKEM768,
			tls.SecP384r1MLKEM1024,
		},
	}
	return NewClient(&http.Client{Transport: transport})
}

// NewPostQuantumClient requires HTTPS with TLS 1.3, hybrid ML-KEM and
// ML-DSA authentication. Go verifies the hostname, time and trust path
// before the additional algorithm restriction. No system defaults change.
func NewPostQuantumClient(attemptTimeout temporal.Duration) (Client, error) {
	client, err := NewPostQuantumKeyAgreementClient(attemptTimeout)
	if err != nil {
		return Client{}, err
	}
	transport, ok := client.http.Transport.(*http.Transport)
	if !ok || transport == nil || transport.TLSClientConfig == nil {
		return Client{}, core.ErrExchangeContract
	}
	transport.TLSClientConfig.VerifyConnection = verifyPostQuantumChain
	client.http.Transport = (*postQuantumTransport)(transport)
	return client, nil
}

func verifyPostQuantumChain(state tls.ConnectionState) error {
	for _, chain := range state.VerifiedChains {
		if len(chain) == 0 {
			continue
		}
		valid := true
		// The trust anchor is configured locally. Each other certificate
		// must be authenticated by an ML-DSA issuer. The leaf key also binds
		// the TLS CertificateVerify signature to ML-DSA.
		for i, cert := range chain {
			if cert == nil || cert.PublicKeyAlgorithm != x509.MLDSA {
				valid = false
				break
			}
			if i < len(chain)-1 && cert.SignatureAlgorithm != x509.MLDSA44 && cert.SignatureAlgorithm != x509.MLDSA65 && cert.SignatureAlgorithm != x509.MLDSA87 {
				valid = false
				break
			}
		}
		if valid {
			return nil
		}
	}
	return core.ErrExchangeContract
}

// Gate every request, including redirects and SDK calls, before dialing.
type postQuantumTransport http.Transport

func (t *postQuantumTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req == nil || req.URL == nil || req.URL.Scheme != "https" {
		if req != nil && req.Body != nil {
			return nil, errors.Join(core.ErrExchangeContract, req.Body.Close())
		}
		return nil, core.ErrExchangeContract
	}
	return (*http.Transport)(t).RoundTrip(req)
}
func (t *postQuantumTransport) CloseIdleConnections() { (*http.Transport)(t).CloseIdleConnections() }
