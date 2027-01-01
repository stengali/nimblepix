package main

import (
	"bytes"
	h "compareall/bench"
	"context"
	gimg "github.com/divyam234/gimg"
	"github.com/divyam234/gimg/process"
	"os"
	"strconv"
)

func main() {
	c, _ := strconv.Atoi(os.Getenv("WORKERS"))
	p := h.Must(process.New(process.Config{Concurrency: max(1, c), Workers: 1}))
	h.Main("gimg", func(f []byte, w, ht int) []byte {
		var b bytes.Buffer
		_, err := p.Transform(context.Background(), &b, bytes.NewReader(f), process.Options{Width: w, Height: ht, Mode: process.Fit, Filter: gimg.Lanczos3, JPEGShrink: true, Encode: process.EncodeOptions{Format: process.JPEG, Quality: h.Q}})
		if err != nil {
			panic(err)
		}
		return b.Bytes()
	})
}
