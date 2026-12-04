# Primitive v2026.1.538

Native Go transcript framing uses a fixed 32 KiB window. Large records
without native syntax bypass unnecessary rune and regular expression scans
after the reader has verified the record extent. The typed observations,
marker grammar, source limits and native read refusals remain intact.

Focused race checks covered native transcript, fuzz metrics, failure signals
and input coordinates. A Witness prototype using these scans completed its
large-record corpus and ran mutations within three seconds on Mac and Furnace.
