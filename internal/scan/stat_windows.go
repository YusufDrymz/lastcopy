package scan

import (
	"io/fs"
	"syscall"
)

const (
	attrOffline            = 0x1000
	attrRecallOnOpen       = 0x40000
	attrRecallOnDataAccess = 0x400000
)

// Volumes mounted into a folder show up as reparse points on Windows, which
// the walker already refuses to enter, so there is no device to compare.
func device(fs.FileInfo) uint64 { return 0 }

// onlineOnly reports OneDrive style placeholders whose content is in the cloud.
func onlineOnly(info fs.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return ok && st.FileAttributes&(attrOffline|attrRecallOnOpen|attrRecallOnDataAccess) != 0
}

func resourceFork(string) int64 { return 0 }
