package nimblepix

import (
	"bytes"
	"encoding/binary"
	"image"
	"testing"
)

// golang.org/x/image before v0.48 crashes on a TIFF file whose LZW data goes on
// for long without starting over (golang/go#81125). Programs that open files
// from strangers must get an error or the picture.
func TestLongLZW(t *testing.T) {
	const size = 300
	var data []byte
	acc, have := uint64(0), 0
	put := func(code, width int) {
		acc, have = acc<<width|uint64(code), have+width
		for ; have >= 8; have -= 8 {
			data = append(data, byte(acc>>(have-8)))
		}
	}
	put(256, 9) // start over
	width, hi := 9, 257
	for i := range size * size {
		put(0, width) // a black pixel
		if i > 0 {
			hi++
		}
		if hi+1 >= 1<<width && width < 12 {
			width++
		}
	}
	put(257, width) // the end
	put(0, 7)

	var b bytes.Buffer
	b.WriteString("II*\x00")
	binary.Write(&b, binary.LittleEndian, uint32(8+len(data)+len(data)%2))
	b.Write(data)
	b.Write(make([]byte, len(data)%2))
	tags := [][3]uint32{{256, 4, size}, {257, 4, size}, {258, 3, 8}, {259, 3, 5}, {262, 3, 1}, {273, 4, 8}, {277, 3, 1}, {278, 4, size}, {279, 4, uint32(len(data))}}
	binary.Write(&b, binary.LittleEndian, uint16(len(tags)))
	for _, tag := range tags {
		binary.Write(&b, binary.LittleEndian, []uint16{uint16(tag[0]), uint16(tag[1])})
		binary.Write(&b, binary.LittleEndian, []uint32{1, tag[2]})
	}
	binary.Write(&b, binary.LittleEndian, uint32(0))

	img, err := Decode(&b)
	t.Log(err)
	if err == nil && img.Bounds() != image.Rect(0, 0, size, size) {
		t.Fatal(img.Bounds())
	}
}
