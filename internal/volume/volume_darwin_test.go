package volume

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseDiskInfo(t *testing.T) {
	for _, tt := range []struct {
		name, plist string
		want        Volume
	}{
		{
			"APFS container",
			`<key>VolumeUUID</key><string>apfs-uuid</string>
			<key>VolumeName</key><string>Macintosh HD</string>
			<key>ParentWholeDisk</key><string>disk3</string>
			<key>SolidState</key><true/>
			<key>Internal</key><true/>
			<key>VirtualOrPhysical</key><string>Physical</string>
			<key>APFSPhysicalStores</key><array>
				<dict><key>APFSPhysicalStore</key><string>disk0s2</string></dict>
				<dict><key>APFSPhysicalStore</key><string>disk1s2</string></dict>
			</array>`,
			Volume{ID: "apfs-uuid", Name: "Macintosh HD", Disks: []string{"disk0", "disk1"}, SolidState: true, Internal: true},
		},
		{
			"external HFS",
			`<key>VolumeUUID</key><string>hfs-uuid</string>
			<key>VolumeName</key><string>Backup</string>
			<key>ParentWholeDisk</key><string>disk4</string>
			<key>Internal</key><false/>
			<key>SolidState</key><false/>
			<key>BusProtocol</key><string>USB</string>`,
			Volume{ID: "hfs-uuid", Name: "Backup", Disks: []string{"disk4"}},
		},
		{
			"disk image",
			`<key>VolumeUUID</key><string>image-uuid</string>
			<key>ParentWholeDisk</key><string>disk5</string>
			<key>VirtualOrPhysical</key><string>Virtual</string>
			<key>BusProtocol</key><string>Disk Image</string>`,
			Volume{ID: "image-uuid", Name: "fallback"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			plist := `<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict>` + tt.plist + `</dict></plist>`
			info, err := parseDiskInfo([]byte(plist))
			require.NoError(t, err)
			v := Volume{Name: "fallback"}
			info.apply(&v)
			require.Equal(t, tt.want, v)
		})
	}
	_, err := parseDiskInfo([]byte("not a plist"))
	require.Error(t, err)
}
