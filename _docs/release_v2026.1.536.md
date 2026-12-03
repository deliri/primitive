# Primitive v2026.1.536

`distributionauth.CertificateUpgradeDeliveryProjection` and its receiving
document support an in-place upgrade when the command authorizes work with a
build-independent installation lease. The receiver verifies the signed download
for the original request, and authenticates a replacement certificate that
changes only the exact selected build. Device identity, owner and original
enrollment remain bound. No lease is renewed by the response.

The existing permit-bearing response remains available with its existing
wire shape. Focused proof covers strict decoding, authenticated grant and
certificate binding, a validly signed foreign account refusal, and rejection
of a grant for another request. The foreign-account mutation fails if the
receiver checks only the destination build.
