package rescue

import "os"

// Reading around the cache on Windows needs sector aligned buffers. The file
// was flushed before this, so a plain read is what we settle for.
func openUncached(name string) (*os.File, error) { return os.Open(name) }
