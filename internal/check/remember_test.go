package check

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRememberedDriveCanVouchButNotAlone(t *testing.T) {
	w := newWorld(t)
	old, blue := w.drive("Old", "disk4"), w.drive("Blue", "disk5")
	w.write(old, "a.bin", random(1, big))
	w.write(old, "b.txt", []byte("b"))
	w.write(blue, "backup/a.bin", random(1, big))
	w.write(blue, "backup/b.txt", []byte("b"))
	id := w.remember(blue)

	res := w.run(Request{Source: old, Drives: []int64{id}})
	require.Equal(t, Likely, res.Verdict)
	require.Equal(t, OfflineCopy, statusOf(t, res, "a.bin"))
	require.Equal(t, "backup/a.bin", fileOf(t, res, "a.bin").Copy.Path)
	require.Equal(t, "offline", res.Reasons[0].Code)
	require.Equal(t, []string{"Blue"}, res.Reasons[0].Names)

	// A copy that can be read right now wins over a remembered one.
	res = w.run(Request{Source: old, Places: []string{blue}, Drives: []int64{id}})
	require.Equal(t, Safe, res.Verdict)
}

func TestDriveCannotVouchForItself(t *testing.T) {
	w := newWorld(t)
	old, mac := w.drive("Old", "disk4"), w.drive("Mac", "disk0")
	w.write(old, "a.txt", []byte("only copy in the world"))
	w.write(mac, "x", []byte("x"))
	id := w.remember(old)

	res := w.run(Request{Source: old, Places: []string{mac}, Drives: []int64{id}})
	require.Equal(t, NotSafe, res.Verdict)
	require.Equal(t, SameDrive, res.Rejected[0].Reason)
}

// Without a volume ID the only clue is that the file lists look alike.
func TestDriveWithoutIDCannotVouchForItself(t *testing.T) {
	w := newWorld(t)
	old, mac := w.drive("Old", ""), w.drive("Mac", "disk0")
	w.volume("Old").ID = ""
	for _, name := range []string{"a", "b", "c"} {
		w.write(old, name+".txt", []byte("only copy of "+name))
	}
	w.write(mac, "x", []byte("x"))
	id := w.remember(old)
	w.write(old, "added-later.txt", []byte("new"))

	res := w.run(Request{Source: old, Places: []string{mac}, Drives: []int64{id}})
	require.Equal(t, NotSafe, res.Verdict)
	require.Equal(t, SameDrive, res.Rejected[0].Reason)
	require.Equal(t, 4, res.Counts[OnlyHere].Files)

	_, err := w.engine.Run(context.Background(), Request{Source: old, Drives: []int64{id}}, &Progress{})
	require.ErrorIs(t, err, ErrNoPlaces)
}

func TestRememberedPartitionOfTheSameDisk(t *testing.T) {
	w := newWorld(t)
	old, twin := w.drive("Old", "disk4"), w.drive("Twin", "disk4")
	w.write(old, "a.txt", []byte("a"))
	w.write(twin, "a.txt", []byte("a"))
	id := w.remember(twin)

	_, _, rejected, err := w.engine.Preview(context.Background(), Request{Source: old, Drives: []int64{id}})
	require.NoError(t, err)
	require.Len(t, rejected, 1)
	require.Equal(t, OnSameDisk, rejected[0].Reason)
}
