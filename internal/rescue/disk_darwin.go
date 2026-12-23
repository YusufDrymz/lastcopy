package rescue

import (
	"os"

	"golang.org/x/sys/unix"
)

// bypassCache makes reads come from the device, not from memory that still
// holds what was just written. Network file systems may ignore it.
func bypassCache(f *os.File) {
	_, _ = unix.FcntlInt(f.Fd(), unix.F_NOCACHE, 1)
}
