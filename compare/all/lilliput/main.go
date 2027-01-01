package main

import (
	h "compareall/bench"

	"github.com/discord/lilliput"
)

func main() {
	ops := lilliput.NewImageOps(8192)
	buf := make([]byte, 50<<20)
	h.Main("lilliput", func(f []byte, w, ht int) []byte {
		d := h.Must(lilliput.NewDecoder(f))
		defer d.Close()
		hd := h.Must(d.Header())
		a, b := h.Fit(hd.Width(), hd.Height(), w, ht)
		return h.Must(ops.Transform(d, &lilliput.ImageOptions{FileType: ".jpeg", Width: a, Height: b, ResizeMethod: lilliput.ImageOpsResize, NormalizeOrientation: true, EncodeOptions: map[int]int{lilliput.JpegQuality: h.Q}}, buf))
	})
}
