package main

import (
	h "compareall/bench"
	"github.com/davidbyttow/govips/v2/vips"
	"os"
	"strconv"
)

func main() {
	c, _ := strconv.Atoi(os.Getenv("THREADS"))
	vips.LoggingSettings(nil, vips.LogLevelError)
	vips.Startup(&vips.Config{ConcurrencyLevel: max(1, c)})
	h.Main("govips", func(f []byte, w, ht int) []byte {
		m := h.Must(vips.NewThumbnailWithSizeFromBuffer(f, w, ht, vips.InterestingNone, vips.SizeDown))
		defer m.Close()
		p := vips.NewJpegExportParams()
		p.Quality = h.Q
		p.Interlace = false
		p.StripMetadata = true
		p.SubsampleMode = vips.VipsForeignSubsampleOn
		o, _, err := m.ExportJpeg(p)
		if err != nil {
			panic(err)
		}
		return o
	})
}
