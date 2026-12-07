//go:build unix

package process

import (
	"syscall"

	"github.com/deliri/primitive/v2026/core"
)

// replaceCurrent returns only when the kernel refused the new image.
func replaceCurrent(command core.AbsolutePath, image, environment []string) error {
	// #nosec G204 -- validated typed argv is this package's sole execution boundary.
	return newFailure(FailureKindStart, command, syscall.Exec(command.String(), image, environment))
}
