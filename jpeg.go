package nimblepix

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"io"
	"os"
	"runtime"
	"sync"
)

// This file reads the most common kinds of JPEG, baseline and (with
// progressive.go) progressive with 8 bits per sample, faster than the standard
// library. Anything unusual or damaged is left to the standard library, which
// then decides what the picture or the error is.

// jpegData holds what has been read of a file, so that the standard library
// can start over from the beginning.
type jpegData struct {
	r   io.Reader
	buf []byte
	err error
	// idle counts the reads in a row that brought nothing.
	idle int
	// size is a guess at the size of the file, or 0.
	size int
}

// Read serves as the rest of the file, after buf.
func (d *jpegData) Read(p []byte) (int, error) {
	if d.err != nil {
		return 0, d.err
	}
	return d.r.Read(p)
}

// decodeAny reads an image of any format. turned tells that the picture will
// be turned on its side afterwards.
func decodeAny(r io.Reader, cfg *decodeConfig, turned bool) (image.Image, error) {
	d := &jpegData{r: r, size: cfg.fileSize}
	img := decodeJPEG(d, func(w, h int) (int, bool) {
		if turned {
			w, h = h, w
		}
		return cfg.blockSize(w, h)
	})
	if img != nil {
		return img, nil
	}
	isWebP := d.need(12) && string(d.buf[:4]) == "RIFF" && string(d.buf[8:12]) == "WEBP"
	rest := io.MultiReader(bytes.NewReader(d.buf), d)
	if isWebP {
		return decodeWebP(rest)
	}
	return decodeOther(rest)
}

// decodeOther reads a picture with the decoders of other packages. Some
// versions of golang.org/x/image crash on certain damaged TIFF files. Here that
// is an error, as a file from a stranger must not stop the whole program.
func decodeOther(r io.Reader) (img image.Image, err error) {
	defer func() {
		if p := recover(); p != nil {
			bad, ok := p.(runtime.Error)
			if !ok {
				panic(p)
			}
			img, err = nil, fmt.Errorf("nimblepix: damaged file: %w", bad)
		}
	}()
	img, _, err = image.Decode(r)
	return img, err
}

// sizeOf guesses how much there is to read, to set aside the right amount of
// memory at once. It returns 0 if it cannot tell.
func sizeOf(r io.Reader) int {
	n := int64(0)
	switch r := r.(type) {
	case interface{ Len() int }: // bytes.Reader, bytes.Buffer and others
		n = int64(r.Len())
	case *os.File:
		if info, err := r.Stat(); err == nil && info.Mode().IsRegular() {
			n = info.Size()
		}
	}
	return int(min(max(n, 0), 64<<20))
}

// blockSize chooses how many pixels wide to make the blocks of 8 of a JPEG
// that is w by h pixels. colour tells that half of that would be hardly enough
// for the colour.
func (c *decodeConfig) blockSize(w, h int) (size int, colour bool) {
	if c.forW <= 0 && c.forH <= 0 {
		return 8, false
	}
	size = 1
	for size < 8 && (w*size/8 < 2*c.forW || h*size/8 < 2*c.forH) {
		size *= 2
	}
	return size, w*size/8 < 5*c.forW/2 || h*size/8 < 5*c.forH/2
}

// need tries to have at least n bytes in buf.
func (d *jpegData) need(n int) bool {
	for len(d.buf) < n && d.err == nil {
		if cap(d.buf)-len(d.buf) < 4096 {
			grown := make([]byte, len(d.buf), 2*cap(d.buf)+32<<10)
			copy(grown, d.buf)
			d.buf = grown
		}
		var k int
		k, d.err = d.r.Read(d.buf[len(d.buf):cap(d.buf)])
		d.buf = d.buf[:len(d.buf)+k]
		if k > 0 {
			d.idle = 0
		} else if d.idle++; d.idle == 100 && d.err == nil {
			d.err = io.ErrNoProgress
		}
	}
	return len(d.buf) >= n
}

type jpegComponent struct {
	id, quant, dc, ac byte
	h, v              int
}

type jpegHeader struct {
	w, h       int
	maxH, maxV int
	restart    int
	comp       []jpegComponent
	quant      [4]*[64]int32 // in natural order
	dc, ac     [2]*huffman
	scan       int // where the compressed data starts

	progressive bool
	scanHeader  []byte // of the scan that starts next, if progressive
	// across and down count the MCUs, the units in which the planes are mixed.
	across, down int
}

// unzig gives the position in an 8 by 8 block of each stored coefficient.
var unzig = [64]uint8{
	0, 1, 8, 16, 9, 2, 3, 10, 17, 24, 32, 25, 18, 11, 4, 5,
	12, 19, 26, 33, 40, 48, 41, 34, 27, 20, 13, 6, 7, 14, 21, 28,
	35, 42, 49, 56, 57, 50, 43, 36, 29, 22, 15, 23, 30, 37, 44, 51,
	58, 59, 52, 45, 38, 31, 39, 46, 53, 60, 61, 54, 47, 55, 62, 63,
}

// readJPEGHeader reads everything up to the compressed data. It returns nil
// if this decoder cannot handle the file.
func readJPEGHeader(d *jpegData) *jpegHeader {
	if !d.need(3) || string(d.buf[:3]) != "\xff\xd8\xff" {
		return nil
	}
	if n := d.size + 4097; d.size > 0 && n > cap(d.buf) { // need wants space at the end
		d.buf = append(make([]byte, 0, n), d.buf...)
	}
	h := &jpegHeader{}
	if h.scan = h.segments(d, 2); h.scan == 0 {
		return nil
	}
	return h
}

// segments reads from at, where a marker must be, up to the start of a scan. It
// returns where the compressed data starts, or 0 if this decoder cannot handle
// the file.
func (h *jpegHeader) segments(d *jpegData, at int) int {
	for {
		if !d.need(at+4) || d.buf[at] != 0xff {
			return 0
		}
		marker := d.buf[at+1]
		n := int(binary.BigEndian.Uint16(d.buf[at+2:]))
		if marker < 0xc0 || marker == 0xff || n < 2 || !d.need(at+2+n) {
			return 0
		}
		body := d.buf[at+4 : at+2+n]
		at += 2 + n
		ok := true
		switch {
		case marker == 0xc0, marker == 0xc2:
			ok = h.frame(body)
			h.progressive = marker == 0xc2
		case marker == 0xc4:
			ok = h.huffman(body)
		case marker == 0xdb:
			ok = h.quantizers(body)
		case marker == 0xdd:
			ok = len(body) == 2
			if ok {
				h.restart = int(binary.BigEndian.Uint16(body))
			}
		case marker == 0xda:
			if h.progressive {
				h.scanHeader = body
			} else if !h.start(body) {
				return 0
			}
			return at
		case marker == 0xee:
			// An Adobe tag with transform 0 means RGB instead of YCbCr.
			ok = !(len(body) >= 12 && string(body[:5]) == "Adobe" && body[11] != 1)
		case marker >= 0xe0 && marker <= 0xef || marker == 0xfe:
		default:
			return 0 // lossless, arithmetic or damaged
		}
		if !ok {
			return 0
		}
	}
}

func (h *jpegHeader) frame(b []byte) bool {
	if h.comp != nil || len(b) < 6 || b[0] != 8 {
		return false
	}
	h.h, h.w = int(binary.BigEndian.Uint16(b[1:])), int(binary.BigEndian.Uint16(b[3:]))
	n := int(b[5])
	if h.w == 0 || h.h == 0 || n != 1 && n != 3 || len(b) != 6+3*n {
		return false
	}
	h.comp = make([]jpegComponent, n)
	for i := range h.comp {
		c := b[6+3*i:]
		h.comp[i] = jpegComponent{id: c[0], h: int(c[1] >> 4), v: int(c[1] & 15), quant: c[2]}
		if c[2] > 3 || !oneTwoFour(h.comp[i].h) || !oneTwoFour(h.comp[i].v) {
			return false
		}
	}
	if n == 1 {
		// The sampling of a lone component has no meaning.
		h.comp[0].h, h.comp[0].v = 1, 1
		h.maxH, h.maxV = 1, 1
		h.across, h.down = (h.w+7)/8, (h.h+7)/8
		return true
	}
	y, cb, cr := h.comp[0], h.comp[1], h.comp[2]
	if y.id == cb.id || y.id == cr.id || cb.id == cr.id || y.id == 'R' && cb.id == 'G' && cr.id == 'B' {
		return false
	}
	h.maxH, h.maxV = y.h, y.v
	h.across = (h.w + 8*h.maxH - 1) / (8 * h.maxH)
	h.down = (h.h + 8*h.maxV - 1) / (8 * h.maxV)
	return cb.h == 1 && cb.v == 1 && cr.h == 1 && cr.v == 1
}

func oneTwoFour(n int) bool { return n == 1 || n == 2 || n == 4 }

func (h *jpegHeader) ratio() (image.YCbCrSubsampleRatio, bool) {
	switch h.maxH<<4 | h.maxV {
	case 0x11:
		return image.YCbCrSubsampleRatio444, true
	case 0x12:
		return image.YCbCrSubsampleRatio440, true
	case 0x21:
		return image.YCbCrSubsampleRatio422, true
	case 0x22:
		return image.YCbCrSubsampleRatio420, true
	case 0x41:
		return image.YCbCrSubsampleRatio411, true
	case 0x42:
		return image.YCbCrSubsampleRatio410, true
	}
	return 0, false
}

func (h *jpegHeader) quantizers(b []byte) bool {
	for len(b) > 0 {
		if len(b) < 65 || b[0] > 3 { // 16-bit tables have the high bits set
			return false
		}
		t := new([64]int32)
		for i, v := range b[1:65] {
			t[unzig[i]] = int32(v)
		}
		h.quant[b[0]] = t
		b = b[65:]
	}
	return true
}

func (h *jpegHeader) huffman(b []byte) bool {
	for len(b) > 0 {
		if len(b) < 17 || b[0]&0xee != 0 {
			return false
		}
		n := 0
		for _, c := range b[1:17] {
			n += int(c)
		}
		if n == 0 || n > 256 || len(b) < 17+n {
			return false
		}
		t := newHuffman(b[1:17], b[17:17+n])
		if t == nil {
			return false
		}
		if b[0]>>4 == 0 {
			h.dc[b[0]&1] = t
		} else {
			h.ac[b[0]&1] = t
		}
		b = b[17+n:]
	}
	return true
}

// start reads the header of the scan, which must hold all components.
func (h *jpegHeader) start(b []byte) bool {
	n := len(h.comp)
	if n == 0 || len(b) != 4+2*n || int(b[0]) != n {
		return false
	}
	for i := range h.comp {
		c, tables := &h.comp[i], b[2+2*i]
		if b[1+2*i] != c.id || tables&0xee != 0 {
			return false
		}
		c.dc, c.ac = tables>>4, tables&1
		if h.dc[c.dc] == nil || h.ac[c.ac] == nil || h.quant[c.quant] == nil {
			return false
		}
	}
	return true
}

// huffman decodes one table of codes.
type huffman struct {
	// fast is indexed by the next 10 bits. Where they hold a whole code and
	// the number that follows it, an entry is number<<16 | run<<8 | bits used,
	// with run 128 for the end of a block. Otherwise it is 0.
	fast [1024]int32
	// short is indexed the same way and holds symbol<<8 | length of the code,
	// or 0 for codes over 10 bits long.
	short [1024]uint16
	// limit[n] is the first 16-bit value past the codes of length n.
	limit  [17]uint32
	offset [17]int32
	values [256]uint8
}

func newHuffman(counts, values []byte) *huffman {
	t := &huffman{}
	copy(t.values[:], values)
	code, k := uint32(0), 0
	for n := 1; n <= 16; n++ {
		t.offset[n] = int32(k) - int32(code)
		for range counts[n-1] {
			if code >= 1<<n {
				return nil // more codes than fit
			}
			if n <= 10 {
				first := code << (10 - n)
				for i := first; i < first+1<<(10-n); i++ {
					t.short[i] = uint16(values[k])<<8 | uint16(n)
				}
			}
			code++
			k++
		}
		t.limit[n] = code << (16 - n)
		code <<= 1
	}
	for i := range t.fast {
		s := t.short[i]
		n, run, size := int(s&255), int32(s>>12), int(s>>8&15)
		switch {
		case n == 0 || n+size > 10:
		case s>>8 == 0:
			t.fast[i] = 128<<8 | int32(n)
		case size > 0:
			v := extend(uint32(i)>>(10-n-size)&(1<<size-1), size)
			t.fast[i] = v<<16 | run<<8 | int32(n+size)
		}
	}
	return t
}

// symbol decodes a code from the top bits of b. Its length is 0 if no code
// matches.
func (t *huffman) symbol(b uint64) (value uint8, length int) {
	if s := t.short[b>>54]; s != 0 {
		return uint8(s >> 8), int(s & 255)
	}
	top := uint32(b >> 48)
	for n := 11; n <= 16; n++ {
		if top < t.limit[n] {
			return t.values[uint8(t.offset[n]+int32(top>>(16-n)))], n
		}
	}
	return 0, 0
}

// extend turns the size bits that follow a code into a signed number.
func extend(v uint32, size int) int32 {
	if size > 0 && v < 1<<(size-1) {
		return int32(v) - 1<<size + 1
	}
	return int32(v)
}

// tail is how far past the end of the data one block can read.
const tail = 64*31/8 + 16

// unstuff copies the compressed data without the zero bytes that follow 0xff
// and without restart markers. ends holds where each restart interval ends.
// next is the position of the marker after the data.
func unstuff(d *jpegData, at int) (data []byte, ends []int, next int, ok bool) {
	// First find the end, reading more of the file as needed.
	for next = at; ; {
		i := bytes.IndexByte(d.buf[min(next, len(d.buf)):], 0xff)
		if i < 0 {
			next = len(d.buf)
			if !d.need(next + 1) {
				return nil, nil, 0, false
			}
			continue
		}
		next += i
		if !d.need(next + 2) {
			return nil, nil, 0, false
		}
		if m := d.buf[next+1]; m != 0 && (m < 0xd0 || m > 0xd7) {
			break
		}
		next += 2
	}
	src := d.buf[at:next]
	data = make([]byte, 0, len(src)+tail)
	for {
		i := bytes.IndexByte(src, 0xff)
		if i < 0 {
			break
		}
		if src[i+1] == 0 {
			data = append(data, src[:i+1]...)
		} else {
			if int(src[i+1]&7) != len(ends)&7 {
				return nil, nil, 0, false // a restart marker is missing
			}
			data = append(data, src[:i]...)
			ends = append(ends, len(data))
		}
		src = src[i+2:]
	}
	data = append(data, src...)
	ends = append(ends, len(data))
	return append(data, make([]byte, tail)...), ends, next, true
}

// band holds the coefficients of one row of MCUs.
type band struct {
	y     int
	coef  [3][]int16 // 64 for each block, block rows one after the other
	dense [3][]bool  // whether a block has more than its average
}

// canvas is the picture to paint the blocks on.
type canvas struct {
	img     image.Image
	planes  [3][]byte
	strides [3]int
	sizes   [3]int // the width of the blocks of each component
}

func (h *jpegHeader) canvas(ratio image.YCbCrSubsampleRatio, reduce func(w, h int) (size int, colour bool)) *canvas {
	size, colour := reduce(h.w, h.h)
	c := &canvas{sizes: [3]int{size, size, size}}
	if colour && size < 8 && ratio == image.YCbCrSubsampleRatio420 {
		c.sizes[1], c.sizes[2] = 2*size, 2*size
		ratio = image.YCbCrSubsampleRatio444
	}
	full := image.Rect(0, 0, h.across*h.maxH*size, h.down*h.maxV*size)
	crop := image.Rect(0, 0, (h.w*size+7)/8, (h.h*size+7)/8)
	if len(h.comp) == 1 {
		m := image.NewGray(full)
		c.planes[0], c.strides[0], c.img = m.Pix, m.Stride, m.SubImage(crop)
	} else {
		m := image.NewYCbCr(full, ratio)
		c.planes = [3][]byte{m.Y, m.Cb, m.Cr}
		c.strides = [3]int{m.YStride, m.CStride, m.CStride}
		c.img = m.SubImage(crop)
	}
	return c
}

// decodeJPEG reads the file in d. reduce is given the size of the picture
// and returns how many pixels wide each block of 8 should become: 8, 4, 2 or
// 1, and whether colour stored at half the size is worth twice as many. It
// returns nil if the standard library should take over.
func decodeJPEG(d *jpegData, reduce func(w, h int) (size int, colour bool)) image.Image {
	h := readJPEGHeader(d)
	if h == nil {
		return nil
	}
	ratio, ok := h.ratio()
	if !ok {
		return nil
	}
	if h.progressive {
		return decodeProgressive(d, h, ratio, reduce)
	}
	data, ends, next, ok := unstuff(d, h.scan)
	if !ok || d.buf[next+1] != 0xd9 {
		return nil // more scans follow, or the file is cut off
	}
	across, down := h.across, h.down
	blocks := 0
	for _, c := range h.comp {
		blocks += c.h * c.v
	}
	intervals := 1
	if h.restart > 0 {
		intervals = (across*down + h.restart - 1) / h.restart
	}
	// Each block takes at least two bits. Checking that first avoids setting
	// aside memory for a huge picture that is not there.
	if len(ends) != intervals || across*down*blocks > ends[len(ends)-1]*4 {
		return nil
	}

	pic := h.canvas(ratio, reduce)
	newBand := func() *band {
		b := &band{}
		for i, c := range h.comp {
			n := across * c.h * c.v
			b.coef[i], b.dense[i] = make([]int16, 64*n), make([]bool, n)
		}
		return b
	}
	paint := func(b *band) {
		for i, c := range h.comp {
			width := across * c.h
			for row := range c.v {
				dst := pic.planes[i][(b.y*c.v+row)*pic.sizes[i]*pic.strides[i]:]
				first := row * width
				paintBlocks(dst, pic.strides[i], pic.sizes[i], b.coef[i][first*64:(first+width)*64], b.dense[i][first:first+width], h.quant[c.quant])
			}
		}
	}

	s := entropy{h: h, data: data, ends: ends, across: across}
	workers := runtime.GOMAXPROCS(0)
	if limit := int(maxProcs.Load()); limit > 0 {
		workers = min(workers, limit)
	}
	// One goroutine unpacks the bits, which has to happen in order, while the
	// others turn coefficients into pixels. More than three have to wait.
	workers = min(workers-1, 3, down)
	if workers < 1 {
		b := newBand()
		for y := range down {
			if !s.read(b, y) {
				return nil
			}
			paint(b)
		}
		return pic.img
	}
	free, full2 := make(chan *band, 2*workers), make(chan *band, 2*workers)
	for range 2 * workers {
		free <- newBand()
	}
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for b := range full2 {
				paint(b)
				free <- b
			}
		}()
	}
	for y := 0; y < down && ok; y++ {
		b := <-free
		if ok = s.read(b, y); ok {
			full2 <- b
		}
	}
	close(full2)
	wg.Wait()
	if !ok {
		return nil
	}
	return pic.img
}

// entropy unpacks the compressed data.
type entropy struct {
	h      *jpegHeader
	data   []byte
	ends   []int
	across int
	pos    int // in bits
	pred   [3]int32
	left   int // MCUs until the next restart
	begun  bool
}

// read unpacks MCU row y.
func (s *entropy) read(b *band, y int) bool {
	b.y = y
	for i := range s.h.comp {
		clear(b.coef[i])
	}
	if !s.begun {
		s.begun, s.left = true, s.h.restart
	}
	for x := range s.across {
		if s.h.restart > 0 {
			if s.left == 0 {
				s.pos = s.ends[0] * 8
				s.ends = s.ends[1:]
				s.pred = [3]int32{}
				s.left = s.h.restart
			}
			s.left--
		}
		for i := range s.h.comp {
			c := &s.h.comp[i]
			dc, ac := s.h.dc[c.dc], s.h.ac[c.ac]
			for v := range c.v {
				for h := range c.h {
					at := v*s.across*c.h + x*c.h + h
					block := (*[64]int16)(b.coef[i][at*64:])
					more, ok := s.block(block, dc, ac, &s.pred[i])
					if !ok {
						return false
					}
					b.dense[i][at] = more
				}
			}
		}
		if s.pos > s.ends[0]*8 {
			return false
		}
	}
	return true
}

// block unpacks one block. more tells whether it has any coefficient besides
// the first.
func (s *entropy) block(out *[64]int16, dc, ac *huffman, pred *int32) (more, ok bool) {
	pos := s.pos
	if pos > s.ends[0]*8 {
		return false, false
	}
	bits := binary.BigEndian.Uint64(s.data[pos>>3:]) << (pos & 7)
	size, n := dc.symbol(bits)
	if n == 0 || size > 15 {
		return false, false
	}
	bits <<= n
	*pred += extend(uint32(bits>>(64-size)), int(size))
	if *pred != int32(int16(*pred)) {
		return false, false
	}
	out[0] = int16(*pred)
	pos += n + int(size)
	bits <<= size
	have := 57 - n - int(size) // at least this many bits are valid

	for k := 1; k < 64; k++ {
		if have < 31 { // the longest code and number
			bits = binary.BigEndian.Uint64(s.data[pos>>3:]) << (pos & 7)
			have = 57
		}
		if e := ac.fast[bits>>54]; e != 0 {
			n := int(e & 255)
			bits <<= n
			have -= n
			pos += n
			k += int(e >> 8 & 255)
			if k > 63 {
				if e>>8&255 != 128 {
					return false, false
				}
				break
			}
			out[unzig[k&63]] = int16(e >> 16)
			more = true
			continue
		}
		symbol, n := ac.symbol(bits)
		if n == 0 {
			return false, false
		}
		run, size := int(symbol>>4), int(symbol&15)
		bits <<= n
		if size == 0 {
			have -= n
			pos += n
			if run == 0 {
				break
			}
			if run != 15 {
				return false, false
			}
			k += 15
			continue
		}
		v := extend(uint32(bits>>(64-size)), size)
		bits <<= size
		have -= n + size
		pos += n + size
		if k += run; k > 63 {
			return false, false
		}
		out[unzig[k&63]] = int16(v)
		more = true
	}
	s.pos = pos
	return more, true
}

// paintBlocks turns a row of blocks into pixels, size by size for each.
func paintBlocks(dst []byte, stride, size int, coef []int16, dense []bool, quant *[64]int32) {
	var tmp [64]int32
	for i, more := range dense {
		c := (*[64]int16)(coef[i*64:])
		out := dst[i*size:]
		_ = out[(size-1)*stride+size-1]
		switch {
		case !more || size == 1:
			// Only an average: one flat square.
			v := uint8(min(max((int32(c[0])*quant[0]+4)>>3+128, 0), 255))
			switch size {
			case 8:
				for y := range 8 {
					binary.LittleEndian.PutUint64(out[y*stride:], uint64(v)*0x0101010101010101)
				}
			case 4:
				for y := range 4 {
					binary.LittleEndian.PutUint32(out[y*stride:], uint32(v)*0x01010101)
				}
			case 2:
				out[0], out[1], out[stride], out[stride+1] = v, v, v, v
			default:
				out[0] = v
			}
		case size == 8:
			if useSIMD {
				idctASM(&out[0], stride, &c[0], &quant[0], &tmp[0])
			} else {
				idct8(out, stride, c, quant, &tmp)
			}
		case size == 4:
			if useSIMD {
				idct4ASM(&out[0], stride, &c[0], &quant[0])
			} else {
				idct4(out, stride, c, quant)
			}
		default:
			idct2(out, stride, c, quant)
		}
	}
}

// Constants of the inverse cosine transform by Loeffler, Ligtenberg and
// Moschytz, times 1<<13.
const (
	k0298 = 2446
	k0390 = 3196
	k0541 = 4433
	k0765 = 6270
	k0899 = 7373
	k1175 = 9633
	k1501 = 12299
	k1847 = 15137
	k1961 = 16069
	k2053 = 16819
	k2562 = 20995
	k3072 = 25172
)

// transform8 is the one-dimensional transform. It reads and writes every
// step-th number, adds round and shifts the results right.
func transform8(b []int32, step int, round int32, shift int) {
	b = b[:7*step+1]
	x0, x1, x2, x3 := b[0], b[step], b[2*step], b[3*step]
	x4, x5, x6, x7 := b[4*step], b[5*step], b[6*step], b[7*step]

	m := (x2 + x6) * k0541
	e2, e3 := m-x6*k1847, m+x2*k0765
	e0, e1 := (x0+x4)<<13+round, (x0-x4)<<13+round
	a0, a3, a1, a2 := e0+e3, e0-e3, e1+e2, e1-e2

	z5 := (x7 + x3 + x5 + x1) * k1175
	z1, z2 := (x7+x1)*-k0899, (x5+x3)*-k2562
	z3, z4 := (x7+x3)*-k1961+z5, (x5+x1)*-k0390+z5
	o0 := x7*k0298 + z1 + z3
	o1 := x5*k2053 + z2 + z4
	o2 := x3*k3072 + z2 + z3
	o3 := x1*k1501 + z1 + z4

	b[0], b[7*step] = (a0+o3)>>shift, (a0-o3)>>shift
	b[step], b[6*step] = (a1+o2)>>shift, (a1-o2)>>shift
	b[2*step], b[5*step] = (a2+o1)>>shift, (a2-o1)>>shift
	b[3*step], b[4*step] = (a3+o0)>>shift, (a3-o0)>>shift
}

func idct8(dst []byte, stride int, coef *[64]int16, quant, tmp *[64]int32) {
	for i, v := range coef {
		tmp[i] = int32(v) * quant[i]
	}
	for x := range 8 {
		transform8(tmp[x:], 8, 1<<10, 11)
	}
	for y := range 8 {
		transform8(tmp[y*8:], 1, 1<<17+128<<18, 18)
		row := dst[y*stride:][:8]
		for x := range row {
			row[x] = uint8(min(max(tmp[y*8+x], 0), 255))
		}
	}
}

// idct4 makes a picture of half the size from the 16 coarsest coefficients.
func idct4(dst []byte, stride int, coef *[64]int16, quant *[64]int32) {
	// cos(pi/8)/sqrt(2), sin(pi/8)/sqrt(2) and 1/2, times 1<<12.
	const a, b, half = 2676, 1108, 2048
	var t [16]int32
	for x := range 4 {
		c0, c1 := int32(coef[x])*quant[x], int32(coef[8+x])*quant[8+x]
		c2, c3 := int32(coef[16+x])*quant[16+x], int32(coef[24+x])*quant[24+x]
		e0, e1 := (c0+c2)*half, (c0-c2)*half
		o0, o1 := c1*a+c3*b, c1*b-c3*a
		t[x], t[4+x], t[8+x], t[12+x] = (e0+o0+256)>>9, (e1+o1+256)>>9, (e1-o1+256)>>9, (e0-o0+256)>>9
	}
	for y := range 4 {
		c0, c1, c2, c3 := t[y*4], t[y*4+1], t[y*4+2], t[y*4+3]
		const round = 1<<15 + 128<<16
		e0, e1 := (c0+c2)*half+round, (c0-c2)*half+round
		o0, o1 := c1*a+c3*b, c1*b-c3*a
		row := dst[y*stride:][:4]
		for x, v := range [4]int32{e0 + o0, e1 + o1, e1 - o1, e0 - o0} {
			row[x] = uint8(min(max(v>>16, 0), 255))
		}
	}
}

// idct2 makes a picture of a quarter of the size from four coefficients.
func idct2(dst []byte, stride int, coef *[64]int16, quant *[64]int32) {
	c0, c1 := int32(coef[0])*quant[0]+4+128<<3, int32(coef[1])*quant[1]
	c2, c3 := int32(coef[8])*quant[8], int32(coef[9])*quant[9]
	out := [4]int32{c0 + c1 + c2 + c3, c0 - c1 + c2 - c3, c0 + c1 - c2 - c3, c0 - c1 - c2 + c3}
	for i, v := range out {
		dst[i>>1*stride+i&1] = uint8(min(max(v>>3, 0), 255))
	}
}
