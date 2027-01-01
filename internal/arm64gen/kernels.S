// NEON kernels in GNU assembler syntax. gen.sh turns them into
// kernels_arm64.s, because Go's own assembler lacks some of these
// instructions in older releases.
//
// Arguments arrive in x0, x1, ... in the order of the Go declaration. Only
// x8 to x15 and the vector registers are used besides them.

//FUNC vertASM dst src stride w pairs n shift
	dup	v31.4s, w6
	neg	v31.4s, v31.4s
	mov	w8, #1
	sub	w9, w6, #1
	lsl	w8, w8, w9
	dup	v30.4s, w8
	lsl	x4, x4, #1
1:	mov	v16.16b, v30.16b
	mov	v17.16b, v30.16b
	mov	v18.16b, v30.16b
	mov	v19.16b, v30.16b
	mov	v20.16b, v30.16b
	mov	v21.16b, v30.16b
	mov	v22.16b, v30.16b
	mov	v23.16b, v30.16b
	mov	x8, x1
	mov	x9, x3
	mov	x10, x4
2:	ld1r	{v0.8h}, [x9], #2
	ldp	q1, q2, [x8]
	add	x8, x8, x2
	uxtl	v3.8h, v1.8b
	uxtl2	v4.8h, v1.16b
	uxtl	v5.8h, v2.8b
	uxtl2	v6.8h, v2.16b
	smlal	v16.4s, v3.4h, v0.4h
	smlal2	v17.4s, v3.8h, v0.8h
	smlal	v18.4s, v4.4h, v0.4h
	smlal2	v19.4s, v4.8h, v0.8h
	smlal	v20.4s, v5.4h, v0.4h
	smlal2	v21.4s, v5.8h, v0.8h
	smlal	v22.4s, v6.4h, v0.4h
	smlal2	v23.4s, v6.8h, v0.8h
	subs	x10, x10, #1
	b.ne	2b
	sshl	v16.4s, v16.4s, v31.4s
	sshl	v17.4s, v17.4s, v31.4s
	sshl	v18.4s, v18.4s, v31.4s
	sshl	v19.4s, v19.4s, v31.4s
	sshl	v20.4s, v20.4s, v31.4s
	sshl	v21.4s, v21.4s, v31.4s
	sshl	v22.4s, v22.4s, v31.4s
	sshl	v23.4s, v23.4s, v31.4s
	sqxtn	v16.4h, v16.4s
	sqxtn2	v16.8h, v17.4s
	sqxtn	v18.4h, v18.4s
	sqxtn2	v18.8h, v19.4s
	sqxtn	v20.4h, v20.4s
	sqxtn2	v20.8h, v21.4s
	sqxtn	v22.4h, v22.4s
	sqxtn2	v22.8h, v23.4s
	sqxtun	v16.8b, v16.8h
	sqxtun2	v16.16b, v18.8h
	sqxtun	v20.8b, v20.8h
	sqxtun2	v20.16b, v22.8h
	stp	q16, q20, [x0], #32
	add	x1, x1, #32
	subs	x5, x5, #32
	b.ne	1b

//FUNC horiz1ASM dst src starts w taps n shift
	dup	v31.4s, w6
	neg	v31.4s, v31.4s
	mov	w8, #1
	sub	w9, w6, #1
	lsl	w8, w8, w9
	fmov	s30, w8
1:	mov	v0.16b, v30.16b
	movi	v1.4s, #0
	ldrsw	x8, [x2], #4
	add	x8, x1, x8
	mov	x10, x4
2:	ldr	d2, [x8], #8
	ldr	q3, [x3], #16
	uxtl	v2.8h, v2.8b
	smlal	v0.4s, v2.4h, v3.4h
	smlal2	v1.4s, v2.8h, v3.8h
	subs	x10, x10, #8
	b.ne	2b
	add	v0.4s, v0.4s, v1.4s
	addv	s0, v0.4s
	sshl	v0.4s, v0.4s, v31.4s
	sqxtn	v0.4h, v0.4s
	sqxtun	v0.8b, v0.8h
	st1	{v0.b}[0], [x0], #1
	subs	x5, x5, #1
	b.ne	1b

//FUNC horiz4ASM dst src starts w taps n shift
	dup	v31.4s, w6
	neg	v31.4s, v31.4s
	mov	w8, #1
	sub	w9, w6, #1
	lsl	w8, w8, w9
	dup	v30.4s, w8
1:	mov	v0.16b, v30.16b
	movi	v1.4s, #0
	ldrsw	x8, [x2], #4
	add	x8, x1, x8, lsl #2
	mov	x10, x4
2:	ldr	q2, [x8], #16
	ldr	d3, [x3], #8
	uxtl	v4.8h, v2.8b
	uxtl2	v5.8h, v2.16b
	smlal	v0.4s, v4.4h, v3.h[0]
	smlal2	v1.4s, v4.8h, v3.h[1]
	smlal	v0.4s, v5.4h, v3.h[2]
	smlal2	v1.4s, v5.8h, v3.h[3]
	subs	x10, x10, #4
	b.ne	2b
	add	v0.4s, v0.4s, v1.4s
	sshl	v0.4s, v0.4s, v31.4s
	sqxtn	v0.4h, v0.4s
	sqxtun	v0.8b, v0.8h
	str	s0, [x0], #4
	subs	x5, x5, #1
	b.ne	1b

//FUNC premulASM acc row weight n
	dup	v30.4s, w2
	fmov	v29.4s, #1.0
1:	ldr	d0, [x1], #8
	uxtl	v0.8h, v0.8b
	uxtl	v1.4s, v0.4h
	uxtl2	v2.4s, v0.8h
	ucvtf	v1.4s, v1.4s
	ucvtf	v2.4s, v2.4s
	fmul	v3.4s, v30.4s, v1.s[3]
	fmul	v4.4s, v30.4s, v2.s[3]
	mov	v1.s[3], v29.s[0]
	mov	v2.s[3], v29.s[0]
	fmul	v1.4s, v1.4s, v3.4s
	fmul	v2.4s, v2.4s, v4.4s
	ldp	q5, q6, [x0]
	fadd	v5.4s, v5.4s, v1.4s
	fadd	v6.4s, v6.4s, v2.4s
	stp	q5, q6, [x0], #32
	subs	x3, x3, #2
	b.ne	1b

//FUNC limitASM acc n
	movi	v31.4s, #0
	mov	w8, #0x437f0000
	dup	v30.4s, w8
1:	ldr	q0, [x0]
	fmax	v0.4s, v0.4s, v31.4s
	fmin	v1.4s, v0.4s, v30.4s
	fmul	v2.4s, v30.4s, v1.s[3]
	mov	v2.s[3], v30.s[0]
	fmin	v0.4s, v0.4s, v2.4s
	str	q0, [x0], #16
	subs	x1, x1, #1
	b.ne	1b

//FUNC horizFASM dst acc starts w pairs n
1:	movi	v0.4s, #0
	movi	v1.4s, #0
	ldrsw	x8, [x2], #4
	add	x8, x1, x8, lsl #4
	mov	x10, x4
2:	ldp	q2, q3, [x8], #32
	ldr	d4, [x3], #8
	fmul	v2.4s, v2.4s, v4.s[0]
	fmul	v3.4s, v3.4s, v4.s[1]
	fadd	v0.4s, v0.4s, v2.4s
	fadd	v1.4s, v1.4s, v3.4s
	subs	x10, x10, #1
	b.ne	2b
	fadd	v0.4s, v0.4s, v1.4s
	str	q0, [x0], #16
	subs	x5, x5, #1
	b.ne	1b
