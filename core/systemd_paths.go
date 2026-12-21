package core

// Systemd path-property arguments identify the native transient-unit wire
// vocabulary. Runner Control compiles the caller's typed path capabilities.
const (
	SystemdReadOnlyPathsArgument     = "--property=ReadOnlyPaths="
	SystemdReadWritePathsArgument    = "--property=ReadWritePaths="
	SystemdInaccessiblePathsArgument = "--property=InaccessiblePaths="
)

// SystemdLiteralCommandArgument keeps systemd-run from expanding $VARIABLE and
// ${VARIABLE} in the command it starts, so a child receives the exact argument
// list its caller typed. systemd 254 introduced it; older versions refuse it.
const SystemdLiteralCommandArgument = "--expand-environment=no"
