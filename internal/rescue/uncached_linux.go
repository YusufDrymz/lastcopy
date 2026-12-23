package rescue

import (
	"os"

	"golang.org/x/sys/unix"
)

// openUncached drops the written pages first, so the read comes from the
// device. Best effort: not every file system honours it.
func openUncached(name string) (*os.File, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	_ = unix.Fadvise(int(f.Fd()), 0, 0, unix.FADV_DONTNEED)
	return f, nil
}
