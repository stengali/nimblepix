package main

import (
	"bytes"
	h "compareall/bench"
	"recursiveai.org/go/oneimage"
)

func main() {
	h.Main("oneimage", func(f []byte, w, ht int) []byte {
		m := h.Must(oneimage.ThumbnailBytes(f, w, ht))
		var b bytes.Buffer
		if err := oneimage.EncodeJPEG(&b, m, &oneimage.JPEGOptions{Quality: h.Q, StripMetadata: true}); err != nil {
			panic(err)
		}
		return b.Bytes()
	})
}
