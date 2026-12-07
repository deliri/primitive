// Package process runs one typed command over Go's os/exec primitive.
//
// Input and output remain caller-owned streams. Process forwards bytes without
// retaining whole output. OutputPolicy explicitly chooses uncapped streaming or
// a caller-declared bound applied independently to stdout and stderr. Process
// reports exact byte counts and the direct child's exit and resource observations.
//
// Process does not interpret a shell language, construct pipelines, schedule
// work, or retain a process registry. It does own the isolation and signal a
// caller declares in Request.Containment: on POSIX hosts a child may lead its
// own process group so a cancellation addresses the whole tree (Windows has
// no group signal and refuses that request rather than delivering it to one
// process), and the cancel signal is a closed choice. A fully zero
// Containment names the documented direct-kill default. Begin hands back a running
// Execution a supervisor holds to signal, terminate, or interrogate the child
// while the reaping wait is in flight; Alive answers whether one identity
// still names a process; Sweep hard-stops every survivor in a group-contained
// tree, before or after the leader is reaped, treating a group already gone
// as success. Registry and force-drain policy above one child stay with the
// caller.
//
// ObserveGroupLiveness performs an observation-only kernel probe for a recorded
// group identity. ObserveGroupUsage streams native POSIX RSS and cumulative
// CPU time rows in fixed space and reports their sums, including zero when the
// group is absent; ObserveGroupMemory reports only the RSS sum.
// Neither observation authorizes signaling. OwnGroup acquires a sealed handle
// only when this process itself leads the native group; its Kill operation
// stops that same group and cannot be reconstructed from a recorded identity.
//
// Ambient process arguments and standard streams remain process facts.
// Executable path, working directory, and environment are host observations
// supplied by hostfacts and admitted into this package's typed request values.
// WriteServiceDocument encodes caller-owned argv/environment into a native
// launchd or systemd user-service document. It does not install the service or
// choose its paths, restart agreement or privileges. QuotePOSIXArgument owns
// the single-word POSIX projection required by OpenSSH's remote command field.
//
// Ambient termination policy belongs to the caller at its process boundary.
// ExitCurrent executes immediate termination through Go; product libraries
// return typed failures and do not choose to terminate their host process.
// ReplaceCurrent hands the calling process to another command image on Unix
// hosts: the command keeps the caller's identity, terminal and streams, so no
// relay stands between it and its parent. Hosts without image replacement
// refuse the request instead of starting a child under the caller's name.
// DiscardDeviceArgument exposes the platform null device as a validated argv
// value for compiler and linker outputs that are intentionally not retained.
//
// Two boundaries belong to the caller and are not defects in this package.
//
// Request.WaitDelay follows os/exec: zero drains owned pipes until EOF; a
// nonzero value bounds them after cancellation or child exit. When a child
// exits while a descendant still holds an inherited output descriptor, Wait
// closes the parent pipes after the delay and Run returns a FailureKindWait
// Failure whose cause preserves the native exec.ErrWaitDelay. When a
// caller-supplied Reader or Writer blocks indefinitely instead, closing those
// pipes cannot unblock it; Process kills and reaps the direct child, and
// releasing a caller-owned stream implementation stays with the caller.
//
// A child that completes before an observed cancellation is a successful
// observation. Cancellation is reported only when this package's kill actually
// signaled the direct child, and that report preserves both the context cause
// and the native wait error.
package process
