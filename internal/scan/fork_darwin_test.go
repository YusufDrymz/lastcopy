package scan

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

func TestOldMacFileWithEverythingInItsResourceFork(t *testing.T) {
	root := t.TempDir()
	write(t, root, "font", "")
	write(t, root, "picture", "data")
	for _, name := range []string{"/font", "/picture"} {
		if err := unix.Setxattr(root+name, "com.apple.ResourceFork", []byte("the actual glyphs"), 0); err != nil {
			t.Skip("no extended attributes here:", err)
		}
	}
	res, err := Walk(context.Background(), root, Options{})
	require.NoError(t, err)
	require.Equal(t, []string{"picture"}, rels(res))
	require.Equal(t, 1, res.Forks)
	require.Len(t, res.Issues, 1)
	require.Equal(t, OldMacFile, res.Issues[0].Reason)
}
