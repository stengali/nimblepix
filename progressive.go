package nimblepix

import (
	"encoding/binary"
	"image"
	"math/bits"
	"sync/atomic"
)

// A progressive JPEG holds the whole picture several times over, each time a
// bit sharper. Every scan adds some of the 64 coefficients of each block, or
// one more bit to coefficients that earlier scans began.

// layer holds all coefficients of one component.
type layer struct {
	coef []int16
	// set has a bit for each coefficient but the first that isn't zero, in the
	// order in which they are stored.
	set    []uint64
	stride int // blocks in a row
	// w and h count the blocks that hold a part of the picture. A scan of
	// this component alone leaves out the others.
	w, h int
}

// scan is one pass over the picture.
type scan struct {
	data       []byte
	end        int // of data, in bits
	comps      []int
	dc         [3]*huffman
	ac         *huffman
	first      int // the first and last coefficient
	last       int
	low        int // the lowest bit that this scan brings
	refine     bool
	pos        int // in bits
	skipBlocks int
}

// maxScans is far more than any real file has. Files with lots of empty scans
// would take very long.
const maxScans = 100

func decodeProgressive(d *jpegData, h *jpegHeader, ratio image.YCbCrSubsampleRatio, reduce func(w, h int) (size int, colour bool)) image.Image {
	if h.restart > 0 {
		return nil
	}
	layers := make([]layer, len(h.comp))
	for i, c := range h.comp {
		layers[i] = layer{
			stride: h.across * c.h,
			w:      (h.w*c.h + 8*h.maxH - 1) / (8 * h.maxH),
			h:      (h.h*c.v + 8*h.maxV - 1) / (8 * h.maxV),
		}
	}

	// The scans for the first coefficients, which may mix components, come in
	// chains[0]. The others hold one component each. Chains don't depend on
	// each other, so they can be unpacked at the same time.
	var chains [4][]*scan
	begun := [3]bool{}
	for n, at := 0, h.scan; ; n++ {
		s := h.nextScan()
		if s == nil || n == maxScans {
			return nil
		}
		data, ends, next, ok := unstuff(d, at)
		if !ok || len(ends) != 1 {
			return nil
		}
		s.data, s.end = data, ends[0]*8
		if s.first > 0 {
			c := s.comps[0]
			chains[1+c] = append(chains[1+c], s)
		} else {
			blocks := 0
			for _, c := range s.comps {
				begun[c] = begun[c] || !s.refine
				if len(s.comps) > 1 {
					blocks += h.across * h.down * h.comp[c].h * h.comp[c].v
				} else {
					blocks += layers[c].w * layers[c].h
				}
			}
			// Each block takes at least a bit. Checking that first avoids
			// setting aside memory for a huge picture that is not there.
			if blocks > s.end {
				return nil
			}
			chains[0] = append(chains[0], s)
		}
		if d.buf[next+1] == 0xd9 {
			break
		}
		if at = h.segments(d, next); at == 0 || h.restart > 0 {
			return nil
		}
	}
	for i, c := range h.comp {
		if !begun[i] || h.quant[c.quant] == nil {
			return nil
		}
	}

	for i := range layers {
		l := &layers[i]
		n := l.stride * h.down * h.comp[i].v
		l.coef, l.set = make([]int16, 64*n), make([]uint64, n)
	}
	var failed atomic.Bool
	parallel(len(chains), func(next func() (int, bool)) {
		for i, ok := next(); ok; i, ok = next() {
			for _, s := range chains[i] {
				if failed.Load() {
					return
				}
				if !s.read(h, layers) {
					failed.Store(true)
				}
			}
		}
	})
	if failed.Load() {
		return nil
	}

	pic := h.canvas(ratio, reduce)
	for i, c := range h.comp {
		l, size := &layers[i], pic.sizes[i]
		parallel(h.down*c.v, func(next func() (int, bool)) {
			dense := make([]bool, l.stride)
			for y, ok := next(); ok; y, ok = next() {
				for x, set := range l.set[y*l.stride:][:l.stride] {
					dense[x] = set != 0
				}
				paintBlocks(pic.planes[i][y*size*pic.strides[i]:], pic.strides[i], size, l.coef[y*l.stride*64:][:l.stride*64], dense, h.quant[c.quant])
			}
		})
	}
	return pic.img
}

// nextScan reads the header of a scan.
func (h *jpegHeader) nextScan() *scan {
	b := h.scanHeader
	if len(b) < 6 || len(b) != 4+2*int(b[0]) || int(b[0]) > len(h.comp) {
		return nil
	}
	n := int(b[0])
	tail := b[1+2*n:]
	high, low := int(tail[2]>>4), int(tail[2]&15)
	s := &scan{first: int(tail[0]), last: int(tail[1]), low: low, refine: high > 0}
	if s.first > s.last || s.last > 63 || s.first == 0 && s.last > 0 || s.first > 0 && n > 1 || low > 13 || high > 0 && high != low+1 {
		return nil
	}
	for i := range n {
		c := 0
		if i > 0 {
			c = s.comps[i-1] + 1 // they must come in order
		}
		for c < len(h.comp) && h.comp[c].id != b[1+2*i] {
			c++
		}
		tables := b[2+2*i]
		if c == len(h.comp) || tables&0xee != 0 {
			return nil
		}
		s.comps = append(s.comps, c)
		if s.first > 0 {
			s.ac = h.ac[tables&1]
		} else {
			s.dc[i] = h.dc[tables>>4]
		}
		if s.first > 0 && s.ac == nil || s.first == 0 && !s.refine && s.dc[i] == nil {
			return nil
		}
	}
	return s
}

// read unpacks the scan into the layers. It returns false if the data is
// damaged.
func (s *scan) read(h *jpegHeader, layers []layer) bool {
	if s.first == 0 {
		return s.readFirst(h, layers) && s.pos <= s.end
	}
	l := &layers[s.comps[0]]
	for y := range l.h {
		coef, set := l.coef[y*l.stride*64:][:l.w*64], l.set[y*l.stride:][:l.w]
		ok := false
		if s.refine {
			ok = s.refineRow(coef, set)
		} else {
			ok = s.row(coef, set)
		}
		if !ok {
			return false
		}
	}
	// A run may not go on past the picture.
	return s.pos <= s.end && s.skipBlocks == 0
}

// peek returns the next 57 or more bits, at the top.
func (s *scan) peek(pos int) uint64 {
	return binary.BigEndian.Uint64(s.data[pos>>3:]) << (pos & 7)
}

// readFirst reads the first coefficient of blocks.
func (s *scan) readFirst(h *jpegHeader, layers []layer) bool {
	var pred [3]int32
	block := func(i int, l *layer, at int) bool {
		if s.pos >= s.end {
			return false
		}
		b := s.peek(s.pos)
		if s.refine {
			s.pos++
			l.coef[at*64] |= int16(b >> 63 << s.low)
			return true
		}
		size, n := s.dc[i].symbol(b)
		if n == 0 || size > 15 {
			return false
		}
		s.pos += n + int(size)
		pred[i] += extend(uint32(b<<n>>(64-size)), int(size))
		v := pred[i] << s.low
		l.coef[at*64] = int16(v)
		return pred[i] == int32(int16(pred[i])) && v == int32(int16(v))
	}
	if len(s.comps) == 1 {
		l := &layers[s.comps[0]]
		for y := range l.h {
			for x := range l.w {
				if !block(0, l, y*l.stride+x) {
					return false
				}
			}
		}
		return true
	}
	for y := range h.down {
		for x := range h.across {
			for i, c := range s.comps {
				l, across, down := &layers[c], h.comp[c].h, h.comp[c].v
				for v := range down {
					for u := range across {
						if !block(i, l, (y*down+v)*l.stride+x*across+u) {
							return false
						}
					}
				}
			}
		}
	}
	return true
}

// row reads new coefficients for a row of blocks.
func (s *scan) row(coef []int16, set []uint64) bool {
	pos, ac, low := s.pos, s.ac, s.low
	for x := 0; x < len(set); x++ {
		if s.skipBlocks > 0 {
			n := min(s.skipBlocks, len(set)-x)
			s.skipBlocks -= n
			x += n - 1
			continue
		}
		if pos >= s.end {
			return false
		}
		out, mask := (*[64]int16)(coef[x*64:]), set[x]
		b, have := s.peek(pos), 57
		for k := s.first; k <= s.last; k++ {
			if have < 31 { // the longest code and number
				b, have = s.peek(pos), 57
			}
			if e := ac.fast[b>>54]; e != 0 {
				n := int(e & 255)
				b <<= n
				have -= n
				pos += n
				k += int(e >> 8 & 255)
				if k > s.last {
					if e>>8&255 != 128 {
						return false
					}
					break
				}
				v := e >> 16 << low
				if v != int32(int16(v)) {
					return false
				}
				out[unzig[k&63]] = int16(v)
				mask |= 1 << k
				continue
			}
			symbol, n := ac.symbol(b)
			if n == 0 {
				return false
			}
			run, size := int(symbol>>4), int(symbol&15)
			b <<= n
			if size == 0 {
				if run == 15 {
					have -= n
					pos += n
					k += 15
					continue
				}
				// This block and some of the next ones are complete.
				s.skipBlocks = 1<<run + int(b>>(64-run)) - 1
				pos += n + run
				break
			}
			v := extend(uint32(b>>(64-size)), size) << low
			b <<= size
			have -= n + size
			pos += n + size
			if k += run; k > s.last || v != int32(int16(v)) {
				return false
			}
			out[unzig[k&63]] = int16(v)
			mask |= 1 << k
		}
		set[x] = mask
	}
	s.pos = pos
	return true
}

// refineRow reads one more bit for the coefficients of a row of blocks that
// aren't zero, and those that stop being zero with this bit.
func (s *scan) refineRow(coef []int16, set []uint64) bool {
	band := ^uint64(0) >> (63 - s.last) &^ (1<<s.first - 1)
	one := int16(1) << s.low
	pos, skip, ac := s.pos, s.skipBlocks, s.ac
	for x, mask := range set {
		rest := band // what is left of the block
		if skip > 0 && mask&rest == 0 {
			skip--
			continue
		}
		if pos > s.end {
			return false
		}
		out := (*[64]int16)(coef[x*64:])
		if skip == 0 {
			b, have := s.peek(pos), 57
			for rest != 0 {
				if have < 30 { // the longest code and what follows
					b, have = s.peek(pos), 57
				}
				symbol, n := ac.symbol(b)
				if n == 0 {
					return false
				}
				b <<= n
				run, size := int(symbol>>4), int(symbol&15)
				if size == 0 && run < 15 {
					skip = 1<<run + int(b>>(64-run))
					pos += n + run
					break
				}
				if size > 1 {
					return false
				}
				// A set bit means plus one, otherwise it's minus one.
				value := one * int16(int(b>>63)*2-1)
				b <<= size
				// Skip run zeros to find the place of the new coefficient.
				zeros := rest &^ mask
				for range run {
					zeros &= zeros - 1
				}
				if zeros == 0 {
					return false
				}
				place := zeros & -zeros
				pos += n + size
				have -= n + size
				if old := mask & rest & (place - 1); old != 0 {
					count := bits.OnesCount64(old)
					if have < count {
						b, have = s.peek(pos), 57
					}
					if have < count {
						s.more(out, old, one, pos)
						have = 0
					} else {
						refine(out, old, one, b)
						b <<= count
						have -= count
					}
					pos += count
				}
				if size == 1 {
					out[unzig[bits.TrailingZeros64(place)&63]] = value
					set[x] |= place
				}
				rest &^= place | (place - 1)
			}
		}
		if skip > 0 {
			skip--
			old := mask & rest
			s.more(out, old, one, pos)
			pos += bits.OnesCount64(old)
		}
	}
	s.pos, s.skipBlocks = pos, skip
	return true
}

// more reads a bit at pos for each of the given coefficients, and where it is
// set, takes them one further from zero.
func (s *scan) more(out *[64]int16, which uint64, one int16, pos int) {
	if bits.OnesCount64(which) > 57 {
		low := which & (1<<32 - 1)
		refine(out, low, one, s.peek(pos))
		which &^= low
		pos += bits.OnesCount64(low)
	}
	refine(out, which, one, s.peek(pos))
}

// refine does the work of more with the bits at the top of b.
func refine(out *[64]int16, which uint64, one int16, b uint64) {
	for ; which != 0; which &= which - 1 {
		v := &out[unzig[bits.TrailingZeros64(which)&63]]
		sign := *v >> 15 // 0 or -1
		*v += (one ^ sign - sign) & -int16(b>>63)
		b <<= 1
	}
}
