# Primitive v2026.1.540

Google Cloud Storage can establish or extend a retention lock on one observed
object generation. The operation verifies the provider result and uses the
observed metageneration to refuse a stale update.

Download signing can cap the bearer at an absolute deadline. The deadline is
verified against the signed provider expiry. Upload and download projections
expose their typed expiry without exposing the bearer.

Focused native tests used a local GCS and IAM provider fixture.
