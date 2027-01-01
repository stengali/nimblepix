package nimblepix

import (
	"errors"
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
