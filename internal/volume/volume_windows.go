package volume

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var wnetGetConnection = windows.NewLazySystemDLL("mpr.dll").NewProc("WNetGetConnectionW")

func List() ([]Volume, error) {
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return nil, err
	}
	var vols []Volume
	for i := range 26 {
		if mask&(1<<i) == 0 {
			continue
		}
		root := string(rune('A'+i)) + `:\`
		switch windows.GetDriveType(windows.StringToUTF16Ptr(root)) {
		case windows.DRIVE_FIXED, windows.DRIVE_REMOVABLE, windows.DRIVE_REMOTE:
			v, err := describe(root)
			if err == nil {
				vols = append(vols, v)
			}
		}
	}
	return vols, nil
}

func Of(path string) (Volume, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return Volume{}, err
	}
	p, err := windows.UTF16PtrFromString(absolute)
	if err != nil {
		return Volume{}, err
	}
	buf := make([]uint16, 32768)
	if err := windows.GetVolumePathName(p, &buf[0], uint32(len(buf))); err != nil {
		return Volume{}, fmt.Errorf("get volume path %s: %w", path, err)
	}
	return describe(windows.UTF16ToString(buf))
}

func describe(root string) (Volume, error) {
	p, err := windows.UTF16PtrFromString(root)
	if err != nil {
		return Volume{}, err
	}
	drive := windows.GetDriveType(p)
	volumeName := filepath.VolumeName(root)
	if rest, ok := strings.CutPrefix(volumeName, `\\?\UNC\`); ok {
		volumeName = `\\` + rest
	} else if rest, ok := strings.CutPrefix(volumeName, `\\?\`); ok && len(rest) == 2 && rest[1] == ':' {
		volumeName = rest
	}
	v := Volume{
		Mount: root, Device: volumeName, Name: strings.TrimRight(root, `\/`),
		Internal: drive == windows.DRIVE_FIXED,
		Network:  drive == windows.DRIVE_REMOTE || strings.HasPrefix(volumeName, `\\`) && !strings.HasPrefix(volumeName, `\\?\`),
	}
	if v.Network {
		v.Internal = false
		if len(volumeName) == 2 && volumeName[1] == ':' {
			v.Device = mappedShare(volumeName)
		}
	}
	var label, fs [261]uint16
	var serial uint32
	if err := windows.GetVolumeInformation(p, &label[0], uint32(len(label)), &serial, nil, nil, &fs[0], uint32(len(fs))); err != nil {
		return Volume{}, fmt.Errorf("get volume information %s: %w", root, err)
	}
	v.FSType = strings.ToLower(windows.UTF16ToString(fs[:]))
	v.ID = fmt.Sprintf("%08x-%s", serial, v.FSType)
	if name := windows.UTF16ToString(label[:]); name != "" {
		v.Name = name
	}
	_ = windows.GetDiskFreeSpaceEx(p, &v.Free, &v.Total, nil)
	systemDrive := filepath.VolumeName(os.Getenv("SystemRoot"))
	v.System = systemDrive != "" && strings.EqualFold(strings.TrimRight(root, `\/`), systemDrive)
	if !v.Network {
		device := `\\.\` + volumeName
		if !strings.EqualFold(root, volumeName+`\`) || len(volumeName) != 2 {
			var guid [261]uint16
			if windows.GetVolumeNameForVolumeMountPoint(p, &guid[0], uint32(len(guid))) != nil {
				return v, nil
			}
			device = strings.TrimRight(windows.UTF16ToString(guid[:]), `\`)
		}
		v.Disks = volumeDisks(device)
		// A mounted VHD is a file on some other disk.
		if slices.ContainsFunc(v.Disks, func(d string) bool { return virtualDisk(`\\.\` + d) }) {
			v.Disks = nil
		}
		v.SolidState = len(v.Disks) > 0
		for _, disk := range v.Disks {
			v.SolidState = v.SolidState && solidState(`\\.\`+disk)
		}
	}
	return v, nil
}

func mappedShare(drive string) string {
	p := windows.StringToUTF16Ptr(drive)
	buf := make([]uint16, 261)
	for {
		n := uint32(len(buf))
		status, _, _ := wnetGetConnection.Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)))
		switch windows.Errno(status) {
		case 0:
			return windows.UTF16ToString(buf)
		case windows.ERROR_MORE_DATA:
			if n <= uint32(len(buf)) {
				return ""
			}
			buf = make([]uint16, n)
		default:
			return ""
		}
	}
}

func openDevice(device string) (windows.Handle, error) {
	return windows.CreateFile(windows.StringToUTF16Ptr(device), 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, 0, 0)
}

const (
	ioctlVolumeGetVolumeDiskExtents = 0x560000
	ioctlStorageQueryProperty       = 0x2d1400
)

func volumeDisks(device string) []string {
	h, err := openDevice(device)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(h)
	// DISK_EXTENT contains two 8-byte-aligned LARGE_INTEGERs.
	const header, extent = 8, 24
	buf := make([]byte, header+extent)
	for {
		var returned uint32
		err := windows.DeviceIoControl(h, ioctlVolumeGetVolumeDiskExtents, nil, 0, &buf[0], uint32(len(buf)), &returned, nil)
		if returned < 4 {
			return nil
		}
		count := uint64(binary.LittleEndian.Uint32(buf))
		needed := header + count*extent
		if errors.Is(err, windows.ERROR_MORE_DATA) {
			if needed <= uint64(len(buf)) || needed > uint64(^uint32(0)) {
				return nil
			}
			buf = make([]byte, needed)
			continue
		}
		if err != nil || needed > uint64(returned) || needed > uint64(len(buf)) {
			return nil
		}
		var disks []string
		for i := range count {
			number := binary.LittleEndian.Uint32(buf[header+i*extent:])
			disks = append(disks, fmt.Sprintf("PhysicalDrive%d", number))
		}
		slices.Sort(disks)
		return slices.Compact(disks)
	}
}

func virtualDisk(device string) bool {
	h, err := openDevice(device)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	var query [12]byte // StorageDeviceProperty, standard query
	descriptor := make([]byte, 1024)
	var returned uint32
	err = windows.DeviceIoControl(h, ioctlStorageQueryProperty, &query[0], uint32(len(query)), &descriptor[0], uint32(len(descriptor)), &returned, nil)
	if err != nil || returned < 32 {
		return false
	}
	const busVirtual, busFileBacked = 14, 15
	bus := binary.LittleEndian.Uint32(descriptor[28:])
	return bus == busVirtual || bus == busFileBacked
}

func solidState(device string) bool {
	h, err := openDevice(device)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	var query [12]byte
	binary.LittleEndian.PutUint32(query[:], 7) // StorageDeviceSeekPenaltyProperty
	var descriptor [12]byte
	var returned uint32
	err = windows.DeviceIoControl(h, ioctlStorageQueryProperty, &query[0], uint32(len(query)), &descriptor[0], uint32(len(descriptor)), &returned, nil)
	return err == nil && returned >= 9 && descriptor[8] == 0
}
