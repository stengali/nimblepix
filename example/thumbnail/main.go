// Command thumbnail makes a small copy of a picture.
//
//	thumbnail photo.jpg small.jpg
package main

import (
	"fmt"
	"log"
	"os"
	"time"

	"github.com/stengali/nimblepix"
)

func main() {
	if len(os.Args) != 3 {
		log.Fatal("usage: thumbnail photo.jpg small.jpg")
	}
	start := time.Now()
	photo, err := nimblepix.Open(os.Args[1],
		nimblepix.AutoOrientation(true),  // turn phone photos upright
		nimblepix.MaxPixels(100_000_000), // refuse absurdly large pictures
	)
	if err != nil {
		log.Fatal(err)
	}
	small := nimblepix.Fit(photo, 800, 600, nimblepix.Lanczos)
	if err := nimblepix.Save(small, os.Args[2], nimblepix.JPEGQuality(85)); err != nil {
		log.Fatal(err)
	}
	from, to := photo.Bounds().Size(), small.Bounds().Size()
	fmt.Printf("%dx%d to %dx%d in %d ms\n", from.X, from.Y, to.X, to.Y, time.Since(start).Milliseconds())
}
