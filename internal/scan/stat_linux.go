package scan

import (
	"io/fs"
	"syscall"
)

func device(info fs.FileInfo) uint64 {
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return uint64(st.Dev)
	}
	return 0
}

func onlineOnly(fs.FileInfo) bool { return false }

func resourceFork(string) int64 { return 0 }
