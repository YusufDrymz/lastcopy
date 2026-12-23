package volume

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"golang.org/x/sys/unix"
)

var networkFS = []string{"smbfs", "nfs", "afpfs", "webdav", "ftp"}

// List returns the mounted volumes a person would recognise in Finder.
func List() ([]Volume, error) {
	n, err := unix.Getfsstat(nil, unix.MNT_NOWAIT)
	if err != nil {
		return nil, fmt.Errorf("getfsstat: %w", err)
	}
	stats := make([]unix.Statfs_t, n)
	if n, err = unix.Getfsstat(stats, unix.MNT_NOWAIT); err != nil {
		return nil, fmt.Errorf("getfsstat: %w", err)
	}

	var found []unix.Statfs_t
	for _, st := range stats[:n] {
		if st.Flags&unix.MNT_DONTBROWSE != 0 {
			continue
		}
		found = append(found, st)
	}

	vols := make([]Volume, len(found))
	var wg sync.WaitGroup
	for i, st := range found {
		wg.Go(func() { vols[i] = describe(st) })
	}
	wg.Wait()
	return vols, nil
}

// Of returns the volume that holds path.
func Of(path string) (Volume, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		return Volume{}, fmt.Errorf("statfs %s: %w", path, err)
	}
	return describe(st), nil
}

func describe(st unix.Statfs_t) Volume {
	v := Volume{
		Mount:  unix.ByteSliceToString(st.Mntonname[:]),
		Device: unix.ByteSliceToString(st.Mntfromname[:]),
		FSType: unix.ByteSliceToString(st.Fstypename[:]),
		Total:  st.Blocks * uint64(st.Bsize),
		Free:   st.Bavail * uint64(st.Bsize),
	}
	v.Name = filepath.Base(v.Mount)
	// The sealed system volume and its Data twin are one disk to the user.
	v.System = v.Mount == "/" || strings.HasPrefix(v.Mount, "/System/Volumes/")
	if slices.Contains(networkFS, v.FSType) {
		v.Network = true
		return v
	}
	if info, err := diskInfo(v.Device); err == nil {
		info.apply(&v)
	}
	return v
}

type diskutilInfo struct {
	VolumeUUID         string
	VolumeName         string
	ParentWholeDisk    string
	SolidState         bool
	Internal           bool
	VirtualOrPhysical  string
	BusProtocol        string
	APFSPhysicalStores []struct{ APFSPhysicalStore string }
}

func diskInfo(device string) (diskutilInfo, error) {
	var info diskutilInfo
	if !strings.HasPrefix(device, "/dev/") {
		return info, ErrNotFound
	}
	plist, err := exec.Command("/usr/sbin/diskutil", "info", "-plist", device).Output()
	if err != nil {
		return info, fmt.Errorf("diskutil info %s: %w", device, err)
	}
	return parseDiskInfo(plist)
}

func parseDiskInfo(plist []byte) (diskutilInfo, error) {
	var info diskutilInfo
	cmd := exec.Command("/usr/bin/plutil", "-convert", "json", "-o", "-", "-")
	cmd.Stdin = bytes.NewReader(plist)
	out, err := cmd.Output()
	if err != nil {
		return info, fmt.Errorf("plutil: %w", err)
	}
	if err := json.Unmarshal(out, &info); err != nil {
		return info, fmt.Errorf("diskutil output: %w", err)
	}
	return info, nil
}

var slice = regexp.MustCompile(`^(disk\d+)(s\d+)*$`)

func (d diskutilInfo) apply(v *Volume) {
	v.ID = d.VolumeUUID
	if d.VolumeName != "" {
		v.Name = d.VolumeName
	}
	v.SolidState = d.SolidState
	v.Internal = d.Internal

	// A mounted disk image lives inside a file on some other disk, so its own
	// device number says nothing about where the data really is.
	if d.VirtualOrPhysical == "Virtual" || d.BusProtocol == "Disk Image" {
		return
	}
	for _, s := range d.APFSPhysicalStores {
		if m := slice.FindStringSubmatch(s.APFSPhysicalStore); m != nil {
			v.Disks = append(v.Disks, m[1])
		}
	}
	if len(v.Disks) == 0 && d.ParentWholeDisk != "" {
		v.Disks = []string{d.ParentWholeDisk}
	}
}
