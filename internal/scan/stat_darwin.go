package scan

import (
	"io/fs"
	"syscall"

	"golang.org/x/sys/unix"
)

const sfDataless = 0x40000000

func device(info fs.FileInfo) uint64 {
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return uint64(st.Dev)
	}
	return 0
}

// onlineOnly reports files evicted to iCloud. Reading one would download it,
// and the drive itself does not hold the content.
func onlineOnly(info fs.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && st.Flags&sfDataless != 0
}

func resourceFork(path string) int64 {
	n, err := unix.Lgetxattr(path, "com.apple.ResourceFork", nil)
	if err != nil {
		return 0
	}
	return int64(n)
}
