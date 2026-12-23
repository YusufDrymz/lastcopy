package scan

import (
	"encoding/binary"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	Trash      = "Trash"
	RecycleBin = "Recycle Bin"
)

// Folders the OS keeps at the top of a volume. Only skipped there: the same
// name deeper down is a copy somebody made.
var rootDirs = map[string]string{
	".spotlight-v100":           "Spotlight index",
	".fseventsd":                "macOS event log",
	".temporaryitems":           "macOS temporary items",
	".documentrevisions-v100":   "macOS document versions",
	".trashes":                  Trash,
	"$recycle.bin":              RecycleBin,
	"system volume information": "System Volume Information",
}

func (w *walker) ignored(e fs.DirEntry, rel string) string {
	name := strings.ToLower(e.Name())
	if !e.IsDir() {
		switch name {
		case ".ds_store", "thumbs.db", "desktop.ini":
			return e.Name()
		}
		return ""
	}
	if w.opts.Volume && !strings.Contains(rel, "/") {
		if rule := rootDirs[name]; rule != "" {
			return rule
		}
	}
	if w.opts.SkipTrash && isTrash(name, strings.ToLower(rel)) {
		return Trash
	}
	return ""
}

func isTrash(name, rel string) bool {
	switch name {
	case ".trash", ".trashes", "$recycle.bin":
		return true
	}
	return strings.HasPrefix(name, ".trash-") || strings.HasSuffix("/"+rel, "/.local/share/trash")
}

// ignore counts what a rule hid. For the trash that is the number of files, so
// an empty one does not worry anybody.
func (w *walker) ignore(rule, path string) {
	if rule != Trash && rule != RecycleBin {
		w.res.Ignored[rule]++
		return
	}
	filepath.WalkDir(path, func(p string, e fs.DirEntry, err error) error {
		if w.ctx.Err() != nil {
			return w.ctx.Err()
		}
		if e != nil && e.Type().IsRegular() && w.ignored(e, "deep/down") == "" {
			w.res.Ignored[rule]++
		}
		return nil
	})
}

// blankFork is the size of the "intentionally left blank" resource fork that
// macOS puts into every companion file.
const blankFork = 286

// companion looks at the "._name" files macOS writes next to "name" on FAT and
// exFAT drives. It reports whether path is one that can be skipped, and
// whether it carries a real resource fork.
func companion(path, name string, size int64) (skip, fork bool) {
	owner, ok := strings.CutPrefix(name, "._")
	if !ok || owner == "" {
		return false, false
	}
	n, ok := doubleFork(path, size)
	if !ok {
		return false, false
	}
	fork = n > blankFork
	info, err := os.Lstat(filepath.Join(filepath.Dir(path), owner))
	if err != nil {
		// Nothing left to accompany, so this may be all there is.
		return false, fork
	}
	// Classic Mac files can keep everything in the fork and look empty.
	return !fork || info.IsDir() || info.Size() > 0, fork
}

// doubleFork returns the length of the resource fork inside an AppleDouble
// file: a magic number, 20 bytes of filler, a count, and that many entries of
// ID, offset and length.
func doubleFork(path string, size int64) (int64, bool) {
	if size < 26 {
		return 0, false
	}
	f, err := os.Open(path)
	if err != nil {
		return 0, false
	}
	defer f.Close()
	header := make([]byte, 26+16*12)
	n, err := io.ReadFull(f, header)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return 0, false
	}
	header = header[:n]
	if n < 26 || binary.BigEndian.Uint32(header) != 0x00051607 {
		return 0, false
	}
	count := int(binary.BigEndian.Uint16(header[24:]))
	const resourceFork = 2
	for e := header[26:]; count > 0 && len(e) >= 12; count, e = count-1, e[12:] {
		if binary.BigEndian.Uint32(e) == resourceFork {
			return int64(binary.BigEndian.Uint32(e[8:])), true
		}
	}
	return 0, true
}
