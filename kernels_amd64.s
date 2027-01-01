#include "textflag.h"

// func cpuid(eax, ecx uint32) (a, b, c, d uint32)
TEXT ·cpuid(SB), NOSPLIT, $0-24
	MOVL eax+0(FP), AX
	MOVL ecx+4(FP), CX
	CPUID
	MOVL AX, a+8(FP)
	MOVL BX, b+12(FP)
	MOVL CX, c+16(FP)
	MOVL DX, d+20(FP)
	RET

// func xgetbv() (eax, edx uint32)
TEXT ·xgetbv(SB), NOSPLIT, $0-8
	XORL CX, CX
	XGETBV
	MOVL AX, eax+0(FP)
	MOVL DX, edx+4(FP)
	RET

// Dword order that undoes the lane interleaving of two pack steps.
DATA unpack<>+0(SB)/4, $0
DATA unpack<>+4(SB)/4, $4
DATA unpack<>+8(SB)/4, $1
DATA unpack<>+12(SB)/4, $5
DATA unpack<>+16(SB)/4, $2
DATA unpack<>+20(SB)/4, $6
DATA unpack<>+24(SB)/4, $3
DATA unpack<>+28(SB)/4, $7
GLOBL unpack<>(SB), RODATA|NOPTR, $32

// Groups two RGBA pixels as r0 r1 g0 g1 b0 b1 a0 a1, twice.
DATA pairpx<>+0(SB)/8, $0x0703060205010400
DATA pairpx<>+8(SB)/8, $0x0f0b0e0a0d090c08
GLOBL pairpx<>(SB), RODATA|NOPTR, $16

// Repeats weights 0,1 over the low lane and weights 2,3 over the high lane.
DATA pairw<>+0(SB)/8, $0x0302010003020100
DATA pairw<>+8(SB)/8, $0x0302010003020100
DATA pairw<>+16(SB)/8, $0x0706050407060504
DATA pairw<>+24(SB)/8, $0x0706050407060504
GLOBL pairw<>(SB), RODATA|NOPTR, $32

// func vertASM(dst, src *uint8, stride int, w *int16, pairs, n, shift int)
// n is a multiple of 32. Two source rows are consumed per step.
TEXT ·vertASM(SB), NOSPLIT, $0-56
	MOVQ         dst+0(FP), DI
	MOVQ         src+8(FP), SI
	MOVQ         stride+16(FP), DX
	MOVQ         w+24(FP), BX
	MOVQ         pairs+32(FP), R8
	MOVQ         n+40(FP), R9
	MOVQ         shift+48(FP), CX
	VMOVQ        CX, X15
	MOVL         $1, AX
	DECQ         CX
	SHLL         CX, AX
	VMOVD        AX, X14
	VPBROADCASTD X14, Y14
	VMOVDQU      unpack<>(SB), Y12

vblock:
	VMOVDQA Y14, Y0
	VMOVDQA Y14, Y1
	VMOVDQA Y14, Y2
	VMOVDQA Y14, Y3
	MOVQ    SI, R10
	MOVQ    BX, R11
	MOVQ    R8, R12

vtaps:
	VPBROADCASTD (R11), Y13
	VMOVDQU      (R10), X4
	VMOVDQU      (R10)(DX*1), X5
	VMOVDQU      16(R10), X8
	VMOVDQU      16(R10)(DX*1), X9
	VPUNPCKLBW   X5, X4, X6
	VPUNPCKHBW   X5, X4, X7
	VPUNPCKLBW   X9, X8, X10
	VPUNPCKHBW   X9, X8, X11
	VPMOVZXBW    X6, Y6
	VPMOVZXBW    X7, Y7
	VPMOVZXBW    X10, Y10
	VPMOVZXBW    X11, Y11
	VPMADDWD     Y13, Y6, Y6
	VPMADDWD     Y13, Y7, Y7
	VPMADDWD     Y13, Y10, Y10
	VPMADDWD     Y13, Y11, Y11
	VPADDD       Y6, Y0, Y0
	VPADDD       Y7, Y1, Y1
	VPADDD       Y10, Y2, Y2
	VPADDD       Y11, Y3, Y3
	LEAQ         (R10)(DX*2), R10
	ADDQ         $4, R11
	DECQ         R12
	JNZ          vtaps

	VPSRAD    X15, Y0, Y0
	VPSRAD    X15, Y1, Y1
	VPSRAD    X15, Y2, Y2
	VPSRAD    X15, Y3, Y3
	VPACKSSDW Y1, Y0, Y0
	VPACKSSDW Y3, Y2, Y2
	VPACKUSWB Y2, Y0, Y0
	VPERMD    Y0, Y12, Y0
	VMOVDQU   Y0, (DI)
	ADDQ      $32, DI
	ADDQ      $32, SI
	SUBQ      $32, R9
	JNZ       vblock
	VZEROUPPER
	RET

// func horiz1ASM(dst, src *uint8, starts *int32, w *int16, taps, n, shift int)
// taps is a multiple of 8.
TEXT ·horiz1ASM(SB), NOSPLIT, $0-56
	MOVQ  dst+0(FP), DI
	MOVQ  src+8(FP), SI
	MOVQ  starts+16(FP), DX
	MOVQ  w+24(FP), R11
	MOVQ  taps+32(FP), R8
	MOVQ  n+40(FP), R9
	MOVQ  shift+48(FP), CX
	VMOVQ CX, X15
	MOVL  $1, AX
	DECQ  CX
	SHLL  CX, AX
	VMOVD AX, X14

h1pixel:
	VMOVDQA X14, X0
	MOVLQSX (DX), R10
	ADDQ    SI, R10
	MOVQ    R8, R12
	SUBQ    $16, R12
	JLT     h1tail

h1sixteen:
	VPMOVZXBW (R10), Y1
	VPMADDWD  (R11), Y1, Y1
	VPADDD    Y1, Y0, Y0
	ADDQ      $16, R10
	ADDQ      $32, R11
	SUBQ      $16, R12
	JGE       h1sixteen

h1tail:
	ADDQ      $16, R12
	JZ        h1sum
	VPMOVZXBW (R10), X1
	VPMADDWD  (R11), X1, X1
	VPADDD    Y1, Y0, Y0
	ADDQ      $16, R11

h1sum:
	VEXTRACTI128 $1, Y0, X1
	VPADDD       X1, X0, X0
	VPSHUFD      $0x4E, X0, X1
	VPADDD       X1, X0, X0
	VPSHUFD      $0xB1, X0, X1
	VPADDD       X1, X0, X0
	VPSRAD       X15, X0, X0
	VPACKSSDW    X0, X0, X0
	VPACKUSWB    X0, X0, X0
	VPEXTRB      $0, X0, (DI)
	INCQ         DI
	ADDQ         $4, DX
	DECQ         R9
	JNZ          h1pixel
	VZEROUPPER
	RET

// func horiz4ASM(dst, src *uint8, starts *int32, w *int16, taps, n, shift int)
// taps is a multiple of 4; starts are in pixels.
TEXT ·horiz4ASM(SB), NOSPLIT, $0-56
	MOVQ         dst+0(FP), DI
	MOVQ         src+8(FP), SI
	MOVQ         starts+16(FP), DX
	MOVQ         w+24(FP), R11
	MOVQ         taps+32(FP), R8
	MOVQ         n+40(FP), R9
	MOVQ         shift+48(FP), CX
	VMOVQ        CX, X15
	MOVL         $1, AX
	DECQ         CX
	SHLL         CX, AX
	VMOVD        AX, X14
	VPBROADCASTD X14, X14
	VMOVDQU      pairpx<>(SB), X13
	VMOVDQU      pairw<>(SB), Y12
	SHRQ         $2, R8

h4pixel:
	VMOVDQA X14, X0
	MOVLQSX (DX), R10
	LEAQ    (SI)(R10*4), R10
	MOVQ    R8, R12

h4taps:
	VMOVDQU      (R10), X1
	VPSHUFB      X13, X1, X1
	VPMOVZXBW    X1, Y1
	VPBROADCASTQ (R11), Y2
	VPSHUFB      Y12, Y2, Y2
	VPMADDWD     Y2, Y1, Y1
	VPADDD       Y1, Y0, Y0
	ADDQ         $16, R10
	ADDQ         $8, R11
	DECQ         R12
	JNZ          h4taps

	VEXTRACTI128 $1, Y0, X1
	VPADDD       X1, X0, X0
	VPSRAD       X15, X0, X0
	VPACKSSDW    X0, X0, X0
	VPACKUSWB    X0, X0, X0
	VMOVD        X0, (DI)
	ADDQ         $4, DI
	ADDQ         $4, DX
	DECQ         R9
	JNZ          h4pixel
	VZEROUPPER
	RET

DATA f255<>+0(SB)/4, $255.0
GLOBL f255<>(SB), RODATA|NOPTR, $4
DATA fone<>+0(SB)/4, $1.0
GLOBL fone<>(SB), RODATA|NOPTR, $4

// func premulASM(acc *float32, row *uint8, weight float32, n int)
// n is a multiple of 2 pixels.
TEXT ·premulASM(SB), NOSPLIT, $0-32
	MOVQ         acc+0(FP), DI
	MOVQ         row+8(FP), SI
	VBROADCASTSS weight+16(FP), Y5
	MOVQ         n+24(FP), CX
	VBROADCASTSS fone<>(SB), Y4

premul:
	VPMOVZXBD (SI), Y0
	VCVTDQ2PS Y0, Y0
	VPERMILPS $0xFF, Y0, Y1
	VMULPS    Y5, Y1, Y1
	VBLENDPS  $0x88, Y4, Y0, Y0
	VMULPS    Y1, Y0, Y0
	VADDPS    (DI), Y0, Y0
	VMOVUPS   Y0, (DI)
	ADDQ      $8, SI
	ADDQ      $32, DI
	SUBQ      $2, CX
	JNZ       premul
	VZEROUPPER
	RET

// func limitASM(acc *float32, n int)
TEXT ·limitASM(SB), NOSPLIT, $0-16
	MOVQ         acc+0(FP), DI
	MOVQ         n+8(FP), CX
	VXORPS       X7, X7, X7
	VBROADCASTSS f255<>(SB), X6

limit:
	VMOVUPS   (DI), X0
	VMAXPS    X7, X0, X0
	VMINPS    X6, X0, X1
	VPERMILPS $0xFF, X1, X1
	VMULPS    X6, X1, X1
	VBLENDPS  $0x08, X6, X1, X1
	VMINPS    X1, X0, X0
	VMOVUPS   X0, (DI)
	ADDQ      $16, DI
	DECQ      CX
	JNZ       limit
	VZEROUPPER
	RET

// func horizFASM(dst, acc *float32, starts *int32, w *float32, pairs, n int)
TEXT ·horizFASM(SB), NOSPLIT, $0-48
	MOVQ dst+0(FP), DI
	MOVQ acc+8(FP), SI
	MOVQ starts+16(FP), DX
	MOVQ w+24(FP), R11
	MOVQ pairs+32(FP), R8
	MOVQ n+40(FP), R9

hfpixel:
	VXORPS  Y0, Y0, Y0
	MOVLQSX (DX), R10
	SHLQ    $4, R10
	ADDQ    SI, R10
	MOVQ    R8, R12

hftaps:
	VBROADCASTSS (R11), X1
	VBROADCASTSS 4(R11), X2
	VINSERTF128  $1, X2, Y1, Y1
	VMULPS       (R10), Y1, Y1
	VADDPS       Y1, Y0, Y0
	ADDQ         $32, R10
	ADDQ         $8, R11
	DECQ         R12
	JNZ          hftaps

	VEXTRACTF128 $1, Y0, X1
	VADDPS       X1, X0, X0
	VMOVUPS      X0, (DI)
	ADDQ         $16, DI
	ADDQ         $4, DX
	DECQ         R9
	JNZ          hfpixel
	VZEROUPPER
	RET

// The constants of transform8 in jpeg.go.
DATA idctk<>+0(SB)/4, $4433
DATA idctk<>+4(SB)/4, $15137
DATA idctk<>+8(SB)/4, $6270
DATA idctk<>+12(SB)/4, $9633
DATA idctk<>+16(SB)/4, $-7373
DATA idctk<>+20(SB)/4, $-20995
DATA idctk<>+24(SB)/4, $-16069
DATA idctk<>+28(SB)/4, $-3196
DATA idctk<>+32(SB)/4, $2446
DATA idctk<>+36(SB)/4, $16819
DATA idctk<>+40(SB)/4, $25172
DATA idctk<>+44(SB)/4, $12299
DATA idctk<>+48(SB)/4, $1024
DATA idctk<>+52(SB)/4, $33685504
GLOBL idctk<>(SB), RODATA|NOPTR, $56

#define MULK(at, src, dst) \
	VPBROADCASTD idctk<>+at(SB), Y15 \
	VPMULLD Y15, src, dst

// Transforms Y0 to Y7, each one input for 8 transforms side by side. The
// results end up in Y8, Y9, Y10, Y11, Y4, Y5, Y6, Y7.
#define TRANSFORM(round, shift) \
	VPADDD Y2, Y6, Y8 \
	MULK(0, Y8, Y8) \
	MULK(4, Y6, Y9) \
	VPSUBD Y9, Y8, Y9 \
	MULK(8, Y2, Y10) \
	VPADDD Y10, Y8, Y8 \
	VPADDD Y4, Y0, Y10 \
	VPSUBD Y4, Y0, Y11 \
	VPSLLD $13, Y10, Y10 \
	VPSLLD $13, Y11, Y11 \
	VPBROADCASTD idctk<>+round(SB), Y15 \
	VPADDD Y15, Y10, Y10 \
	VPADDD Y15, Y11, Y11 \
	VPADDD Y8, Y10, Y0 \
	VPSUBD Y8, Y10, Y4 \
	VPADDD Y9, Y11, Y2 \
	VPSUBD Y9, Y11, Y6 \
	VPADDD Y7, Y3, Y8 \
	VPADDD Y5, Y1, Y9 \
	VPADDD Y8, Y9, Y10 \
	MULK(12, Y10, Y10) \
	MULK(24, Y8, Y8) \
	VPADDD Y10, Y8, Y8 \
	MULK(28, Y9, Y9) \
	VPADDD Y10, Y9, Y9 \
	VPADDD Y7, Y1, Y10 \
	MULK(16, Y10, Y10) \
	VPADDD Y5, Y3, Y11 \
	MULK(20, Y11, Y11) \
	MULK(32, Y7, Y7) \
	VPADDD Y10, Y7, Y7 \
	VPADDD Y8, Y7, Y7 \
	MULK(36, Y5, Y5) \
	VPADDD Y11, Y5, Y5 \
	VPADDD Y9, Y5, Y5 \
	MULK(40, Y3, Y3) \
	VPADDD Y11, Y3, Y3 \
	VPADDD Y8, Y3, Y3 \
	MULK(44, Y1, Y1) \
	VPADDD Y10, Y1, Y1 \
	VPADDD Y9, Y1, Y1 \
	VPADDD Y1, Y0, Y8 \
	VPSUBD Y1, Y0, Y12 \
	VPADDD Y3, Y2, Y9 \
	VPSUBD Y3, Y2, Y13 \
	VPADDD Y5, Y6, Y10 \
	VPSUBD Y5, Y6, Y14 \
	VPADDD Y7, Y4, Y11 \
	VPSUBD Y7, Y4, Y4 \
	VPSRAD $shift, Y8, Y8 \
	VPSRAD $shift, Y9, Y9 \
	VPSRAD $shift, Y10, Y10 \
	VPSRAD $shift, Y11, Y11 \
	VPSRAD $shift, Y4, Y4 \
	VPSRAD $shift, Y14, Y5 \
	VPSRAD $shift, Y13, Y6 \
	VPSRAD $shift, Y12, Y7

// Turns rows into columns: from where TRANSFORM leaves them to Y0 to Y7.
#define TURN \
	VPUNPCKLDQ Y9, Y8, Y0 \
	VPUNPCKHDQ Y9, Y8, Y1 \
	VPUNPCKLDQ Y11, Y10, Y2 \
	VPUNPCKHDQ Y11, Y10, Y3 \
	VPUNPCKLDQ Y5, Y4, Y8 \
	VPUNPCKHDQ Y5, Y4, Y9 \
	VPUNPCKLDQ Y7, Y6, Y10 \
	VPUNPCKHDQ Y7, Y6, Y11 \
	VPUNPCKLQDQ Y2, Y0, Y4 \
	VPUNPCKHQDQ Y2, Y0, Y5 \
	VPUNPCKLQDQ Y3, Y1, Y6 \
	VPUNPCKHQDQ Y3, Y1, Y7 \
	VPUNPCKLQDQ Y10, Y8, Y12 \
	VPUNPCKHQDQ Y10, Y8, Y13 \
	VPUNPCKLQDQ Y11, Y9, Y14 \
	VPUNPCKHQDQ Y11, Y9, Y15 \
	VPERM2I128 $0x20, Y12, Y4, Y0 \
	VPERM2I128 $0x20, Y13, Y5, Y1 \
	VPERM2I128 $0x20, Y14, Y6, Y2 \
	VPERM2I128 $0x20, Y15, Y7, Y3 \
	VPERM2I128 $0x31, Y12, Y4, Y4 \
	VPERM2I128 $0x31, Y13, Y5, Y5 \
	VPERM2I128 $0x31, Y14, Y6, Y6 \
	VPERM2I128 $0x31, Y15, Y7, Y7

#define LOAD(n, reg) \
	VPMOVSXWD (n*16)(SI), reg \
	VPMULLD (n*32)(BX), reg, reg

// func idctASM(dst *uint8, stride int, coef *int16, quant, tmp *int32)
TEXT ·idctASM(SB), NOSPLIT, $0-40
	MOVQ dst+0(FP), DI
	MOVQ stride+8(FP), DX
	MOVQ coef+16(FP), SI
	MOVQ quant+24(FP), BX
	LOAD(0, Y0)
	LOAD(1, Y1)
	LOAD(2, Y2)
	LOAD(3, Y3)
	LOAD(4, Y4)
	LOAD(5, Y5)
	LOAD(6, Y6)
	LOAD(7, Y7)
	TRANSFORM(48, 11)
	TURN
	TRANSFORM(52, 18)
	TURN
	VPACKSSDW Y1, Y0, Y0
	VPACKSSDW Y3, Y2, Y2
	VPACKSSDW Y5, Y4, Y4
	VPACKSSDW Y7, Y6, Y6
	VPACKUSWB Y2, Y0, Y0
	VPACKUSWB Y6, Y4, Y4
	// Each half row is a dword: rows 0 to 3 in the low lane, then again.
	VEXTRACTI128 $1, Y0, X1
	VEXTRACTI128 $1, Y4, X5
	VPUNPCKLDQ X1, X0, X2
	VPUNPCKHDQ X1, X0, X3
	VPUNPCKLDQ X5, X4, X6
	VPUNPCKHDQ X5, X4, X7
	LEAQ (DX)(DX*2), CX
	LEAQ (DI)(DX*4), R8
	VMOVQ X2, (DI)
	VMOVHPS X2, (DI)(DX*1)
	VMOVQ X3, (DI)(DX*2)
	VMOVHPS X3, (DI)(CX*1)
	VMOVQ X6, (R8)
	VMOVHPS X6, (R8)(DX*1)
	VMOVQ X7, (R8)(DX*2)
	VMOVHPS X7, (R8)(CX*1)
	VZEROUPPER
	RET
