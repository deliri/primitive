package googleidentity

import (
	"context"
	"errors"
	"net/url"

	"github.com/deliri/primitive/v2026/contextstate"
	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/exchange"
	"github.com/deliri/primitive/v2026/temporal"
)

// SearchConsoleReadOnlyScope is the sole OAuth scope for the Search reader.
const SearchConsoleReadOnlyScope = "https://www.googleapis.com/auth/webmasters.readonly"
const searchConsoleTokenLifetime = "300s"

// SearchConsoleAccessRequest requests one IAM bearer for the configured reader
// itself. Signer identifies that account in the existing caller contract.
// https://docs.cloud.google.com/iam/docs/reference/credentials/rest/v1/projects.serviceAccounts/generateAccessToken
// https://developers.google.com/webmaster-tools/v1/how-tos/authorizing
type SearchConsoleAccessRequest struct {
	Signer     ServiceAccountEmail
	ObservedAt temporal.Instant
	Policy     Policy
}

func (r SearchConsoleAccessRequest) Validate() error {
	return errors.Join(validateAccessObservation(r.ObservedAt), r.Signer.Validate(), r.Policy.Validate())
}

type searchIAMAccessRequest struct {
	Scope    [1]string `json:"scope"`
	Lifetime string    `json:"lifetime"`
}

type searchIAMAccessReply struct {
	Token      delegationBearerText `json:"accessToken"`
	ExpireTime string               `json:"expireTime"`
}

func AcquireSearchConsoleAccess(ctx context.Context, client Client, request SearchConsoleAccessRequest) (DelegatedAccessToken, error) {
	if err := errors.Join(validateAcquisition(client, request), contextstate.Validate(ctx)); err != nil {
		return DelegatedAccessToken{}, contractError(err)
	}
	ctx, cancel, err := temporal.WithTimeout(temporal.TimeoutRequest{Parent: ctx, Duration: request.Policy.OperationTimeout})
	if err != nil {
		return DelegatedAccessToken{}, contractError(err)
	}
	defer cancel()

	runtime, err := AcquireGoogleCloudAccessToken(ctx, client, GoogleCloudAccessTokenRequest{Policy: request.Policy})
	if err != nil {
		return DelegatedAccessToken{}, err
	}
	body, err := core.MarshalCanonicalJSONDocument(searchIAMAccessRequest{
		Scope: [1]string{SearchConsoleReadOnlyScope}, Lifetime: searchConsoleTokenLifetime,
	})
	if err != nil {
		return DelegatedAccessToken{}, contractError(err)
	}
	name, err := exchange.StandardHeaderAuthorization.Name()
	if err != nil {
		return DelegatedAccessToken{}, contractError(err)
	}
	bearer := []byte(*runtime.value)
	defer clear(bearer)
	reply, err := runDelegationPOST(ctx, client.exchange, request.Policy, delegationPOST{
		path:    delegationIAMBase + url.PathEscape(request.Signer.String()) + ":generateAccessToken",
		media:   core.HTTPMediaTypeJSON(),
		headers: []exchange.SecretHeader{{Name: name, Value: bearer, Scheme: exchange.SecretHeaderBearer}},
		body:    body,
	})
	defer clear(reply)
	if err != nil {
		return DelegatedAccessToken{}, classifyDelegationFault(reply, err)
	}
	return decodeSearchIAMAccessReply(reply, request.ObservedAt)
}

func decodeSearchIAMAccessReply(data []byte, observedAt temporal.Instant) (DelegatedAccessToken, error) {
	reply, err := decodeDelegationDocument[searchIAMAccessReply](data, 2)
	defer clear(reply.Token)
	if err != nil {
		return DelegatedAccessToken{}, err
	}
	expiry, err := temporal.ParseRFC3339(reply.ExpireTime)
	if err != nil {
		return DelegatedAccessToken{}, core.ErrGoogleDelegationResponse
	}
	lifetime, err := expiry.Since(observedAt)
	if err != nil || lifetime.IsZero() || lifetime.Nanoseconds() > delegationLifetimeMaximum*int64(temporal.NanosecondsPerSecond) {
		return DelegatedAccessToken{}, core.ErrGoogleDelegationResponse
	}
	if err := (exchange.BearerAuthorization{Token: reply.Token}).Validate(); err != nil {
		return DelegatedAccessToken{}, errors.Join(core.ErrGoogleDelegationResponse, err)
	}
	secret, err := core.NewOAuthClientSecret(reply.Token)
	if err != nil {
		return DelegatedAccessToken{}, errors.Join(core.ErrGoogleDelegationResponse, err)
	}
	return DelegatedAccessToken{secret: secret, start: observedAt, expiry: expiry, lifetime: lifetime}, nil
}

func (SearchConsoleAccessRequest) googleIdentityProtocolFact() {}
func (searchIAMAccessRequest) googleIdentityProtocolFact()     {}
func (searchIAMAccessReply) googleIdentityInternalFlow()       {}
