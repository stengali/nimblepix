// Package compare checks the results against github.com/disintegration/imaging.
// It is a separate module so that the library does not depend on the original.
package compare

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"math/rand/v2"
	"testing"

	old "github.com/disintegration/imaging"
	ours "github.com/stengali/nimblepix"
)

// picture draws smooth shapes, hard edges and a little noise.
func picture(w, h int, alpha bool) *image.NRGBA {
	rng := rand.New(rand.NewPCG(3, 4))
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.NRGBA{uint8(x * 255 / w), uint8(y * 255 / h), uint8(127 + 120*math.Sin(float64(x*y)/900)), 255}
			if (x/17+y/23)%5 == 0 {
				c.R, c.G = 250, 10
			}
			c.B ^= uint8(rng.Uint32() & 7)
			if alpha {
				c.A = uint8(x * 255 / w)
				if y > h*3/4 {
					c.A = 0
				}
			}
			m.SetNRGBA(x, y, c)
		}
	}
	return m
}

func sources(w, h int) map[string]image.Image {
	p := picture(w, h, false)
	out := map[string]image.Image{"opaque": p, "alpha": picture(w, h, true)}
	var b bytes.Buffer
	jpeg.Encode(&b, p, nil)
	out["photo"], _ = jpeg.Decode(&b)
	g := image.NewGray(p.Rect)
	r := image.NewRGBA(p.Rect)
	pal := image.NewPaletted(p.Rect, color.Palette{color.Black, color.White, color.NRGBA{200, 30, 30, 255}, color.Transparent})
	n64 := image.NewNRGBA64(p.Rect)
	for y := range h {
		for x := range w {
			g.Set(x, y, p.At(x, y))
			r.Set(x, y, out["alpha"].At(x, y))
			n64.Set(x, y, p.At(x, y))
			pal.SetColorIndex(x, y, uint8((x/9+y/7)%4))
		}
	}
	out["gray"], out["rgba"], out["palette"], out["16bit"] = g, r, pal, n64
	out["cut"] = out["photo"].(*image.YCbCr).SubImage(image.Rect(7, 9, w-4, h-3))
	return out
}

// difference returns the largest and the average difference in the colours as
// they appear on screen, where transparent pixels have no colour.
func difference(t *testing.T, a, b *image.NRGBA) (int, float64) {
	if a.Rect != b.Rect {
		t.Fatalf("sizes differ: original %v, ours %v", a.Rect, b.Rect)
	}
	worst, sum := 0, 0
	for i := 0; i < len(a.Pix); i += 4 {
		for c := range 4 {
			x, y := int(a.Pix[i+c]), int(b.Pix[i+c])
			if c < 3 {
				x, y = x*int(a.Pix[i+3])/255, y*int(b.Pix[i+3])/255
			}
			d := max(x-y, y-x)
			worst, sum = max(worst, d), sum+d
		}
	}
	return worst, float64(sum) / float64(max(len(a.Pix), 1))
}

func TestSamePictures(t *testing.T) {
	type op struct {
		name string
		old  func(image.Image) *image.NRGBA
		new  func(image.Image) *image.NRGBA
		max  int     // largest difference allowed in one pixel
		avg  float64 // and on average
	}
	var ops []op
	add := func(name string, max int, avg float64, o, n func(image.Image) *image.NRGBA) {
		ops = append(ops, op{name, o, n, max, avg})
	}
	type pair struct {
		name string
		o    old.ResampleFilter
		n    ours.ResampleFilter
	}
	filters := []pair{{"nearest", old.NearestNeighbor, ours.NearestNeighbor}, {"box", old.Box, ours.Box}, {"linear", old.Linear, ours.Linear},
		{"hermite", old.Hermite, ours.Hermite}, {"mitchell", old.MitchellNetravali, ours.MitchellNetravali}, {"catmullrom", old.CatmullRom, ours.CatmullRom},
		{"bspline", old.BSpline, ours.BSpline}, {"gaussian", old.Gaussian, ours.Gaussian}, {"lanczos", old.Lanczos, ours.Lanczos},
		{"bartlett", old.Bartlett, ours.Bartlett}, {"hann", old.Hann, ours.Hann}, {"hamming", old.Hamming, ours.Hamming},
		{"blackman", old.Blackman, ours.Blackman}, {"welch", old.Welch, ours.Welch}, {"cosine", old.Cosine, ours.Cosine}}
	for _, f := range filters {
		for _, s := range [][2]int{{70, 0}, {0, 300}, {500, 350}, {211, 40}, {40, 157}} {
			add("resize "+f.name, 40, 2.5, func(m image.Image) *image.NRGBA { return old.Resize(m, s[0], s[1], f.o) },
				func(m image.Image) *image.NRGBA { return ours.Resize(m, s[0], s[1], f.n) })
		}
	}
	for a := range 9 {
		add("fill", 255, 1, func(m image.Image) *image.NRGBA { return old.Fill(m, 60, 90, old.Anchor(a), old.Linear) },
			func(m image.Image) *image.NRGBA { return ours.Fill(m, 60, 90, ours.Anchor(a), ours.Linear) })
		add("crop", 1, 0.5, func(m image.Image) *image.NRGBA { return old.CropAnchor(m, 60, 400, old.Anchor(a)) },
			func(m image.Image) *image.NRGBA { return ours.CropAnchor(m, 60, 400, ours.Anchor(a)) })
	}
	add("fit", 255, 1, func(m image.Image) *image.NRGBA { return old.Fit(m, 90, 90, old.Linear) }, func(m image.Image) *image.NRGBA { return ours.Fit(m, 90, 90, ours.Linear) })
	add("blur", 12, 1, func(m image.Image) *image.NRGBA { return old.Blur(m, 2.5) }, func(m image.Image) *image.NRGBA { return ours.Blur(m, 2.5) })
	add("sharpen", 15, 1, func(m image.Image) *image.NRGBA { return old.Sharpen(m, 1.5) }, func(m image.Image) *image.NRGBA { return ours.Sharpen(m, 1.5) })
	same := func(name string, o, n func(image.Image) *image.NRGBA) { add(name, 2, 0.5, o, n) }
	same("clone", old.Clone, ours.Clone)
	same("grayscale", old.Grayscale, ours.Grayscale)
	same("invert", old.Invert, ours.Invert)
	same("fliph", old.FlipH, ours.FlipH)
	same("flipv", old.FlipV, ours.FlipV)
	same("transpose", old.Transpose, ours.Transpose)
	same("transverse", old.Transverse, ours.Transverse)
	same("rotate90", old.Rotate90, ours.Rotate90)
	same("rotate180", old.Rotate180, ours.Rotate180)
	same("rotate270", old.Rotate270, ours.Rotate270)
	bg := color.NRGBA{10, 200, 30, 128}
	for _, angle := range []float64{33, -120.5, 271, 450} {
		same("rotate", func(m image.Image) *image.NRGBA { return old.Rotate(m, angle, bg) }, func(m image.Image) *image.NRGBA { return ours.Rotate(m, angle, bg) })
	}
	for _, v := range []float64{-100, -40, 0, 25, 99, 100} {
		same("brightness", func(m image.Image) *image.NRGBA { return old.AdjustBrightness(m, v) }, func(m image.Image) *image.NRGBA { return ours.AdjustBrightness(m, v) })
		same("contrast", func(m image.Image) *image.NRGBA { return old.AdjustContrast(m, v) }, func(m image.Image) *image.NRGBA { return ours.AdjustContrast(m, v) })
		same("saturation", func(m image.Image) *image.NRGBA { return old.AdjustSaturation(m, v) }, func(m image.Image) *image.NRGBA { return ours.AdjustSaturation(m, v) })
		same("hue", func(m image.Image) *image.NRGBA { return old.AdjustHue(m, v) }, func(m image.Image) *image.NRGBA { return ours.AdjustHue(m, v) })
		same("sigmoid", func(m image.Image) *image.NRGBA { return old.AdjustSigmoid(m, 0.4, v/10) }, func(m image.Image) *image.NRGBA { return ours.AdjustSigmoid(m, 0.4, v/10) })
		same("gamma", func(m image.Image) *image.NRGBA { return old.AdjustGamma(m, v/40) }, func(m image.Image) *image.NRGBA { return ours.AdjustGamma(m, v/40) })
	}
	k3, k5 := [9]float64{-1, -1, 0, -1, 1, 1, 0, 1, 1}, [25]float64{2: 1, 7: 2, 10: 1, 12: -4, 24: 3}
	same("convolve3", func(m image.Image) *image.NRGBA { return old.Convolve3x3(m, k3, nil) }, func(m image.Image) *image.NRGBA { return ours.Convolve3x3(m, k3, nil) })
	same("convolve5", func(m image.Image) *image.NRGBA {
		return old.Convolve5x5(m, k5, &old.ConvolveOptions{Normalize: true, Abs: true, Bias: 9})
	}, func(m image.Image) *image.NRGBA {
		return ours.Convolve5x5(m, k5, &ours.ConvolveOptions{Normalize: true, Abs: true, Bias: 9})
	})
	top := picture(120, 90, true)
	at := image.Pt(-20, 60)
	same("paste", func(m image.Image) *image.NRGBA { return old.Paste(m, top, at) }, func(m image.Image) *image.NRGBA { return ours.Paste(m, top, at) })
	same("pastecenter", func(m image.Image) *image.NRGBA { return old.PasteCenter(m, top) }, func(m image.Image) *image.NRGBA { return ours.PasteCenter(m, top) })
	same("overlay", func(m image.Image) *image.NRGBA { return old.Overlay(m, top, at, 0.6) }, func(m image.Image) *image.NRGBA { return ours.Overlay(m, top, at, 0.6) })
	same("overlaycenter", func(m image.Image) *image.NRGBA { return old.OverlayCenter(m, top, 1) }, func(m image.Image) *image.NRGBA { return ours.OverlayCenter(m, top, 1) })

	type result struct {
		max int
		avg float64
	}
	seen := map[string]result{}
	for kind, img := range sources(211, 157) {
		for _, op := range ops {
			m, avg := difference(t, op.old(img), op.new(img))
			r := seen[op.name+" / "+kind]
			seen[op.name+" / "+kind] = result{max(r.max, m), max(r.avg, avg)}
			if m > op.max || avg > op.avg {
				t.Errorf("%s of %s: largest difference %d, average %.3f", op.name, kind, m, avg)
			}
		}
	}
	for k, r := range seen {
		if r.max > 3 {
			t.Logf("%-34s largest %3d average %.3f", k, r.max, r.avg)
		}
	}
	for kind, img := range sources(90, 70) {
		a, b := old.Histogram(img), ours.Histogram(img)
		for i := range a {
			if math.Abs(a[i]-b[i]) > 0.002 {
				t.Errorf("histogram of %s: level %d is %v, was %v", kind, i, b[i], a[i])
			}
		}
	}
}
