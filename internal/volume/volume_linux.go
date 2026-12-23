package volume

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

type mountInfo struct {
	device, root, mount, fsType, source string
}

var networkFS = []string{"nfs", "nfs4", "cifs", "smb3", "smbfs", "9p", "afs", "ceph", "fuse.sshfs", "fuse.rclone", "fuse.davfs", "davfs"}

func decodeEscapes(s string, hex bool) string {
	var decoded strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) {
			digits, base := s[i+1:i+4], 8
			if hex {
				digits, base = s[i+2:i+4], 16
			}
			if !hex || s[i+1] == 'x' {
				if n, err := strconv.ParseUint(digits, base, 8); err == nil {
					decoded.WriteByte(byte(n))
					i += 3
					continue
				}
			}
		}
		decoded.WriteByte(s[i])
	}
	return decoded.String()
}

func parseMountInfo(r io.Reader) ([]mountInfo, error) {
	var mounts []mountInfo
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 4096), 1024*1024)
	for scanner.Scan() {
		fields := strings.Split(scanner.Text(), " ")
		if len(fields) < 10 {
			return nil, fmt.Errorf("invalid mountinfo: %q", scanner.Text())
		}
		separator := slices.Index(fields[6:], "-")
		if separator < 0 || len(fields) < separator+10 {
			return nil, fmt.Errorf("invalid mountinfo separator: %q", scanner.Text())
		}
		separator += 6
		mounts = append(mounts, mountInfo{
			device: fields[2],
			root:   decodeEscapes(fields[3], false),
			mount:  decodeEscapes(fields[4], false),
			fsType: fields[separator+1],
			source: decodeEscapes(fields[separator+2], false),
		})
	}
	return mounts, scanner.Err()
}

func readMounts() ([]mountInfo, error) {
	f, err := os.Open("/proc/self/mountinfo")
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return parseMountInfo(f)
}

func mountForPath(mounts []mountInfo, path string) (mountInfo, error) {
	var best mountInfo
	for _, m := range mounts {
		if (path == m.mount || strings.HasPrefix(path, strings.TrimRight(m.mount, "/")+"/")) && len(m.mount) >= len(best.mount) {
			best = m
		}
	}
	if best.mount == "" {
		return best, ErrNotFound
	}
	return best, nil
}

func Of(path string) (Volume, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return Volume{}, err
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return Volume{}, err
	}
	mounts, err := readMounts()
	if err != nil {
		return Volume{}, err
	}
	m, err := mountForPath(mounts, path)
	if err != nil {
		return Volume{}, err
	}
	v := describe(m)
	v.Total, v.Free = mountSizes(path)
	return v, nil
}

func storageMounts(mounts []mountInfo) []mountInfo {
	visible := make(map[string]int)
	for i, m := range mounts {
		visible[m.mount] = i
	}
	type key struct{ device, root string }
	indices := make(map[key]int)
	var found []mountInfo
	for i, m := range mounts {
		if visible[m.mount] != i || strings.HasPrefix(m.mount, "/boot") || slices.Contains([]string{"squashfs", "overlay", "tmpfs", "devtmpfs", "proc", "sysfs", "devpts", "cgroup", "cgroup2", "ramfs", "rootfs", "securityfs", "debugfs", "tracefs", "configfs", "pstore", "autofs", "mqueue", "hugetlbfs", "fusectl", "nsfs"}, m.fsType) {
			continue
		}
		if !strings.HasPrefix(m.source, "/dev/") && m.fsType != "zfs" && !slices.Contains(networkFS, m.fsType) {
			continue
		}
		k := key{m.device, m.root}
		if previous, ok := indices[k]; ok {
			if len(m.mount) < len(found[previous].mount) {
				found[previous] = m
			}
			continue
		}
		indices[k] = len(found)
		found = append(found, m)
	}
	return found
}

func List() ([]Volume, error) {
	mounts, err := readMounts()
	if err != nil {
		return nil, err
	}
	found := storageMounts(mounts)
	vols := make([]Volume, len(found))
	var wg sync.WaitGroup
	for i, m := range found {
		wg.Go(func() {
			v := describe(m)
			// A stalled filesystem can keep statfs blocked after the deadline.
			type sizes struct{ total, free uint64 }
			result := make(chan sizes, 1)
			go func() {
				total, free := mountSizes(m.mount)
				result <- sizes{total, free}
			}()
			select {
			case s := <-result:
				v.Total, v.Free = s.total, s.free
			case <-time.After(2 * time.Second):
			}
			vols[i] = v
		})
	}
	wg.Wait()
	return vols, nil
}

func mountSizes(path string) (uint64, uint64) {
	var st unix.Statfs_t
	if unix.Statfs(path, &st) != nil {
		return 0, 0
	}
	return st.Blocks * uint64(st.Bsize), st.Bavail * uint64(st.Bsize)
}

func diskLink(dir, device string) string {
	target, err := filepath.EvalSymlinks(device)
	if err != nil {
		return ""
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, entry := range entries {
		if resolved, err := filepath.EvalSymlinks(filepath.Join(dir, entry.Name())); err == nil && resolved == target {
			return entry.Name()
		}
	}
	return ""
}

func describe(m mountInfo) Volume {
	v := Volume{
		Name: filepath.Base(m.mount), Mount: m.mount, Device: m.source,
		FSType: m.fsType, Network: slices.Contains(networkFS, m.fsType), System: m.mount == "/",
		Partial: m.root != "/" && !slices.Contains(networkFS, m.fsType),
	}
	if v.Network || !strings.HasPrefix(m.source, "/dev/") {
		return v
	}
	v.ID = diskLink("/dev/disk/by-uuid", m.source)
	if label := diskLink("/dev/disk/by-label", m.source); label != "" {
		v.Name = decodeEscapes(label, true)
	}
	v.Disks, v.SolidState, v.Internal = resolveDisks("/sys", m)
	return v
}

func resolveDisks(sysRoot string, m mountInfo) ([]string, bool, bool) {
	block := filepath.Join(sysRoot, "dev/block", m.device)
	if strings.HasPrefix(m.device, "0:") {
		if !strings.HasPrefix(m.source, "/dev/") {
			return nil, false, false
		}
		source := m.source
		if resolved, err := filepath.EvalSymlinks(source); err == nil {
			source = resolved
		}
		if filepath.Dir(source) != "/dev" {
			return nil, false, false
		}
		block = filepath.Join(sysRoot, "class/block", filepath.Base(source))
	}
	blocks := []string{block}
	if m.fsType == "btrfs" {
		var ok bool
		blocks, ok = btrfsBlocks(sysRoot, block)
		if !ok {
			return nil, false, false
		}
	}
	var disks []string
	for _, block := range blocks {
		resolved, ok := physicalDisks(block, make(map[string]bool))
		if !ok {
			return nil, false, false
		}
		disks = append(disks, resolved...)
	}
	if len(disks) == 0 {
		return nil, false, false
	}
	names := make([]string, 0, len(disks))
	solid, internal := true, true
	for _, disk := range disks {
		names = append(names, filepath.Base(disk))
		solid = solid && readValue(filepath.Join(disk, "queue/rotational")) == "0"
		internal = internal && readValue(filepath.Join(disk, "removable")) == "0" && !strings.Contains(disk, "/usb")
	}
	slices.Sort(names)
	names = slices.Compact(names)
	return names, solid, internal
}

func btrfsBlocks(sysRoot, block string) ([]string, bool) {
	source, err := filepath.EvalSymlinks(block)
	if err != nil {
		return nil, false
	}
	root := filepath.Join(sysRoot, "fs/btrfs")
	filesystems, err := os.ReadDir(root)
	if os.IsNotExist(err) {
		return []string{block}, true
	}
	if err != nil {
		return nil, false
	}
	for _, fs := range filesystems {
		dir := filepath.Join(root, fs.Name())
		devices, err := os.ReadDir(filepath.Join(dir, "devices"))
		if err != nil {
			continue
		}
		var blocks []string
		matches := false
		for _, device := range devices {
			path := filepath.Join(dir, "devices", device.Name())
			resolved, err := filepath.EvalSymlinks(path)
			if err == nil && resolved == source {
				matches = true
			}
			blocks = append(blocks, path)
		}
		if matches {
			// A degraded filesystem can have missing devices absent from devices/.
			if info, err := os.ReadDir(filepath.Join(dir, "devinfo")); err == nil {
				if len(info) != len(blocks) {
					return nil, false
				}
			} else if !os.IsNotExist(err) {
				return nil, false
			}
			return blocks, true
		}
	}
	return nil, false
}

func readValue(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func physicalDisks(block string, visiting map[string]bool) ([]string, bool) {
	block, err := filepath.EvalSymlinks(block)
	if err != nil || visiting[block] {
		return nil, false
	}
	visiting[block] = true
	defer delete(visiting, block)
	name := filepath.Base(block)
	if strings.HasPrefix(name, "loop") {
		return nil, false
	}
	if _, err := os.Stat(filepath.Join(block, "partition")); err == nil {
		return physicalDisks(filepath.Dir(block), visiting)
	} else if !os.IsNotExist(err) {
		return nil, false
	}
	slaves, err := os.ReadDir(filepath.Join(block, "slaves"))
	if err != nil && !os.IsNotExist(err) {
		return nil, false
	}
	if len(slaves) > 0 {
		var disks []string
		for _, slave := range slaves {
			resolved, ok := physicalDisks(filepath.Join(block, "slaves", slave.Name()), visiting)
			if !ok {
				return nil, false
			}
			disks = append(disks, resolved...)
		}
		return disks, true
	}
	if strings.Contains(block, "/virtual/") || strings.HasPrefix(name, "dm-") || strings.HasPrefix(name, "md") {
		return nil, false
	}
	if _, err := os.Stat(filepath.Join(block, "queue/rotational")); err != nil {
		return nil, false
	}
	return []string{block}, true
}
