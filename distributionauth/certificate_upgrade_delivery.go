package distributionauth

import (
	"errors"

	"github.com/deliri/primitive/v2026/attest"
	"github.com/deliri/primitive/v2026/controlplane"
	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/distribution"
	"github.com/deliri/primitive/v2026/temporal"
)

// CertificateUpgradeDeliveryProjection carries the upgraded build certificate
// for a client that derives its rights from an installation lease. The lease
// itself is independent of build and is never replaced by this response.
type CertificateUpgradeDeliveryProjection struct {
	Download    distribution.UpgradeGrantProjection          `json:"download"`
	Certificate controlplane.InstallationCertificateDocument `json:"certificate"`
}

func (p CertificateUpgradeDeliveryProjection) Validate() error {
	return errors.Join(p.Download.Validate(), p.Certificate.Validate())
}

func (p CertificateUpgradeDeliveryProjection) MarshalJSON() ([]byte, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	type wire CertificateUpgradeDeliveryProjection
	return core.MarshalCanonicalJSONDocument(wire(p))
}

func (p CertificateUpgradeDeliveryProjection) ValidateJSONProjection(encoded []byte, limits core.StrictJSONLimits) error {
	return core.ValidateReceiveOnlyJSONProjection[CertificateUpgradeDeliveryProjection, CertificateUpgradeDeliveryDocument, *CertificateUpgradeDeliveryDocument](p, encoded, limits)
}

// CertificateUpgradeDeliveryDocument receives the bound capability and the
// replacement certificate. Verification requires the original installation
// and the exact locally selected upgrade request.
type CertificateUpgradeDeliveryDocument struct {
	Download    distribution.UpgradeGrantDocument            `json:"download"`
	Certificate controlplane.InstallationCertificateDocument `json:"certificate"`
}

func (d CertificateUpgradeDeliveryDocument) Validate() error {
	return errors.Join(d.Download.Validate(), d.Certificate.Validate())
}

func (d *CertificateUpgradeDeliveryDocument) UnmarshalJSON(data []byte) error {
	if d == nil {
		return core.ErrDistributionContract
	}
	type wire CertificateUpgradeDeliveryDocument
	value, err := core.DecodeStrictJSONStructure[wire](data, core.ExtensibleJSONLimits())
	if err != nil {
		return errors.Join(core.ErrDistributionContract, err)
	}
	got := CertificateUpgradeDeliveryDocument(value)
	if err := got.Validate(); err != nil {
		return errors.Join(core.ErrDistributionContract, err)
	}
	*d = got
	return nil
}

// CertificateUpgradeVerification carries locally authenticated input and the
// selected destination's original request. Loading it never renews a lease.
type CertificateUpgradeVerification struct {
	Request     distribution.UpgradeRequestPayload
	Previous    controlplane.VerifiedInstallationCertificate
	TrustedKeys attest.TrustedKeys
	ObservedAt  temporal.Instant
}

// Verify authenticates both parts with the same authority. It returns neither
// proof unless the only certificate change is the requested destination build.
func (d CertificateUpgradeDeliveryDocument) Verify(verification CertificateUpgradeVerification) (distribution.VerifiedUpgradeGrant, controlplane.VerifiedInstallationCertificate, error) {
	if err := d.Validate(); err != nil {
		return distribution.VerifiedUpgradeGrant{}, controlplane.VerifiedInstallationCertificate{}, err
	}
	if err := d.bindCertificate(verification.Request, verification.Previous); err != nil {
		return distribution.VerifiedUpgradeGrant{}, controlplane.VerifiedInstallationCertificate{}, err
	}
	client, err := controlplane.NewClient(controlplane.ClientConfiguration{TrustedAuthorityKeys: verification.TrustedKeys})
	if err != nil {
		return distribution.VerifiedUpgradeGrant{}, controlplane.VerifiedInstallationCertificate{}, err
	}
	certificate, err := client.VerifyInstallationCertificate(d.Certificate)
	if err != nil {
		return distribution.VerifiedUpgradeGrant{}, controlplane.VerifiedInstallationCertificate{}, err
	}
	grant, err := distribution.VerifyUpgradeGrant(distribution.UpgradeGrantExpectation{
		Document: d.Download, Request: verification.Request, TrustedKeys: verification.TrustedKeys, ObservedAt: verification.ObservedAt,
	})
	if err != nil {
		return distribution.VerifiedUpgradeGrant{}, controlplane.VerifiedInstallationCertificate{}, err
	}
	return grant, certificate, nil
}

func (d CertificateUpgradeDeliveryDocument) bindCertificate(request distribution.UpgradeRequestPayload, previous controlplane.VerifiedInstallationCertificate) error {
	if err := request.Validate(); err != nil {
		return err
	}
	body, err := previous.Body()
	if err != nil {
		return err
	}
	if body.Build != request.Available.Installed {
		return core.ErrDistributionBinding
	}
	body.Build = request.Available.Candidate
	if d.Certificate.Body != body {
		return core.ErrDistributionBinding
	}
	return nil
}
