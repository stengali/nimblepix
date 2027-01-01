// Command speed times Go image resizing libraries on the same pictures.
//
//	go run ./speed              a drawn 4000 by 3000 test picture
//	go run ./speed photo.jpg    your own photo
//
// Every library makes an 800 by 600 picture, or as large as fits in that, with
// its Lanczos filter. golang.org/x/image/draw has no Lanczos, so it uses
// CatmullRom, which does less work. The libraries take turns, so that a slow
// moment of the machine hits all of them, and the table shows the middle one
// of the times.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"log"
	"math"
	"math/rand/v2"
	"os"
	"runtime"
	"slices"
	"time"

	fork "github.com/boxes-ltd/imaging"
	original "github.com/disintegration/imaging"
	"github.com/stengali/nimblepix"
	"golang.org/x/image/draw"
)

type library struct {
	name   string
	open   func([]byte) (image.Image, error)
	shrink func(m image.Image, w, h int) image.Image
}

func standardOpen(file []byte) (image.Image, error) {
	return jpeg.Decode(bytes.NewReader(file))
}

var libraries = []library{
	{
		"disintegration/imaging",
		func(f []byte) (image.Image, error) { return original.Decode(bytes.NewReader(f)) },
		func(m image.Image, w, h int) image.Image { return original.Resize(m, w, h, original.Lanczos) },
	},
	{
		"boxes-ltd/imaging",
		func(f []byte) (image.Image, error) { return fork.Decode(bytes.NewReader(f)) },
		func(m image.Image, w, h int) image.Image { return fork.Resize(m, w, h, fork.Lanczos) },
	},
	{
		"x/image/draw (CatmullRom)",
		standardOpen,
		func(m image.Image, w, h int) image.Image {
			out := image.NewRGBA(image.Rect(0, 0, w, h))
			draw.CatmullRom.Scale(out, out.Rect, m, m.Bounds(), draw.Src, nil)
			return out
		},
	},
	{
		"nimblepix",
		func(f []byte) (image.Image, error) { return nimblepix.Decode(bytes.NewReader(f)) },
		func(m image.Image, w, h int) image.Image { return nimblepix.Resize(m, w, h, nimblepix.Lanczos) },
	},
}

// drawn makes smooth shapes, hard edges and a little noise.
func drawn(w, h int) *image.NRGBA {
	rng := rand.New(rand.NewPCG(3, 4))
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.NRGBA{uint8(x * 255 / w), uint8(y * 255 / h), uint8(127 + 120*math.Sin(float64(x*y)/900)), 255}
			if (x/17+y/23)%5 == 0 {
				c.R, c.G = 250, 10
			}
			c.B ^= uint8(rng.Uint32() & 7)
			m.SetNRGBA(x, y, c)
		}
	}
	return m
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func main() {
	runs := flag.Int("runs", 7, "how often to time each job")
	flag.Parse()

	var file []byte
	if name := flag.Arg(0); name != "" {
		var err error
		file, err = os.ReadFile(name)
		check(err)
	} else {
		var b bytes.Buffer
		check(jpeg.Encode(&b, drawn(4000, 3000), &jpeg.Options{Quality: 85}))
		file = b.Bytes()
	}
	photo, err := standardOpen(file)
	check(err)
	size := photo.Bounds().Size()
	w, h := 800, max(1, size.Y*800/size.X)
	if h > 600 {
		w, h = max(1, size.X*600/size.Y), 600
	}
	opaque := image.NewNRGBA(image.Rect(0, 0, size.X, size.Y))
	draw.Draw(opaque, opaque.Rect, photo, photo.Bounds().Min, draw.Src)
	clear := image.NewNRGBA(opaque.Rect)
	copy(clear.Pix, opaque.Pix)
	for i := range size.X * size.Y {
		clear.Pix[4*i+3] = uint8(i % size.X * 255 / size.X)
	}

	jobs := []struct {
		name string
		run  func(library)
	}{
		{"shrink a JPEG photo", func(l library) { l.shrink(photo, w, h) }},
		{"shrink an opaque PNG", func(l library) { l.shrink(opaque, w, h) }},
		{"shrink a transparent PNG", func(l library) { l.shrink(clear, w, h) }},
		{"open, shrink and save a JPEG", func(l library) {
			m, err := l.open(file)
			check(err)
			// nimblepix saves with its own writer. The others get Go's, which the
			// imaging libraries use too, and the layout that it likes best.
			small := l.shrink(m, w, h)
			if l.name == "nimblepix" {
				check(nimblepix.Encode(&bytes.Buffer{}, small, nimblepix.JPEG, nimblepix.JPEGQuality(85)))
				return
			}
			if n, ok := small.(*image.NRGBA); ok {
				small = &image.RGBA{Pix: n.Pix, Stride: n.Stride, Rect: n.Rect}
			}
			check(jpeg.Encode(&bytes.Buffer{}, small, &jpeg.Options{Quality: 85}))
		}},
	}

	fmt.Printf("%s/%s, %s, %d by %d pixels to %d by %d, middle of %d runs, in milliseconds.\n",
		runtime.GOOS, runtime.GOARCH, runtime.Version(), size.X, size.Y, w, h, *runs)
	all := runtime.GOMAXPROCS(0)
	for _, procs := range slices.Compact([]int{1, all}) {
		runtime.GOMAXPROCS(procs)
		fmt.Printf("\n| Processors: %d |", procs)
		for _, l := range libraries {
			fmt.Printf(" %s |", l.name)
		}
		fmt.Print("\n|---|---|---|---|---|\n")
		for _, j := range jobs {
			times := make([][]time.Duration, len(libraries))
			for run := range *runs + 1 {
				for i, l := range libraries {
					runtime.GC()
					start := time.Now()
					j.run(l)
					if run > 0 { // the first one warms up
						times[i] = append(times[i], time.Since(start))
					}
				}
			}
			fmt.Printf("| %s |", j.name)
			for _, t := range times {
				slices.Sort(t)
				fmt.Printf(" %.1f |", t[len(t)/2].Seconds()*1000)
			}
			fmt.Println()
		}
	}
}
