package main

import (
	"bytes"
	h "compareall/bench"
	"github.com/anthonynsimon/bild/transform"
	"image"
	_ "image/jpeg"
	_ "image/png"
)

func main() {
	h.Main("bild", func(f []byte, w, ht int) []byte {
		m, _, err := image.Decode(bytes.NewReader(f))
		if err != nil {
			panic(err)
		}
		a, b := h.Fit(m.Bounds().Dx(), m.Bounds().Dy(), w, ht)
		return h.StdJPEG(transform.Resize(m, a, b, transform.Lanczos))
	})
}
