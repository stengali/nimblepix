package nimblepix

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image/color"
	"io"
	"os"
	"testing"
	"time"
)

// animatedWebP shows testdata/lossless.webp three times on a canvas of 96 by
// 96 pixels: in the top left corner, then 32 pixels further right and down on
// top of the first, and then in the corner again after removing the second.
func animatedWebP(t testing.TB) []byte {
	still, err := os.ReadFile("testdata/lossless.webp")
	if err != nil {
		t.Fatal(err)
	}
	still = still[12:] // one chunk
	chunk := func(out []byte, name string, data ...byte) []byte {
		out = binary.LittleEndian.AppendUint32(append(out, name...), uint32(len(data)))
		return append(out, data...)
	}
	out := chunk([]byte("RIFF\x00\x00\x00\x00WEBP"), "VP8X", 0x12, 0, 0, 0, 95, 0, 0, 95, 0, 0)
	out = chunk(out, "ANIM", 0, 0, 0, 0, 0, 0)
	for i, f := range []struct{ at, flags byte }{{0, 2}, {16, 1}, {0, 0}} {
		data := []byte{f.at, 0, 0, f.at, 0, 0, 63, 0, 0, 63, 0, 0, byte(10 * (i + 1)), 0, 0, f.flags}
		out = chunk(out, "ANMF", append(data, still...)...)
	}
	binary.LittleEndian.PutUint32(out[4:], uint32(len(out)-8))
	return out
}

func TestWebPFrames(t *testing.T) {
	file := animatedWebP(t)
	if name := os.Getenv("WRITE_WEBP"); name != "" { // to look at it elsewhere
		os.WriteFile(name, file, 0o644)
	}
	black, white := color.NRGBA{A: 255}, color.NRGBA{255, 255, 255, 255}
	red, blue, none := color.NRGBA{200, 30, 30, 255}, color.NRGBA{30, 90, 200, 128}, color.NRGBA{}
	// Blue over blue, both half transparent.
	twice := color.NRGBA{30, 90, 200, 192}
	// The colours in the middle of 3 by 3 squares.
	want := [][9]color.NRGBA{
		{black, white, none, red, blue, none, none, none, none},
		{black, white, none, red, black, white, none, red, blue},
		{black, white, none, red, blue, none, none, none, none},
	}
	i := 0
	for frame, err := range WebPFrames(bytes.NewReader(file)) {
		if err != nil {
			t.Fatal(err)
		}
		if frame.Delay != time.Duration(10*(i+1))*time.Millisecond {
			t.Errorf("picture %d is shown for %v", i, frame.Delay)
		}
		if frame.Image.Rect.Dx() != 96 || frame.Image.Rect.Dy() != 96 {
			t.Fatal(frame.Image.Rect)
		}
		for j, c := range want[i] {
			if got := frame.Image.NRGBAAt(16+j%3*32, 16+j/3*32); got != c {
				t.Errorf("picture %d, square %d: %v, want %v", i, j, got, c)
			}
		}
		i++
	}
	if i != 3 {
		t.Errorf("%d pictures, want 3", i)
	}

	// The last one blended with what is there, without removing anything.
	a := webpAnimation{r: bytes.NewReader(file)}
	frame, err := a.next()
	if err != nil {
		t.Fatal(err)
	}
	again, _ := Open("testdata/lossless.webp")
	a.draw(again, again.Bounds(), true)
	if got := frame.Image.NRGBAAt(48, 48); got != twice {
		t.Errorf("blended: %v, want %v", got, twice)
	}

	// Decode gives the first picture.
	img, err := Decode(bytes.NewReader(file), MaxPixels(96*96))
	if err != nil {
		t.Fatal(err)
	}
	if got := Clone(img).NRGBAAt(48, 48); img.Bounds().Dx() != 96 || got != blue {
		t.Error(img.Bounds(), got)
	}
}

func TestWebPFramesErrors(t *testing.T) {
	last := func(file []byte, opts ...DecodeOption) (n int, last error) {
		for _, err := range WebPFrames(bytes.NewReader(file), opts...) {
			if last != nil {
				t.Error("more after an error")
			}
			if last = err; err == nil {
				n++
			}
		}
		return n, last
	}
	file := animatedWebP(t)
	if n, err := last(file, MaxPixels(1000)); n != 0 || !errors.Is(err, ErrTooLarge) {
		t.Error(n, err)
	}
	if n, err := last(file[:len(file)-9]); n != 2 || err != io.ErrUnexpectedEOF {
		t.Error(n, err)
	}
	if n, err := last(file[:50]); n != 0 || err == nil {
		t.Error(n, err)
	}
	if n, err := last([]byte("GIF89a something else")); n != 0 || err != ErrUnsupportedFormat {
		t.Error(n, err)
	}
	still, _ := os.ReadFile("testdata/lossy.webp")
	if n, err := last(still); n != 1 || err != nil {
		t.Error(n, err)
	}
	for range WebPFrames(bytes.NewReader(file)) {
		break // must not go on
	}
}

func FuzzWebPFrames(f *testing.F) {
	f.Add(animatedWebP(f))
	for _, name := range []string{"lossy", "lossy-alpha"} {
		file, _ := os.ReadFile("testdata/" + name + ".webp")
		f.Add(file)
	}
	f.Fuzz(func(t *testing.T, file []byte) {
		n := 0
		for frame, err := range WebPFrames(bytes.NewReader(file), MaxPixels(1<<16)) {
			if err == nil && frame.Image.Rect.Empty() {
				t.Fatal("empty picture")
			}
			if n++; n == 20 {
				break
			}
		}
	})
}
