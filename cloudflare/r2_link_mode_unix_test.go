//go:build unix

package cloudflare

import (
	"errors"

	"golang.org/x/sys/unix"
)

// privateLinkMode makes the link itself private. A platform whose links carry
// no mode of their own has nothing to change.
func privateLinkMode(path string) error {
	err := unix.Fchmodat(unix.AT_FDCWD, path, 0o600, unix.AT_SYMLINK_NOFOLLOW)
	if errors.Is(err, unix.EOPNOTSUPP) || errors.Is(err, unix.ENOTSUP) {
		return nil
	}
	return err
}
