package exchange

import (
	"crypto/tls"
	"crypto/x509"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"time"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/temporal"
)

// privatePoolIdleLifetime is Go's own DefaultTransport idle lifetime. A fresh
// http.Transport keeps an idle connection forever, holding its descriptor and
// peer until the peer closes it.
const privatePoolIdleLifetime = 90 * time.Second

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
	transport := &http.Transport{Proxy: http.ProxyFromEnvironment, ForceAttemptHTTP2: true, TLSHandshakeTimeout: deadline, ResponseHeaderTimeout: deadline, IdleConnTimeout: privatePoolIdleLifetime}
	transport.TLSClientConfig = hybridTLSConfig()
	return NewClient(&http.Client{Transport: transport})
}

func hybridTLSConfig() *tls.Config {
	return &tls.Config{
		MinVersion: tls.VersionTLS13,
		CurvePreferences: []tls.CurveID{
			tls.X25519MLKEM768,
			tls.SecP256r1MLKEM768,
			tls.SecP384r1MLKEM1024,
		},
	}

}

// PostQuantumTLSConfig returns a private client policy for native SDKs.
// Normal trust and hostname verification must remain enabled.
func PostQuantumTLSConfig() *tls.Config {
	cfg := hybridTLSConfig()
	cfg.VerifyConnection = verifyPostQuantumChain
	return cfg
}

// NewPostQuantumClient requires HTTPS with TLS 1.3, hybrid ML-KEM and
// ML-DSA authentication. Each client owns its native connection pool.
func NewPostQuantumClient(attemptTimeout temporal.Duration) (Client, error) {
	deadline, err := attemptTimeout.Stdlib()
	if err != nil || deadline <= 0 {
		return Client{}, core.ErrExchangeContract
	}
	transport := &http.Transport{Proxy: proxyHTTPS, TLSClientConfig: PostQuantumTLSConfig(), ForceAttemptHTTP2: true, TLSHandshakeTimeout: deadline, ResponseHeaderTimeout: deadline, IdleConnTimeout: privatePoolIdleLifetime}
	return Client{http: &http.Client{Transport: transport}, requireHTTPS: true}, nil
}

// WithCookieJar derives a session sharing the original transport and policy.
func (c Client) WithCookieJar(jar *cookiejar.Jar) (Client, error) {
	if c.Validate() != nil || jar == nil {
		return Client{}, core.ErrExchangeContract
	}
	session := *c.http
	session.Jar = jar
	c.http = &session
	return c, nil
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

// Go calls Proxy before selecting a connection, including on redirects
// and SDK requests. Direct clients keep the scheme check without a proxy.
func directHTTPS(req *http.Request) (*url.URL, error) {
	if req == nil || req.URL == nil || req.URL.Scheme != "https" {
		return nil, core.ErrExchangeContract
	}
	return nil, nil
}

func proxyHTTPS(req *http.Request) (*url.URL, error) {
	if _, err := directHTTPS(req); err != nil {
		return nil, err
	}
	return http.ProxyFromEnvironment(req)
}
