package exchange

import (
	"crypto/mldsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"net"
	"time"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/keygen"
	"github.com/deliri/primitive/v2026/temporal"
)

// ListenPostQuantumLoopback binds a direct TLS listener with a fresh,
// process-local ML-DSA-87 identity. The returned PEM is the public trust anchor for
// this listener only. Clients must trust it explicitly and verify the address.
func ListenPostQuantumLoopback(address ListenAddress, lifetime temporal.Duration) (*ServerListener, []byte, error) {
	duration, err := lifetime.Stdlib()
	if err != nil || duration < time.Second || address.Validate() != nil || !address.value.Addr().IsLoopback() {
		return nil, nil, core.ErrExchangeContract
	}
	key, err := mldsa.GenerateKey(mldsa.MLDSA87())
	if err != nil {
		return nil, nil, err
	}
	observed, err := temporal.Observe()
	if err != nil {
		return nil, nil, err
	}
	instant, err := observed.Instant()
	if err != nil {
		return nil, nil, err
	}
	now, err := instant.Time()
	if err != nil {
		return nil, nil, err
	}
	issuer, err := mldsa.GenerateKey(mldsa.MLDSA87())
	if err != nil {
		return nil, nil, err
	}
	root := &x509.Certificate{
		Subject: pkix.Name{CommonName: "Loopback ML-DSA-87"},
		IsCA:    true, BasicConstraintsValid: true, MaxPathLenZero: true,
		NotBefore: now, NotAfter: now.Add(duration), KeyUsage: x509.KeyUsageCertSign,
	}
	entropy := keygen.NewEntropyReader()
	anchor, err := x509.CreateCertificate(entropy, root, root, issuer.Public(), issuer)
	if err != nil {
		return nil, nil, err
	}
	cert := &x509.Certificate{
		IPAddresses: []net.IP{address.value.Addr().Unmap().AsSlice()},
		DNSNames:    []string{"localhost"},
		NotBefore:   now, NotAfter: now.Add(duration),
		KeyUsage:    x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(entropy, cert, root, key.Public(), issuer)
	if err != nil {
		return nil, nil, err
	}
	cfg := hybridTLSConfig()
	cfg.SessionTicketsDisabled = true
	cfg.Certificates = []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}
	listener, err := Listen(address)
	if err != nil {
		return nil, nil, err
	}
	listener.listener = tls.NewListener(listener.listener, cfg)
	return listener, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: anchor}), nil
}
