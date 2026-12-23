// Package volume identifies the filesystem behind a path and the physical
// disks behind that filesystem.
package volume

import (
	"errors"
	"net"
	"os"
	"slices"
	"strings"
)

var ErrNotFound = errors.New("volume not found")

type Volume struct {
	ID         string   `json:"id"` // filesystem UUID or serial, empty when the OS does not expose one
	Name       string   `json:"name"`
	Mount      string   `json:"mount"`
	Device     string   `json:"device"`
	FSType     string   `json:"fsType"`
	Disks      []string `json:"disks"` // physical disks, empty when they could not be resolved
	Total      uint64   `json:"total"`
	Free       uint64   `json:"free"`
	Internal   bool     `json:"internal"`
	SolidState bool     `json:"solidState"`
	Network    bool     `json:"network"`
	System     bool     `json:"system"` // holds the running OS
	Partial    bool     `json:"-"`      // the mount shows only a folder of the file system
}

// Relation says whether losing one volume's disk would take the other with it.
type Relation int

const (
	Unknown Relation = iota
	Separate
	SameDisk
)

// Relate compares the hardware behind two volumes. Two volumes can look like
// two drives and still sit on one disk: APFS volumes share a container,
// partitions share a platter. Unknown means the caller must not assume either.
func Relate(a, b Volume) Relation {
	if a.Mount != "" && a.Mount == b.Mount {
		return SameDisk
	}
	if a.ID != "" && a.ID == b.ID {
		return SameDisk
	}
	if a.Network && b.Network {
		// One server has many names, so different ones prove nothing.
		return Unknown
	}
	if a.Network != b.Network {
		server := host(a.Device) + host(b.Device) // the local one has none
		if server == "" || thisMachine(server) {
			return Unknown
		}
		return Separate
	}
	if len(a.Disks) == 0 || len(b.Disks) == 0 {
		return Unknown
	}
	for _, d := range a.Disks {
		if slices.Contains(b.Disks, d) {
			return SameDisk
		}
	}
	return Separate
}

// thisMachine catches a local folder that comes back as a network share.
func thisMachine(host string) bool {
	if host == "localhost" || net.ParseIP(host).IsLoopback() {
		return true
	}
	own, err := os.Hostname()
	if err != nil {
		return false
	}
	short := func(s string) string { s, _, _ = strings.Cut(strings.ToLower(s), "."); return s }
	return net.ParseIP(host) == nil && short(host) == short(own)
}

// host pulls the server out of "//user@nas/share", "nas:/export" or `\\nas\share`.
func host(device string) string {
	d := strings.ReplaceAll(device, `\`, "/")
	if i := strings.Index(d, "://"); i >= 0 {
		d = d[i+1:]
	}
	if rest, ok := strings.CutPrefix(d, "//"); ok {
		rest, _, _ = strings.Cut(rest, "/")
		if i := strings.LastIndex(rest, "@"); i >= 0 {
			rest = rest[i+1:]
		}
		return strings.ToLower(rest)
	}
	if h, _, ok := strings.Cut(d, ":/"); ok {
		if i := strings.LastIndex(h, "@"); i >= 0 {
			h = h[i+1:]
		}
		return strings.ToLower(h)
	}
	return ""
}
