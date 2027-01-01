package nimblepix

import (
	"image"
	"image/color"
	"math"
	"sync"
)

// edit copies img and lets change modify each row.
func edit(img image.Image, change func(row []byte)) *image.NRGBA {
	w, h := size(img)
	read := rowReader(img)
	return build(w, h, func(row []byte, y int) {
		read(row, 0, w, y)
		change(row)
	})
}

func luminance(p []byte) float64 {
	return 0.299*float64(p[0]) + 0.587*float64(p[1]) + 0.114*float64(p[2])
}

// Grayscale removes the colour from img.
func Grayscale(img image.Image) *image.NRGBA {
	return edit(img, func(row []byte) {
		for i := 0; i+4 <= len(row); i += 4 {
			p := row[i : i+4 : i+4]
			v := uint8(luminance(p) + 0.5)
			p[0], p[1], p[2] = v, v, v
		}
	})
}

// Invert makes a negative of img.
func Invert(img image.Image) *image.NRGBA {
	return edit(img, func(row []byte) {
		for i := 0; i+4 <= len(row); i += 4 {
			p := row[i : i+4 : i+4]
			p[0], p[1], p[2] = ^p[0], ^p[1], ^p[2]
		}
	})
}

// AdjustFunc changes every pixel with fn. Several goroutines call fn at once.
func AdjustFunc(img image.Image, fn func(c color.NRGBA) color.NRGBA) *image.NRGBA {
	return edit(img, func(row []byte) {
		for i := 0; i+4 <= len(row); i += 4 {
			p := row[i : i+4 : i+4]
			c := fn(color.NRGBA{R: p[0], G: p[1], B: p[2], A: p[3]})
			p[0], p[1], p[2], p[3] = c.R, c.G, c.B, c.A
		}
	})
}

// curve maps each colour value, given and returned as 0 to 1, through f.
func curve(img image.Image, f func(float64) float64) *image.NRGBA {
	var lut [256]uint8
	for i := range lut {
		lut[i] = clamp8(f(float64(i)/255) * 255)
	}
	return edit(img, func(row []byte) {
		for i := 0; i+4 <= len(row); i += 4 {
			p := row[i : i+4 : i+4]
			p[0], p[1], p[2] = lut[p[0]], lut[p[1]], lut[p[2]]
		}
	})
}

func percent(p float64) float64 { return math.Min(math.Max(p, -100), 100) / 100 }

// AdjustBrightness lightens or darkens img. Percentage runs from -100, all
// black, to 100, all white.
func AdjustBrightness(img image.Image, percentage float64) *image.NRGBA {
	shift := percent(percentage)
	return curve(img, func(v float64) float64 { return v + shift })
}

// AdjustContrast changes the contrast. Percentage runs from -100, all gray,
// to 100, only black and white.
func AdjustContrast(img image.Image, percentage float64) *image.NRGBA {
	p := percent(percentage)
	gain := 1 + p
	if p > 0 {
		gain = 1 / (1 - p) // +Inf at 100
	}
	return curve(img, func(v float64) float64 { return 0.5 + (v-0.5)*gain })
}

// AdjustGamma applies a gamma curve. Values below 1 darken, above 1 lighten.
func AdjustGamma(img image.Image, gamma float64) *image.NRGBA {
	e := 1 / math.Max(gamma, 0.0001)
	return curve(img, func(v float64) float64 { return math.Pow(v, e) })
}

// AdjustSigmoid changes the contrast around midpoint, which runs from 0 to 1,
// while keeping detail in highlights and shadows. A positive factor raises
// the contrast and a negative one lowers it.
func AdjustSigmoid(img image.Image, midpoint, factor float64) *image.NRGBA {
	if factor == 0 {
		return Clone(img)
	}
	mid, slope := math.Min(math.Max(midpoint, 0), 1), math.Abs(factor)
	s := func(v float64) float64 { return 1 / (1 + math.Exp(slope*(mid-v))) }
	lo, hi := s(0), s(1)
	if factor > 0 {
		return curve(img, func(v float64) float64 { return (s(v) - lo) / (hi - lo) })
	}
	return curve(img, func(v float64) float64 {
		const edge = 1e-6
		y := math.Min(math.Max(lo+(hi-lo)*v, edge), 1-edge)
		return mid - math.Log(1/y-1)/slope
	})
}

// AdjustSaturation changes how strong the colours are. Percentage runs from
// -100, gray, to 100, doubled.
func AdjustSaturation(img image.Image, percentage float64) *image.NRGBA {
	gain := 1 + percent(percentage)
	if gain == 1 {
		return Clone(img)
	}
	return AdjustFunc(img, func(c color.NRGBA) color.NRGBA {
		h, s, l := toHSL(c)
		return fromHSL(h, math.Min(s*gain, 1), l, c.A)
	})
}

// AdjustHue moves all colours around the colour wheel by shift degrees.
func AdjustHue(img image.Image, shift float64) *image.NRGBA {
	turn := math.Mod(shift, 360) / 360
	if turn == 0 {
		return Clone(img)
	}
	return AdjustFunc(img, func(c color.NRGBA) color.NRGBA {
		h, s, l := toHSL(c)
		h += turn
		return fromHSL(h-math.Floor(h), s, l, c.A)
	})
}

// toHSL returns hue, saturation and lightness, all from 0 to 1.
func toHSL(c color.NRGBA) (h, s, l float64) {
	r, g, b := float64(c.R)/255, float64(c.G)/255, float64(c.B)/255
	hi, lo := max(r, g, b), min(r, g, b)
	l = (hi + lo) / 2
	d := hi - lo
	if d == 0 {
		return 0, 0, l
	}
	s = d / (1 - math.Abs(2*l-1))
	switch hi {
	case r:
		h = (g - b) / d
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	h /= 6
	return h - math.Floor(h), s, l
}

func fromHSL(h, s, l float64, a uint8) color.NRGBA {
	reach := s * math.Min(l, 1-l)
	channel := func(n float64) uint8 {
		k := math.Mod(n+h*12, 12)
		return clamp8((l - reach*math.Max(-1, min(k-3, 9-k, 1))) * 255)
	}
	return color.NRGBA{R: channel(0), G: channel(8), B: channel(4), A: a}
}

// Histogram returns, for each of the 256 levels of brightness, the share of
// pixels that have it.
func Histogram(img image.Image) [256]float64 {
	var total [256]float64
	w, h := size(img)
	if w == 0 || h == 0 {
		return total
	}
	read := rowReader(img)
	var mu sync.Mutex
	parallel(h, func(next func() (int, bool)) {
		var counts [256]int
		row := make([]byte, w*4)
		for y, ok := next(); ok; y, ok = next() {
			read(row, 0, w, y)
			for i := 0; i+4 <= len(row); i += 4 {
				counts[uint8(luminance(row[i:i+4])+0.5)]++
			}
		}
		mu.Lock()
		defer mu.Unlock()
		for i, n := range counts {
			total[i] += float64(n)
		}
	})
	for i := range total {
		total[i] /= float64(w * h)
	}
	return total
}
