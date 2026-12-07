# Primitive v2026.2.0

`process.ReplaceCurrent` hands the calling process to another command image.
The command keeps the caller's process identity, parent, process group,
working directory, standard streams and controlling terminal, so a launcher
no longer stands between the command and its parent as a relay: the parent
observes the command's own exit status or termination signal, and a terminal
delivers signals to the command directly.

`process.ReplaceRequest` carries the command, its typed arguments and an
exact environment. The kernel inherits nothing on the caller's behalf;
`hostfacts.AmbientEnvironment` supplies the ambient environment when the
image should keep it.

A successful replacement never returns and runs no deferred function. An
invalid request returns `ErrProcessContract`; a kernel refusal returns
`ErrProcessStart` with its native cause and leaves the caller running.
Signals the caller catches return to their default action in the new image.

Unix hosts replace the image through `execve`. Hosts with no image
replacement, Windows included, return `ErrProcessUnsupported` rather than
start a child under the caller's name. That refusal is compiled and vetted
for Windows; it was not executed on a Windows host.
