package nimblepix

import (
	"encoding/binary"
	"errors"
	"image"
	"image/jpeg"
	"io"
	"math"
	"math/bits"
)

// This file writes the most common kind of JPEG: baseline, with colour at half
// the size of the brightness. The files are laid out as those of the standard
// library, which still writes the other kinds of image.

// quantTables are the example tables of the JPEG standard, in the order of the
// file: brightness, then colour. Everyone scales them to get a quality.
var quantTables = [2][64]byte{
	// Luminance.
	{
		16, 11, 12, 14, 12, 10, 16, 14,
		13, 14, 18, 17, 16, 19, 24, 40,
		26, 24, 22, 22, 24, 49, 35, 37,
		29, 40, 58, 51, 61, 60, 57, 51,
		56, 55, 64, 72, 92, 78, 64, 68,
		87, 69, 55, 56, 80, 109, 81, 87,
		95, 98, 103, 104, 103, 62, 77, 113,
		121, 112, 100, 120, 92, 101, 103, 99,
	},
	// Chrominance.
	{
		17, 18, 18, 24, 21, 24, 47, 26,
		26, 47, 99, 66, 56, 66, 99, 99,
		99, 99, 99, 99, 99, 99, 99, 99,
		99, 99, 99, 99, 99, 99, 99, 99,
		99, 99, 99, 99, 99, 99, 99, 99,
		99, 99, 99, 99, 99, 99, 99, 99,
		99, 99, 99, 99, 99, 99, 99, 99,
		99, 99, 99, 99, 99, 99, 99, 99,
	},
}

// codeTables are the example codes of the JPEG standard: how many there are of
// each length, and what they stand for. First those for brightness, averages
// and then the rest, and after that those for colour.
var codeTables = [4]struct {
	counts [16]byte
	values []byte
}{
	// Luminance DC.
	{
		[16]byte{0, 1, 5, 1, 1, 1, 1, 1, 1, 0, 0, 0, 0, 0, 0, 0},
		[]byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11},
	},
	// Luminance AC.
	{
		[16]byte{0, 2, 1, 3, 3, 2, 4, 3, 5, 5, 4, 4, 0, 0, 1, 125},
		[]byte{
			0x01, 0x02, 0x03, 0x00, 0x04, 0x11, 0x05, 0x12,
			0x21, 0x31, 0x41, 0x06, 0x13, 0x51, 0x61, 0x07,
			0x22, 0x71, 0x14, 0x32, 0x81, 0x91, 0xa1, 0x08,
			0x23, 0x42, 0xb1, 0xc1, 0x15, 0x52, 0xd1, 0xf0,
			0x24, 0x33, 0x62, 0x72, 0x82, 0x09, 0x0a, 0x16,
			0x17, 0x18, 0x19, 0x1a, 0x25, 0x26, 0x27, 0x28,
			0x29, 0x2a, 0x34, 0x35, 0x36, 0x37, 0x38, 0x39,
			0x3a, 0x43, 0x44, 0x45, 0x46, 0x47, 0x48, 0x49,
			0x4a, 0x53, 0x54, 0x55, 0x56, 0x57, 0x58, 0x59,
			0x5a, 0x63, 0x64, 0x65, 0x66, 0x67, 0x68, 0x69,
			0x6a, 0x73, 0x74, 0x75, 0x76, 0x77, 0x78, 0x79,
			0x7a, 0x83, 0x84, 0x85, 0x86, 0x87, 0x88, 0x89,
			0x8a, 0x92, 0x93, 0x94, 0x95, 0x96, 0x97, 0x98,
			0x99, 0x9a, 0xa2, 0xa3, 0xa4, 0xa5, 0xa6, 0xa7,
			0xa8, 0xa9, 0xaa, 0xb2, 0xb3, 0xb4, 0xb5, 0xb6,
			0xb7, 0xb8, 0xb9, 0xba, 0xc2, 0xc3, 0xc4, 0xc5,
			0xc6, 0xc7, 0xc8, 0xc9, 0xca, 0xd2, 0xd3, 0xd4,
			0xd5, 0xd6, 0xd7, 0xd8, 0xd9, 0xda, 0xe1, 0xe2,
			0xe3, 0xe4, 0xe5, 0xe6, 0xe7, 0xe8, 0xe9, 0xea,
			0xf1, 0xf2, 0xf3, 0xf4, 0xf5, 0xf6, 0xf7, 0xf8,
			0xf9, 0xfa,
		},
	},
	// Chrominance DC.
	{
		[16]byte{0, 3, 1, 1, 1, 1, 1, 1, 1, 1, 1, 0, 0, 0, 0, 0},
		[]byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11},
	},
	// Chrominance AC.
	{
		[16]byte{0, 2, 1, 2, 4, 4, 3, 4, 7, 5, 4, 4, 0, 1, 2, 119},
		[]byte{
			0x00, 0x01, 0x02, 0x03, 0x11, 0x04, 0x05, 0x21,
			0x31, 0x06, 0x12, 0x41, 0x51, 0x07, 0x61, 0x71,
			0x13, 0x22, 0x32, 0x81, 0x08, 0x14, 0x42, 0x91,
			0xa1, 0xb1, 0xc1, 0x09, 0x23, 0x33, 0x52, 0xf0,
			0x15, 0x62, 0x72, 0xd1, 0x0a, 0x16, 0x24, 0x34,
			0xe1, 0x25, 0xf1, 0x17, 0x18, 0x19, 0x1a, 0x26,
			0x27, 0x28, 0x29, 0x2a, 0x35, 0x36, 0x37, 0x38,
			0x39, 0x3a, 0x43, 0x44, 0x45, 0x46, 0x47, 0x48,
			0x49, 0x4a, 0x53, 0x54, 0x55, 0x56, 0x57, 0x58,
			0x59, 0x5a, 0x63, 0x64, 0x65, 0x66, 0x67, 0x68,
			0x69, 0x6a, 0x73, 0x74, 0x75, 0x76, 0x77, 0x78,
			0x79, 0x7a, 0x82, 0x83, 0x84, 0x85, 0x86, 0x87,
			0x88, 0x89, 0x8a, 0x92, 0x93, 0x94, 0x95, 0x96,
			0x97, 0x98, 0x99, 0x9a, 0xa2, 0xa3, 0xa4, 0xa5,
			0xa6, 0xa7, 0xa8, 0xa9, 0xaa, 0xb2, 0xb3, 0xb4,
			0xb5, 0xb6, 0xb7, 0xb8, 0xb9, 0xba, 0xc2, 0xc3,
			0xc4, 0xc5, 0xc6, 0xc7, 0xc8, 0xc9, 0xca, 0xd2,
			0xd3, 0xd4, 0xd5, 0xd6, 0xd7, 0xd8, 0xd9, 0xda,
			0xe2, 0xe3, 0xe4, 0xe5, 0xe6, 0xe7, 0xe8, 0xe9,
			0xea, 0xf2, 0xf3, 0xf4, 0xf5, 0xf6, 0xf7, 0xf8,
			0xf9, 0xfa,
		},
	},
}

// codes holds length | code<<8 for each value.
var codes = func() (out [4][256]uint32) {
	for i, t := range codeTables {
		code, k := uint32(0), 0
		for n, count := range t.counts {
			for range count {
				out[i][t.values[k]] = uint32(n+1) | code<<8
				code++
				k++
			}
			code <<= 1
		}
	}
	return out
}()

// The transform leaves a block on its side, so that coefficient u across and v
// down is at 8*u+v. fileOrder[i] is where the one at i goes in the file, and
// fromFile is the inverse.
var fileOrder, fromFile = func() (a, b [64]uint8) {
	for k, at := range unzig {
		side := at&7<<3 | at>>3
		a[side], b[k] = uint8(k), side
	}
	return a, b
}()

type jpegWriter struct {
	w   io.Writer
	err error
	buf []byte
	// bits holds the lowest n bits that are not in buf yet.
	bits uint64
	n    uint
}

// room makes sure that a block fits in buf: 64 times 27 bits, each byte of
// which may need a zero byte after it.
func (e *jpegWriter) room() {
	if len(e.buf)+512 > cap(e.buf) {
		e.flush()
	}
}

func (e *jpegWriter) flush() {
	if e.err == nil {
		_, e.err = e.w.Write(e.buf)
	}
	e.buf = e.buf[:0]
}

// put adds a code of up to 27 bits.
func (e *jpegWriter) put(v uint32, n uint) {
	e.bits = e.bits<<n | uint64(v)
	if e.n += n; e.n < 32 {
		return
	}
	e.n -= 32
	x := uint32(e.bits >> e.n)
	if (^x-0x01010101)&x&0x80808080 == 0 { // no byte is 0xff
		e.buf = binary.BigEndian.AppendUint32(e.buf, x)
		return
	}
	for shift := 24; shift >= 0; shift -= 8 {
		b := byte(x >> shift)
		if e.buf = append(e.buf, b); b == 0xff {
			e.buf = append(e.buf, 0)
		}
	}
}

// coefficient adds the code for a run of zeros and the number after it.
func (e *jpegWriter) coefficient(table *[256]uint32, run uint32, v int32) {
	sign := v >> 31
	size := uint(bits.Len32(uint32((v ^ sign) - sign)))
	c := table[(run<<4|uint32(size))&255]
	low := uint32(v+sign) & (1<<size - 1)
	e.put(c>>8<<size|low, uint(c&255)+size)
}

// block adds one transformed block. mask tells which coefficients are not 0.
func (e *jpegWriter) block(c *[64]int16, mask uint64, dc, ac *[256]uint32, before *int32) {
	e.room()
	v := int32(c[0])
	e.coefficient(dc, 0, v-*before)
	*before = v
	todo := uint64(0)
	for m := mask &^ 1; m != 0; m &= m - 1 {
		todo |= 1 << fileOrder[bits.TrailingZeros64(m)&63]
	}
	last := uint32(0)
	for ; todo != 0; todo &= todo - 1 {
		k := uint32(bits.TrailingZeros64(todo))
		run := k - last - 1
		for ; run > 15; run -= 16 {
			e.put(ac[0xf0]>>8, uint(ac[0xf0]&255))
		}
		e.coefficient(ac, run, int32(c[fromFile[k&63]&63]))
		last = k
	}
	if last != 63 {
		e.put(ac[0]>>8, uint(ac[0]&255))
	}
}

// encodeJPEG writes img as the standard library would, faster where it can.
func encodeJPEG(w io.Writer, img image.Image, quality int) error {
	size := img.Bounds().Size()
	var pix []uint8
	var stride int
	var planes *image.YCbCr
	switch m := img.(type) {
	case *image.NRGBA:
		if m.Opaque() {
			pix, stride = m.Pix, m.Stride
		}
	case *image.RGBA:
		pix, stride = m.Pix, m.Stride
	case *image.YCbCr:
		if m.SubsampleRatio == image.YCbCrSubsampleRatio420 && m.Rect.Min.X&1 == 0 && m.Rect.Min.Y&1 == 0 {
			planes = m
		}
	}
	if size.X <= 0 || size.Y <= 0 || pix == nil && planes == nil {
		return jpeg.Encode(w, img, &jpeg.Options{Quality: quality})
	}
	if size.X > 0xffff || size.Y > 0xffff {
		return errors.New("nimblepix: image is too large for a JPEG file")
	}

	e := &jpegWriter{w: w, buf: make([]byte, 0, 32<<10)}
	quality = min(max(quality, 1), 100)
	scale := 200 - 2*quality
	if quality < 50 {
		scale = 5000 / quality
	}
	// The transform gives 8 times the coefficients.
	var factor [2][64]float32
	e.buf = append(e.buf, 0xff, 0xd8, 0xff, 0xdb, 0, 2+2*65)
	for i, t := range quantTables {
		e.buf = append(e.buf, byte(i))
		for k, v := range t {
			q := min(max((int(v)*scale+50)/100, 1), 255)
			e.buf = append(e.buf, byte(q))
			factor[i][fromFile[k]] = 1 / float32(8*q)
		}
	}
	e.buf = append(e.buf, 0xff, 0xc0, 0, 17, 8, byte(size.Y>>8), byte(size.Y), byte(size.X>>8), byte(size.X), 3,
		1, 0x22, 0, 2, 0x11, 1, 3, 0x11, 1)
	n := 2
	for _, t := range codeTables {
		n += 17 + len(t.values)
	}
	e.buf = append(e.buf, 0xff, 0xc4, byte(n>>8), byte(n))
	for i, t := range codeTables {
		e.buf = append(e.buf, byte(i&1<<4|i>>1))
		e.buf = append(append(e.buf, t.counts[:]...), t.values...)
	}
	e.buf = append(e.buf, 0xff, 0xda, 0, 12, 3, 1, 0, 2, 0x11, 3, 0x11, 0, 63, 0)

	// One row of MCUs: 16 lines of brightness, then 8 of each colour.
	across := (size.X + 15) / 16
	width := across * 16
	lines := make([]uint8, width*16+width*8)
	luma, cb, cr := lines[:width*16], lines[width*16:][:width*4], lines[width*20:]
	var c [64]int16
	var tmp [64]int32
	var before [3]int32
	transform := func(plane []uint8, stride int, factor *[64]float32) (mask uint64) {
		if useSIMD {
			_ = plane[7*stride+7]
			fdctASM(&c[0], &plane[0], stride, &factor[0], &tmp[0], &mask)
			return mask
		}
		return fdct8(&c, plane, stride, factor, &tmp)
	}
	for top := 0; top < size.Y && e.err == nil; top += 16 {
		for y := range 8 {
			y0, y1 := min(top+2*y, size.Y-1), min(top+2*y+1, size.Y-1)
			l0, l1 := luma[2*y*width:][:width], luma[(2*y+1)*width:][:width]
			b, r := cb[y*width/2:][:width/2], cr[y*width/2:][:width/2]
			if planes != nil {
				half, line := (size.X+1)/2, min(top/2+y, (size.Y-1)/2)*planes.CStride
				extendLine(l0, planes.Y[y0*planes.YStride:][:size.X])
				extendLine(l1, planes.Y[y1*planes.YStride:][:size.X])
				extendLine(b, planes.Cb[line:][:half])
				extendLine(r, planes.Cr[line:][:half])
			} else {
				toYCbCr(l0, l1, b, r, pix[y0*stride:][:4*size.X], pix[y1*stride:][:4*size.X])
			}
		}
		for x := range across {
			for i := range 4 {
				mask := transform(luma[i>>1*8*width+16*x+i&1*8:], width, &factor[0])
				e.block(&c, mask, &codes[0], &codes[1], &before[0])
			}
			mask := transform(cb[8*x:], width/2, &factor[1])
			e.block(&c, mask, &codes[2], &codes[3], &before[1])
			mask = transform(cr[8*x:], width/2, &factor[1])
			e.block(&c, mask, &codes[2], &codes[3], &before[2])
		}
	}
	e.room()
	e.bits, e.n = e.bits<<7|127, e.n+7 // fill the last byte with ones
	for ; e.n >= 8; e.n -= 8 {
		b := byte(e.bits >> (e.n - 8))
		if e.buf = append(e.buf, b); b == 0xff {
			e.buf = append(e.buf, 0)
		}
	}
	e.buf = append(e.buf, 0xff, 0xd9)
	e.flush()
	return e.err
}

// extendLine copies src and repeats its last sample to fill dst.
func extendLine(dst, src []uint8) {
	n := copy(dst, src)
	for i := n; i < len(dst); i++ {
		dst[i] = src[n-1]
	}
}

// toYCbCr converts two lines of RGBA pixels. The lines of brightness are a
// multiple of 16 long, and the last pixel is repeated to fill them.
func toYCbCr(l0, l1, cb, cr, a, b []uint8) {
	n := len(a) / 4 &^ 15
	if n > 0 {
		convertLines(l0[:n], l1[:n], cb[:n/2], cr[:n/2], a, b)
	}
	if n < len(l0) {
		var ends [2][64]uint8
		for i, line := range [2][]uint8{a, b} {
			for at := copy(ends[i][:], line[4*n:]); at < 64; at += 4 {
				copy(ends[i][at:], line[len(line)-4:])
			}
		}
		convertLines(l0[n:], l1[n:], cb[n/2:], cr[n/2:], ends[0][:], ends[1][:])
	}
}

func convertLines(l0, l1, cb, cr, a, b []uint8) {
	n := len(l0)
	a, b = a[:4*n], b[:4*n]
	if useSIMD {
		lumaASM(&l0[0], &a[0], n)
		lumaASM(&l1[0], &b[0], n)
		chromaASM(&cb[0], &cr[0], &a[0], &b[0], len(cb))
		return
	}
	for i, line := range [2][]uint8{a, b} {
		out := [2][]uint8{l0, l1}[i]
		for x := range out {
			p := line[4*x:][:4]
			out[x] = uint8((9798*int32(p[0]) + 19235*int32(p[1]) + 3735*int32(p[2]) + 1<<14) >> 15)
		}
	}
	for x := range cb {
		p, q := a[8*x:][:8], b[8*x:][:8]
		r := int32(p[0]) + int32(p[4]) + int32(q[0]) + int32(q[4])
		g := int32(p[1]) + int32(p[5]) + int32(q[1]) + int32(q[5])
		b := int32(p[2]) + int32(p[6]) + int32(q[2]) + int32(q[6])
		const round = 128<<17 + 1<<16
		cb[x] = uint8(min((16384*b-5528*r-10856*g+round)>>17, 255))
		cr[x] = uint8(min((16384*r-13720*g-2664*b+round)>>17, 255))
	}
}

// forward8 is the inverse of transform8, by the same authors, times the square
// root of 8.
func forward8(b []int32, step int, round int32, shift int) {
	b = b[:7*step+1]
	x0, x7 := b[0]+b[7*step], b[0]-b[7*step]
	x1, x6 := b[step]+b[6*step], b[step]-b[6*step]
	x2, x5 := b[2*step]+b[5*step], b[2*step]-b[5*step]
	x3, x4 := b[3*step]+b[4*step], b[3*step]-b[4*step]

	e0, e3, e1, e2 := x0+x3, x0-x3, x1+x2, x1-x2
	b[0] = ((e0+e1)<<13 + round) >> shift
	b[4*step] = ((e0-e1)<<13 + round) >> shift
	m := (e2 + e3) * k0541
	b[2*step] = (m + e3*k0765 + round) >> shift
	b[6*step] = (m - e2*k1847 + round) >> shift

	z5 := (x4 + x6 + x5 + x7) * k1175
	z1, z2 := (x4+x7)*-k0899, (x5+x6)*-k2562
	z3, z4 := (x4+x6)*-k1961+z5, (x5+x7)*-k0390+z5
	b[7*step] = (x4*k0298 + z1 + z3 + round) >> shift
	b[5*step] = (x5*k2053 + z2 + z4 + round) >> shift
	b[3*step] = (x6*k3072 + z2 + z3 + round) >> shift
	b[step] = (x7*k1501 + z1 + z4 + round) >> shift
}

// fdct8 transforms a block, multiplies each coefficient by its factor and
// rounds it. It reports which ones are not 0.
func fdct8(out *[64]int16, src []uint8, stride int, factor *[64]float32, tmp *[64]int32) (mask uint64) {
	for y := range 8 {
		for x, v := range src[y*stride:][:8] {
			tmp[8*x+y] = int32(v) - 128 // on its side
		}
	}
	for x := range 8 {
		forward8(tmp[8*x:], 1, 1<<10, 11)
	}
	for v := range 8 {
		forward8(tmp[v:], 8, 1<<14, 15)
	}
	for i, v := range tmp {
		// Adding a large number rounds to the nearest whole one, as the vector
		// code does. The conversion keeps the compiler from fusing the steps.
		const large = 3 << 22
		f := float32(float32(v)*factor[i]) + large
		q := int16(int32(math.Float32bits(f)) - 0x4b400000)
		if out[i] = q; q != 0 {
			mask |= 1 << i
		}
	}
	return mask
}
