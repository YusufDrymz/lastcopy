package rescue

import (
	"os"

	"golang.org/x/sys/unix"
)

// openUncached makes the read come from the device, not from memory that still
// holds what was just written.
func openUncached(name string) (*os.File, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	// Best effort: network file systems may not support it.
	_, _ = unix.FcntlInt(f.Fd(), unix.F_NOCACHE, 1)
	return f, nil
}
