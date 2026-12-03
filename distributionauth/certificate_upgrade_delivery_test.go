package distributionauth

import (
	"bytes"
	"errors"
	"testing"

	"github.com/deliri/primitive/v2026/controlwire"
	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/receipt"
)

func certificateDeliveryFixture(t testing.TB) (CertificateUpgradeDeliveryProjection, CertificateUpgradeDeliveryDocument, CertificateUpgradeVerification, []byte) {
	t.Helper()
	prior, grant, transfer := upgradeDeliveryFixture(t)
	projection := CertificateUpgradeDeliveryProjection{Download: prior.Download, Certificate: prior.Transfer.Certificate}
	data, err := projection.MarshalJSON()
	if err != nil {
		t.Fatalf("marshal certificate upgrade = %v", err)
	}
	var document CertificateUpgradeDeliveryDocument
	if err := document.UnmarshalJSON(data); err != nil {
		t.Fatalf("receive certificate upgrade = %v", err)
	}
	return projection, document, CertificateUpgradeVerification{
		Request: grant.Request, Previous: transfer.PreviousCertificate, TrustedKeys: grant.TrustedKeys, ObservedAt: grant.ObservedAt,
	}, data
}

func TestCertificateUpgradeDeliveryLayerTriad(t *testing.T) {
	t.Parallel()
	projection, document, verification, canonical := certificateDeliveryFixture(t)
	if err := projection.ValidateJSONProjection(canonical, core.ExtensibleJSONLimits()); err != nil {
		t.Fatalf("outbound projection validation = %v", err)
	}
	grant, certificate, err := document.Verify(verification)
	if err != nil || grant.Validate() != nil {
		t.Fatalf("verify certificate upgrade = %v, grant = %v", err, grant.Validate())
	}
	before, err := verification.Previous.Body()
	if err != nil {
		t.Fatal(err)
	}
	after, err := certificate.Body()
	before.Build = verification.Request.Available.Candidate
	if err != nil || after != before {
		t.Fatalf("replacement certificate = %+v/%v, want %+v", after, err, before)
	}
	assertCertificateUpgradeRefusals(t, document, verification)
}

func assertCertificateUpgradeRefusals(t *testing.T, document CertificateUpgradeDeliveryDocument, verification CertificateUpgradeVerification) {
	t.Helper()
	signer := newPublicationAuthFixture(t, publicationAuthFixtureRequest{offering: verification.Request.Available.Candidate.Offering()})
	authority := distributionAuthServer(t, verification.TrustedKeys)
	for _, tc := range []struct {
		name   string
		mutate func(*CertificateUpgradeDeliveryDocument, *CertificateUpgradeVerification)
	}{
		{name: "original build is not the selected build", mutate: func(d *CertificateUpgradeDeliveryDocument, v *CertificateUpgradeVerification) {
			body := d.Certificate.Body
			body.Build = v.Request.Available.Installed
			var err error
			d.Certificate, err = authority.IssueInstallationCertificate(body, signer.installation.AuthorityPrivate)
			if err != nil {
				t.Fatal(err)
			}
		}},
		{name: "replacing the account is not a build change", mutate: func(d *CertificateUpgradeDeliveryDocument, _ *CertificateUpgradeVerification) {
			foreign, err := receipt.NewPrincipalIdentity([receipt.LifecycleIdentityBytes]byte{239})
			if err != nil || foreign == d.Certificate.Body.Account {
				t.Fatalf("foreign principal fixture = %v", err)
			}
			body := d.Certificate.Body
			body.Account = foreign
			d.Certificate, err = authority.IssueInstallationCertificate(body, signer.installation.AuthorityPrivate)
			if err != nil {
				t.Fatal(err)
			}
		}},
		{name: "request nonce cannot select another grant", mutate: func(_ *CertificateUpgradeDeliveryDocument, v *CertificateUpgradeVerification) {
			var err error
			v.Request.Nonce, err = controlwire.NewRequestNonce([32]byte{211})
			if err != nil {
				t.Fatal(err)
			}
		}},
		{name: "a grant does not replace the original installation", mutate: func(_ *CertificateUpgradeDeliveryDocument, v *CertificateUpgradeVerification) {
			*v = CertificateUpgradeVerification{Request: v.Request, TrustedKeys: v.TrustedKeys, ObservedAt: v.ObservedAt}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, input := document, verification
			tc.mutate(&got, &input)
			grant, certificate, err := got.Verify(input)
			if err == nil || grant.Validate() == nil || certificate.Validate() == nil {
				t.Fatalf("foreign upgrade exposed an authenticated result: %v", err)
			}
		})
	}
}

func FuzzCertificateUpgradeDeliverySemanticClosure(f *testing.F) {
	projection, document, verification, canonical := certificateDeliveryFixture(f)
	f.Add(canonical)
	f.Add([]byte("null"))
	f.Add(canonical[:len(canonical)-1])
	f.Add(append(bytes.Clone(canonical), canonical...))
	f.Fuzz(func(t *testing.T, data []byte) {
		received := document
		err := received.UnmarshalJSON(data)
		grant, certificate, verificationErr := received.Verify(verification)
		if err != nil {
			if !errors.Is(err, core.ErrDistributionContract) || verificationErr != nil || grant.Validate() != nil || certificate.Validate() != nil {
				t.Fatalf("rejected wire did not preserve its populated receiver: %v/%v", err, verificationErr)
			}
			return
		}
		if verificationErr != nil {
			if grant.Validate() == nil || certificate.Validate() == nil {
				t.Fatal("unverified input exposed an admitted projection")
			}
			return
		}
		if err := projection.ValidateJSONProjection(data, core.ExtensibleJSONLimits()); err != nil ||
			received.Certificate != document.Certificate {
			t.Fatalf("authenticated response does not preserve the expected projection: %v", err)
		}
	})
}
