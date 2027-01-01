package compare

import (
	"bytes"
	"image"
	"image/jpeg"
	"math"
	"os"
	"testing"

	old "github.com/disintegration/imaging"
	ours "github.com/stengali/nimblepix"
)

// exact scales with full precision and rounds only once, at the end.
func exact(m *image.NRGBA, w, h int, f ours.ResampleFilter) *image.NRGBA {
	weights := func(dst, src, i int) (int, []float64) {
		step := float64(src) / float64(dst)
		s := math.Max(step, 1)
		c := (float64(i)+.5)*step - .5
		lo, hi := max(0, int(math.Ceil(c-f.Support*s))), min(src-1, int(math.Floor(c+f.Support*s)))
		var ws []float64
		sum := 0.0
		for u := lo; u <= hi; u++ {
			v := f.Kernel((float64(u) - c) / s)
			ws, sum = append(ws, v), sum+v
		}
		for k := range ws {
			ws[k] /= sum
		}
		return lo, ws
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		y0, wy := weights(h, m.Rect.Dy(), y)
		for x := range w {
			x0, wx := weights(w, m.Rect.Dx(), x)
			var p [4]float64
			for j, a := range wy {
				for i, b := range wx {
					s := m.Pix[(y0+j)*m.Stride+(x0+i)*4:][:4]
					k := a * b * float64(s[3])
					p[0], p[1], p[2], p[3] = p[0]+k*float64(s[0]), p[1]+k*float64(s[1]), p[2]+k*float64(s[2]), p[3]+k
				}
			}
			for c := range 4 {
				v := p[c]
				if c < 3 && p[3] > 0 {
					v /= p[3]
				}
				out.Pix[y*out.Stride+x*4+c] = uint8(math.Max(0, math.Min(255, v+.5)))
			}
		}
	}
	return out
}

// TestCloseToExact checks that we are not further from the exact answer than
// the original is, apart from rounding.
func TestCloseToExact(t *testing.T) {
	check := func(name string, m image.Image, w, h int) {
		want := exact(old.Clone(m), w, h, ours.Lanczos)
		om, oa := difference(t, want, old.Resize(m, w, h, old.Lanczos))
		nm, na := difference(t, want, ours.Resize(m, w, h, ours.Lanczos))
		t.Logf("%-18s original: largest %2d average %.3f   ours: largest %2d average %.3f", name, om, oa, nm, na)
		if na > oa*1.2+0.5 {
			t.Errorf("%s: ours is further off", name)
		}
	}
	for name, m := range sources(211, 157) {
		check(name, m, 70, 52)
	}
	// A real photo, if the original library's source is at hand.
	if file := os.Getenv("PHOTO"); file != "" {
		m, err := ours.Open(file)
		if err != nil {
			t.Fatal(err)
		}
		check("real png", m, 150, 100)
		var b bytes.Buffer
		jpeg.Encode(&b, m, &jpeg.Options{Quality: 90})
		j, _ := jpeg.Decode(&b)
		check("real jpeg", j, 150, 100)
	}
}
