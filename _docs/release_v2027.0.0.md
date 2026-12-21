# Primitive v2027.0.0

Security and performance release. Applications set policy; Primitive executes it.

## Upgrade

1. Change the import path from `github.com/deliri/primitive/v2026` to
   `github.com/deliri/primitive/v2027`.
2. Bind a body maximum once at each HTTP ingress, before the receive:

   ```go
   call, err := call.WithBodyMaximum(maximum)
   ```

   Every JSON receive, `ReceiveBounded`, the socket JSON
   receives, `controlwire`, and the Stripe, Twilio, Loops and PayPal webhook
   receives refuse a call that has none. `ReceiveStream` accepts one and does
   not require it. A declared length above the maximum is refused before any
   read; a longer body fails with `core.ErrExchangeBodyLimit`. Applications can
   delete their own body-limiting readers.
3. Rename the path in code generators, templates and build scripts too. Linker
   `-X` flags must use the `release.EmbeddedBuild*LinkSymbol` constants; Go
   ignores an old path silently.

The control-plane wire path stays `/v2026/control/`. It is a deployed address,
not the module version.

## Security

- Whole-value and webhook receives had no limit an application could set.
- A refused response body was read to its end. A 1 GiB body took 1.93 s. It is
  now closed unread and Go's transport owns its own bounded drain.
- A forged Twilio form was sorted at quadratic cost before its signature
  failed. 1 MiB took 6.69 s. Forms are now parsed once in memory.
- A forged Twilio JSON delivery was written to disk before its URL signature
  was checked. The signature is now checked before any body byte is read.
- Overlapping character-map segments made an 84-byte WOFF2 font take 2.15 s.
  They are now refused.
- `runtime.Goexit` in a background callback ended that worker for good and its
  completion never arrived. The worker is replaced and the completion reports
  `core.ErrBackgroundStopped`.
- A second source acquisition removed the first one's verified checkout. An
  occupied checkout is now refused untouched.
- The post-quantum clients kept idle connections open until the peer closed
  them. They now close after 90 s, Go's own default.

## Performance

Apple M1 Max, v2026.2.14 against this release:

- Twilio form with 24 fields: 13.9 ms to 0.019 ms, 1,342 to 177 allocations.
- Source checkout of 32 small files: 790 ms to 19 ms. The tree is confirmed
  durable once instead of once for each file.
- Whole-body read of 2 KiB with no declared length: 3.7 µs to 1.1 µs and
  34 KiB to 6 KiB. A 40 KiB body with no declared length is 9% slower.

Binding a body maximum adds about 0.4 µs and two allocations to a JSON receive.
A Twilio form is now held in memory up to the bound maximum instead of being
spooled to disk.

## Removed

Six Core constants used only by the old Twilio form parser:
`TwilioWebhookFieldSeparator`, `TwilioWebhookValueSeparator`,
`TwilioWebhookEscape`, `TwilioWebhookSpaceEncoding`, `TwilioWebhookSpace` and
`TwilioWebhookInvalidFieldSeparator`.
