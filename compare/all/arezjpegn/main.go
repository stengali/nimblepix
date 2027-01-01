package main

import (
	"bytes"
	h "compareall/bench"
	"github.com/gen2brain/jpegn"
	"github.com/pgaskin/arez"
	"image"
	_ "image/png"
)

func main() {
	h.Main("arez+jpegn", func(f []byte, w, ht int) []byte {
		var m image.Image
		if f[0] == 0xff {
			c := h.Must(jpegn.DecodeConfig(bytes.NewReader(f)))
			a, b := h.Fit(c.Width, c.Height, w, ht)
			d := 1
			for d < 8 && c.Width/(2*d) >= 2*a && c.Height/(2*d) >= 2*b {
				d *= 2
			}
			m = h.Must(jpegn.Decode(bytes.NewReader(f), &jpegn.Options{ScaleDenom: d, AutoRotate: true}))
		} else {
			var err error
			m, _, err = image.Decode(bytes.NewReader(f))
			if err != nil {
				panic(err)
			}
		}
		a, b := h.Fit(m.Bounds().Dx(), m.Bounds().Dy(), w, ht)
		o := image.NewYCbCr(image.Rect(0, 0, a, b), image.YCbCrSubsampleRatio420)
		if err := arez.Convert(o, m, arez.Lanczos(3)); err != nil {
			panic(err)
		}
		var bf bytes.Buffer
		if err := jpegn.Encode(&bf, o, &jpegn.EncodeOptions{Quality: h.Q, Subsampling: jpegn.Subsample420}); err != nil {
			panic(err)
		}
		return bf.Bytes()
	})
}
