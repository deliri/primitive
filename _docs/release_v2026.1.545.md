# Primitive v2026.1.545

`proofledger.SealedEvidence` carries a ledger identity, artifact digests and a
portable RFC 3161 timestamp. A consumer authenticates the original timestamp
against the digest derived from the ledger chain. The owner retains the
underlying artifacts for independent verification.
