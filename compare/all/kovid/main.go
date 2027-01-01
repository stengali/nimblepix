package main

import (
	"bytes"
	h "compareall/bench"
	imaging "github.com/kovidgoyal/imaging"
)

func main() {
	h.Main("kovid", func(f []byte, w, ht int) []byte {
		m := h.Must(imaging.Decode(bytes.NewReader(f), imaging.AutoOrientation(true)))
		var b bytes.Buffer
		if err := imaging.Encode(&b, imaging.Fit(m, w, ht, imaging.Lanczos), imaging.JPEG, imaging.JPEGQuality(h.Q)); err != nil {
			panic(err)
		}
		return b.Bytes()
	})
}
