package nimblepix

import "image"

// floatTable holds contributions as an even number of float32 taps for every
// output pixel.
type floatTable struct {
	taps   int
	starts []int32
	w      []float32
	simd   bool
}

func newFloatTable(spans []span, src int) *floatTable {
	longest := 1
	for _, s := range spans {
		longest = max(longest, len(s.w))
	}
	t := &floatTable{taps: (longest + 1) &^ 1, simd: useSIMD}
	if t.taps > src {
		t.taps, t.simd = src, false
	}
	t.starts = make([]int32, len(spans))
	t.w = make([]float32, len(spans)*t.taps)
	for i, s := range spans {
		start := min(s.first, src-t.taps)
		t.starts[i] = int32(start)
		for k, v := range s.w {
			t.w[i*t.taps+s.first-start+k] = float32(v)
		}
	}
	return t
}

// row filters pixels of four float32 values. Even and odd taps are added up
// apart, and products are rounded before adding, as the vector code does.
func (t *floatTable) row(dst, acc []float32) {
	dst = dst[:4*len(t.starts)]
	if t.simd {
		horizFASM(&dst[0], &acc[0], &t.starts[0], &t.w[0], t.taps/2, len(t.starts))
		return
	}
	for i, start := range t.starts {
		var sum [2][4]float32
		px := acc[int(start)*4:][:t.taps*4]
		for k, v := range t.w[i*t.taps:][:t.taps] {
			p, s := px[k*4:k*4+4:k*4+4], &sum[k&1]
			s[0] += float32(p[0] * v)
			s[1] += float32(p[1] * v)
			s[2] += float32(p[2] * v)
			s[3] += float32(p[3] * v)
		}
		for c := range 4 {
			dst[i*4+c] = sum[0][c] + sum[1][c]
		}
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
	table := newFloatTable(xs, w)
	// Work on this many pixels at a time, so that the sums stay in the
	// fastest cache.
	const block = 512
	parallel(dst.Rect.Dy(), func(next func() (int, bool)) {
		acc, out := make([]float32, w*4), make([]float32, len(xs)*4)
		for y, ok := next(); ok; y, ok = next() {
			clear(acc)
			for x := 0; x < w; x += block {
				end := min(x+block, w)
				part := acc[x*4 : end*4]
				for k, weight := range ys[y].w {
					addPremultiplied(part, rowOf(src, ys[y].first+k)[x*4:end*4], float32(weight))
				}
				limit(part)
			}
			table.row(out, acc)
			row := rowOf(dst, y)
			for i := 0; i+4 <= len(row); i += 4 {
				p, d := out[i:i+4:i+4], row[i:i+4:i+4]
				if a := p[3]; a > 0 {
					d[0], d[1], d[2], d[3] = clamp8(p[0]/a), clamp8(p[1]/a), clamp8(p[2]/a), clamp8(a)
				}
			}
		}
	})
}

// addPremultiplied adds a row of pixels, multiplied by alpha and weight.
func addPremultiplied(acc []float32, row []byte, weight float32) {
	row = row[:len(acc)]
	if useSIMD {
		if n := len(acc) / 4 &^ 1; n > 0 {
			premulASM(&acc[0], &row[0], weight, n)
			acc, row = acc[n*4:], row[n*4:]
		}
	}
	for i := 0; i+4 <= len(acc); i += 4 {
		s, d := row[i:i+4:i+4], acc[i:i+4:i+4]
		a := float32(float32(s[3]) * weight)
		d[0] += float32(float32(s[0]) * a)
		d[1] += float32(float32(s[1]) * a)
		d[2] += float32(float32(s[2]) * a)
		d[3] += a
	}
}

// limit brings sums that sharp filters push too far back to possible colours.
func limit(acc []float32) {
	if useSIMD && len(acc) >= 4 {
		limitASM(&acc[0], len(acc)/4)
		return
	}
	for i := 0; i+4 <= len(acc); i += 4 {
		p := acc[i : i+4 : i+4]
		a := min(max(p[3], 0), 255)
		top := float32(a * 255)
		p[0] = min(max(p[0], 0), top)
		p[1] = min(max(p[1], 0), top)
		p[2] = min(max(p[2], 0), top)
		p[3] = a
	}
}
