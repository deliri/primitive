package cloudflare

import _ "embed"

//go:embed durable_wake.mjs
var durableWakeModule string

// DurableWakeGuardHeader carries a positive relative guard duration as exact
// decimal nanoseconds. A guarded reservation requires HTTP 201; ordinary wake
// acknowledgment is HTTP 204. Callers must cover their full writer lifetime.
const DurableWakeGuardHeader = "X-Wake-Guard-Nanoseconds"

// DurableWakeContinuityScope is the Worker variable for one tenant whose
// successful deadline-less drain retains a ten-minute durable successor.
const DurableWakeContinuityScope = "CONTINUITY_SCOPE"

// DurableWakeModule emits a native Cloudflare Worker and SQLite Durable Object.
// The application configures the one HTTPS destination, scope header and secret
// bindings. The executor stores only a scope key, an optional writer guard
// deadline, and Cloudflare's own alarm. The destination owns the work and
// any explicit deadline. One configured scope can retain an idle successor.
func DurableWakeModule() string { return durableWakeModule }
