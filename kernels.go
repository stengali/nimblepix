//go:build amd64 || arm64

package nimblepix

// The vector kernels, in kernels_amd64.s and kernels_arm64.s. They read and
// write only what the callers in weights.go and alpha.go have checked.

//go:noescape
func vertASM(dst, src *uint8, stride int, w *int16, pairs, n, shift int)

//go:noescape
func horiz1ASM(dst, src *uint8, starts *int32, w *int16, taps, n, shift int)

//go:noescape
func horiz4ASM(dst, src *uint8, starts *int32, w *int16, taps, n, shift int)

//go:noescape
func premulASM(acc *float32, row *uint8, weight float32, n int)

//go:noescape
func limitASM(acc *float32, n int)

//go:noescape
func horizFASM(dst, acc *float32, starts *int32, w *float32, pairs, n int)

//go:noescape
func idctASM(dst *uint8, stride int, coef *int16, quant, tmp *int32)

//go:noescape
func lumaASM(dst, src *uint8, n int)

//go:noescape
func chromaASM(cb, cr, a, b *uint8, n int)

//go:noescape
func fdctASM(out *int16, src *uint8, stride int, factor *float32, tmp *int32, mask *uint64)

//go:noescape
func idct4ASM(dst *uint8, stride int, coef *int16, quant *int32)
