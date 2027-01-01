// Command rivals compares nimblepix with two newer libraries: jpegn, which
// reads and writes JPEG files, and arez, which resizes.
//
//	GOEXPERIMENT=simd go run .              a drawn 4000 by 3000 test picture
//	GOEXPERIMENT=simd go run . photo.png    your own picture
//
// arez needs GOEXPERIMENT=simd to be fast. The other two ignore it. Give a
// PNG, so that the picture quality is judged against a picture without JPEG
// damage.
//
// Each library is used in the way that suits it best. arez keeps a photo in
// the colours of the JPEG format, which saves work if the result is saved as
// a JPEG again, and jpegn saves such a picture directly.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	_ "image/png"
	"log"
	"math"
	"math/rand/v2"
	"runtime"
	"slices"
	"time"

	"github.com/gen2brain/jpegn"
	"github.com/pgaskin/arez"
	"github.com/stengali/nimblepix"
)

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func must[T any](v T, err error) T {
	check(err)
	return v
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

var w, h = 800, 600

const quality = 85

func arezPhoto(m image.Image) image.Image {
	out := image.NewYCbCr(image.Rect(0, 0, w, h), image.YCbCrSubsampleRatio420)
	check(arez.Convert(out, m, arez.Lanczos(3)))
	return out
}

func toRGBA(m image.Image) image.Image {
	out := image.NewRGBA(m.Bounds())
	jpegn.DrawYCbCr(out, m.(*image.YCbCr), m.Bounds().Min)
	return out
}

func ours(m image.Image) image.Image { return nimblepix.Resize(m, w, h, nimblepix.Lanczos) }

func jpegnOpen(file []byte, denom int) image.Image {
	return must(jpegn.Decode(bytes.NewReader(file), &jpegn.Options{ScaleDenom: denom}))
}

func jpegnSave(m image.Image) []byte {
	var b bytes.Buffer
	check(jpegn.Encode(&b, m, &jpegn.EncodeOptions{Quality: quality, Subsampling: jpegn.Subsample420}))
	return b.Bytes()
}

func standardOpen(file []byte) image.Image { return must(jpeg.Decode(bytes.NewReader(file))) }

func standardSave(m image.Image) []byte {
	var b bytes.Buffer
	check(jpeg.Encode(&b, m, &jpeg.Options{Quality: quality}))
	return b.Bytes()
}

func oursOpen(file []byte, opts ...nimblepix.DecodeOption) image.Image {
	return must(nimblepix.Decode(bytes.NewReader(file), opts...))
}

func oursSave(m image.Image) []byte {
	var b bytes.Buffer
	check(nimblepix.Encode(&b, m, nimblepix.JPEG, nimblepix.JPEGQuality(quality)))
	return b.Bytes()
}

// exact scales with Lanczos in full precision and rounds only once.
func exact(m *image.NRGBA) *image.NRGBA {
	pass := func(in []float64, src, dst, lines int) []float64 {
		// Scales lines of src values and turns the result on its side.
		out := make([]float64, dst*lines*4)
		step := float64(src) / float64(dst)
		s := max(step, 1)
		for i := range dst {
			c := (float64(i)+.5)*step - .5
			lo, hi := max(0, int(math.Ceil(c-3*s))), min(src-1, int(math.Floor(c+3*s)))
			ws, sum := make([]float64, hi-lo+1), 0.0
			for k := range ws {
				x := (float64(lo+k) - c) / s * math.Pi
				ws[k] = 1
				if x != 0 {
					ws[k] = math.Sin(x) / x * math.Sin(x/3) / (x / 3)
				}
				sum += ws[k]
			}
			for l := range lines {
				var p [4]float64
				for k, v := range ws {
					q := in[(l*src+lo+k)*4:][:4]
					for c := range p {
						p[c] += v * q[c]
					}
				}
				for c := range p {
					out[(i*lines+l)*4+c] = p[c] / sum
				}
			}
		}
		return out
	}
	size := m.Rect.Size()
	in := make([]float64, len(m.Pix))
	for i := 0; i < len(in); i += 4 {
		a := float64(m.Pix[i+3])
		in[i], in[i+1], in[i+2], in[i+3] = float64(m.Pix[i])*a, float64(m.Pix[i+1])*a, float64(m.Pix[i+2])*a, a
	}
	got := pass(pass(in, size.X, w, size.Y), size.Y, h, w)
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(got); i += 4 {
		for c := range 4 {
			v := got[i+c]
			if c < 3 && got[i+3] > 0 {
				v /= got[i+3]
			}
			out.Pix[i+c] = uint8(max(0, min(255, v+.5)))
		}
	}
	return out
}

// difference is the root mean square difference of the colours as they appear
// on screen, in steps of 255.
func difference(a, b image.Image) float64 {
	p, q := nimblepix.Clone(a), nimblepix.Clone(b)
	sum := 0.0
	for i := 0; i < len(p.Pix); i += 4 {
		for c := range 3 {
			d := (float64(p.Pix[i+c])*float64(p.Pix[i+3]) - float64(q.Pix[i+c])*float64(q.Pix[i+3])) / 255
			sum += d * d
		}
	}
	return math.Sqrt(sum / float64(len(p.Pix)/4*3))
}

func main() {
	runs := flag.Int("runs", 7, "how often to time each job")
	flag.Parse()
	var original *image.NRGBA
	if name := flag.Arg(0); name != "" {
		original = nimblepix.Clone(must(nimblepix.Open(name)))
	} else {
		original = drawn(4000, 3000)
	}
	size := original.Rect.Size()
	if h = size.Y * 800 / size.X; h > 600 {
		w, h = size.X*600/size.Y, 600
	}

	file := standardSave(original)
	var b bytes.Buffer
	check(jpegn.Encode(&b, original, &jpegn.EncodeOptions{Quality: quality, Progressive: true}))
	progressive := b.Bytes()
	photo := standardOpen(file)
	rgba := image.NewRGBA(original.Rect)
	draw.Draw(rgba, rgba.Rect, original, image.Point{}, draw.Src)
	clear := nimblepix.Clone(original)
	for i := range size.X * size.Y {
		clear.Pix[4*i+3] = uint8(i % size.X * 255 / size.X)
	}
	small := ours(photo)
	smallYCbCr := arezPhoto(photo)

	wantPhoto, want, wantClear := exact(nimblepix.Clone(photo)), exact(original), exact(clear)

	type job struct {
		name string
		run  func() image.Image
		want image.Image // what to judge the picture against, if anything
	}
	groups := []struct {
		name string
		jobs []job
	}{
		{"Open, shrink and save a photo", []job{
			{"Go's own JPEG + arez", func() image.Image { return standardOpen(standardSave(arezPhoto(standardOpen(file)))) }, want},
			{"nimblepix", func() image.Image { return standardOpen(oursSave(ours(oursOpen(file)))) }, want},
			{"nimblepix, ShrinkFor", func() image.Image {
				return standardOpen(oursSave(ours(oursOpen(file, nimblepix.ShrinkFor(w, h)))))
			}, want},
			{"jpegn + arez + jpegn", func() image.Image { return standardOpen(jpegnSave(arezPhoto(jpegnOpen(file, 1)))) }, want},
			{"jpegn at half size + arez + jpegn", func() image.Image { return standardOpen(jpegnSave(arezPhoto(jpegnOpen(file, 2)))) }, want},
			{"jpegn + nimblepix + jpegn", func() image.Image { return standardOpen(jpegnSave(ours(jpegnOpen(file, 1)))) }, want},
		}},
		{"Open an ordinary JPEG", []job{
			{"Go's own", func() image.Image { return standardOpen(file) }, original},
			{"jpegn", func() image.Image { return jpegnOpen(file, 1) }, original},
			{"nimblepix", func() image.Image { return oursOpen(file) }, original},
			{"jpegn at half size", func() image.Image { return jpegnOpen(file, 2) }, nil},
			{"nimblepix, ShrinkFor", func() image.Image { return oursOpen(file, nimblepix.ShrinkFor(w, h)) }, nil},
		}},
		{"Open a progressive JPEG", []job{
			{"Go's own", func() image.Image { return standardOpen(progressive) }, original},
			{"jpegn", func() image.Image { return jpegnOpen(progressive, 1) }, original},
			// nimblepix leaves these to image.Decode, so it takes as long as Go's
			// own. It is not timed here, because importing jpegn replaces that.
		}},
		{"Shrink a photo in memory", []job{
			{"arez", func() image.Image { return arezPhoto(photo) }, wantPhoto},
			{"arez, then to RGBA", func() image.Image { return toRGBA(arezPhoto(photo)) }, wantPhoto},
			{"nimblepix (gives RGBA)", func() image.Image { return ours(photo) }, wantPhoto},
		}},
		{"Shrink an opaque picture", []job{
			{"arez", func() image.Image {
				out := image.NewRGBA(image.Rect(0, 0, w, h))
				check(arez.Convert(out, rgba, arez.Lanczos(3)))
				return out
			}, want},
			{"nimblepix", func() image.Image { return ours(rgba) }, want},
		}},
		{"Shrink a transparent picture", []job{
			{"arez", func() image.Image {
				out := image.NewNRGBA(image.Rect(0, 0, w, h))
				cfg := must(arez.Prepare(out, clear))
				cfg.PremultiplyAlpha = true
				check(must(arez.NewConverter(cfg, arez.Lanczos(3))).Convert(out, clear))
				return out
			}, wantClear},
			{"nimblepix", func() image.Image { return ours(clear) }, wantClear},
		}},
		{"Save the small photo", []job{
			{"Go's own", func() image.Image {
				n := small.(*image.NRGBA)
				standardSave(&image.RGBA{Pix: n.Pix, Stride: n.Stride, Rect: n.Rect})
				return nil
			}, nil},
			{"nimblepix", func() image.Image { oursSave(small); return nil }, nil},
			{"jpegn, from RGBA", func() image.Image { jpegnSave(small); return nil }, nil},
			{"jpegn, from arez's result", func() image.Image { jpegnSave(smallYCbCr); return nil }, nil},
		}},
	}
	// Opening the saved file again serves only the judging, so it is timed on
	// its own and taken off.
	saved := oursSave(small)

	all := runtime.GOMAXPROCS(0)
	fmt.Printf("%s/%s, %s, %d by %d pixels to %d by %d, middle of %d runs. Error: root mean square, in steps of 255.\n",
		runtime.GOOS, runtime.GOARCH, runtime.Version(), size.X, size.Y, w, h, *runs)
	for g, group := range groups {
		fmt.Printf("\n| %s | ms, 1 processor | ms, %d processors | MB set aside | error |\n|---|---|---|---|---|\n", group.name, all)
		times := make([][2][]float64, len(group.jobs))
		mem := make([]float64, len(group.jobs))
		pics := make([]image.Image, len(group.jobs))
		for p, procs := range []int{1, all} {
			runtime.GOMAXPROCS(procs)
			for run := range *runs + 1 {
				extra, extraMem := 0.0, 0.0
				if g == 0 {
					extra, extraMem, _ = measure(func() image.Image { return standardOpen(saved) })
				}
				for i, j := range group.jobs {
					ms, mb, pic := measure(j.run)
					if run > 0 {
						times[i][p] = append(times[i][p], ms-extra)
					}
					mem[i], pics[i] = mb-extraMem, pic
				}
			}
		}
		for i, j := range group.jobs {
			fmt.Printf("| %s |", j.name)
			for _, t := range times[i] {
				slices.Sort(t)
				fmt.Printf(" %.1f |", t[len(t)/2])
			}
			fmt.Printf(" %.1f |", mem[i])
			if j.want != nil {
				fmt.Printf(" %.2f |\n", difference(pics[i], j.want))
			} else {
				fmt.Println(" |")
			}
		}
	}
}

// measure runs f once with empty pools and returns the milliseconds and the
// megabytes that it set aside.
func measure(f func() image.Image) (ms, mb float64, out image.Image) {
	runtime.GC()
	runtime.GC()
	var a, b runtime.MemStats
	runtime.ReadMemStats(&a)
	start := time.Now()
	out = f()
	ms = time.Since(start).Seconds() * 1000
	runtime.ReadMemStats(&b)
	return ms, float64(b.TotalAlloc-a.TotalAlloc) / 1e6, out
}
