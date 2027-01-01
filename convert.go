package nimblepix

import (
	"image"
	"image/color"
)

func rowOf(img *image.NRGBA, y int) []byte {
	i := y * img.Stride
	return img.Pix[i : i+img.Rect.Dx()*4]
}

// asNRGBA returns img itself if it is an NRGBA image, or else a converted
// copy. Callers must not write to the result. Row y of the picture is rowOf(y)
// whatever the bounds are.
func asNRGBA(img image.Image) *image.NRGBA {
	if src, ok := img.(*image.NRGBA); ok {
		return src
	}
	return Clone(img)
}

// rowReader returns a function that writes the pixels x0 <= x < x1 of row y to
// dst, counted from the top left corner of the image.
func rowReader(img image.Image) func(dst []byte, x0, x1, y int) {
	b := img.Bounds()
	switch src := img.(type) {
	case *image.NRGBA:
		return func(dst []byte, x0, x1, y int) {
			copy(dst[:(x1-x0)*4], src.Pix[y*src.Stride+x0*4:y*src.Stride+x1*4])
		}
	case *image.RGBA:
		return func(dst []byte, x0, x1, y int) {
			row := src.Pix[y*src.Stride+x0*4 : y*src.Stride+x1*4]
			for i := 0; i < len(row); i += 4 {
				s, d := row[i:i+4:i+4], dst[i:i+4:i+4]
				switch a := uint32(s[3]); a {
				case 255:
					copy(d, s)
				case 0:
					clear(d)
				default:
					d[0] = uint8(min(uint32(s[0])*255/a, 255))
					d[1] = uint8(min(uint32(s[1])*255/a, 255))
					d[2] = uint8(min(uint32(s[2])*255/a, 255))
					d[3] = s[3]
				}
			}
		}
	case *image.Gray:
		return func(dst []byte, x0, x1, y int) {
			for i, v := range src.Pix[y*src.Stride+x0 : y*src.Stride+x1] {
				d := dst[i*4 : i*4+4 : i*4+4]
				d[0], d[1], d[2], d[3] = v, v, v, 255
			}
		}
	case *image.YCbCr:
		return func(dst []byte, x0, x1, y int) {
			for x := x0; x < x1; x++ {
				yi, ci := src.YOffset(b.Min.X+x, b.Min.Y+y), src.COffset(b.Min.X+x, b.Min.Y+y)
				r, g, bl := color.YCbCrToRGB(src.Y[yi], src.Cb[ci], src.Cr[ci])
				d := dst[(x-x0)*4:][:4]
				d[0], d[1], d[2], d[3] = r, g, bl, 255
			}
		}
	case *image.NYCbCrA: // from WebP files
		colour := rowReader(&src.YCbCr)
		return func(dst []byte, x0, x1, y int) {
			colour(dst, x0, x1, y)
			i := src.AOffset(b.Min.X, b.Min.Y+y)
			for x, a := range src.A[i+x0 : i+x1] {
				dst[4*x+3] = a
			}
		}
	case *image.Paletted:
		// Broken files can hold indexes past the end of the palette. Those
		// pixels become transparent.
		var palette [256][4]uint8
		for i, c := range src.Palette {
			if i < len(palette) && c != nil {
				n := color.NRGBAModel.Convert(c).(color.NRGBA)
				palette[i] = [4]uint8{n.R, n.G, n.B, n.A}
			}
		}
		return func(dst []byte, x0, x1, y int) {
			for i, v := range src.Pix[y*src.Stride+x0 : y*src.Stride+x1] {
				copy(dst[i*4:i*4+4], palette[v][:])
			}
		}
	}
	return func(dst []byte, x0, x1, y int) {
		for x := x0; x < x1; x++ {
			c := color.NRGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
			d := dst[(x-x0)*4:][:4]
			d[0], d[1], d[2], d[3] = c.R, c.G, c.B, c.A
		}
	}
}

// build creates a w by h image and lets fill write each row.
func build(w, h int, fill func(row []byte, y int)) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	parallel(h, func(next func() (int, bool)) {
		for y, ok := next(); ok; y, ok = next() {
			fill(rowOf(dst, y), y)
		}
	})
	return dst
}

func size(img image.Image) (w, h int) {
	b := img.Bounds()
	return max(b.Dx(), 0), max(b.Dy(), 0)
}
