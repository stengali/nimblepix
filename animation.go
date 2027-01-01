package nimblepix

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"io"
	"iter"
	"time"
)

var errWebP = errors.New("nimblepix: damaged WebP file")

// Frame is one picture of an animation.
type Frame struct {
	// Image is the whole picture as it appears on screen, not only the part
	// that changed.
	Image *image.NRGBA
	// Delay is how long to show it.
	Delay time.Duration
}

// WebPFrames reads an animated WebP file picture by picture, so that a long
// animation does not have to fit in memory. A file with a still picture gives
// one frame. After an error there are no more frames. Of the options, only
// MaxPixels has an effect. It applies to each picture.
//
//	for frame, err := range nimblepix.WebPFrames(file) {
//		if err != nil {
//			return err
//		}
//		small := nimblepix.Fit(frame.Image, 200, 200, nimblepix.Lanczos)
//		...
//	}
func WebPFrames(r io.Reader, opts ...DecodeOption) iter.Seq2[Frame, error] {
	var cfg decodeConfig
	for _, opt := range opts {
		opt(&cfg)
	}
	return func(yield func(Frame, error) bool) {
		br := bufio.NewReader(r)
		if head, _ := br.Peek(12); len(head) < 12 || string(head[:4]) != "RIFF" || string(head[8:]) != "WEBP" {
			yield(Frame{}, ErrUnsupportedFormat)
			return
		}
		if !isAnimation(br) {
			img, err := Decode(br, opts...)
			if err != nil {
				yield(Frame{}, err)
				return
			}
			yield(Frame{Image: Clone(img)}, nil)
			return
		}
		a := webpAnimation{r: br, maxPixels: cfg.maxPixels}
		for {
			frame, err := a.next()
			if err == io.EOF {
				return
			}
			if err != nil {
				yield(Frame{}, err)
				return
			}
			shown := image.NewNRGBA(frame.Image.Rect) // the next one changes the canvas
			copy(shown.Pix, frame.Image.Pix)
			if !yield(Frame{shown, frame.Delay}, nil) {
				return
			}
		}
	}
}

// isAnimation looks at the start of a WebP file.
func isAnimation(r *bufio.Reader) bool {
	head, _ := r.Peek(21)
	return len(head) == 21 && string(head[12:16]) == "VP8X" && head[20]&2 != 0
}

// webpAnimation puts the pictures of an animation together. Each frame in the
// file covers a part of the canvas.
type webpAnimation struct {
	r         io.Reader
	maxPixels int64
	canvas    *image.NRGBA
	// clear is the part to make transparent before the next frame.
	clear image.Rectangle
}

// chunk reads the next part of the file: a name of four letters, a length and
// the data.
func (a *webpAnimation) chunk() (name string, data []byte, err error) {
	var head [8]byte
	if _, err := io.ReadFull(a.r, head[:]); err != nil {
		return "", nil, err
	}
	n := int64(binary.LittleEndian.Uint32(head[4:]))
	// The buffer grows with what is really there, whatever the length says.
	var b bytes.Buffer
	if _, err := io.CopyN(&b, a.r, n); err != nil {
		return "", nil, noEOF(err)
	}
	if n&1 == 1 { // padding, which may be missing at the end
		if _, err := io.ReadFull(a.r, head[:1]); err != nil && err != io.EOF {
			return "", nil, err
		}
	}
	return string(head[:4]), b.Bytes(), nil
}

func noEOF(err error) error {
	if err == io.EOF {
		return io.ErrUnexpectedEOF
	}
	return err
}

func uint24(b []byte) int { return int(b[0]) | int(b[1])<<8 | int(b[2])<<16 }

func (a *webpAnimation) start() error {
	if _, err := io.CopyN(io.Discard, a.r, 12); err != nil {
		return noEOF(err)
	}
	name, data, err := a.chunk()
	if err != nil {
		return noEOF(err)
	}
	if name != "VP8X" || len(data) < 10 {
		return errWebP
	}
	w, h := uint24(data[4:])+1, uint24(data[7:])+1
	limit := int64(1) << 29 // more would not fit in memory on some machines
	if a.maxPixels > 0 {
		limit = min(limit, a.maxPixels)
	}
	if int64(w)*int64(h) > limit {
		return fmt.Errorf("%w: %d by %d pixels", ErrTooLarge, w, h)
	}
	a.canvas = image.NewNRGBA(image.Rect(0, 0, w, h))
	return nil
}

// next draws the next frame and returns the canvas. It returns io.EOF after
// the last one.
func (a *webpAnimation) next() (Frame, error) {
	first := a.canvas == nil
	if first {
		if err := a.start(); err != nil {
			return Frame{}, err
		}
	}
	for {
		name, data, err := a.chunk()
		if err == io.EOF && first {
			err = errWebP // no frame at all
		}
		if err != nil {
			return Frame{}, err
		}
		if name != "ANMF" {
			continue
		}
		if len(data) < 16 {
			return Frame{}, errWebP
		}
		x, y := 2*uint24(data), 2*uint24(data[3:])
		part := image.Rect(x, y, x+uint24(data[6:])+1, y+uint24(data[9:])+1)
		if !part.In(a.canvas.Rect) {
			return Frame{}, errWebP
		}
		img, err := decodeWebP(stillWebP(data[16:], part.Size()))
		if err != nil {
			return Frame{}, err
		}
		if img.Bounds().Size() != part.Size() {
			return Frame{}, errWebP
		}
		for y := a.clear.Min.Y; y < a.clear.Max.Y; y++ {
			clear(rowOf(a.canvas, y)[4*a.clear.Min.X : 4*a.clear.Max.X])
		}
		a.clear = image.Rectangle{}
		if data[15]&1 != 0 {
			a.clear = part
		}
		a.draw(img, part, data[15]&2 == 0)
		return Frame{a.canvas, time.Duration(uint24(data[12:])) * time.Millisecond}, nil
	}
}

// stillWebP makes a file of its own from the data of one frame.
func stillWebP(data []byte, size image.Point) io.Reader {
	head := []byte("RIFF\x00\x00\x00\x00WEBP")
	if len(data) >= 4 && string(data[:4]) == "ALPH" {
		w, h := size.X-1, size.Y-1
		head = append(head, "VP8X\x0a\x00\x00\x00\x10\x00\x00\x00"...)
		head = append(head, byte(w), byte(w>>8), byte(w>>16), byte(h), byte(h>>8), byte(h>>16))
	}
	binary.LittleEndian.PutUint32(head[4:], uint32(len(head)-8+len(data)))
	return io.MultiReader(bytes.NewReader(head), bytes.NewReader(data))
}

// draw puts img on the canvas. If blend is set, the canvas shows through
// where img is transparent.
func (a *webpAnimation) draw(img image.Image, part image.Rectangle, blend bool) {
	read := rowReader(img)
	parallel(part.Dy(), func(next func() (int, bool)) {
		row := make([]byte, 4*part.Dx())
		for y, ok := next(); ok; y, ok = next() {
			dst := rowOf(a.canvas, part.Min.Y+y)[4*part.Min.X : 4*part.Max.X]
			if !blend {
				read(dst, 0, part.Dx(), y)
				continue
			}
			read(row, 0, part.Dx(), y)
			for i := 0; i < len(row); i += 4 {
				s, d := row[i:i+4:i+4], dst[i:i+4:i+4]
				switch {
				case s[3] == 255 || d[3] == 0:
					copy(d, s)
				case s[3] > 0:
					// Everything is in units of 1/255 of a step.
					over := uint32(s[3]) * 255
					under := uint32(d[3]) * (255 - uint32(s[3]))
					sum := over + under
					for c := range 3 {
						d[c] = uint8((uint32(s[c])*over + uint32(d[c])*under + sum/2) / sum)
					}
					d[3] = uint8((sum + 127) / 255)
				}
			}
		}
	})
}
