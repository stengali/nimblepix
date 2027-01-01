package imaging

import "math"

// span lists the source samples that contribute to one output sample.
type span struct {
	first int
	w     []float64
}

// filterSpans computes the contributions for scaling src samples to dst.
// When shrinking, the filter is stretched so that no source sample is skipped.
func filterSpans(dst, src int, f ResampleFilter) []span {
	step := float64(src) / float64(dst)
	stretch := math.Max(step, 1)
	radius := math.Ceil(stretch * f.Support)
	spans := make([]span, dst)
	for i := range spans {
		center := (float64(i)+0.5)*step - 0.5
		lo := max(int(math.Ceil(center-radius)), 0)
		hi := min(int(math.Floor(center+radius)), src-1)
		w := make([]float64, 0, max(hi-lo+1, 0))
		for u := lo; u <= hi; u++ {
			w = append(w, f.Kernel((float64(u)-center)/stretch))
		}
		spans[i] = normalized(lo, w)
	}
	return spans
}

// normalized drops zero weights at both ends and scales the rest to sum to 1.
func normalized(first int, w []float64) span {
	for len(w) > 0 && w[0] == 0 {
		w, first = w[1:], first+1
	}
	for len(w) > 0 && w[len(w)-1] == 0 {
		w = w[:len(w)-1]
	}
	sum := 0.0
	for _, v := range w {
		sum += v
	}
	if sum != 0 {
		for i := range w {
			w[i] /= sum
		}
	}
	if len(w) == 0 {
		first = 0
	}
	return span{first, w}
}

// fold merges the weights of source samples that share one stored sample, as
// the columns and rows of a subsampled colour plane do. index must not
// decrease. The result equals filtering the plane after repeating its samples.
func fold(spans []span, index func(int) int) []span {
	out := make([]span, len(spans))
	for i, s := range spans {
		if len(s.w) == 0 {
			continue
		}
		first := index(s.first)
		w := make([]float64, index(s.first+len(s.w)-1)-first+1)
		for k, v := range s.w {
			w[index(s.first+k)-first] += v
		}
		out[i] = span{first, w}
	}
	return out
}

// table holds the same contributions as fixed-point numbers, with an equal
// number of taps for every output sample.
type table struct {
	taps   int
	shift  int
	starts []int32
	w      []int16
	simd   bool
}

// newTable converts spans over src samples. Taps are padded with zero weights
// to a multiple of align, which the vector kernels need, when src has room.
func newTable(spans []span, src, align int) *table {
	longest, peak, total := 1, 1e-9, 1.0
	for _, s := range spans {
		longest = max(longest, len(s.w))
		sum := 0.0
		for _, v := range s.w {
			peak = math.Max(peak, math.Abs(v))
			sum += math.Abs(v)
		}
		total = math.Max(total, sum)
	}
	// The most precision that fits: weights in 16 bits, sums in 32.
	shift := 21
	for shift > 1 && (peak*float64(int(1)<<shift) > 32000 || total*255*float64(int(1)<<shift) > 1<<30) {
		shift--
	}

	t := &table{taps: (longest + align - 1) / align * align, shift: shift, simd: useSIMD}
	if t.taps > src {
		t.taps, t.simd = min(longest, src), false
	}
	t.starts = make([]int32, len(spans))
	t.w = make([]int16, len(spans)*t.taps)
	one := float64(int(1) << shift)
	for i, s := range spans {
		if len(s.w) == 0 {
			continue
		}
		start := min(s.first, src-t.taps)
		t.starts[i] = int32(start)
		row := t.w[i*t.taps:][:t.taps][s.first-start:]
		sum, exact, big := 0, 0.0, 0
		for k, v := range s.w {
			q := math.Round(math.Max(-32000, math.Min(32000, v*one)))
			row[k] = int16(q)
			sum += int(q)
			exact += v
			if v > s.w[big] {
				big = k
			}
		}
		// Make the rounded weights add up exactly, so flat areas stay flat.
		if fix := int(math.Round(exact*one)) - sum; fix >= -700 && fix <= 700 {
			row[big] += int16(fix)
		}
	}
	return t
}

func clampFixed(v int32, shift int) uint8 {
	v >>= shift
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v)
}

// column filters n bytes of output row i out of the rows stored in pix.
func (t *table) column(dst, pix []byte, stride, i, n int) {
	if n == 0 {
		return
	}
	start := int(t.starts[i])
	w := t.w[i*t.taps:][:t.taps]
	pix = pix[start*stride:]
	pix = pix[:(t.taps-1)*stride+n]
	dst = dst[:n]
	if t.simd && n >= 32 {
		whole := n &^ 31
		vertAVX2(&dst[0], &pix[0], stride, &w[0], t.taps/2, whole, t.shift)
		if whole < n {
			vertAVX2(&dst[n-32], &pix[n-32], stride, &w[0], t.taps/2, 32, t.shift)
		}
		return
	}
	round := int32(1) << (t.shift - 1)
	for x := range dst {
		acc, p := round, x
		for _, v := range w {
			acc += int32(pix[p]) * int32(v)
			p += stride
		}
		dst[x] = clampFixed(acc, t.shift)
	}
}

// row1 filters one row of single bytes, row4 one row of four-byte pixels.
func (t *table) row1(dst, src []byte) {
	dst = dst[:len(t.starts)]
	if t.simd {
		horiz1AVX2(&dst[0], &src[0], &t.starts[0], &t.w[0], t.taps, len(dst), t.shift)
		return
	}
	round := int32(1) << (t.shift - 1)
	for i, start := range t.starts {
		acc := round
		w := t.w[i*t.taps:][:t.taps]
		s := src[start:][:len(w)]
		for k, v := range w {
			acc += int32(s[k]) * int32(v)
		}
		dst[i] = clampFixed(acc, t.shift)
	}
}

func (t *table) row4(dst, src []byte) {
	dst = dst[:4*len(t.starts)]
	if t.simd {
		horiz4AVX2(&dst[0], &src[0], &t.starts[0], &t.w[0], t.taps, len(t.starts), t.shift)
		return
	}
	round := int32(1) << (t.shift - 1)
	for i, start := range t.starts {
		r, g, b, a := round, round, round, round
		w := t.w[i*t.taps:][:t.taps]
		s := src[int(start)*4:][:len(w)*4]
		for k, v := range w {
			p := s[k*4 : k*4+4 : k*4+4]
			r += int32(p[0]) * int32(v)
			g += int32(p[1]) * int32(v)
			b += int32(p[2]) * int32(v)
			a += int32(p[3]) * int32(v)
		}
		d := dst[i*4 : i*4+4 : i*4+4]
		d[0] = clampFixed(r, t.shift)
		d[1] = clampFixed(g, t.shift)
		d[2] = clampFixed(b, t.shift)
		d[3] = clampFixed(a, t.shift)
	}
}
