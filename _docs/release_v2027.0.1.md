# Primitive v2027.0.1

Security, correctness and performance fixes from a second read of every
production Go file. The import path stays `github.com/deliri/primitive/v2027`.

## Upgrade

- Linux memory caps and subject isolation need systemd 254 or newer. They now
  pass `--expand-environment=no`; before, systemd rewrote `$NAME` inside a
  subject's own arguments.
- `ArtifactManifestEntry` idempotency keys cover the whole entry, so they differ
  from v2027.0.0. Finish or discard uploads in flight before switching.
- Go and Bun profile targets are spelled `./path`.

## Security and correctness

- `attest` refuses small-order trusted keys, which accepted forged signatures.
- `runnercontrol` refuses a run admitted at or after any of its grants expires.
- `timematch` and `cloudflare` refuse `.` and `..` as provider identities.
- `googleidentity` applies the attempt timeout to browser profile reads.
- `process` keeps the memory limit when a plan is written to JSON.
- `github` renews tokens without holding the client lock. One stalled renewal
  used to block `Validate`, `Close` and callers that had already given up.
- `hostfacts` reads `host_processor_info` on macOS. `host_statistics` serves
  cached counters, so about a quarter of 250 ms samples were refused.
- `runnercontrol` stops a subject whose unit is already gone, and accepts
  coverage records for functions with no statements.
- `runworkspace` survives a process that exits while the residue walk reads it.

## Performance

Apple M1 Max, v2027.0.0 against this release:

- `Location.CivilDayBounds` in Toronto: 59.5 µs to 0.30 µs.
- `LocalTimeRequest.ResolveUnique` in Toronto: 56.5 µs to 0.22 µs.
- Git record split: 68.5 µs to 8.7 µs. Repository index check: 74 µs to 12 µs.
- `lineio.ObserveLastRecordRange` over 64 KiB: 37 µs to 23 µs.

Building with `GOEXPERIMENT=simd` on Go 1.27 vectorizes the runner's JSON string
scan: 64 KiB event strings rise from about 185 to 267 MB/s on an AMD EPYC 7282.
Ordinary events are unchanged, and other builds use the scalar scan.

## Checked

Every production Go file was read; test files were not audited. Linux tests ran
for the packages with Linux-specific changes. Windows was vetted, not run. The
module stays on Go 1.27.5: under Go 1.28rc1, `go list -e -export` omits package
errors, so `gotoolchain` cannot analyse a package that fails to compile.
