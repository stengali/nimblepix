// Package bench times one library: PROGRAM dir w h rounds [outdir]
package bench

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

const Q = 85

func Must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
func Fit(sw, sh, w, h int) (int, int) {
	if sw <= w && sh <= h {
		return sw, sh
	}
	if sw*h > sh*w {
		return w, max(1, (sh*w+sw/2)/sw)
	}
	return max(1, (sw*h+sh/2)/sh), h
}
func StdJPEG(m image.Image) []byte {
	var b bytes.Buffer
	if err := jpeg.Encode(&b, m, &jpeg.Options{Quality: Q}); err != nil {
		panic(err)
	}
	return b.Bytes()
}

func Main(name string, job func(file []byte, w, h int) []byte) {
	fs := Must(filepath.Glob(os.Args[1] + "/*"))
	w, h, rounds := Must(strconv.Atoi(os.Args[2])), Must(strconv.Atoi(os.Args[3])), Must(strconv.Atoi(os.Args[4]))
	workers := 1
	if s := os.Getenv("WORKERS"); s != "" {
		workers = Must(strconv.Atoi(s))
	}
	var data [][]byte
	for _, f := range fs {
		data = append(data, Must(os.ReadFile(f)))
	}
	size := 0
	for i, d := range data { // warm up, and keep the results
		o := job(d, w, h)
		size += len(o)
		if len(os.Args) > 5 {
			if err := os.WriteFile(filepath.Join(os.Args[5], filepath.Base(fs[i])+".jpg"), o, 0o644); err != nil {
				panic(err)
			}
		}
	}
	best := time.Duration(1 << 62)
	var all []float64
	for range rounds {
		t := time.Now()
		var n atomic.Int64
		var wg sync.WaitGroup
		for range workers {
			wg.Go(func() {
				for {
					i := int(n.Add(1)) - 1
					if i >= len(data) {
						return
					}
					job(data[i], w, h)
				}
			})
		}
		wg.Wait()
		d := time.Since(t)
		best = min(best, d)
		all = append(all, d.Seconds()*1000/float64(len(data)))
	}
	var ru syscall.Rusage
	syscall.Getrusage(syscall.RUSAGE_SELF, &ru)
	rss := float64(ru.Maxrss) / 1024
	if runtime.GOOS == "darwin" {
		rss /= 1024
	}
	in := 0
	for _, d := range data {
		in += len(d)
	}
	j, _ := json.Marshal(map[string]any{"name": name, "ms": all, "rssMB": rss, "inputMB": float64(in) / 1e6, "outKB": size / len(data) / 1000})
	fmt.Println(string(j))
}
