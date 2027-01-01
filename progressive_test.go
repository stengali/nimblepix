package nimblepix

import (
	"bytes"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
)

// progressiveFiles returns files that Pillow and jpegtran made, as Go can't
// write progressive JPEGs.
func progressiveFiles(t testing.TB) map[string][]byte {
	names, err := filepath.Glob("testdata/progressive/*.jpg")
	if err != nil || len(names) == 0 {
		t.Fatal("no files", err)
	}
	files := map[string][]byte{}
	for _, name := range names {
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		files[filepath.Base(name)] = b
	}
	return files
}

func TestProgressiveMatchesStandard(t *testing.T) {
	for name, file := range progressiveFiles(t) {
		got := decodeJPEG(&jpegData{r: bytes.NewReader(file)}, full)
		want, err := jpeg.Decode(bytes.NewReader(file))
		switch name {
		case "restart.jpg", "arithmetic.jpg":
			if got != nil {
				t.Errorf("%s: should be left to the standard library", name)
			}
			continue
		}
		if err != nil {
			t.Fatal(name, err)
		}
		if got == nil {
			t.Errorf("%s: left to the standard library", name)
			continue
		}
		t.Log(name)
		samePicture(t, got, want, 2)
	}
}

// Shrinking while opening must give the same for a progressive file as for the
// ordinary file with the same picture.
func TestProgressiveShrunk(t *testing.T) {
	for name, file := range progressiveFiles(t) {
		for _, size := range []int{1, 2, 4} {
			for _, colour := range []bool{false, true} {
				got := decodeJPEG(&jpegData{r: bytes.NewReader(file)}, func(int, int) (int, bool) { return size, colour })
				if got == nil {
					continue
				}
				big, err := jpeg.Decode(bytes.NewReader(file))
				if err != nil {
					t.Fatal(name, err)
				}
				b := big.Bounds()
				if want := image.Rect(0, 0, (b.Dx()*size+7)/8, (b.Dy()*size+7)/8); got.Bounds() != want {
					t.Errorf("%s: %v, want %v", name, got.Bounds(), want)
				}
				a, c := averageGray(got), averageGray(big)
				if d := a - c; b.Dx() > 60 && (d > 3 || d < -3) {
					t.Errorf("%s at %d/8: average %.1f, want %.1f", name, size, a, c)
				}
			}
		}
	}
}

func averageGray(m image.Image) float64 {
	sum, b := 0.0, m.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, b, _ := m.At(x, y).RGBA()
			sum += float64(r+g+b) / 3 / 257
		}
	}
	return sum / float64(b.Dx()*b.Dy())
}

// Damaged files: whatever our reader accepts, the standard library must accept
// and show the same.
func TestProgressiveDamaged(t *testing.T) {
	check := func(name string, file []byte) {
		got := decodeJPEG(&jpegData{r: bytes.NewReader(file)}, full)
		if got == nil {
			return
		}
		want, err := jpeg.Decode(bytes.NewReader(file))
		if err != nil {
			t.Fatalf("%s: read a file that the standard library refuses: %v", name, err)
		}
		if got.Bounds() != want.Bounds() {
			t.Fatalf("%s: %v, want %v", name, got.Bounds(), want.Bounds())
		}
	}
	for name, file := range progressiveFiles(t) {
		for n := 0; n < len(file); n += 1 + len(file)/200 {
			check(name+" cut", file[:n])
			check(name+" cut and ended", append(file[:n:n], 0xff, 0xd9))
		}
		for i := 0; i < len(file); i += 1 + len(file)/600 {
			for _, v := range []byte{0, 1, 0x80, 0xff} {
				bad := bytes.Clone(file)
				bad[i] ^= v ^ 0x10
				check(name+" changed", bad)
			}
		}
	}
}

func FuzzProgressive(f *testing.F) {
	for _, file := range progressiveFiles(f) {
		f.Add(file, uint8(3))
	}
	f.Fuzz(fuzzJPEG)
}
