package nimblepix

import (
	"image"
	"image/color"
	"math"
)

// New creates an image filled with one colour.
func New(width, height int, fillColor color.Color) *image.NRGBA {
	if width <= 0 || height <= 0 {
		return &image.NRGBA{}
	}
	c := color.NRGBAModel.Convert(fillColor).(color.NRGBA)
	return build(width, height, func(row []byte, _ int) {
		for i := 0; i < len(row); i += 4 {
			row[i], row[i+1], row[i+2], row[i+3] = c.R, c.G, c.B, c.A
		}
	})
}

// Clone copies any image into a new NRGBA image that starts at (0, 0).
func Clone(img image.Image) *image.NRGBA {
	w, h := size(img)
	read := rowReader(img)
	return build(w, h, func(row []byte, y int) { read(row, 0, w, y) })
}

// Anchor names the part of an image that stays when the rest is cut off.
type Anchor int

// The nine anchors.
const (
	Center Anchor = iota
	TopLeft
	Top
	TopRight
	Left
	Right
	BottomLeft
	Bottom
	BottomRight
)

// anchored places a w by h rectangle inside b.
func anchored(b image.Rectangle, w, h int, anchor Anchor) image.Rectangle {
	x, y := b.Min.X+(b.Dx()-w)/2, b.Min.Y+(b.Dy()-h)/2
	switch anchor {
	case TopLeft, Left, BottomLeft:
		x = b.Min.X
	case TopRight, Right, BottomRight:
		x = b.Max.X - w
	}
	switch anchor {
	case TopLeft, Top, TopRight:
		y = b.Min.Y
	case BottomLeft, Bottom, BottomRight:
		y = b.Max.Y - h
	}
	return image.Rectangle{Min: image.Pt(x, y), Max: image.Pt(x+w, y+h)}
}

// Crop copies the part of img that lies inside rect.
func Crop(img image.Image, rect image.Rectangle) *image.NRGBA {
	r := rect.Intersect(img.Bounds()).Sub(img.Bounds().Min)
	if r.Empty() {
		return &image.NRGBA{}
	}
	read := rowReader(img)
	return build(r.Dx(), r.Dy(), func(row []byte, y int) {
		read(row, r.Min.X, r.Max.X, r.Min.Y+y)
	})
}

// CropAnchor cuts img to width by height, keeping the part at the anchor.
func CropAnchor(img image.Image, width, height int, anchor Anchor) *image.NRGBA {
	if width <= 0 || height <= 0 {
		return &image.NRGBA{}
	}
	return Crop(img, anchored(img.Bounds(), width, height, anchor))
}

// CropCenter cuts img to width by height, keeping the middle.
func CropCenter(img image.Image, width, height int) *image.NRGBA {
	return CropAnchor(img, width, height, Center)
}

// Paste copies img onto a copy of background, with its corner at pos.
func Paste(background, img image.Image, pos image.Point) *image.NRGBA {
	return compose(background, img, pos, func(dst, src []byte) { copy(dst, src) })
}

// PasteCenter pastes img onto the middle of background.
func PasteCenter(background, img image.Image) *image.NRGBA {
	return Paste(background, img, centered(background, img))
}

// Overlay draws img onto a copy of background, with its corner at pos.
// Opacity runs from 0, which leaves the background as it is, to 1.
func Overlay(background, img image.Image, pos image.Point, opacity float64) *image.NRGBA {
	opacity = math.Min(math.Max(opacity, 0), 1)
	return compose(background, img, pos, func(dst, src []byte) {
		for i := 0; i+4 <= len(src); i += 4 {
			s, d := src[i:i+4:i+4], dst[i:i+4:i+4]
			top := opacity * float64(s[3]) / 255
			under := (1 - top) * float64(d[3]) / 255
			alpha := top + under
			if alpha == 0 {
				continue
			}
			for c := 0; c < 3; c++ {
				d[c] = uint8((float64(d[c])*under + float64(s[c])*top) / alpha)
			}
			d[3] = uint8(math.Min(alpha*255, 255))
		}
	})
}

// OverlayCenter overlays img on the middle of background.
func OverlayCenter(background, img image.Image, opacity float64) *image.NRGBA {
	return Overlay(background, img, centered(background, img), opacity)
}

func centered(background, img image.Image) image.Point {
	b, size := background.Bounds(), img.Bounds().Size()
	return image.Pt(b.Min.X+b.Dx()/2-size.X/2, b.Min.Y+b.Dy()/2-size.Y/2)
}

// compose merges the rows of img into a copy of background.
func compose(background, img image.Image, pos image.Point, merge func(dst, src []byte)) *image.NRGBA {
	dst := Clone(background)
	pos = pos.Sub(background.Bounds().Min)
	area := image.Rectangle{Min: pos, Max: pos.Add(img.Bounds().Size())}.Intersect(dst.Rect)
	if area.Empty() {
		return dst
	}
	read := rowReader(img)
	parallel(area.Dy(), func(next func() (int, bool)) {
		buf := make([]byte, area.Dx()*4)
		for i, ok := next(); ok; i, ok = next() {
			y := area.Min.Y + i
			read(buf, area.Min.X-pos.X, area.Max.X-pos.X, y-pos.Y)
			merge(rowOf(dst, y)[area.Min.X*4:area.Max.X*4], buf)
		}
	})
	return dst
}
