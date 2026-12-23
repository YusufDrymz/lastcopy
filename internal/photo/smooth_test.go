package photo

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"math/rand/v2"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/image/draw"
)

// landscape is mostly sky: large areas where neighbouring cells barely differ.
func landscape(seed uint64) *image.RGBA {
	const w, h = 1600, 1200
	r := rand.New(rand.NewPCG(seed, 2))
	phase, freq, horizon := r.Float64()*6, 0.004+r.Float64()*0.01, h/2+r.Float64()*h/4
	sunX, sunY := r.Float64()*w, r.Float64()*horizon/2
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := range w {
		ridge := horizon - 160*math.Sin(float64(x)*freq+phase) - 60*math.Sin(float64(x)*freq*3.1+phase*2)
		for y := range h {
			v := 150 + 80*float64(y)/h + r.Float64()*6
			if float64(y) > ridge {
				v = 50 + 25*math.Sin(float64(x)*freq*2+phase) + r.Float64()*6
			} else if math.Hypot(float64(x)-sunX, float64(y)-sunY) < 90 {
				v = 250
			}
			img.SetRGBA(x, y, color.RGBA{uint8(v), uint8(v), uint8(min(255, v*1.1)), 255})
		}
	}
	return img
}

func TestSmoothPicturesSurviveRecompression(t *testing.T) {
	read := func(img image.Image, quality int) Print {
		var buf bytes.Buffer
		require.NoError(t, jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}))
		p, err := Read(&buf)
		require.NoError(t, err)
		return p
	}
	var prints []Print
	for seed := range uint64(6) {
		img := landscape(seed)
		small := image.NewRGBA(image.Rect(0, 0, 640, 480))
		draw.CatmullRom.Scale(small, small.Bounds(), img, img.Bounds(), draw.Src, nil)
		original := read(img, 92)
		require.True(t, original.Similar(read(small, 50)), "landscape %d", seed)
		for _, other := range prints {
			require.False(t, original.Similar(other))
		}
		prints = append(prints, original)
	}
}
