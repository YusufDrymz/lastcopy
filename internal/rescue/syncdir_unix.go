//go:build unix

package rescue

import (
	"errors"
	"os"
	"syscall"
)

// syncDir makes the new name survive a power cut, not just the contents.
func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	// Network shares often refuse to sync a directory.
	if err := d.Sync(); err != nil && !errors.Is(err, syscall.EINVAL) && !errors.Is(err, syscall.ENOTSUP) {
		return err
	}
	return nil
}
