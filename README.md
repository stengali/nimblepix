# nimblepix

Fast image resizing for Go. Opens pictures (JPEG, PNG, WebP, GIF, TIFF and BMP),
makes thumbnails, crops, rotates, blurs and saves in the same formats. It is all
Go, so there is no cgo and no C library to install.

![test](https://github.com/stengali/nimblepix/actions/workflows/test.yml/badge.svg)

This is an early version. It is well tested but new, so try it on your own
pictures before you rely on it.

## Try it in five minutes

You need [Go](https://go.dev/dl/) 1.26 or newer.

```sh
mkdir tryit && cd tryit
go mod init tryit
go get github.com/stengali/nimblepix@latest
```

Save this as `main.go`, next to a photo called `photo.jpg`:

```go
package main

import (
	"log"

	"github.com/stengali/nimblepix"
)

func main() {
	photo, err := nimblepix.Open("photo.jpg", nimblepix.AutoOrientation(true))
	if err != nil {
		log.Fatal(err)
	}
	small := nimblepix.Fit(photo, 800, 600, nimblepix.Lanczos)
	if err := nimblepix.Save(small, "small.jpg"); err != nil {
		log.Fatal(err)
	}
}
```

Run `go run .` and open `small.jpg`.

There is also a ready-made command:

```sh
go run github.com/stengali/nimblepix/example/thumbnail@latest photo.jpg small.jpg
```

## Pictures for AI models

Claude and OpenAI charge for pictures by size. Say how many tokens one may
cost, and `FitForAI` shrinks it to the largest size that stays within that:

```go
small := nimblepix.FitForAI(screenshot, nimblepix.ClaudeHighRes, 1200, nimblepix.Lanczos)
```

A 1920 by 1080 screenshot costs 2,691 tokens on Claude 4.7 and later. This makes
it 1288 by 724, for 1,196 tokens. Small text may become hard to read, so try it
on your own pictures. The sizes follow the published rules of
[Anthropic](https://platform.claude.com/docs/en/build-with-claude/vision) and
[OpenAI](https://developers.openai.com/api/docs/guides/images-vision) as of
January 2027. You can fill in an `AIModel` for other rules.

## Switching from disintegration/imaging

nimblepix has the same functions as
[disintegration/imaging](https://github.com/disintegration/imaging), whose last
code change was in December 2020. Most programs switch by changing one line:

```diff
-import "github.com/disintegration/imaging"
+import imaging "github.com/stengali/nimblepix"
```

What is different:

- Pictures look the same but are not identical byte for byte. The tests in `compare` check how close they are.
- JPEG colours can differ by one or two steps of 255 from Go's own reader, which rounds differently.
- Pixels with a colour number outside the palette, as in damaged files, become transparent. The original crashes on them.
- WebP files open too, with the right colours (Go's own WebP reader makes lossy ones look washed out). Animated ones give their first picture, and `WebPFrames` gives all of them.
- Saving as WebP is new: give the file a name that ends in `.webp`. `WebPQuality` sets the quality, and `WebPLossless` keeps every pixel exactly. Animations can't be saved.
- `MaxPixels` is new. It refuses files that claim to hold a gigantic picture. Use it for files from strangers.
- `ShrinkFor` is new. It opens a JPEG at reduced size when only a small picture is needed, which saves time and memory.
- `AutoOrientation` also finds the tag when other metadata comes first.

## Speed

Milliseconds to make an 800 by 600 picture from a 4000 by 3000 one, using one processor core. Lower is better.

On a Mac with Apple's own chip (GitHub's `macos-latest` machine):

| | disintegration/imaging | boxes-ltd/imaging (a maintained fork) | x/image/draw | nimblepix |
|---|---|---|---|---|
| Shrink a JPEG photo | 195 | 151 | 228 | **11** |
| Shrink an opaque PNG | 135 | 102 | 159 | **24** |
| Shrink a transparent PNG | 131 | 98 | 161 | **52** |
| Open, shrink and save a JPEG | 330 | 300 | 348 | **60** |

On an Intel Xeon server:

| | disintegration/imaging | boxes-ltd/imaging | x/image/draw | nimblepix |
|---|---|---|---|---|
| Shrink a JPEG photo | 243 | 171 | 291 | **11** |
| Shrink an opaque PNG | 198 | 127 | 246 | **29** |
| Shrink a transparent PNG | 199 | 127 | 246 | **41** |
| Open, shrink and save a JPEG | 385 | 312 | 433 | **61** |

All use the Lanczos filter, except x/image/draw, which lacks it and uses the cheaper CatmullRom.
Transparent pictures gain least: on GitHub's ARM Linux machine they take 112 ms, against 128 ms for the fork.

Repeat it on your machine, with a drawn test picture or your own photo:

```sh
git clone https://github.com/stengali/nimblepix
cd nimblepix/compare
go run ./speed
go run ./speed /path/to/photo.jpg
```

On real photos, opening, shrinking and saving took this many times less time than with disintegration/imaging, on an Intel Xeon server:

| | one core | four cores, one photo at a time |
|---|---|---|
| Ordinary web JPEGs (6 megapixels, about 1 MB) | 7 times | 5 times |
| Large files straight from a camera (6 megapixels, about 5 MB) | 4 times | 3.5 times |

With four cores the gain is smaller, because disintegration/imaging also shrinks on all cores, while opening a JPEG stays mostly one core's work. It is 4 to 7 times on one core, depending on the photo and the machine.

Good to know:

- The test makes very small pictures from large ones, where nimblepix gains most.
- Two newer libraries are closer in speed. [pgaskin/arez](https://github.com/pgaskin/arez) shrinks photos about as fast and is often faster on opaque pictures, but needs Go's experimental `GOEXPERIMENT=simd` build. [gen2brain/jpegn](https://github.com/gen2brain/jpegn) opens ordinary JPEGs more slowly than nimblepix, but is faster at progressive ones. Opening with one, shrinking with the other and saving takes longer than with nimblepix in our tests. See for yourself with `cd compare/rivals && GOEXPERIMENT=simd go run .`
- The fast JPEG reader handles ordinary ("baseline") files. Progressive files, which some websites use, go to Go's own reader at its normal speed.
- Saving is faster for opaque pictures. Gray ones use Go's own code.
- The vector code runs on Intel and AMD processors with AVX2 and on 64-bit ARM, such as Apple's. Other processors use plain Go code, which is slower.

## Credits

The functions and their behaviour follow disintegration/imaging by Grigory
Dryapak (MIT licence). The code was written anew. MIT licence.

WebP files are written by [gen2brain/vpx](https://github.com/gen2brain/vpx), a
Go version of Google's libwebp (BSD licence). If you ship a program that uses
nimblepix, include its licence texts too.
