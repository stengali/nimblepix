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
		idct4(a, stride, &c, &quant)
		idct4ASM(&b[0], stride, &c[0], &quant[0])
		if !bytes.Equal(a, b) {
			t.Fatalf("half block %d:\n%v\n%v", n, a, b)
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

func full(w, h int) (int, bool) { return 8, false }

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
				got := decodeJPEG(&jpegData{r: iotest.OneByteReader(bytes.NewReader(file))}, full)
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
	f.Fuzz(fuzzJPEG)
}

func fuzzJPEG(t *testing.T, file []byte, size uint8) {
	c, err := jpeg.DecodeConfig(bytes.NewReader(file))
	if err == nil && c.Width*c.Height > 1<<20 {
		return
	}
	want, err := jpeg.Decode(bytes.NewReader(file))
	got := decodeJPEG(&jpegData{r: bytes.NewReader(file)}, full)
	decodeJPEG(&jpegData{r: bytes.NewReader(file)}, func(int, int) (int, bool) { return 1 << (size & 3), size&4 != 0 })
	if got == nil {
		return
	}
	if err != nil {
		t.Fatalf("read a file that the standard library refuses: %v", err)
	}
	if got.Bounds() != want.Bounds() {
		t.Fatalf("%v, want %v", got.Bounds(), want.Bounds())
	}
}

func TestForwardTransformVector(t *testing.T) {
	if !useSIMD {
		t.Skip("no vector code")
	}
	r := rand.New(rand.NewPCG(3, 4))
	var tmp [64]int32
	var factor [64]float32
	const stride = 13
	src := make([]uint8, 7*stride+8)
	for n := range 20000 {
		for i := range src {
			switch n % 3 {
			case 0:
				src[i] = uint8(r.Uint32())
			case 1:
				src[i] = uint8(r.Uint32() & 1 * 255)
			case 2:
				src[i] = uint8(100 + r.IntN(1+n%40))
			}
		}
		for i := range factor {
			factor[i] = 1 / float32(8*(1+r.IntN(1+n%255)))
		}
		var a, b [64]int16
		var mask uint64
		want := fdct8(&a, src, stride, &factor, &tmp)
		fdctASM(&b[0], &src[0], stride, &factor[0], &tmp[0], &mask)
		if a != b || mask != want {
			t.Fatalf("block %d:\n%v %x\n%v %x", n, a, want, b, mask)
		}
	}
}

// TestSaveLikeStandard compares the files with those of the standard library.
func TestSaveLikeStandard(t *testing.T) {
	rms := func(a, b image.Image) float64 {
		p, q := Clone(a), Clone(b)
		sum := 0.0
		for i := range p.Pix {
			d := float64(p.Pix[i]) - float64(q.Pix[i])
			sum += d * d
		}
		return math.Sqrt(sum / float64(len(p.Pix)))
	}
	for _, size := range [][2]int{{1, 1}, {2, 15}, {16, 16}, {17, 33}, {31, 7}, {250, 131}} {
		m := image.NewNRGBA(image.Rect(0, 0, size[0], size[1]))
		n := image.NewNRGBA(m.Rect) // hard black and white noise
		r := rand.New(rand.NewPCG(5, 6))
		for i := range m.Pix {
			x, y := i/4%size[0], i/4/size[0]
			m.Pix[i] = uint8(128 + 100*math.Sin(float64(x)/9+float64(i%4))*math.Cos(float64(y)/13))
			n.Pix[i] = uint8(r.Uint32() & 1 * 255)
			if i%4 == 3 {
				m.Pix[i], n.Pix[i] = 255, 255
			}
		}
		half, err := jpeg.Decode(bytes.NewReader(jpegFiles(size[0], size[1])["coloure"]))
		if err != nil {
			t.Fatal(err)
		}
		for name, src := range map[string]image.Image{"smooth": m, "noise": n, "planes": half} {
			for _, q := range []int{-3, 1, 30, 75, 95, 100} {
				var a, b, plain bytes.Buffer
				if err := Encode(&a, src, JPEG, JPEGQuality(q)); err != nil {
					t.Fatal(err)
				}
				old := useSIMD
				useSIMD = false
				Encode(&plain, src, JPEG, JPEGQuality(q))
				useSIMD = old
				if !bytes.Equal(a.Bytes(), plain.Bytes()) {
					t.Errorf("%v %s %d: vector and plain code differ", size, name, q)
				}
				std := src
				if x, ok := src.(*image.NRGBA); ok {
					std = &image.RGBA{Pix: x.Pix, Stride: x.Stride, Rect: x.Rect}
				}
				jpeg.Encode(&b, std, &jpeg.Options{Quality: q})
				got, err := jpeg.Decode(bytes.NewReader(a.Bytes()))
				if err != nil {
					t.Fatalf("%v %s %d: %v", size, name, q, err)
				}
				want, _ := jpeg.Decode(&b)
				if got.Bounds() != want.Bounds() {
					t.Fatal(got.Bounds(), want.Bounds())
				}
				e1, e2 := rms(got, src), rms(want, src)
				// In a tiny picture, the rounding of a few pixels decides which
				// of the two is closer.
				slack := 0.2
				if size[0]*size[1] < 64 {
					slack = 0.35
				}
				if e1 > e2*1.02+slack {
					t.Errorf("%v %s %d: error %.3f, standard %.3f", size, name, q, e1, e2)
				}
			}
		}
	}
}

func BenchmarkSaveJPEG(b *testing.B) {
	m, _ := Decode(bytes.NewReader(jpegFiles(800, 600)["colourf"]))
	n := Blur(m, 1)
	var file bytes.Buffer
	b.Run("standard", func(b *testing.B) {
		for b.Loop() {
			file.Reset()
			jpeg.Encode(&file, &image.RGBA{Pix: n.Pix, Stride: n.Stride, Rect: n.Rect}, &jpeg.Options{Quality: 85})
		}
		b.ReportMetric(float64(file.Len()), "bytes")
	})
	b.Run("ours", func(b *testing.B) {
		for b.Loop() {
			file.Reset()
			Encode(&file, n, JPEG, JPEGQuality(85))
		}
		b.ReportMetric(float64(file.Len()), "bytes")
	})
}

// FuzzSaveJPEG saves pictures of any size and content and opens them again.
func FuzzSaveJPEG(f *testing.F) {
	f.Add([]byte("some pixels"), uint8(17), uint8(75))
	f.Fuzz(func(t *testing.T, data []byte, width, quality uint8) {
		w := int(width)%80 + 1
		h := len(data)/3/w + 1
		m := image.NewNRGBA(image.Rect(0, 0, w, h))
		for i := range w * h {
			copy(m.Pix[4*i:4*i+3], data[min(3*i, len(data)):])
			m.Pix[4*i+3] = 255
		}
		var b bytes.Buffer
		if err := Encode(&b, m, JPEG, JPEGQuality(int(quality))); err != nil {
			t.Fatal(err)
		}
		got, err := jpeg.Decode(bytes.NewReader(b.Bytes()))
		if err != nil || got.Bounds() != m.Rect {
			t.Fatalf("%v %v", got, err)
		}
		if decodeJPEG(&jpegData{r: &b}, full) == nil {
			t.Fatal("our own reader refuses it")
		}
	})
}
