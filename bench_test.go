package nimblepix

import "testing"

func BenchmarkResizePhoto(b *testing.B) {
	img := samples(4000, 3000)["YCbCrSubsampleRatio420"]
	run := func(name string, simd bool) {
		b.Run(name, func(b *testing.B) {
			if simd && !useSIMD {
				b.Skip("no vector code on this machine")
			}
			defer func(old bool) { useSIMD = old }(useSIMD)
			useSIMD = simd
			for b.Loop() {
				Resize(img, 800, 600, Lanczos)
			}
		})
	}
	run("vector", true)
	run("plain", false)
}
