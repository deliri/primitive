# Primitive v2026.1.539

`runprotocol.NewGoFuzzMutationStart` observes the native Go fuzz transition
from seed execution to mutation. It works with fragmented writes and retains
a fixed record window. A premature, duplicate or missing transition cannot
provide completion evidence.

Focused native parser tests and three-second semantic fuzz runs passed on macOS
and Linux.
