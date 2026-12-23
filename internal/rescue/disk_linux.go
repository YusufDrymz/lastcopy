package rescue

import (
	"os"

	"golang.org/x/sys/unix"
)

// bypassCache drops the pages that were just written, so reads come from the
// device. Not every file system honours it.
func bypassCache(f *os.File) {
	_ = unix.Fadvise(int(f.Fd()), 0, 0, unix.FADV_DONTNEED)
}
