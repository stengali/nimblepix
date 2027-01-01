package nimblepix

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"io"
	"path/filepath"
	"testing"
)

// TestWebP opens files made with libwebp: black, white, red and blue squares,
// the last of them half transparent unless the file cannot hold that.
func TestWebP(t *testing.T) {
	for _, name := range []string{"lossy", "lossy-alpha", "lossless"} {
		img, err := Open("testdata/" + name + ".webp")
		if err != nil {
			t.Fatal(err)
		}
		alpha := uint8(128)
		if name == "lossy" {
			alpha = 255
		}
		want := [4][4]uint8{{0, 0, 0, 255}, {255, 255, 255, 255}, {200, 30, 30, 255}, {30, 90, 200, alpha}}
		pic := Clone(img)
		for i, c := range want {
			got := pic.NRGBAAt(16+i%2*32, 16+i/2*32)
			for j, v := range [4]uint8{got.R, got.G, got.B, got.A} {
				if d := int(v) - int(c[j]); d > 3 || d < -3 {
					t.Errorf("%s: square %d is %v, want %v", name, i, got, c)
				}
			}
		}
		if _, err := Open("testdata/"+name+".webp", MaxPixels(1000)); !errors.Is(err, ErrTooLarge) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestSaveWebP saves every kind of image and opens it again.
func TestSaveWebP(t *testing.T) {
	save := func(img image.Image, opts ...EncodeOption) (*image.NRGBA, int) {
		t.Helper()
		var b bytes.Buffer
		if err := Encode(&b, img, WebP, opts...); err != nil {
			t.Fatal(err)
		}
		n := b.Len()
		got, err := Decode(&b)
		if err != nil {
			t.Fatal(err)
		}
		return Clone(got), n
	}
	for _, size := range []image.Point{{1, 1}, {2, 3}, {17, 16}, {53, 41}} {
		for name, img := range samples(size.X, size.Y) {
			want := Clone(img)
			if got, _ := save(img, WebPLossless(true)); got.Rect != want.Rect || !bytes.Equal(got.Pix, want.Pix) {
				t.Errorf("%s, %v: lossless is not exact", name, size)
			}
			if got, _ := save(img); got.Rect != want.Rect {
				t.Errorf("%s, %v: lossy is %v", name, size, got.Rect)
			}
		}
	}

	// A smooth picture with a soft edge, cut out of a larger one.
	whole := image.NewNRGBA(image.Rect(-10, -10, 130, 110))
	for y := -10; y < 110; y++ {
		for x := -10; x < 130; x++ {
			whole.SetNRGBA(x, y, color.NRGBA{uint8(60 + x), uint8(90 + y), uint8(200 - x), uint8(min(150+x, 255))})
		}
	}
	part := whole.SubImage(image.Rect(5, 7, 105, 87))
	want := Clone(part)
	got, normal := save(part)
	for i, v := range got.Pix {
		if d := int(v) - int(want.Pix[i]); d > 12 || d < -12 {
			t.Fatalf("lossy: byte %d is %d, want %d", i, v, want.Pix[i])
		}
	}
	_, low := save(part, WebPQuality(5))
	_, high := save(part, WebPQuality(100))
	if low >= normal || normal >= high {
		t.Errorf("sizes at quality 5, 75 and 100: %d, %d, %d", low, normal, high)
	}

	for _, size := range []image.Point{{0, 5}, {5, 0}, {16384, 1}, {1, 16384}} {
		if err := Encode(io.Discard, image.NewNRGBA(image.Rectangle{Max: size}), WebP); err == nil {
			t.Errorf("%v: no error", size)
		}
	}
	save(image.NewNRGBA(image.Rect(0, 0, 16383, 1)))

	name := filepath.Join(t.TempDir(), "a.WebP")
	if err := Save(part, name, WebPLossless(true)); err != nil {
		t.Fatal(err)
	}
	if img, err := Open(name); err != nil || !bytes.Equal(Clone(img).Pix, want.Pix) {
		t.Errorf("Save: %v", err)
	}
}

// FuzzSaveWebP saves pictures of any size and content. Lossless files must
// keep them exactly.
func FuzzSaveWebP(f *testing.F) {
	f.Add(uint8(9), uint8(5), true, []byte("\x10\x20\x30\xff\x10\x20\x30\x00"))
	f.Add(uint8(40), uint8(33), false, []byte("nimblepix"))
	f.Fuzz(func(t *testing.T, w, h uint8, lossless bool, data []byte) {
		img := image.NewNRGBA(image.Rect(0, 0, int(w)+1, int(h)+1))
		for i := range img.Pix {
			if len(data) > 0 {
				img.Pix[i] = data[i%len(data)] + uint8(i/len(data)/7)
			}
		}
		var b bytes.Buffer
		if err := Encode(&b, img, WebP, WebPLossless(lossless), WebPQuality(1+len(data)%100)); err != nil {
			t.Fatal(err)
		}
		got, err := Decode(&b)
		if err != nil || got.Bounds() != img.Rect {
			t.Fatal(err, got)
		}
		if lossless && !bytes.Equal(Clone(got).Pix, img.Pix) {
			t.Fatal("lossless is not exact")
		}
	})
}
