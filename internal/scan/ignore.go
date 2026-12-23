package scan

import (
	"io"
	"os"
	"strings"
)

// Folders the OS keeps at the top of a volume. Only skipped there: the same
// name deeper down is a copy somebody made.
var rootDirs = map[string]string{
	".spotlight-v100":           "Spotlight index",
	".fseventsd":                "macOS event log",
	".temporaryitems":           "macOS temporary items",
	".documentrevisions-v100":   "macOS document versions",
	".trashes":                  "Trash",
	"$recycle.bin":              "Recycle Bin",
	"system volume information": "System Volume Information",
}

func ignoredName(name string, dir, atRoot bool) string {
	lower := strings.ToLower(name)
	if dir {
		if atRoot {
			return rootDirs[lower]
		}
		return ""
	}
	switch lower {
	case ".ds_store", "thumbs.db", "desktop.ini":
		return name
	}
	return ""
}

// isAppleDouble spots the "._name" companions macOS writes on FAT and exFAT
// drives. The name alone is not enough, so the magic number has to match too.
func isAppleDouble(path, name string, size int64) bool {
	if !strings.HasPrefix(name, "._") || size < 26 {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	var magic [4]byte
	if _, err := io.ReadFull(f, magic[:]); err != nil {
		return false
	}
	return magic == [4]byte{0x00, 0x05, 0x16, 0x07}
}
