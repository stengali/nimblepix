package nimblepix

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/gif"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/gen2brain/vpx/webp"
	"golang.org/x/image/bmp"
	"golang.org/x/image/tiff"
)

// Format is an image file format.
type Format int

// The formats that Encode and Save can write. Decode and Open read them too, as
// well as any other format registered with the standard image package. They give
// the first picture of an animated WebP file.
const (
	JPEG Format = iota
	PNG
	GIF
	TIFF
	BMP
	WebP
)

// ErrUnsupportedFormat means that the file format or extension is unknown.
var ErrUnsupportedFormat = errors.New("nimblepix: unsupported image format")

// ErrTooLarge means that an image has more pixels than MaxPixels allows.
var ErrTooLarge = errors.New("nimblepix: image is too large")

func (f Format) String() string {
	names := [...]string{"JPEG", "PNG", "GIF", "TIFF", "BMP", "WebP"}
	if f < 0 || int(f) >= len(names) {
		return ""
	}
	return names[f]
}

// FormatFromExtension finds the format for an extension such as "jpg" or
// ".png". Upper and lower case are the same.
func FormatFromExtension(ext string) (Format, error) {
	switch strings.ToLower(strings.TrimPrefix(ext, ".")) {
	case "jpg", "jpeg":
		return JPEG, nil
	case "png":
		return PNG, nil
	case "gif":
		return GIF, nil
	case "tif", "tiff":
		return TIFF, nil
	case "bmp":
		return BMP, nil
	case "webp":
		return WebP, nil
	}
	return -1, ErrUnsupportedFormat
}

// FormatFromFilename finds the format from the extension of a file name.
func FormatFromFilename(filename string) (Format, error) {
	return FormatFromExtension(filepath.Ext(filename))
}

type decodeConfig struct {
	orient     bool
	maxPixels  int64
	forW, forH int
	fileSize   int
}

// DecodeOption changes how Decode and Open work.
type DecodeOption func(*decodeConfig)

// AutoOrientation turns photos upright, as the camera's EXIF tag asks.
func AutoOrientation(enabled bool) DecodeOption {
	return func(c *decodeConfig) { c.orient = enabled }
}

// MaxPixels makes decoding fail with ErrTooLarge, before memory is set aside
// for the picture, if width times height is over n. Use it for files from
// strangers: a tiny file can claim to hold a gigantic picture.
func MaxPixels(n int) DecodeOption {
	return func(c *decodeConfig) { c.maxPixels = int64(n) }
}

// ShrinkFor tells Decode that the picture is only needed to make one of about
// width by height pixels. A JPEG may then be opened at a half, a quarter or an
// eighth of its size, which takes less time and a fraction of the memory. It
// stays at least twice as large
// as asked for in both directions, unless the file is smaller than that. Zero
// means any size, as in Resize, and other formats are opened in full.
//
// The bounds of the image are then not the size of the picture in the file.
func ShrinkFor(width, height int) DecodeOption {
	return func(c *decodeConfig) { c.forW, c.forH = min(width, 1<<20), min(height, 1<<20) }
}

// headerSize is how far into a file Decode looks for sizes and EXIF tags.
const headerSize = 256 << 10

// Decode reads an image.
func Decode(r io.Reader, opts ...DecodeOption) (image.Image, error) {
	var cfg decodeConfig
	for _, opt := range opts {
		opt(&cfg)
	}
	cfg.fileSize = sizeOf(r)
	turn := 0
	if cfg.orient {
		br := bufio.NewReaderSize(r, headerSize)
		head, _ := br.Peek(headerSize) // a read error comes back while decoding
		turn = orientation(head)
		r = br
	}
	if cfg.maxPixels > 0 {
		var head strings.Builder
		c, _, err := image.DecodeConfig(io.TeeReader(r, &head))
		if err != nil {
			return nil, err
		}
		if c.Width > 0 && int64(c.Height) > cfg.maxPixels/int64(c.Width) {
			return nil, fmt.Errorf("%w: %d by %d pixels", ErrTooLarge, c.Width, c.Height)
		}
		r = io.MultiReader(strings.NewReader(head.String()), r)
	}
	img, err := decodeAny(r, &cfg, turn >= 5)
	if err != nil {
		return nil, err
	}
	switch turn {
	case 2:
		return FlipH(img), nil
	case 3:
		return Rotate180(img), nil
	case 4:
		return FlipV(img), nil
	case 5:
		return Transpose(img), nil
	case 6:
		return Rotate270(img), nil
	case 7:
		return Transverse(img), nil
	case 8:
		return Rotate90(img), nil
	}
	return img, nil
}

// Open reads an image file.
func Open(filename string, opts ...DecodeOption) (image.Image, error) {
	f, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return Decode(f, opts...)
}

// orientation finds the EXIF orientation, 1 to 8, in the start of a JPEG
// file. It returns 0 if there is none or the data is damaged.
func orientation(b []byte) int {
	if len(b) < 2 || b[0] != 0xff || b[1] != 0xd8 {
		return 0
	}
	b = b[2:]
	for len(b) >= 4 && b[0] == 0xff {
		marker, n := b[1], int(binary.BigEndian.Uint16(b[2:]))
		if marker == 0xff { // padding
			b = b[1:]
			continue
		}
		if marker == 0xda || n < 2 { // the picture starts here
			return 0
		}
		body := b[4:min(2+n, len(b))]
		if marker == 0xe1 && len(body) > 6 && string(body[:6]) == "Exif\x00\x00" {
			return exifOrientation(body[6:])
		}
		if 2+n > len(b) {
			return 0
		}
		b = b[2+n:]
	}
	return 0
}

func exifOrientation(b []byte) int {
	if len(b) < 8 {
		return 0
	}
	var order binary.ByteOrder
	switch string(b[:2]) {
	case "MM":
		order = binary.BigEndian
	case "II":
		order = binary.LittleEndian
	default:
		return 0
	}
	at := uint64(order.Uint32(b[4:]))
	if at < 8 || at+2 > uint64(len(b)) {
		return 0
	}
	count := int(order.Uint16(b[at:]))
	entries := b[at+2:]
	for ; count > 0 && len(entries) >= 12; count-- {
		if order.Uint16(entries) == 0x0112 {
			if v := int(order.Uint16(entries[8:])); v >= 1 && v <= 8 {
				return v
			}
			return 0
		}
		entries = entries[12:]
	}
	return 0
}

type encodeConfig struct {
	jpegQuality int
	webp        webp.EncodeOptions
	gif         gif.Options
	png         png.CompressionLevel
}

// EncodeOption changes how Encode and Save work.
type EncodeOption func(*encodeConfig)

// JPEGQuality sets the quality of JPEG files, from 1 to 100. It is 95 unless
// set.
func JPEGQuality(quality int) EncodeOption {
	return func(c *encodeConfig) { c.jpegQuality = quality }
}

// WebPQuality sets the quality of WebP files, from 1 to 100. It is 75 unless
// set. The numbers don't mean the same as those of JPEGQuality.
func WebPQuality(quality int) EncodeOption {
	return func(c *encodeConfig) { c.webp.Quality = min(max(quality, 1), 100) }
}

// WebPLossless writes WebP files that keep every pixel exactly. They are
// larger than lossy ones, but often smaller than PNG files. It is off unless
// set.
func WebPLossless(enabled bool) EncodeOption {
	return func(c *encodeConfig) { c.webp.Lossless = enabled }
}

// GIFNumColors sets how many colours GIF files use, from 1 to 256. It is 256
// unless set.
func GIFNumColors(numColors int) EncodeOption {
	return func(c *encodeConfig) { c.gif.NumColors = numColors }
}

// GIFQuantizer sets what chooses the colours of GIF files.
func GIFQuantizer(quantizer draw.Quantizer) EncodeOption {
	return func(c *encodeConfig) { c.gif.Quantizer = quantizer }
}

// GIFDrawer sets what converts a picture to the chosen colours of a GIF file.
func GIFDrawer(drawer draw.Drawer) EncodeOption {
	return func(c *encodeConfig) { c.gif.Drawer = drawer }
}

// PNGCompressionLevel sets how hard PNG files are compressed.
func PNGCompressionLevel(level png.CompressionLevel) EncodeOption {
	return func(c *encodeConfig) { c.png = level }
}

// Encode writes img to w in the given format.
func Encode(w io.Writer, img image.Image, format Format, opts ...EncodeOption) error {
	cfg := encodeConfig{jpegQuality: 95, gif: gif.Options{NumColors: 256}, webp: webp.EncodeOptions{Quality: webp.DefaultQuality, Method: webp.DefaultMethod}}
	for _, opt := range opts {
		opt(&cfg)
	}
	switch format {
	case JPEG:
		return encodeJPEG(w, img, cfg.jpegQuality)
	case PNG:
		enc := png.Encoder{CompressionLevel: cfg.png}
		return enc.Encode(w, img)
	case GIF:
		return gif.Encode(w, img, &cfg.gif)
	case TIFF:
		return tiff.Encode(w, img, &tiff.Options{Compression: tiff.Deflate, Predictor: true})
	case BMP:
		return bmp.Encode(w, img)
	case WebP:
		return encodeWebP(w, img, cfg.webp)
	}
	return ErrUnsupportedFormat
}

// Save writes img to a file. The extension of the name decides the format.
func Save(img image.Image, filename string, opts ...EncodeOption) error {
	format, err := FormatFromFilename(filename)
	if err != nil {
		return err
	}
	f, err := os.Create(filename)
	if err != nil {
		return err
	}
	err = Encode(f, img, format, opts...)
	return errors.Join(err, f.Close())
}
