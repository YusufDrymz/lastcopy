package photo

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"math"
	"math/bits"
	"path/filepath"
	"strings"

	_ "golang.org/x/image/bmp"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
	"golang.org/x/sync/semaphore"
)

const (
	maxBytes    = 200 * 1024 * 1024
	maxPixels   = 200_000_000
	maxSide     = 1 << 16
	maxDecoded  = 1 << 30 // bytes, over all pictures being decoded at once
	maxDistance = 20      // per hash, Index relies on it

	// Skies and walls differ by less than this between neighbouring cells.
	// Recompression decides their sign at random, so they count as no edge.
	minStep   = 2.0
	minDetail = 32
)

var ErrFlat = errors.New("photo: image has insufficient detail")

// Print marks where brightness falls (Hash) and rises (Rise) from left to
// right on a 16 by 16 grid.
type Print struct {
	Hash, Rise    [4]uint64
	Width, Height int
}

func Supported(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".bmp", ".tif", ".tiff":
		return true
	}
	return false
}

func decode(r io.Reader) (img image.Image, orient int, err error) {
	defer func() {
		if p := recover(); p != nil {
			img, err = nil, fmt.Errorf("photo: decoder panic: %v", p)
		}
	}()
	data, err := io.ReadAll(io.LimitReader(r, maxBytes))
	if err != nil {
		return nil, 0, err
	}
	if len(data) == maxBytes {
		return nil, 0, errors.New("photo: image exceeds byte limit")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, 0, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxSide || cfg.Height > maxSide || cfg.Width > maxPixels/cfg.Height {
		return nil, 0, errors.New("photo: invalid or excessive image dimensions")
	}
	// A small file can unpack to more than a gigabyte. Big ones wait for each
	// other instead of adding up.
	need := decodedSize(cfg)
	if need > maxDecoded {
		return nil, 0, errors.New("photo: image needs too much memory")
	}
	if err := decoded.Acquire(context.Background(), need); err != nil {
		return nil, 0, err
	}
	defer decoded.Release(need)
	img, _, err = image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, 0, err
	}
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	if w <= 0 || h <= 0 || w > maxPixels/h {
		return nil, 0, errors.New("photo: invalid or excessive decoded dimensions")
	}
	orient = 1
	if format == "jpeg" {
		orient = exifOrientation(data)
	}
	return img, orient, nil
}

var decoded = semaphore.NewWeighted(maxDecoded)

func decodedSize(cfg image.Config) int64 {
	perPixel := int64(4)
	switch cfg.ColorModel {
	case color.RGBA64Model, color.NRGBA64Model:
		perPixel = 8
	case color.YCbCrModel:
		perPixel = 3
	case color.GrayModel:
		perPixel = 1
	}
	return int64(cfg.Width) * int64(cfg.Height) * perPixel
}

func Read(r io.Reader) (Print, error) {
	img, orient, err := decode(r)
	if err != nil {
		return Print{}, err
	}
	return fingerprint(img, orient)
}

func (a Print) Similar(b Print) bool {
	if a.Width <= 0 || a.Height <= 0 || b.Width <= 0 || b.Height <= 0 {
		return false
	}
	x := float64(a.Width) * float64(b.Height)
	y := float64(b.Width) * float64(a.Height)
	if math.Max(x, y) > 1.02*math.Min(x, y) {
		return false
	}
	fall, rise := distance(a.Hash, b.Hash), distance(a.Rise, b.Rise)
	return fall <= maxDistance && rise <= maxDistance && (fall+rise)*4 <= min(a.detail(), b.detail())
}

func distance(a, b [4]uint64) int {
	return bits.OnesCount64(a[0]^b[0]) + bits.OnesCount64(a[1]^b[1]) +
		bits.OnesCount64(a[2]^b[2]) + bits.OnesCount64(a[3]^b[3])
}

func Thumbnail(r io.Reader, size int) ([]byte, error) {
	if size <= 0 {
		return nil, errors.New("photo: thumbnail size must be positive")
	}
	img, orient, err := decode(r)
	if err != nil {
		return nil, err
	}
	// Shrink first: turning a small picture is much cheaper than a big one.
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	if longest := max(w, h); longest > size {
		w = max(1, int(int64(w)*int64(size)/int64(longest)))
		h = max(1, int(int64(h)*int64(size)/int64(longest)))
		dst := image.NewRGBA(image.Rect(0, 0, w, h))
		draw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, img.Bounds(), draw.Src, nil)
		img = dst
	}
	if orient != 1 {
		img = orientedImage{img, orient}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 80}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

type orientedImage struct {
	image.Image
	orientation int
}

func (o orientedImage) Bounds() image.Rectangle {
	w, h := o.Image.Bounds().Dx(), o.Image.Bounds().Dy()
	if o.orientation >= 5 {
		w, h = h, w
	}
	return image.Rect(0, 0, w, h)
}

func (o orientedImage) At(x, y int) color.Color {
	b := o.Image.Bounds()
	x, y = sourcePoint(x, y, b.Dx(), b.Dy(), o.orientation)
	return o.Image.At(x+b.Min.X, y+b.Min.Y)
}

func sourcePoint(x, y, w, h, orientation int) (int, int) {
	switch orientation {
	case 2:
		return w - 1 - x, y
	case 3:
		return w - 1 - x, h - 1 - y
	case 4:
		return x, h - 1 - y
	case 5:
		return y, x
	case 6:
		return y, h - 1 - x
	case 7:
		return w - 1 - y, h - 1 - x
	case 8:
		return w - 1 - y, x
	default:
		return x, y
	}
}
