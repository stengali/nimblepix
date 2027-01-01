package imaging

import (
	"image"
	"image/color"
)

// resample filters img with separate horizontal and vertical contributions.
// A nil slice leaves that direction alone. Every output row is computed on its
// own: first the source rows are merged, then the merged row is filtered.
func resample(img image.Image, w, h int, xs, ys []span) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	switch src := img.(type) {
	case *image.YCbCr:
		if resampleYCbCr(dst, src, xs, ys) {
			return dst
		}
	case *image.Gray:
		resampleGray(dst, src, xs, ys)
		return dst
	case *image.RGBA:
		if src.Opaque() { // the same bytes as NRGBA
			resampleOpaque(dst, src.Pix, src.Stride, src.Rect, xs, ys)
			return dst
		}
	}
	src := asNRGBA(img)
	if src.Opaque() {
		resampleOpaque(dst, src.Pix, src.Stride, src.Rect, xs, ys)
	} else {
		resampleAlpha(dst, src, xs, ys)
	}
	return dst
}

// plane scales rows of samples that are size bytes wide.
type plane struct {
	pix    []byte
	stride int
	size   int
	srcW   int
	x, y   *table
}

func newPlane(pix []byte, stride, size, srcW, srcH int, xs, ys []span) *plane {
	p := &plane{pix: pix, stride: stride, size: size, srcW: srcW}
	if xs != nil {
		align := 4
		if size == 1 {
			align = 8
		}
		p.x = newTable(xs, srcW, align)
	}
	if ys != nil {
		p.y = newTable(ys, srcH, 2)
	}
	return p
}

// scratch returns the working memory that row needs.
func (p *plane) scratch() []byte { return make([]byte, p.srcW*p.size) }

func (p *plane) row(dst []byte, y int, tmp []byte) {
	n := p.srcW * p.size
	merged := tmp[:n]
	switch {
	case p.y == nil:
		merged = p.pix[y*p.stride:][:n]
	case p.x == nil:
		p.y.column(dst, p.pix, p.stride, y, n)
		return
	default:
		p.y.column(merged, p.pix, p.stride, y, n)
	}
	switch {
	case p.x == nil:
		copy(dst, merged)
	case p.size == 1:
		p.x.row1(dst, merged)
	default:
		p.x.row4(dst, merged)
	}
}

func resampleOpaque(dst *image.NRGBA, pix []byte, stride int, r image.Rectangle, xs, ys []span) {
	p := newPlane(pix, stride, 4, r.Dx(), r.Dy(), xs, ys)
	parallel(dst.Rect.Dy(), func(next func() (int, bool)) {
		tmp := p.scratch()
		for y, ok := next(); ok; y, ok = next() {
			row := rowOf(dst, y)
			p.row(row, y, tmp)
			for i := 3; i < len(row); i += 4 {
				row[i] = 255
			}
		}
	})
}

func resampleGray(dst *image.NRGBA, src *image.Gray, xs, ys []span) {
	p := newPlane(src.Pix, src.Stride, 1, src.Rect.Dx(), src.Rect.Dy(), xs, ys)
	parallel(dst.Rect.Dy(), func(next func() (int, bool)) {
		tmp, gray := p.scratch(), make([]byte, dst.Rect.Dx())
		for y, ok := next(); ok; y, ok = next() {
			p.row(gray, y, tmp)
			row := rowOf(dst, y)
			for x, v := range gray {
				d := row[x*4 : x*4+4 : x*4+4]
				d[0], d[1], d[2], d[3] = v, v, v, 255
			}
		}
	})
}

// resampleYCbCr scales the three planes of a JPEG photo as they are stored and
// converts only the output to RGB. That touches far fewer bytes than turning
// the whole photo into RGB first.
func resampleYCbCr(dst *image.NRGBA, src *image.YCbCr, xs, ys []span) bool {
	var dx, dy int
	switch src.SubsampleRatio {
	case image.YCbCrSubsampleRatio444:
		dx, dy = 1, 1
	case image.YCbCrSubsampleRatio422:
		dx, dy = 2, 1
	case image.YCbCrSubsampleRatio420:
		dx, dy = 2, 2
	case image.YCbCrSubsampleRatio440:
		dx, dy = 1, 2
	case image.YCbCrSubsampleRatio411:
		dx, dy = 4, 1
	case image.YCbCrSubsampleRatio410:
		dx, dy = 4, 2
	default:
		return false
	}
	r := src.Rect
	if r.Min.X < 0 || r.Min.Y < 0 {
		return false
	}
	w, h := r.Dx(), r.Dy()
	column := func(x int) int { return (r.Min.X+x)/dx - r.Min.X/dx }
	line := func(y int) int { return (r.Min.Y+y)/dy - r.Min.Y/dy }
	cw, ch := column(w-1)+1, line(h-1)+1

	// A subsampled plane must be expanded even where the size stays the same.
	cxs, cys := xs, ys
	if dx > 1 {
		if xs == nil {
			xs2 := identity(w)
			cxs = xs2
		}
		cxs = fold(cxs, column)
	}
	if dy > 1 {
		if ys == nil {
			cys = identity(h)
		}
		cys = fold(cys, line)
	}
	luma := newPlane(src.Y, src.YStride, 1, w, h, xs, ys)
	cb := newPlane(src.Cb, src.CStride, 1, cw, ch, cxs, cys)
	cr := *cb
	cr.pix = src.Cr

	parallel(dst.Rect.Dy(), func(next func() (int, bool)) {
		n := dst.Rect.Dx()
		tmp, buf := luma.scratch(), make([]byte, 3*n)
		yy, bb, rr := buf[:n], buf[n:2*n], buf[2*n:]
		for y, ok := next(); ok; y, ok = next() {
			luma.row(yy, y, tmp)
			cb.row(bb, y, tmp)
			cr.row(rr, y, tmp)
			ycbcrToNRGBA(rowOf(dst, y), yy, bb, rr)
		}
	})
	return true
}

func identity(n int) []span {
	s := make([]span, n)
	for i := range s {
		s[i] = span{i, []float64{1}}
	}
	return s
}

func ycbcrToNRGBA(dst, y, cb, cr []byte) {
	for x := range y {
		r, g, b := color.YCbCrToRGB(y[x], cb[x], cr[x])
		d := dst[x*4 : x*4+4 : x*4+4]
		d[0], d[1], d[2], d[3] = r, g, b, 255
	}
}

// resampleAlpha handles images with transparency. Colours are weighted by
// alpha, so that invisible pixels do not bleed into visible ones.
func resampleAlpha(dst, src *image.NRGBA, xs, ys []span) {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	if xs == nil {
		xs = identity(w)
	}
	if ys == nil {
		ys = identity(h)
	}
	parallel(dst.Rect.Dy(), func(next func() (int, bool)) {
		acc := make([]float32, w*4)
		for y, ok := next(); ok; y, ok = next() {
			clear(acc)
			for k, weight := range ys[y].w {
				addRow(acc, rowOf(src, ys[y].first+k), float32(weight))
			}
			for i := 0; i < len(acc); i += 4 {
				p := acc[i : i+4 : i+4]
				a := min(max(p[3], 0), 255)
				p[0] = min(max(p[0], 0), a*255)
				p[1] = min(max(p[1], 0), a*255)
				p[2] = min(max(p[2], 0), a*255)
				p[3] = a
			}
			row := rowOf(dst, y)
			for x, s := range xs {
				var r, g, b, a float32
				px := acc[s.first*4:][:len(s.w)*4]
				for k, v := range s.w {
					p, v := px[k*4:k*4+4:k*4+4], float32(v)
					r += p[0] * v
					g += p[1] * v
					b += p[2] * v
					a += p[3] * v
				}
				if a <= 0 {
					continue
				}
				d := row[x*4 : x*4+4 : x*4+4]
				d[0], d[1], d[2], d[3] = clamp8(r/a), clamp8(g/a), clamp8(b/a), clamp8(a)
			}
		}
	})
}

// addRow adds one row of pixels, multiplied by alpha and weight, to acc.
func addRow(acc []float32, row []byte, weight float32) {
	row = row[:len(acc)]
	for i := 0; i+4 <= len(acc); i += 4 {
		s, d := row[i:i+4:i+4], acc[i:i+4:i+4]
		if s[3] == 0 {
			continue
		}
		a := float32(s[3]) * weight
		d[0] += float32(s[0]) * a
		d[1] += float32(s[1]) * a
		d[2] += float32(s[2]) * a
		d[3] += a
	}
}

func clamp8[F float32 | float64](v F) uint8 {
	v += 0.5
	if !(v > 0) { // also catches NaN
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v)
}
