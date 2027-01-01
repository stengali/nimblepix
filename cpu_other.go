//go:build !amd64

package imaging

var useSIMD = false

func vertAVX2(dst, src *uint8, stride int, w *int16, pairs, n, shift int)     {}
func horiz1AVX2(dst, src *uint8, starts *int32, w *int16, taps, n, shift int) {}
func horiz4AVX2(dst, src *uint8, starts *int32, w *int16, taps, n, shift int) {}
