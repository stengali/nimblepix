package nimblepix_test

import (
	"bytes"
	"fmt"
	"image"

	"github.com/stengali/nimblepix"
)

func ExampleFit() {
	photo := image.NewNRGBA(image.Rect(0, 0, 4000, 3000))
	small := nimblepix.Fit(photo, 800, 800, nimblepix.Lanczos)
	fmt.Println(small.Bounds().Size())
	// Output: (800,600)
}

func ExampleFill() {
	photo := image.NewNRGBA(image.Rect(0, 0, 4000, 3000))
	avatar := nimblepix.Fill(photo, 200, 200, nimblepix.Center, nimblepix.Lanczos)
	fmt.Println(avatar.Bounds().Size())
	// Output: (200,200)
}

func ExampleShrinkFor() {
	var file bytes.Buffer
	nimblepix.Encode(&file, image.NewNRGBA(image.Rect(0, 0, 4000, 3000)), nimblepix.JPEG)
	// Only as much of the picture is kept in memory as a 400 by 300 one needs.
	photo, err := nimblepix.Decode(&file, nimblepix.ShrinkFor(400, 300))
	fmt.Println(photo.Bounds().Size(), err)
	fmt.Println(nimblepix.Resize(photo, 400, 300, nimblepix.Lanczos).Bounds().Size())
	// Output:
	// (1000,750) <nil>
	// (400,300)
}
