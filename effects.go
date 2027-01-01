package nimblepix

import (
	"image"
	"math"
)

// Blur softens img with a Gaussian of the given sigma, in pixels.
func Blur(img image.Image, sigma float64) *image.NRGBA {
	w, h := size(img)
	if !(sigma > 0) || w == 0 || h == 0 {
		return Clone(img)
	}
	return resample(img, w, h, gaussianSpans(w, sigma), gaussianSpans(h, sigma))
}

func gaussianSpans(n int, sigma float64) []span {
	radius := int(math.Ceil(math.Min(sigma*3, float64(n))))
	kernel := make([]float64, radius+1)
	for i := range kernel {
		kernel[i] = math.Exp(-float64(i*i) / (2 * sigma * sigma))
	}
	spans := make([]span, n)
	for i := range spans {
		lo, hi := max(i-radius, 0), min(i+radius, n-1)
		w := make([]float64, 0, hi-lo+1)
		for u := lo; u <= hi; u++ {
			w = append(w, kernel[max(u-i, i-u)])
		}
		spans[i] = normalized(lo, w)
	}
	return spans
}

// Sharpen makes edges stand out. Sigma says how wide the edges are, in pixels.
func Sharpen(img image.Image, sigma float64) *image.NRGBA {
	if !(sigma > 0) {
		return Clone(img)
	}
	w, _ := size(img)
	read := rowReader(img)
	dst := Blur(img, sigma)
	parallel(dst.Rect.Dy(), func(next func() (int, bool)) {
		row := make([]byte, w*4)
		for y, ok := next(); ok; y, ok = next() {
			read(row, 0, w, y)
			out := rowOf(dst, y)
			for i, v := range row {
				out[i] = uint8(min(max(2*int(v)-int(out[i]), 0), 255))
			}
		}
	})
	return dst
}

// ConvolveOptions changes how Convolve3x3 and Convolve5x5 work.
type ConvolveOptions struct {
	// Normalize scales the kernel so that it does not change the brightness.
	Normalize bool
	// Abs uses the absolute value of each result.
	Abs bool
	// Bias is added to each result.
	Bias int
}

// Convolve3x3 applies a 3 by 3 kernel, given row by row. Options may be nil.
func Convolve3x3(img image.Image, kernel [9]float64, options *ConvolveOptions) *image.NRGBA {
	return convolve(img, kernel[:], 3, options)
}

// Convolve5x5 applies a 5 by 5 kernel, given row by row. Options may be nil.
func Convolve5x5(img image.Image, kernel [25]float64, options *ConvolveOptions) *image.NRGBA {
	return convolve(img, kernel[:], 5, options)
}

func convolve(img image.Image, kernel []float64, n int, options *ConvolveOptions) *image.NRGBA {
	w, h := size(img)
	if w == 0 || h == 0 {
		return &image.NRGBA{}
	}
	var opt ConvolveOptions
	if options != nil {
		opt = *options
	}
	if opt.Normalize {
		sum, positive := 0.0, 0.0
		for _, v := range kernel {
			sum += v
			positive += math.Max(v, 0)
		}
		if sum == 0 {
			sum = positive
		}
		if sum != 0 {
			for i := range kernel {
				kernel[i] /= sum
			}
		}
	}
	src := asNRGBA(img)
	return build(w, h, func(row []byte, y int) {
		// Pixels past the edge repeat the pixel on the edge.
		lines := make([][]byte, n)
		for i := range lines {
			lines[i] = rowOf(src, min(max(y+i-n/2, 0), h-1))
		}
		for x := 0; x < w; x++ {
			var sum [3]float64
			for i, k := range kernel {
				if k == 0 {
					continue
				}
				at := min(max(x+i%n-n/2, 0), w-1) * 4
				p := lines[i/n][at : at+4 : at+4]
				sum[0] += float64(p[0]) * k
				sum[1] += float64(p[1]) * k
				sum[2] += float64(p[2]) * k
			}
			d := row[x*4 : x*4+4 : x*4+4]
			for c, v := range sum {
				if opt.Abs {
					v = math.Abs(v)
				}
				d[c] = clamp8(v + float64(opt.Bias))
			}
			d[3] = lines[n/2][x*4+3]
		}
	})
}
