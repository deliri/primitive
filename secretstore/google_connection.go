package secretstore

import (
	"context"
	"crypto/x509"
	"errors"
	"net/netip"

	"github.com/deliri/primitive/v2026/contextstate"
	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/exchange"
	"google.golang.org/api/option"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

// GoogleConnectionRequest supplies a caller-configured native connection. Its
// authentication, endpoint and transport security remain connection-owned.
type GoogleConnectionRequest struct {
	Connection *grpc.ClientConn
}

func (r GoogleConnectionRequest) Validate() error {
	if r.Connection == nil {
		return core.ErrSecretStoreContract
	}
	return nil
}

// NewGoogleReaderWithConnection uses one existing native gRPC connection with
// the official SDK. On success, ownership transfers to the reader: Close closes
// the connection. A refused construction leaves the connection with its caller.
// This door supports caller-configured staging/emulator transports without
// changing the SDK's authentication, wire protocol or access-result validation.
func NewGoogleReaderWithConnection(ctx context.Context, request GoogleConnectionRequest) (*GoogleReader, error) {
	if err := contextstate.Validate(ctx); err != nil {
		return nil, errors.Join(core.ErrSecretStoreContract, err)
	}
	if err := request.Validate(); err != nil {
		return nil, err
	}
	return newGoogleReader(ctx, option.WithGRPCConn(request.Connection))
}

// NewPostQuantumLoopbackConnection prepares a direct Secret Manager SDK
// channel for an isolated peer. No RPC occurs during construction. The
// caller owns the channel until a reader accepts it. The TLS handshake
// verifies the IP address and ML-DSA chain against a private trust snapshot.
func NewPostQuantumLoopbackConnection(endpoint netip.AddrPort, roots *x509.CertPool) (GoogleConnectionRequest, error) {
	if !endpoint.Addr().IsLoopback() || endpoint.Addr().Zone() != "" || endpoint.Port() == 0 || roots == nil {
		return GoogleConnectionRequest{}, core.ErrSecretStoreContract
	}
	cfg := exchange.PostQuantumTLSConfig()
	cfg.RootCAs = roots.Clone()
	conn, err := grpc.NewClient("passthrough:///"+endpoint.String(), grpc.WithNoProxy(), grpc.WithTransportCredentials(credentials.NewTLS(cfg)))
	if err != nil {
		return GoogleConnectionRequest{}, err
	}
	return GoogleConnectionRequest{Connection: conn}, nil
}
