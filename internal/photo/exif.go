package photo

import (
	"bytes"
	"encoding/binary"
)

func exifOrientation(data []byte) int {
	if len(data) < 2 || data[0] != 0xff || data[1] != 0xd8 {
		return 1
	}
	data = data[2:]
	for len(data) > 0 && data[0] == 0xff {
		for len(data) > 0 && data[0] == 0xff {
			data = data[1:]
		}
		if len(data) == 0 {
			break
		}
		marker := data[0]
		data = data[1:]
		if marker == 0xda || marker == 0xd9 || marker == 0 {
			break
		}
		if marker == 1 || marker >= 0xd0 && marker <= 0xd7 {
			continue
		}
		if len(data) < 2 {
			break
		}
		size := int(binary.BigEndian.Uint16(data))
		if size < 2 || size > len(data) {
			break
		}
		segment := data[2:size]
		if marker == 0xe1 && bytes.HasPrefix(segment, []byte("Exif\x00\x00")) {
			if orientation := tiffOrientation(segment[6:]); orientation != 0 {
				return orientation
			}
		}
		data = data[size:]
	}
	return 1
}

func tiffOrientation(data []byte) int {
	if len(data) < 8 {
		return 0
	}
	var order binary.ByteOrder
	switch string(data[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 0
	}
	if order.Uint16(data[2:4]) != 42 {
		return 0
	}
	offset := uint64(order.Uint32(data[4:8]))
	if offset < 8 || offset+2 > uint64(len(data)) {
		return 0
	}
	entries := data[int(offset):]
	count := int(order.Uint16(entries))
	entries = entries[2:]
	if count > len(entries)/12 {
		return 0
	}
	for i := range count {
		e := entries[i*12:][:12]
		if order.Uint16(e[:2]) != 0x0112 || order.Uint16(e[2:4]) != 3 || order.Uint32(e[4:8]) != 1 {
			continue
		}
		value := int(order.Uint16(e[8:10]))
		if value >= 1 && value <= 8 {
			return value
		}
	}
	return 0
}
