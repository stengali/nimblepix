//go:build !amd64 && !arm64

package nimblepix

var useSIMD = false

func vertASM(dst, src *uint8, stride int, w *int16, pairs, n, shift int)     {}
func horiz1ASM(dst, src *uint8, starts *int32, w *int16, taps, n, shift int) {}
func horiz4ASM(dst, src *uint8, starts *int32, w *int16, taps, n, shift int) {}
func premulASM(acc *float32, row *uint8, weight float32, n int)              {}
func limitASM(acc *float32, n int)                                           {}
func horizFASM(dst, acc *float32, starts *int32, w *float32, pairs, n int)   {}
func idctASM(dst *uint8, stride int, coef *int16, quant, tmp *int32)         {}
