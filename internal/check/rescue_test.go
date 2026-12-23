package check

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/YusufDrymz/lastcopy/internal/rescue"
)

func TestRescueTurnsNotSafeIntoSafe(t *testing.T) {
	w := newWorld(t)
	old, mac := w.drive("Old: 2009", "disk4"), w.drive("Mac", "disk0")
	w.write(old, "a/only.bin", random(1, big))
	w.write(old, "both.txt", []byte("both"))
	w.write(mac, "both.txt", []byte("both"))
	res := w.run(Request{Source: old, Places: []string{mac}})
	require.Equal(t, NotSafe, res.Verdict)

	var only []int
	for i, f := range res.Files {
		if f.Status == OnlyHere {
			only = append(only, i)
		}
	}
	place, out, err := w.engine.Rescue(context.Background(), res, only, mac, &rescue.Progress{})
	require.NoError(t, err)
	res.ApplyRescue(place, out)
	require.Equal(t, Safe, res.Verdict)
	require.Equal(t, filepath.Join(mac, "Old- 2009 (rescued)", "a", "only.bin"), fileOf(t, res, "a/only.bin").Copy.Path)

	// A fresh check has to agree with the updated result.
	require.Equal(t, Safe, w.run(Request{Source: old, Places: []string{mac}}).Verdict)
}

func TestRescueRefusesTheDiskBeingErased(t *testing.T) {
	w := newWorld(t)
	old, twin, mac := w.drive("Old", "disk4"), w.drive("Twin", "disk4"), w.drive("Mac", "disk0")
	w.write(old, "a/a.txt", []byte("a"))
	w.write(mac, "x", []byte("x"))
	res := w.run(Request{Source: old, Places: []string{mac}})

	for dest, want := range map[string]RejectReason{
		twin: OnSameDisk, filepath.Join(old, "a"): InsideSource, filepath.Join(mac, "missing"): NoAccess,
	} {
		_, _, err := w.engine.Rescue(context.Background(), res, []int{0}, dest, &rescue.Progress{})
		var de *DestinationError
		require.ErrorAs(t, err, &de)
		require.Equal(t, want, de.Rejection.Reason)
	}
}
