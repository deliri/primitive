//go:build !unix

package process

import (
	"errors"

	"github.com/deliri/primitive/v2026/core"
)

// Only Unix replaces a process image in place. Starting a child here instead
// would hand the caller a different process under the same name.
func replaceCurrent(core.AbsolutePath, []string, []string) error {
	return errors.Join(core.ErrProcessUnsupported, errors.New("host has no process image replacement"))
}
