package volume

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseMountInfo(t *testing.T) {
	input := `21 1 8:1 / / rw shared:1 - ext4 /dev/sda1 rw
22 21 8:2 /some\040root /mnt/My\040Disk rw master:1 propagate_from:2 - ext4 /dev/disk\134name rw
23 21 0:42 / /mnt/nas rw - nfs4 nas:/export rw
24 21 8:3 / /mnt/My\040Disk rw - xfs /dev/sdb1 rw
`
	mounts, err := parseMountInfo(strings.NewReader(input))
	require.NoError(t, err)
	require.Equal(t, []mountInfo{
		{"8:1", "/", "/", "ext4", "/dev/sda1"},
		{"8:2", "/some root", "/mnt/My Disk", "ext4", `/dev/disk\name`},
		{"0:42", "/", "/mnt/nas", "nfs4", "nas:/export"},
		{"8:3", "/", "/mnt/My Disk", "xfs", "/dev/sdb1"},
	}, mounts)
	for path, want := range map[string]string{
		"/mnt/My Disk/file": "/dev/sdb1",
		"/mnt/My Disk":      "/dev/sdb1",
		"/mnt/My Diskette":  "/dev/sda1",
		"/mnt/nas/a":        "nas:/export",
	} {
		m, err := mountForPath(mounts, path)
		require.NoError(t, err)
		require.Equal(t, want, m.source)
	}
	_, err = parseMountInfo(strings.NewReader("1 2 3 / / rw x y z q"))
	require.Error(t, err)
	require.Equal(t, "My Disk\\name", decodeEscapes(`My\x20Disk\x5cname`, true))
}

func TestStorageMounts(t *testing.T) {
	mounts := []mountInfo{
		{"8:1", "/", "/long/bind", "ext4", "/dev/sda1"},
		{"8:1", "/", "/", "ext4", "/dev/sda1"},
		{"8:1", "/other", "/other", "ext4", "/dev/sda1"},
		{"8:2", "/", "/boot/efi", "vfat", "/dev/sda2"},
		{"7:0", "/", "/snap/app", "squashfs", "/dev/loop0"},
		{"0:1", "/", "/tmp", "tmpfs", "tmpfs"},
		{"0:2", "/", "/overlay", "overlay", "overlay"},
		{"0:3", "/", "/net", "cifs", "//nas/share"},
		{"0:4", "/", "/pool", "zfs", "pool/data"},
	}
	require.Equal(t, []mountInfo{mounts[1], mounts[2], mounts[7], mounts[8]}, storageMounts(mounts))
}

func TestResolveDisks(t *testing.T) {
	root := t.TempDir()
	write := func(path, value string) {
		t.Helper()
		path = filepath.Join(root, path)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0755))
		require.NoError(t, os.WriteFile(path, []byte(value), 0644))
	}
	link := func(path, target string) {
		t.Helper()
		path = filepath.Join(root, path)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0755))
		require.NoError(t, os.Symlink(filepath.Join(root, target), path))
	}
	const first = "devices/pci/block/sda"
	const second = "devices/pci/usb1/block/sdb"
	const lvm = "devices/virtual/block/dm-0"
	const loop = "devices/virtual/block/loop0"
	write(first+"/queue/rotational", "0\n")
	write(first+"/removable", "0\n")
	write(first+"/sda1/partition", "1\n")
	write(second+"/queue/rotational", "1\n")
	write(second+"/removable", "0\n")
	write(second+"/sdb1/partition", "1\n")
	link("dev/block/8:1", first+"/sda1")
	link("dev/block/8:17", second+"/sdb1")
	link("class/block/sda1", first+"/sda1")
	link(lvm+"/slaves/sda1", first+"/sda1")
	link(lvm+"/slaves/sdb1", second+"/sdb1")
	link("dev/block/253:0", lvm)
	write(loop+"/queue/rotational", "0")
	link("dev/block/7:0", loop)

	for _, tt := range []struct {
		name, device, source string
		disks                []string
		solid, internal      bool
	}{
		{"partition", "8:1", "/dev/sda1", []string{"sda"}, true, true},
		{"USB HDD", "8:17", "/dev/sdb1", []string{"sdb"}, false, false},
		{"LVM", "253:0", "/dev/dm-0", []string{"sda", "sdb"}, false, false},
		{"loop", "7:0", "/dev/loop0", nil, false, false},
		{"btrfs", "0:42", "/dev/sda1", []string{"sda"}, true, true},
		{"unknown", "8:99", "/dev/unknown", nil, false, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := mountInfo{device: tt.device, source: tt.source}
			if tt.name == "btrfs" {
				m.fsType = "btrfs"
			}
			disks, solid, internal := resolveDisks(root, m)
			require.Equal(t, tt.disks, disks)
			require.Equal(t, tt.solid, solid)
			require.Equal(t, tt.internal, internal)
		})
	}
	link("fs/btrfs/uuid/devices/sda1", first+"/sda1")
	link("fs/btrfs/uuid/devices/sdb1", second+"/sdb1")
	disks, solid, internal := resolveDisks(root, mountInfo{device: "0:42", source: "/dev/sda1", fsType: "btrfs"})
	require.Equal(t, []string{"sda", "sdb"}, disks)
	require.False(t, solid)
	require.False(t, internal)

	link(lvm+"/slaves/missing", "missing")
	disks, _, _ = resolveDisks(root, mountInfo{device: "253:0"})
	require.Empty(t, disks)
}
