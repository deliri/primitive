# Primitive v2026.2.1

`shutdown.Controller.Close` no longer discards a signal the process had
already caught.

Go either delivers a caught signal to the subscribed channel or leaves it to
the default action. Close used to end the observer and cancel the context
with `context.Canceled` while such a signal could still be waiting on the
channel. The process had taken the signal, nothing acted on it, and a caller
that then replaced its process image with `process.ReplaceCurrent` handed
over without it. With real signals the released code lost the signal within
a few attempts when Close followed the signal closely.

Close now stops the observer, which ends the subscription and then admits a
first supported signal that is already on the channel. The context cause
after Close is an authentic `SignalCause` when a signal arrived while the
Controller observed, and `context.Canceled` otherwise. A closed observer
publishes no escalation.

Callers already had to handle both causes, because the observer could win
the same race. No signature, type or error changed.
