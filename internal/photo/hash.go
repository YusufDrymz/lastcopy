package photo

import (
	"image"
	"image/color"
)

func fingerprint(img image.Image, orientation int) (Print, error) {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	cols, rows := 17, 16
	if orientation >= 5 {
		w, h = h, w
		cols, rows = rows, cols
	}
	grid := boxAverage(img, cols, rows)
	p := Print{Width: w, Height: h}
	for y := range 16 {
		for x := range 16 {
			sx, sy := sourcePoint(x, y, cols, rows, orientation)
			tx, ty := sourcePoint(x+1, y, cols, rows, orientation)
			delta := grid[sy][sx] - grid[ty][tx]
			i := y*16 + x
			switch {
			case delta > minStep:
				p.Hash[i/64] |= uint64(1) << (i % 64)
			case delta < -minStep:
				p.Rise[i/64] |= uint64(1) << (i % 64)
			}
		}
	}
	if p.detail() < minDetail {
		return Print{}, ErrFlat
	}
	return p, nil
}

// detail counts the cells with a clear edge.
func (a Print) detail() int { return distance(a.Hash, [4]uint64{}) + distance(a.Rise, [4]uint64{}) }

// Integer overlap weights preserve fractional pixel coverage at cell boundaries.
func boxAverage(img image.Image, cols, rows int) [17][17]float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	var sums [17][17]uint64
	var grayRow []byte
	switch img.(type) {
	case *image.YCbCr, *image.Gray:
	default:
		grayRow = make([]byte, w)
	}
	for y := range h {
		var line []byte
		switch src := img.(type) {
		case *image.YCbCr:
			off := src.YOffset(b.Min.X, b.Min.Y+y)
			line = src.Y[off : off+w]
		case *image.Gray:
			off := src.PixOffset(b.Min.X, b.Min.Y+y)
			line = src.Pix[off : off+w]
		default:
			for x := range w {
				grayRow[x] = color.GrayModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.Gray).Y
			}
			line = grayRow
		}
		var horizontal [17]uint64
		for col := range cols {
			left, right := col*w, (col+1)*w
			first, last := left/cols, (right-1)/cols
			if first == last {
				horizontal[col] = uint64(line[first]) * uint64(right-left)
				continue
			}
			sum := uint64(line[first])*uint64((first+1)*cols-left) + uint64(line[last])*uint64(right-last*cols)
			for _, v := range line[first+1 : last] {
				sum += uint64(v) * uint64(cols)
			}
			horizontal[col] = sum
		}
		top, bottom := y*rows, (y+1)*rows
		for row := top / h; row <= (bottom-1)/h; row++ {
			weight := uint64(min(bottom, (row+1)*h) - max(top, row*h))
			for col := range cols {
				sums[row][col] += horizontal[col] * weight
			}
		}
	}
	var grid [17][17]float64
	for row := range rows {
		for col := range cols {
			grid[row][col] = float64(sums[row][col]) / (float64(w) * float64(h))
		}
	}
	return grid
}
