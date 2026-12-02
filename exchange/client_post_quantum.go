package exchange

import (
	"crypto/tls"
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
