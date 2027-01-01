package main

import (
	"bytes"
	h "compareall/bench"
	imaging "github.com/stengali/nimblepix"
)

func main() {
	h.Main("nimbleshrink", func(f []byte, w, ht int) []byte {
		m := h.Must(imaging.Decode(bytes.NewReader(f), imaging.AutoOrientation(true), imaging.ShrinkFor(w, ht)))
		var b bytes.Buffer
		if err := imaging.Encode(&b, imaging.Fit(m, w, ht, imaging.Lanczos), imaging.JPEG, imaging.JPEGQuality(h.Q)); err != nil {
			panic(err)
		}
		return b.Bytes()
	})
}
