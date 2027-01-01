package nimblepix

import (
	"bytes"
	"errors"
	"hash/fnv"
	"image"
	"image/color"
	"image/jpeg"
	"math/rand/v2"
	"os"
	"testing"
)

func noise(img image.Image, pix ...[]byte) image.Image {
	rng := rand.New(rand.NewPCG(1, 2))
	for _, p := range pix {
		for i := range p {
			p[i] = uint8(rng.Uint32())
		}
	}
	return img
}

// samples returns noisy images of every kind that has its own code path.
func samples(w, h int) map[string]image.Image {
	r := image.Rect(0, 0, w, h)
	out := map[string]image.Image{}
	n := image.NewNRGBA(r)
	out["alpha"] = noise(n, n.Pix)
	o := image.NewNRGBA(r)
	noise(o, o.Pix)
	for i := 3; i < len(o.Pix); i += 4 {
		o.Pix[i] = 255
	}
	out["opaque"] = o
	g := image.NewGray(r)
	out["gray"] = noise(g, g.Pix)
	for _, s := range []image.YCbCrSubsampleRatio{image.YCbCrSubsampleRatio444, image.YCbCrSubsampleRatio422,
		image.YCbCrSubsampleRatio420, image.YCbCrSubsampleRatio440, image.YCbCrSubsampleRatio411, image.YCbCrSubsampleRatio410} {
		y := image.NewYCbCr(image.Rect(3, 5, 3+w, 5+h), s)
		out[s.String()] = noise(y, y.Y, y.Cb, y.Cr)
	}
	return out
}

func TestVectorMatchesScalar(t *testing.T) {
	if !useSIMD {
		t.Skip("no vector code on this machine")
	}
	defer func() { useSIMD = true }()
	sizes := [][4]int{{200, 150, 37, 29}, {200, 150, 311, 222}, {97, 33, 13, 64}, {5, 7, 40, 3}, {1, 1, 9, 9}, {333, 2, 20, 1}, {1301, 40, 333, 21}, {1025, 9, 1025, 4}, {64, 64, 64, 10}, {64, 64, 10, 64}}
	for _, s := range sizes {
		for name, img := range samples(s[0], s[1]) {
			for _, f := range []ResampleFilter{Box, Linear, CatmullRom, Lanczos} {
				useSIMD = true
				fast := Resize(img, s[2], s[3], f)
				useSIMD = false
				if !bytes.Equal(fast.Pix, Resize(img, s[2], s[3], f).Pix) {
					t.Errorf("%s %v support %v: results differ", name, s, f.Support)
				}
			}
		}
	}
}

func TestFlatStaysFlat(t *testing.T) {
	for _, c := range []color.NRGBA{{1, 2, 3, 255}, {255, 255, 255, 255}, {0, 128, 254, 255}, {200, 100, 50, 77}} {
		src := New(301, 199, c)
		for _, out := range []*image.NRGBA{Resize(src, 50, 60, Lanczos), Resize(src, 700, 60, Lanczos), Blur(src, 4)} {
			for i := 0; i < len(out.Pix); i += 4 {
				if got := (color.NRGBA{out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3]}); got != c {
					t.Fatalf("flat %v became %v", c, got)
				}
			}
		}
	}
}

func TestBadPaletteIndex(t *testing.T) {
	p := image.NewPaletted(image.Rect(0, 0, 150, 150), color.Palette{color.White})
	noise(p, p.Pix)
	Resize(p, 10, 10, Lanczos)
	Resize(p, 10, 10, NearestNeighbor)
	Blur(Rotate90(p), 2)
	Fill(p, 20, 10, Left, Linear)
}

func TestMaxPixels(t *testing.T) {
	var b bytes.Buffer
	if err := Encode(&b, New(100, 50, color.White), PNG); err != nil {
		t.Fatal(err)
	}
	if _, err := Decode(bytes.NewReader(b.Bytes()), MaxPixels(4999)); !errors.Is(err, ErrTooLarge) {
		t.Errorf("got %v, want ErrTooLarge", err)
	}
	if _, err := Decode(bytes.NewReader(b.Bytes()), MaxPixels(5000), AutoOrientation(true)); err != nil {
		t.Error(err)
	}
}

type badImage struct{ image.Image }

func (badImage) At(x, y int) color.Color { panic("broken") }

func TestPanicReachesCaller(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("the panic was lost")
		}
	}()
	Clone(badImage{image.NewGray(image.Rect(0, 0, 50, 50))})
}

// FuzzDecode feeds damaged files through decoding and the main operations.
func FuzzDecode(f *testing.F) {
	for _, format := range []Format{JPEG, PNG, GIF, TIFF, BMP, WebP} {
		for _, name := range []string{"alpha", "gray"} {
			var b bytes.Buffer
			if err := Encode(&b, samples(23, 17)[name], format); err != nil {
				f.Fatal(err)
			}
			f.Add(b.Bytes())
		}
	}
	for _, name := range []string{"lossy", "lossy-alpha", "lossless"} {
		file, err := os.ReadFile("testdata/" + name + ".webp")
		if err != nil {
			f.Fatal(err)
		}
		f.Add(file)
	}
	f.Add(animatedWebP(f))
	var b bytes.Buffer
	jpeg.Encode(&b, samples(40, 30)["YCbCrSubsampleRatio420"], nil)
	exif := "\xff\xd8\xff\xe1\x00\x22Exif\x00\x00II*\x00\x08\x00\x00\x00\x01\x00\x12\x01\x03\x00\x01\x00\x00\x00\x06\x00\x00\x00\x00\x00\x00\x00"
	f.Add(append([]byte(exif), b.Bytes()[2:]...))
	f.Fuzz(func(t *testing.T, data []byte) {
		img, err := Decode(bytes.NewReader(data), AutoOrientation(true), MaxPixels(1<<16))
		if err != nil {
			return
		}
		Fit(img, 9, 9, Lanczos)
		Fill(img, 20, 30, TopRight, Box)
		Resize(img, 31, 7, NearestNeighbor)
		Blur(img, 0.7)
	})
}

// FuzzResize checks sizes, subsampling and filters: no crash, and the same
// picture from the vector and the plain code.
func FuzzResize(f *testing.F) {
	f.Add(uint16(64), uint16(48), uint16(10), uint16(70), uint8(0), uint8(0), uint8(3))
	f.Add(uint16(1030), uint16(3), uint16(900), uint16(1), uint8(8), uint8(1), uint8(0))
	kinds := []string{"alpha", "opaque", "gray", "YCbCrSubsampleRatio444", "YCbCrSubsampleRatio422", "YCbCrSubsampleRatio420",
		"YCbCrSubsampleRatio440", "YCbCrSubsampleRatio411", "YCbCrSubsampleRatio410"}
	filters := []ResampleFilter{Lanczos, CatmullRom, Linear, Box, Gaussian}
	f.Fuzz(func(t *testing.T, w, h, dw, dh uint16, kind, filter, cut uint8) {
		sw, sh := int(w)%1100+1, int(h)%80+1
		img := samples(sw, sh)[kinds[int(kind)%len(kinds)]]
		b := img.Bounds()
		b.Min.X += min(int(cut&15), sw-1)
		b.Min.Y += min(int(cut>>4), sh-1)
		img = view(img, b)
		dst := [2]int{int(dw)%900 + 1, int(dh)%200 + 1}
		fl := filters[int(filter)%len(filters)]
		simd := useSIMD
		defer func() { useSIMD = simd }()
		fast := Resize(img, dst[0], dst[1], fl)
		useSIMD = false
		if slow := Resize(img, dst[0], dst[1], fl); !bytes.Equal(fast.Pix, slow.Pix) {
			t.Fatal("vector and plain code differ")
		}
	})
}

// TestSameOnEveryProcessor pins the results, so that a run on another kind of
// processor shows whether it makes the same pictures.
func TestSameOnEveryProcessor(t *testing.T) {
	h := fnv.New64a()
	for _, name := range []string{"alpha", "opaque", "gray", "YCbCrSubsampleRatio420"} {
		h.Write(Resize(samples(200, 150)[name], 37, 311, Lanczos).Pix)
		h.Write(Blur(samples(90, 80)[name], 1.7).Pix)
	}
	if got := h.Sum64(); got != 0xe5fa825fe50aae30 {
		t.Errorf("fingerprint is %#x", got)
	}
}
