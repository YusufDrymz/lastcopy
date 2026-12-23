package photo

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
	"math/rand"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/image/draw"
)

func picture(w, h int, variant int) *image.Gray {
	img := image.NewGray(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			u, v := float64(x)/float64(w), float64(y)/float64(h)
			value := 128 + 45*math.Sin(23*u+11*v+float64(variant)) + 35*math.Cos(34*v-17*u+float64(variant)*3) + 25*math.Sin(43*u-19*v+float64(variant)*2)
			img.SetGray(x, y, color.Gray{Y: uint8(value)})
		}
	}
	return img
}

func jpegBytes(t testing.TB, img image.Image, quality int) []byte {
	t.Helper()
	var buf bytes.Buffer
	require.NoError(t, jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}))
	return buf.Bytes()
}

func printOf(t testing.TB, data []byte) Print {
	t.Helper()
	p, err := Read(bytes.NewReader(data))
	require.NoError(t, err)
	return p
}

func TestReadSimilarity(t *testing.T) {
	img := picture(640, 480, 0)
	original := printOf(t, jpegBytes(t, img, 95))
	resized := image.NewGray(image.Rect(0, 0, 160, 120))
	draw.BiLinear.Scale(resized, resized.Bounds(), img, img.Bounds(), draw.Src, nil)
	copy := printOf(t, jpegBytes(t, resized, 40))
	require.True(t, original.Similar(copy))
	require.False(t, original.Similar(printOf(t, jpegBytes(t, picture(640, 480, 2), 95))))
	crop := img.SubImage(image.Rect(0, 0, 480, 480))
	require.False(t, original.Similar(printOf(t, jpegBytes(t, crop, 95))))
	_, err := Read(bytes.NewReader(jpegBytes(t, image.NewGray(image.Rect(0, 0, 100, 100)), 90)))
	require.ErrorIs(t, err, ErrFlat)
}

func withOrientation(jpg []byte, value int, order binary.ByteOrder) []byte {
	segment := make([]byte, 6+26)
	copy(segment, "Exif\x00\x00")
	d := segment[6:]
	if order == binary.LittleEndian {
		copy(d, "II")
	} else {
		copy(d, "MM")
	}
	order.PutUint16(d[2:], 42)
	order.PutUint32(d[4:], 8)
	order.PutUint16(d[8:], 1)
	order.PutUint16(d[10:], 0x0112)
	order.PutUint16(d[12:], 3)
	order.PutUint32(d[14:], 1)
	order.PutUint16(d[18:], uint16(value))
	out := append([]byte{}, jpg[:2]...)
	out = append(out, 0xff, 0xe1, 0, byte(len(segment)+2))
	out = append(out, segment...)
	return append(out, jpg[2:]...)
}

func TestOrientationAndThumbnail(t *testing.T) {
	img := picture(320, 240, 0)
	jpg := jpegBytes(t, img, 95)
	rotated := image.NewGray(image.Rect(0, 0, 240, 320))
	for y := range 320 {
		for x := range 240 {
			rotated.SetGray(x, y, img.GrayAt(y, 239-x))
		}
	}
	physical := printOf(t, jpegBytes(t, rotated, 95))
	for _, order := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		data := withOrientation(jpg, 6, order)
		p := printOf(t, data)
		require.Equal(t, 240, p.Width)
		require.Equal(t, 320, p.Height)
		require.True(t, p.Similar(physical))
		for _, size := range []int{100, 1000} {
			thumb, err := Thumbnail(bytes.NewReader(data), size)
			require.NoError(t, err)
			cfg, err := jpeg.DecodeConfig(bytes.NewReader(thumb))
			require.NoError(t, err)
			require.Equal(t, min(320, size), cfg.Height)
			require.Equal(t, min(240, size*3/4), cfg.Width)
			require.True(t, physical.Similar(printOf(t, thumb)))
		}
	}
}

func TestInvalidInput(t *testing.T) {
	jpg := jpegBytes(t, picture(100, 100, 0), 90)
	for _, data := range [][]byte{nil, []byte("bad"), jpg[:len(jpg)/2]} {
		_, err := Read(bytes.NewReader(data))
		require.Error(t, err)
		_, err = Thumbnail(bytes.NewReader(data), 100)
		require.Error(t, err)
	}
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, picture(10, 10, 0)))
	data := buf.Bytes()
	binary.BigEndian.PutUint32(data[16:20], 20001)
	binary.BigEndian.PutUint32(data[20:24], 20001)
	binary.BigEndian.PutUint32(data[29:33], crc32.ChecksumIEEE(data[12:29]))
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	require.NoError(t, err)
	require.Equal(t, 20001, cfg.Width)
	_, err = Read(bytes.NewReader(data))
	require.ErrorContains(t, err, "excessive image dimensions")
}

func TestAreaAverage(t *testing.T) {
	img := image.NewGray(image.Rect(5, 7, 8, 9))
	copy(img.Pix, []byte{0, 60, 120, 30, 90, 150})
	grid := boxAverage(img, 2, 1)
	require.Equal(t, 35.0, grid[0][0])
	require.Equal(t, 115.0, grid[0][1])
	colorImg := image.NewYCbCr(img.Bounds(), image.YCbCrSubsampleRatio420)
	copy(colorImg.Y, img.Pix)
	require.Equal(t, grid, boxAverage(colorImg, 2, 1))
}

func TestSupported(t *testing.T) {
	for _, ext := range []string{"JPG", "jpeg", "PNG", "gif", "WEBP", "bmp", "TIF", "tiff"} {
		require.True(t, Supported("picture."+ext))
	}
	require.False(t, Supported("image.jpg.txt"))
}

func TestIndex(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	var idx Index
	var prints []Print
	add := func(p Print) { idx.Add(p, len(prints)); prints = append(prints, p) }
	for range 5000 {
		p := Print{Width: 640, Height: 480}
		for i := range p.Hash {
			p.Hash[i] = rng.Uint64()
		}
		add(p)
	}
	query := prints[1234]
	near := query
	// Distribute the errors across parts so exact-part lookup would miss this match.
	for i := range near.Hash {
		near.Hash[i] ^= 3 | (7 << 32)
	}
	near.Width, near.Height = 1280, 960
	add(near)
	add(Print{Hash: query.Hash, Width: 3000, Height: 1000})
	add(near)
	for _, p := range append([]Print{query, {Hash: [4]uint64{1}, Width: 640, Height: 480}}, prints[:30]...) {
		want := -1
		for i, candidate := range prints {
			if p.Similar(candidate) && (want < 0 || candidate.Width*candidate.Height > prints[want].Width*prints[want].Height) {
				want = i
			}
		}
		got, ok := idx.Find(p)
		require.Equal(t, want >= 0, ok)
		if ok {
			require.Equal(t, want, got)
		}
	}
}

func FuzzEXIF(f *testing.F) {
	f.Add([]byte{})
	f.Add(withOrientation([]byte{0xff, 0xd8, 0xff, 0xd9}, 6, binary.LittleEndian))
	f.Add(withOrientation([]byte{0xff, 0xd8, 0xff, 0xd9}, 8, binary.BigEndian))
	f.Fuzz(func(t *testing.T, data []byte) {
		orientation := exifOrientation(data)
		require.GreaterOrEqual(t, orientation, 1)
		require.LessOrEqual(t, orientation, 8)
	})
}

func BenchmarkRead12MP(b *testing.B) {
	gray := picture(4000, 3000, 0)
	img := image.NewYCbCr(gray.Bounds(), image.YCbCrSubsampleRatio420)
	copy(img.Y, gray.Pix)
	for i := range img.Cb {
		img.Cb[i], img.Cr[i] = 100, 150
	}
	jpg := jpegBytes(b, img, 90)
	b.SetBytes(int64(len(jpg)))
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		_, err := Read(bytes.NewReader(jpg))
		require.NoError(b, err)
	}
}
