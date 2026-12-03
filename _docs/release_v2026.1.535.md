# Primitive v2026.1.535

Exchange adds `NewPostQuantumKeyAgreementClient(attemptTimeout)` for HTTPS
operations whose application policy requires hybrid ML-KEM. It creates a private
native Go transport with TLS1.3 and exactly X25519MLKEM768,
SecP256r1MLKEM768 and SecP384r1MLKEM1024. A classical-only peer fails. Native
certificate/hostname verification and ambient proxy selection remain enabled.
The positive typed Temporal attempt budget sets both handshake and header
bounds; there is no competing client-wide timeout or inherited TLS dial callback.
Callers own HTTPS endpoint selection and close their idle pool after joining calls.
Certificate signatures and issuer-signed identity tokens are separate migrations.

Focused Furnace proof, Go1.27.4, is retained at
`/data/evidence/primitive/2026-12-02/auth-post-quantum/`. Network-isolated OS
sandboxes use private bounded scratch and local synthetic certificates only.

- `red1`: a deliberate classical-only group control fails the three hybrid
  positives and accepts forbidden X25519. Trust/name/expiry cause assertions also
  fail when negotiation is blocked before certificate verification.
- `green1`: preserves the failed net.Pipe retry fixture for P256/P384. `green2`
  closes those failed leaves with native buffered Unix sockets.
- `green3-final`: race-instrumented real native TLS/HTTP proves all three groups,
  classical/TLS12 refusal, unknown CA, hostname and expiry enforcement, separate
  client/config custody and the compiler-bound ingress inventory.
- `green4-timeout`: race-instrumented zero-budget refusal and exact 1ns/10s/native
  MaxInt64 propagation pass. Final affected vet/staticcheck pass. Earlier owned
  deprecated-field, missing deadline and test-message findings are fixed without
  suppressions. Handshake policy is unchanged by this typed budget addition.
- Native Witness returns six existing records, exactly equal to the actual
  `doctrine-baseline1` base55c20030 run. The old findings remain unwaived; the
  package is not claimed wholly clean. The baseline command mounts the exact
  archived Git base; its inherited source.sha256 names the candidate overlay
  and is not its baseline identity. `doctrine-baseline-comparison.txt` records
  this clarification and equality.
- `release535-config`: current authored release configuration passes its two
  native preservation/copy-isolation leaves. Version-only changes do not repeat
  the unchanged handshake/fuzz/package suites.

Release535 is published at `5c1c95290408b49d9356f0d250306b56dfe2f91f`.
Kernel release2026.17.507 adopts that exact GitHub module at
`807e044424ce30325283c0cc4670755bbaec7681`; direct module Origin and h1 checks match.
Its focused boot/race and real browser/storage evidence is retained under
`/data/evidence/blink-kernel/2026-12-02/post-quantum/`. Read-only native peer
handshakes establish that Google accepts hybrid ML-KEM while GitHub currently
rejects all three required groups. Downstream rollout remains blocked by that
compatibility gap, Google's RSA identity signatures and hosted certificate
migration. No production account operation, hosted TLS change or CNSA
certification is claimed.
