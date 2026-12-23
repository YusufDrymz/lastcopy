package volume

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRelate(t *testing.T) {
	tests := []struct {
		name string
		a, b Volume
		want Relation
	}{
		{"same mount", Volume{Mount: "/a"}, Volume{Mount: "/a"}, SameDisk},
		{"same ID", Volume{ID: "uuid", Mount: "/a"}, Volume{ID: "uuid", Mount: "/b"}, SameDisk},
		{"APFS volumes", Volume{Device: "disk3s1", Disks: []string{"disk0"}}, Volume{Device: "disk3s2", Disks: []string{"disk0"}}, SameDisk},
		{"overlapping disks", Volume{Disks: []string{"a", "b"}}, Volume{Disks: []string{"b", "c"}}, SameDisk},
		{"different disks", Volume{Disks: []string{"a"}}, Volume{Disks: []string{"b"}}, Separate},
		{"unknown disk", Volume{Disks: []string{"a"}}, Volume{}, Unknown},
		{"both unknown", Volume{}, Volume{}, Unknown},
		{"same NAS", Volume{Network: true, Device: "//NAS/one"}, Volume{Network: true, Device: "nas:/two"}, Unknown},
		{"two names, maybe one NAS", Volume{Network: true, Device: "//nas/one"}, Volume{Network: true, Device: "//10.0.0.5/two"}, Unknown},
		{"unknown NAS", Volume{Network: true}, Volume{Network: true, Device: "//nas/one"}, Unknown},
		{"local and NAS", Volume{Device: "/dev/disk4s1", Disks: []string{"a"}}, Volume{Network: true, Device: "//me@nas/photos"}, Separate},
		{"local and unnamed share", Volume{Disks: []string{"a"}}, Volume{Network: true}, Unknown},
		{"own folder shared back", Volume{Disks: []string{"a"}}, Volume{Network: true, Device: "//me@localhost/photos"}, Unknown},
		{"own folder by address", Volume{Disks: []string{"a"}}, Volume{Network: true, Device: "127.0.0.1:/export"}, Unknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, Relate(tt.a, tt.b))
			require.Equal(t, tt.want, Relate(tt.b, tt.a))
		})
	}
}

func TestHost(t *testing.T) {
	for _, tt := range []struct{ device, want string }{
		{"//user@NAS/share", "nas"},
		{"nas:/export", "nas"},
		{`\\NAS\share`, "nas"},
		{"smb://user@NAS/share", "nas"},
		{"user@NAS:/export", "nas"},
		{"/dev/sda", ""},
		{"", ""},
	} {
		t.Run(tt.device, func(t *testing.T) {
			require.Equal(t, tt.want, host(tt.device))
		})
	}
}
