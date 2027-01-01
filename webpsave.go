package nimblepix

import (
	"fmt"
	"image"
	"io"

	"github.com/gen2brain/vpx/webp"
)

// maxWebP is the largest width and height that the WebP format can hold.
const maxWebP = 16383

func encodeWebP(w io.Writer, img image.Image, opts webp.EncodeOptions) error {
	size := img.Bounds().Size()
	if size.X < 1 || size.Y < 1 || size.X > maxWebP || size.Y > maxWebP {
		return fmt.Errorf("nimblepix: WebP can't hold %d by %d pixels, only 1 to %d each way", size.X, size.Y, maxWebP)
	}
	// Exact also keeps the colours of invisible pixels, as PNG does.
	opts.Exact = opts.Lossless
	src := asNRGBA(img)
	return webp.Encode(w, &image.NRGBA{Pix: src.Pix, Stride: src.Stride, Rect: image.Rectangle{Max: size}}, opts)
}
