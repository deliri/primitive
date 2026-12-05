# Primitive v2026.1.543

`timeproof.TimestampSource` carries an RFC 3161 request and its exact signed
response in a canonical document. The verifier supplies an independently
obtained digest to `timeproof.Verify`. Decoding a source document does not
authenticate it.
