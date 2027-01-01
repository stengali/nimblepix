package nimblepix

import (
	"encoding/binary"
	"image"
	"image/color"
	"math"
)

// FlipH mirrors img left to right.
func FlipH(img image.Image) *image.NRGBA {
	w, h := size(img)
	return remap(img, w, h, func(x, y int) (int, int) { return w - 1 - x, y })
}

// FlipV mirrors img top to bottom.
func FlipV(img image.Image) *image.NRGBA {
	w, h := size(img)
	read := rowReader(img)
	return build(w, h, func(row []byte, y int) { read(row, 0, w, h-1-y) })
}

// Transpose mirrors img along the diagonal from its top left corner.
func Transpose(img image.Image) *image.NRGBA {
	w, h := size(img)
	return remap(img, h, w, func(x, y int) (int, int) { return y, x })
}

// Transverse mirrors img along the diagonal from its top right corner.
func Transverse(img image.Image) *image.NRGBA {
	w, h := size(img)
	return remap(img, h, w, func(x, y int) (int, int) { return w - 1 - y, h - 1 - x })
}

// Rotate90 turns img by 90 degrees counterclockwise.
func Rotate90(img image.Image) *image.NRGBA {
	w, h := size(img)
	return remap(img, h, w, func(x, y int) (int, int) { return w - 1 - y, x })
}

// Rotate180 turns img upside down.
func Rotate180(img image.Image) *image.NRGBA {
	w, h := size(img)
	return remap(img, w, h, func(x, y int) (int, int) { return w - 1 - x, h - 1 - y })
}

// Rotate270 turns img by 270 degrees counterclockwise.
func Rotate270(img image.Image) *image.NRGBA {
	w, h := size(img)
	return remap(img, h, w, func(x, y int) (int, int) { return y, h - 1 - x })
}

// remap builds a w by h image by moving whole pixels. from must be linear: it
// gives the source position of an output pixel.
func remap(img image.Image, w, h int, from func(x, y int) (int, int)) *image.NRGBA {
	if w == 0 || h == 0 {
		return &image.NRGBA{}
	}
	src := asNRGBA(img)
	offset := func(x, y int) int {
		sx, sy := from(x, y)
		return sy*src.Stride + sx*4
	}
	step := offset(1, 0) - offset(0, 0)
	return build(w, h, func(row []byte, y int) {
		at := offset(0, y)
		for i := 0; i < len(row); i += 4 {
			pixel := binary.NativeEndian.Uint32(src.Pix[at:])
			binary.NativeEndian.PutUint32(row[i:], pixel)
			at += step
		}
	})
}

// Rotate turns img counterclockwise by angle degrees. The result is large
// enough to hold all of it, and bgColor fills the corners.
func Rotate(img image.Image, angle float64, bgColor color.Color) *image.NRGBA {
	angle -= math.Floor(angle/360) * 360
	switch angle {
	case 0:
		return Clone(img)
	case 90:
		return Rotate90(img)
	case 180:
		return Rotate180(img)
	case 270:
		return Rotate270(img)
	}
	w, h := size(img)
	if w == 0 || h == 0 || math.IsNaN(angle) {
		return &image.NRGBA{}
	}
	src := asNRGBA(img)
	sin, cos := math.Sincos(math.Pi * angle / 180)
	turned := func(across, up float64) int {
		n := math.Abs(across*float64(w-1)) + math.Abs(up*float64(h-1)) + 1
		if n-math.Floor(n) > 0.1 {
			n++
		}
		return int(n)
	}
	dw, dh := turned(cos, sin), turned(sin, cos)
	bg := color.NRGBAModel.Convert(bgColor).(color.NRGBA)
	outside := []byte{bg.R, bg.G, bg.B, bg.A}
	pixel := func(x, y int) []byte {
		if x < 0 || y < 0 || x >= w || y >= h {
			return outside
		}
		return src.Pix[y*src.Stride+x*4:][:4]
	}
	return build(dw, dh, func(row []byte, y int) {
		dy := float64(y) - (float64(dh)/2 - 0.5)
		for x := 0; x < dw; x++ {
			dx := float64(x) - (float64(dw)/2 - 0.5)
			sx := dx*cos - dy*sin + float64(w)/2 - 0.5
			sy := dx*sin + dy*cos + float64(h)/2 - 0.5
			left, top := math.Floor(sx), math.Floor(sy)
			d := row[x*4 : x*4+4 : x*4+4]
			if left < -1 || top < -1 || left >= float64(w) || top >= float64(h) {
				copy(d, outside)
				continue
			}
			ix, iy, fx, fy := int(left), int(top), sx-left, sy-top
			var r, g, b, a float64
			mix := func(p []byte, weight float64) {
				weight *= float64(p[3])
				r += float64(p[0]) * weight
				g += float64(p[1]) * weight
				b += float64(p[2]) * weight
				a += weight
			}
			mix(pixel(ix, iy), (1-fx)*(1-fy))
			mix(pixel(ix+1, iy), fx*(1-fy))
			mix(pixel(ix, iy+1), (1-fx)*fy)
			mix(pixel(ix+1, iy+1), fx*fy)
			if a > 0 {
				d[0], d[1], d[2], d[3] = clamp8(r/a), clamp8(g/a), clamp8(b/a), clamp8(a)
			}
		}
	})
}
