package compare

import (
	"bytes"
	"image"
	"image/jpeg"
	"runtime"
	"syscall"
	"testing"
	"time"

	old "github.com/disintegration/imaging"
	ours "github.com/stengali/nimblepix"
)

func cpuTime() time.Duration {
	var r syscall.Rusage
	syscall.Getrusage(syscall.RUSAGE_SELF, &r)
	return time.Duration(r.Utime.Nano() + r.Stime.Nano())
}

// TestSpeed prints the time and the processor time for a 12 megapixel photo.
// Run it with: go test -run Speed -v
func TestSpeed(t *testing.T) {
	if !testing.Verbose() {
		t.Skip("only prints")
	}
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(0))
	opaque, alpha := picture(4000, 3000, false), picture(4000, 3000, true)
	var file bytes.Buffer
	jpeg.Encode(&file, opaque, &jpeg.Options{Quality: 85})
	photo, _ := jpeg.Decode(bytes.NewReader(file.Bytes()))
	small := old.Resize(opaque, 800, 600, old.Lanczos)
	sink := func(m image.Image) []byte {
		var b bytes.Buffer
		ours.Encode(&b, m, ours.JPEG, ours.JPEGQuality(85))
		return b.Bytes()
	}
	open := func() image.Image { m, _ := jpeg.Decode(bytes.NewReader(file.Bytes())); return m }
	openOurs := func(opts ...ours.DecodeOption) image.Image {
		m, _ := ours.Decode(bytes.NewReader(file.Bytes()), opts...)
		return m
	}
	jobs := []struct {
		name     string
		old, new func()
	}{
		{"resize photo", func() { old.Resize(photo, 800, 600, old.Lanczos) }, func() { ours.Resize(photo, 800, 600, ours.Lanczos) }},
		{"resize opaque", func() { old.Resize(opaque, 800, 600, old.Lanczos) }, func() { ours.Resize(opaque, 800, 600, ours.Lanczos) }},
		{"resize transparent", func() { old.Resize(alpha, 800, 600, old.Lanczos) }, func() { ours.Resize(alpha, 800, 600, ours.Lanczos) }},
		{"blur 800x600", func() { old.Blur(small, 3) }, func() { ours.Blur(small, 3) }},
		{"open", func() { open() }, func() { openOurs() }},
		{"open+resize+save", func() { sink(old.Resize(open(), 800, 600, old.Lanczos)) }, func() { sink(ours.Resize(openOurs(), 800, 600, ours.Lanczos)) }},
		{"same, ShrinkFor", func() { sink(old.Resize(open(), 800, 600, old.Lanczos)) }, func() { sink(ours.Resize(openOurs(ours.ShrinkFor(800, 600)), 800, 600, ours.Lanczos)) }},
	}
	measure := func(f func()) (wall, cpu float64) {
		const runs = 6
		f()
		c, w := cpuTime(), time.Now()
		for range runs {
			f()
		}
		return time.Since(w).Seconds() * 1000 / runs, (cpuTime() - c).Seconds() * 1000 / runs
	}
	for _, procs := range []int{1, 4} {
		runtime.GOMAXPROCS(procs)
		for _, j := range jobs {
			w1, c1 := measure(j.old)
			w2, c2 := measure(j.new)
			t.Logf("cores %d  %-19s original %6.1f ms (cpu %6.1f)   ours %6.1f ms (cpu %6.1f)   %4.1fx", procs, j.name, w1, c1, w2, c2, w1/w2)
		}
	}
}
