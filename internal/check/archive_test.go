package check

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"image"
	"image/color"
	"image/jpeg"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/image/draw"
)

func zipOf(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		require.NoError(t, err)
		_, err = w.Write(body)
		require.NoError(t, err)
	}
	require.NoError(t, zw.Close())
	return buf.Bytes()
}

func TestCopiesInsideTakeoutArchives(t *testing.T) {
	w := newWorld(t)
	old, mac := w.drive("Old", "disk4"), w.drive("Mac", "disk0")
	w.write(old, "in-zip.bin", random(1, big))
	w.write(old, "in-tgz.bin", random(2, big))
	w.write(old, "nowhere.bin", random(3, big))
	w.write(mac, "Downloads/takeout-001.zip", zipOf(t, map[string][]byte{"Takeout/Photos/x.bin": random(1, big)}))

	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	require.NoError(t, tw.WriteHeader(&tar.Header{Name: "Takeout/y.bin", Typeflag: tar.TypeReg, Size: big, Mode: 0o644}))
	_, err := tw.Write(random(2, big))
	require.NoError(t, err)
	require.NoError(t, tw.Close())
	require.NoError(t, gz.Close())
	tgz := w.write(mac, "Downloads/takeout-002.tgz", buf.Bytes())

	res := w.run(Request{Source: old, Places: []string{mac}})
	require.Equal(t, Copied, statusOf(t, res, "in-zip.bin"))
	require.Equal(t, "Takeout/Photos/x.bin", fileOf(t, res, "in-zip.bin").Copy.Inner)
	require.Equal(t, Copied, statusOf(t, res, "in-tgz.bin"))
	require.Equal(t, OnlyHere, statusOf(t, res, "nowhere.bin"))

	res = w.run(Request{Source: old, Places: []string{tgz}})
	require.Equal(t, Copied, statusOf(t, res, "in-tgz.bin"))
	require.Equal(t, OnlyHere, statusOf(t, res, "in-zip.bin"))
}

func TestDamagedArchiveIsReportedNotFatal(t *testing.T) {
	w := newWorld(t)
	old, mac := w.drive("Old", "disk4"), w.drive("Mac", "disk0")
	w.write(old, "a.txt", []byte("a"))
	w.write(mac, "a.txt", []byte("a"))
	w.write(mac, "broken.zip", []byte("PK nope"))
	res := w.run(Request{Source: old, Places: []string{mac}})
	require.Equal(t, Safe, res.Verdict)
	require.Len(t, res.Places[0].Issues, 1)
}

func picture(seed int, w, h int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			v := (x*(seed+3)/40 ^ y*(seed+5)/40) * 23
			img.Set(x, y, color.RGBA{uint8(v), uint8(v >> 1), uint8(v * 3), 255})
		}
	}
	return img
}

func jpegOf(t *testing.T, img image.Image, quality int) []byte {
	t.Helper()
	var buf bytes.Buffer
	require.NoError(t, jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}))
	return buf.Bytes()
}

func TestSmallerPhotoIsAHintNotACopy(t *testing.T) {
	w := newWorld(t)
	old, mac := w.drive("Old", "disk4"), w.drive("Mac", "disk0")
	original := picture(1, 1200, 900)
	small := image.NewRGBA(image.Rect(0, 0, 400, 300))
	draw.CatmullRom.Scale(small, small.Bounds(), original, original.Bounds(), draw.Src, nil)

	w.write(old, "DSC_0001.jpg", jpegOf(t, original, 95))
	w.write(old, "DSC_0002.jpg", jpegOf(t, picture(9, 1200, 900), 95))
	w.write(mac, "WhatsApp/IMG-WA0001.jpg", jpegOf(t, small, 60))

	res := w.run(Request{Source: old, Places: []string{mac}, Photos: true})
	require.Equal(t, NotSafe, res.Verdict)
	f := fileOf(t, res, "DSC_0001.jpg")
	require.Equal(t, OnlyHere, f.Status)
	require.NotNil(t, f.Similar)
	require.Equal(t, filepath.Join(mac, "WhatsApp", "IMG-WA0001.jpg"), f.Similar.Path)
	require.Equal(t, [4]int{400, 300, 1200, 900}, [4]int{f.Similar.Width, f.Similar.Height, f.Similar.SourceWidth, f.Similar.SourceHeight})
	require.Nil(t, fileOf(t, res, "DSC_0002.jpg").Similar)
}
