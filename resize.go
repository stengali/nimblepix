package nimblepix

import (
	"image"
	"math"
)

// Resize scales img to width by height pixels. If one of them is zero, it is
// chosen to keep the shape of the image. The result is an empty image if a
// size is negative, if both are zero, or if img is empty.
func Resize(img image.Image, width, height int, filter ResampleFilter) *image.NRGBA {
	w, h := size(img)
	if width < 0 || height < 0 || width == 0 && height == 0 || w == 0 || h == 0 {
		return &image.NRGBA{}
	}
	if width == 0 {
		width = scaled(height, w, h)
	}
	if height == 0 {
		height = scaled(width, h, w)
	}
	if width == w && height == h {
		return Clone(img)
	}
	if filter.Support <= 0 || filter.Kernel == nil {
		return nearest(img, width, height)
	}
	var xs, ys []span
	if width != w {
		xs = filterSpans(width, w, filter)
	}
	if height != h {
		ys = filterSpans(height, h, filter)
	}
	return resample(img, width, height, xs, ys)
}

// scaled returns n*a/b, rounded, but at least 1.
func scaled(n, a, b int) int {
	return max(1, int(math.Floor(float64(n)*float64(a)/float64(b)+0.5)))
}

func nearest(img image.Image, width, height int) *image.NRGBA {
	w, h := size(img)
	stepX, stepY := float64(w)/float64(width), float64(h)/float64(height)
	columns := make([]int, width)
	for x := range columns {
		columns[x] = min(int((float64(x)+0.5)*stepX), w-1)
	}
	var read func(dst []byte, x0, x1, y int)
	if width >= w || height >= h {
		img = asNRGBA(img) // pixels are read more than once
	}
	read = rowReader(img)
	return build(width, height, func(row []byte, y int) {
		from := min(int((float64(y)+0.5)*stepY), h-1)
		for x, c := range columns {
			read(row[x*4:x*4+4], c, c+1, from)
		}
	})
}

// Fit shrinks img, keeping its shape, until it is no larger than width by
// height. An image that already fits is copied unchanged.
func Fit(img image.Image, width, height int, filter ResampleFilter) *image.NRGBA {
	w, h := size(img)
	if width <= 0 || height <= 0 || w == 0 || h == 0 {
		return &image.NRGBA{}
	}
	if w <= width && h <= height {
		return Clone(img)
	}
	shape := float64(w) / float64(h)
	if shape > float64(width)/float64(height) {
		height = int(float64(width) / shape)
	} else {
		width = int(float64(height) * shape)
	}
	// A very long or very tall image can round to zero; Resize then picks 1.
	return Resize(img, width, height, filter)
}

// Fill scales img to cover width by height and cuts off what sticks out. The
// anchor says which part of the image to keep.
func Fill(img image.Image, width, height int, anchor Anchor, filter ResampleFilter) *image.NRGBA {
	w, h := size(img)
	if width <= 0 || height <= 0 || w == 0 || h == 0 {
		return &image.NRGBA{}
	}
	if w == width && h == height {
		return Clone(img)
	}
	wider := float64(w)/float64(h) >= float64(width)/float64(height)
	if w < 100 || h < 100 {
		// Whole source pixels are too coarse to cut on in a small image, so
		// scale first.
		if wider {
			img = Resize(img, 0, height, filter)
		} else {
			img = Resize(img, width, 0, filter)
		}
		return CropAnchor(img, width, height, anchor)
	}
	cutW, cutH := w, h
	if wider {
		cutW = int(math.Max(1, float64(h)*float64(width)/float64(height)) + 0.5)
	} else {
		cutH = int(math.Max(1, float64(w)*float64(height)/float64(width)) + 0.5)
	}
	r := anchored(img.Bounds(), cutW, cutH, anchor).Intersect(img.Bounds())
	return Resize(view(img, r), width, height, filter)
}

// view returns the part of img inside r, without copying pixels if possible.
func view(img image.Image, r image.Rectangle) image.Image {
	switch src := img.(type) {
	case *image.NRGBA:
		return src.SubImage(r)
	case *image.RGBA:
		return src.SubImage(r)
	case *image.YCbCr:
		return src.SubImage(r)
	case *image.Gray:
		return src.SubImage(r)
	case *image.Paletted:
		return src.SubImage(r)
	}
	return Crop(img, r)
}

// Thumbnail is Fill with the middle of the image kept.
func Thumbnail(img image.Image, width, height int, filter ResampleFilter) *image.NRGBA {
	return Fill(img, width, height, Center, filter)
}
