package main

import (
	"bytes"
	h "compareall/bench"
	"github.com/go-images/images"
)

func main() {
	h.Main("goimages", func(f []byte, w, ht int) []byte {
		m := h.Must(images.Decode(bytes.NewReader(f)))
		a, b := h.Fit(m.Bounds().Dx(), m.Bounds().Dy(), w, ht)
		return h.StdJPEG(h.Must(images.Resize(m, a, b, images.Area)))
	})
}
