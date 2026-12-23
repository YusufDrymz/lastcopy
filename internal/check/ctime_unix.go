//go:build unix

package check

import (
	"os"
	"syscall"
)

// changeTime is when anything about the file last changed. Unlike the
// modification time, programs cannot set it.
func changeTime(f *os.File) int64 {
	info, err := f.Stat()
	if err != nil {
		return 0
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0
	}
	at := ctime(st)
	return at.Nano()
}
