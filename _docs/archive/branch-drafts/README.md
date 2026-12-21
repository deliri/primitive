# Retired SDK experiments

Captured on 2026-11-03 for the owner's no-lingering-branches requirement. These exact base-to-tip patches preserve unfinished source, not approved production behavior. The manifest binds each former branch, base, tip, byte count and SHA-256. The histories are retained as merge parents so original commits, tests and controls remain inspectable.

- The TAR file is an additional manual matched-stage measurement that was deliberately excluded from publication; the real streaming implementation is already in main.
- HTTP cleanup's branch contains a borrowed-native-client cleanup proposal and earlier forms of fixes already collected on main. Its new cleanup API is not admitted as a new SDK capability by this archive.
- The process memory-exhaustion experiment has unclosed native proof and is not a new authoritative exhaustion signal.
- The Darwin CPU alternative has no completed changed-Darwin test evidence in its handoff. Its new Mach ownership path is not promoted without that proof.
  Landed 2026-12-21 with that proof: `host_statistics` serves cached counters to ordinary processes, so a 250 ms sample was refused in about a quarter of runs on a busy Mac; the landed `host_processor_info` path passed 40 of 40.

Known handoff/proof references are retained in the canonical `agent_coordination.md`, including the Darwin checkpoint at `/private/tmp/primitive-resource-cpu-uncached-proof/PROOF-CHECKPOINT.json` and the manual TAR-stage evidence. No new behavior, native acceptance, version bump, consumer adoption or speed claim follows from this source preservation. These noncompiled references are not a second implementation.

On 2026-11-08, the response-forwarder negative control was retained here before branch retirement. Its two deliberate changes admit a typed-nil writer and traverse a decorator that declined hijacking. Native control `0cdd4699` failed the two intended leaves; proper source `b56303c5` passed139 nodes. Only the noncompiled patch and ancestry are preserved; the proper response forwarding implementation stays unchanged. Originals remain in the existing private receipt store.

On2026-11-08, the two Exchange transport-clone controls were retained before retirement.1bf04962 disables the configured proxy; native fd130f fails with2origin/2proxy calls instead of0/4.7acea46a aliases the source transport/pool; native e89e82 fails at the first identical native connection. Proper85e9 passes145selected nodes/no skips, including separate pool custody and proxy preservation. Neither deliberately wrong implementation is applied to main; exact ancestry and noncompiled patches preserve both counterexamples.
