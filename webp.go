package nimblepix

import (
	"bufio"
	"image"
	"io"

	"golang.org/x/image/webp"
)

// decodeWebP reads a WebP picture, the first one of an animation. Lossy ones store brightness from 16 to 235
// and colour from 16 to 240, as video does. The webp package returns these
// numbers as they are, in an image type where they mean a range from 0 to 255,
// so that black comes out as dark grey and white as light grey. This sets it
// right.
func decodeWebP(r io.Reader) (image.Image, error) {
	br := bufio.NewReader(r)
	if isAnimation(br) {
		// The caller has checked the size if there is a limit.
		frame, err := (&webpAnimation{r: br}).next()
		if err != nil {
			return nil, noEOF(err)
		}
		return frame.Image, nil
	}
	img, err := webp.Decode(br)
	if err != nil {
		return nil, err
	}
	if img.Bounds().Empty() {
		return nil, errWebP
	}
	var m *image.YCbCr
	switch src := img.(type) {
	case *image.YCbCr:
		m = src
	case *image.NYCbCrA:
		m = &src.YCbCr
	default:
		return img, nil
	}
	parallel(3, func(next func() (int, bool)) {
		for i, ok := next(); ok; i, ok = next() {
			table, pix := &fullColour, [3][]uint8{m.Y, m.Cb, m.Cr}[i]
			if i == 0 {
				table = &fullBrightness
			}
			for j, v := range pix {
				pix[j] = table[v]
			}
		}
	})
	return img, nil
}

var fullBrightness, fullColour = func() (y, c [256]uint8) {
	for i := range 256 {
		y[i] = uint8(min(max(((i-16)*255+109)/219, 0), 255))
		// 128 is the middle, which means no colour.
		c[i] = uint8(min(max(((i-128)*510+128*448+224)/448, 0), 255))
	}
	return y, c
}()
