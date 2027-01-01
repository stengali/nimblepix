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

//FUNC idctASM dst stride coef quant tmp
// transform reads v0 to v7, 4 transforms side by side, and leaves the results
// there. It uses v16 to v23, and the constants in v24 to v28.
	.macro	transform round
	add	v16.4s, v2.4s, v6.4s
	mul	v16.4s, v16.4s, v24.s[0]
	mov	v17.16b, v16.16b
	mls	v17.4s, v6.4s, v24.s[1]
	mla	v16.4s, v2.4s, v24.s[2]
	add	v18.4s, v0.4s, v4.4s
	sub	v19.4s, v0.4s, v4.4s
	shl	v18.4s, v18.4s, #13
	shl	v19.4s, v19.4s, #13
	add	v18.4s, v18.4s, \round\().4s
	add	v19.4s, v19.4s, \round\().4s
	add	v0.4s, v18.4s, v16.4s
	sub	v4.4s, v18.4s, v16.4s
	add	v2.4s, v19.4s, v17.4s
	sub	v6.4s, v19.4s, v17.4s
	add	v16.4s, v7.4s, v3.4s
	add	v17.4s, v5.4s, v1.4s
	add	v18.4s, v16.4s, v17.4s
	mul	v18.4s, v18.4s, v24.s[3]
	mov	v19.16b, v18.16b
	mls	v18.4s, v16.4s, v25.s[2]
	mls	v19.4s, v17.4s, v25.s[3]
	add	v20.4s, v7.4s, v1.4s
	mul	v20.4s, v20.4s, v25.s[0]
	add	v21.4s, v5.4s, v3.4s
	mul	v21.4s, v21.4s, v25.s[1]
	mul	v7.4s, v7.4s, v26.s[0]
	sub	v7.4s, v7.4s, v20.4s
	add	v7.4s, v7.4s, v18.4s
	mul	v5.4s, v5.4s, v26.s[1]
	sub	v5.4s, v5.4s, v21.4s
	add	v5.4s, v5.4s, v19.4s
	mul	v3.4s, v3.4s, v26.s[2]
	sub	v3.4s, v3.4s, v21.4s
	add	v3.4s, v3.4s, v18.4s
	mul	v1.4s, v1.4s, v26.s[3]
	sub	v1.4s, v1.4s, v20.4s
	add	v1.4s, v1.4s, v19.4s
	add	v16.4s, v0.4s, v1.4s
	sub	v23.4s, v0.4s, v1.4s
	add	v17.4s, v2.4s, v3.4s
	sub	v22.4s, v2.4s, v3.4s
	add	v18.4s, v6.4s, v5.4s
	sub	v21.4s, v6.4s, v5.4s
	add	v19.4s, v4.4s, v7.4s
	sub	v20.4s, v4.4s, v7.4s
	.endm
	// turn4 makes the 4 rows a to d the columns of w to z.
	.macro	turn4 a b c d w x y z
	trn1	v29.4s, \a\().4s, \b\().4s
	trn2	v30.4s, \a\().4s, \b\().4s
	trn1	v31.4s, \c\().4s, \d\().4s
	trn2	\z\().4s, \c\().4s, \d\().4s
	trn1	\w\().2d, v29.2d, v31.2d
	trn2	\y\().2d, v29.2d, v31.2d
	trn1	\x\().2d, v30.2d, \z\().2d
	trn2	\z\().2d, v30.2d, \z\().2d
	.endm
	.macro	const reg v0 v1 v2 v3
	mov	w8, #\v0
	mov	w9, #\v1
	mov	w10, #\v2
	mov	w11, #\v3
	mov	\reg\().s[0], w8
	mov	\reg\().s[1], w9
	mov	\reg\().s[2], w10
	mov	\reg\().s[3], w11
	.endm
	const	v24 4433 15137 6270 9633
	const	v25 7373 20995 16069 3196
	const	v26 2446 16819 25172 12299
	movi	v27.4s, #4, lsl #8
	movz	w8, #0x202, lsl #16
	dup	v28.4s, w8
	// Columns, 4 at a time. The results go to tmp, each group of 4 by 4
	// turned over: first rows 0 to 3, then rows 4 to 7.
	mov	x12, #2
	mov	x13, x4
1:	ldr	d0, [x2]
	ldr	d1, [x2, #16]
	ldr	d2, [x2, #32]
	ldr	d3, [x2, #48]
	ldr	d4, [x2, #64]
	ldr	d5, [x2, #80]
	ldr	d6, [x2, #96]
	ldr	d7, [x2, #112]
	ldr	q16, [x3]
	ldr	q17, [x3, #32]
	ldr	q18, [x3, #64]
	ldr	q19, [x3, #96]
	ldr	q20, [x3, #128]
	ldr	q21, [x3, #160]
	ldr	q22, [x3, #192]
	ldr	q23, [x3, #224]
	sxtl	v0.4s, v0.4h
	sxtl	v1.4s, v1.4h
	sxtl	v2.4s, v2.4h
	sxtl	v3.4s, v3.4h
	sxtl	v4.4s, v4.4h
	sxtl	v5.4s, v5.4h
	sxtl	v6.4s, v6.4h
	sxtl	v7.4s, v7.4h
	mul	v0.4s, v0.4s, v16.4s
	mul	v1.4s, v1.4s, v17.4s
	mul	v2.4s, v2.4s, v18.4s
	mul	v3.4s, v3.4s, v19.4s
	mul	v4.4s, v4.4s, v20.4s
	mul	v5.4s, v5.4s, v21.4s
	mul	v6.4s, v6.4s, v22.4s
	mul	v7.4s, v7.4s, v23.4s
	transform v27
	.irp	r, 16, 17, 18, 19, 20, 21, 22, 23
	sshr	v\r\().4s, v\r\().4s, #11
	.endr
	turn4	v16 v17 v18 v19 v0 v1 v2 v3
	turn4	v20 v21 v22 v23 v4 v5 v6 v7
	stp	q0, q1, [x13]
	stp	q2, q3, [x13, #32]
	stp	q4, q5, [x13, #128]
	stp	q6, q7, [x13, #160]
	add	x13, x13, #64
	add	x2, x2, #8
	add	x3, x3, #16
	subs	x12, x12, #1
	b.ne	1b
	// Rows, 4 at a time.
	mov	x12, #2
2:	ldp	q0, q1, [x4]
	ldp	q2, q3, [x4, #32]
	ldp	q4, q5, [x4, #64]
	ldp	q6, q7, [x4, #96]
	add	x4, x4, #128
	transform v28
	.irp	r, 16, 17, 18, 19, 20, 21, 22, 23
	sshr	v\r\().4s, v\r\().4s, #18
	.endr
	turn4	v16 v17 v18 v19 v0 v1 v2 v3
	turn4	v20 v21 v22 v23 v4 v5 v6 v7
	sqxtn	v0.4h, v0.4s
	sqxtn	v1.4h, v1.4s
	sqxtn	v2.4h, v2.4s
	sqxtn	v3.4h, v3.4s
	sqxtn2	v0.8h, v4.4s
	sqxtn2	v1.8h, v5.4s
	sqxtn2	v2.8h, v6.4s
	sqxtn2	v3.8h, v7.4s
	sqxtun	v0.8b, v0.8h
	sqxtun	v1.8b, v1.8h
	sqxtun	v2.8b, v2.8h
	sqxtun	v3.8b, v3.8h
	str	d0, [x0]
	add	x0, x0, x1
	str	d1, [x0]
	add	x0, x0, x1
	str	d2, [x0]
	add	x0, x0, x1
	str	d3, [x0]
	add	x0, x0, x1
	subs	x12, x12, #1
	b.ne	2b
