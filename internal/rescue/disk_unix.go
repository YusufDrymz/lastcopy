//go:build unix

package rescue

import (
	"errors"
	"os"
	"syscall"
)

// Network shares often refuse to sync a directory, which is not a failed copy.
func syncDir(d *os.File) error {
	if err := d.Sync(); err != nil && !errors.Is(err, syscall.EINVAL) && !errors.Is(err, syscall.ENOTSUP) {
		return err
	}
	return nil
}

func deviceOf(root *os.Root, name string) (uint64, error) {
	info, err := root.Stat(name)
	if err != nil {
		return 0, err
	}
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return uint64(st.Dev), nil
	}
	return 0, nil
}
