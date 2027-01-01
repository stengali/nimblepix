package imaging

// Implemented in kernels_amd64.s.
func cpuid(eax, ecx uint32) (a, b, c, d uint32)
func xgetbv() (eax, edx uint32)

//go:noescape
func vertAVX2(dst, src *uint8, stride int, w *int16, pairs, n, shift int)

//go:noescape
func horiz1AVX2(dst, src *uint8, starts *int32, w *int16, taps, n, shift int)

//go:noescape
func horiz4AVX2(dst, src *uint8, starts *int32, w *int16, taps, n, shift int)

// useSIMD reports whether the AVX2 kernels can run on this machine. Tests
// switch it off to check that both code paths agree.
var useSIMD = hasAVX2()

func hasAVX2() bool {
	maxLeaf, _, _, _ := cpuid(0, 0)
	if maxLeaf < 7 {
		return false
	}
	const osxsaveAVX = 1<<27 | 1<<28
	if _, _, c, _ := cpuid(1, 0); c&osxsaveAVX != osxsaveAVX {
		return false
	}
	if lo, _ := xgetbv(); lo&6 != 6 { // the OS saves XMM and YMM state
		return false
	}
	_, b, _, _ := cpuid(7, 0)
	return b&(1<<5) != 0
}
