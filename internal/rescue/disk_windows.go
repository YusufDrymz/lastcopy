package rescue

import "os"

// Reading around the cache on Windows needs sector aligned buffers. The file
// was flushed before this, so a plain read is what we settle for.
func bypassCache(*os.File) {}

func syncDir(*os.File) error { return nil }

// A Root refuses to pass through mount points on Windows.
func deviceOf(root *os.Root, name string) (uint64, error) {
	_, err := root.Stat(name)
	return 0, err
}
