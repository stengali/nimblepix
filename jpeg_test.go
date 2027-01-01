package nimblepix

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"math"
	"math/rand/v2"
	"testing"
	"testing/iotest"
)

func TestInverseTransformVector(t *testing.T) {
	if !useSIMD {
		t.Skip("no vector code")
	}
	r := rand.New(rand.NewPCG(1, 2))
	var quant, tmp [64]int32
	for n := range 20000 {
		var c [64]int16
		for i := range c {
			quant[i] = 1 + r.Int32N(255)
			if n%3 == 0 { // damaged files can hold any number
				c[i] = int16(r.Uint32())
			} else if r.IntN(1+n%16) == 0 {
				c[i] = int16(r.IntN(2000)-1000) / int16(quant[i])
			}
		}
		const stride = 11
		a, b := make([]byte, 7*stride+8), make([]byte, 7*stride+8)
		idct8(a, stride, &c, &quant, &tmp)
		idctASM(&b[0], stride, &c[0], &quant[0], &tmp[0])
		if !bytes.Equal(a, b) {
			t.Fatalf("block %d:\n%v\n%v", n, a, b)
		}
	}
}

func BenchmarkDecodeJPEG(b *testing.B) {
	m := image.NewNRGBA(image.Rect(0, 0, 4000, 3000))
	r := rand.New(rand.NewPCG(1, 2))
	for i := range m.Pix {
		m.Pix[i] = uint8((i/4%4000)/16+(i/16000)/24) + uint8(r.IntN(8))
	}
	for i := 3; i < len(m.Pix); i += 4 {
		m.Pix[i] = 255
	}
	var file bytes.Buffer
	Encode(&file, m, JPEG, JPEGQuality(85))
	b.Logf("%d bytes", file.Len())
	b.Run("standard", func(b *testing.B) {
		for b.Loop() {
			jpeg.Decode(bytes.NewReader(file.Bytes()))
		}
	})
	b.Run("full", func(b *testing.B) {
		for b.Loop() {
			Decode(bytes.NewReader(file.Bytes()))
		}
	})
	b.Run("for 800x600", func(b *testing.B) {
		for b.Loop() {
			Decode(bytes.NewReader(file.Bytes()), ShrinkFor(800, 600))
		}
	})
}

// jpegFiles makes colour and grey files at several qualities.
func jpegFiles(w, h int) map[string][]byte {
	files := map[string][]byte{}
	r := rand.New(rand.NewPCG(uint64(w), uint64(h)))
	for _, kind := range []string{"colour", "grey"} {
		for _, q := range []int{20, 85, 100} {
			m := image.NewRGBA(image.Rect(0, 0, w, h))
			for y := range h {
				for x := range w {
					p := m.Pix[m.PixOffset(x, y):]
					p[0], p[1], p[2], p[3] = uint8(x*3+r.IntN(20)), uint8(y*2+x), uint8(x*y/9), 255
				}
			}
			var src image.Image = m
			if kind == "grey" {
				g := image.NewGray(m.Rect)
				for i := range g.Pix {
					g.Pix[i] = m.Pix[4*i]
				}
				src = g
			}
			var b bytes.Buffer
			jpeg.Encode(&b, src, &jpeg.Options{Quality: q})
			files[kind+string(rune('a'+q/20))] = b.Bytes()
		}
	}
	return files
}

func jpegPlanes(img image.Image) [][]byte {
	switch m := img.(type) {
	case *image.Gray:
		var out []byte
		for y := range m.Rect.Dy() {
			out = append(out, m.Pix[y*m.Stride:][:m.Rect.Dx()]...)
		}
		return [][]byte{out}
	case *image.YCbCr:
		var out [3][]byte
		for y := range m.Rect.Dy() {
			for x := range m.Rect.Dx() {
				c := m.COffset(x, y)
				out[0] = append(out[0], m.Y[m.YOffset(x, y)])
				out[1], out[2] = append(out[1], m.Cb[c]), append(out[2], m.Cr[c])
			}
		}
		return out[:]
	}
	return nil
}

func full(w, h int) int { return 8 }

// samePicture compares with the standard library, which rounds differently.
func samePicture(t *testing.T, a, b image.Image, most int) {
	t.Helper()
	if a.Bounds() != b.Bounds() || a.ColorModel() != b.ColorModel() {
		t.Fatalf("%v %T, want %v %T", a.Bounds(), a, b.Bounds(), b)
	}
	p, q := jpegPlanes(a), jpegPlanes(b)
	for i := range p {
		for j := range p[i] {
			if d := int(p[i][j]) - int(q[i][j]); d > most || d < -most {
				t.Fatalf("plane %d sample %d: %d, want %d", i, j, p[i][j], q[i][j])
			}
		}
	}
}

func TestJPEGMatchesStandard(t *testing.T) {
	for _, size := range [][2]int{{1, 1}, {7, 9}, {16, 16}, {17, 33}, {200, 131}} {
		for name, file := range jpegFiles(size[0], size[1]) {
			want, err := jpeg.Decode(bytes.NewReader(file))
			if err != nil {
				t.Fatal(err)
			}
			for _, simd := range []bool{true, false} {
				if old := useSIMD; !simd {
					useSIMD = false
					defer func() { useSIMD = old }()
				}
				got := decodeBaseline(&jpegData{r: iotest.OneByteReader(bytes.NewReader(file))}, full)
				if got == nil {
					t.Fatalf("%v %s: left to the standard library", size, name)
				}
				samePicture(t, got, want, 2)
			}
		}
	}
}

func TestShrinkForSize(t *testing.T) {
	file := jpegFiles(403, 302)["greye"]
	for _, c := range []struct{ w, h, gotW, gotH int }{
		{100, 75, 202, 151}, {50, 0, 101, 76}, {20, 10, 51, 38}, {101, 75, 403, 302},
		{0, 0, 403, 302}, {20, 75, 202, 151}, {-1, math.MaxInt, 403, 302},
	} {
		got, err := Decode(bytes.NewReader(file), ShrinkFor(c.w, c.h))
		if err != nil || got.Bounds() != image.Rect(0, 0, c.gotW, c.gotH) {
			t.Fatalf("for %dx%d: %v %v", c.w, c.h, got.Bounds(), err)
		}
	}
}

// TestShrunkPicture compares small pictures made with and without ShrinkFor.
func TestShrunkPicture(t *testing.T) {
	m := image.NewRGBA(image.Rect(0, 0, 480, 320))
	for y := range 320 {
		for x := range 480 {
			fx, fy := float64(x), float64(y)
			m.SetRGBA(x, y, color.RGBA{uint8(128 + 90*math.Sin(fx/23+fy/40)), uint8(fx / 2), uint8(128 + 90*math.Cos(fy/19-fx/50)), 255})
		}
	}
	g := image.NewGray(m.Rect)
	draw.Draw(g, g.Rect, m, image.Point{}, draw.Src)
	for _, src := range []image.Image{m, g} {
		var b bytes.Buffer
		jpeg.Encode(&b, src, &jpeg.Options{Quality: 95})
		whole, _ := Decode(bytes.NewReader(b.Bytes()))
		for _, by := range []int{2, 4, 8} {
			w, h := 480/by, 320/by
			got, _ := Decode(bytes.NewReader(b.Bytes()), ShrinkFor(w/2, h/2))
			if got.Bounds().Dx() != w {
				t.Fatal(got.Bounds())
			}
			want, have := Resize(whole, w/2, h/2, Lanczos), Resize(got, w/2, h/2, Lanczos)
			sum := 0
			for i := range want.Pix {
				d := int(want.Pix[i]) - int(have.Pix[i])
				sum += d * d
			}
			mse := float64(sum) / float64(len(want.Pix))
			t.Logf("%T 1/%d: mean square error %.2f", src, by, mse)
			if mse > 3 {
				t.Errorf("%T 1/%d: mean square error %.2f", src, by, mse)
			}
		}
	}
}

// FuzzJPEG checks that damaged files never give another answer than the
// standard library: where that reports an error, so does Decode.
func FuzzJPEG(f *testing.F) {
	for _, file := range jpegFiles(37, 21) {
		f.Add(file, uint8(3))
	}
	f.Fuzz(func(t *testing.T, file []byte, size uint8) {
		c, err := jpeg.DecodeConfig(bytes.NewReader(file))
		if err == nil && c.Width*c.Height > 1<<20 {
			return
		}
		want, err := jpeg.Decode(bytes.NewReader(file))
		got := decodeBaseline(&jpegData{r: bytes.NewReader(file)}, full)
		decodeBaseline(&jpegData{r: bytes.NewReader(file)}, func(int, int) int { return 1 << (size & 3) })
		if got == nil {
			return
		}
		if err != nil {
			t.Fatalf("read a file that the standard library refuses: %v", err)
		}
		if got.Bounds() != want.Bounds() {
			t.Fatalf("%v, want %v", got.Bounds(), want.Bounds())
		}
	})
}
