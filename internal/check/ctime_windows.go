package check

import (
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// changeTime is when anything about the file last changed. FAT has no such
// time and reports zero.
func changeTime(f *os.File) int64 {
	var info struct {
		Created, Accessed, Written, Changed int64
		Attributes                          uint32
		_                                   uint32
	}
	err := windows.GetFileInformationByHandleEx(windows.Handle(f.Fd()), windows.FileBasicInfo,
		(*byte)(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)))
	if err != nil {
		return 0
	}
	return info.Changed
}
