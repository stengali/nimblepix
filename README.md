# nimblepix (private draft)

Fast image resizing for Go. Makes thumbnails and edits pictures, without cgo.

It has the same functions as [disintegration/imaging](https://github.com/disintegration/imaging),
whose last code change was in December 2020. Most programs switch by changing one line:

```diff
-import "github.com/disintegration/imaging"
+import imaging "github.com/stengali/nimblepix"
```

```go
photo, err := imaging.Open("photo.jpg", imaging.AutoOrientation(true))
small := imaging.Fit(photo, 800, 600, imaging.Lanczos)
err = imaging.Save(small, "small.jpg")
```

## Speed

A 4000 by 3000 test picture shrunk to 800 by 600 with Lanczos, on a 4-core Intel Xeon:

| Job | Original | This library |
|---|---|---|
| Shrink a JPEG photo, 1 core | 240 ms | 11 ms |
| Shrink a JPEG photo, 4 cores | 63 ms | 4 ms |
| Shrink an opaque PNG, 1 core | 194 ms | 32 ms |
| Shrink a transparent PNG, 1 core | 193 ms | 40 ms |
| Open a JPEG, 1 core | 130 ms | 48 ms |
| Open, shrink and save a JPEG, 1 core | 382 ms | 70 ms |
| Open, shrink and save a JPEG, 4 cores | 210 ms | 58 ms |

The fast JPEG reader handles ordinary ("baseline") files, which is what cameras
and phones write. Progressive files, which some websites use, and damaged files go to
Go's own reader at its normal speed. So does saving.
Repeat the test with `cd compare && go test -run Speed -v`.

Hand-written vector code runs on Intel and AMD processors with AVX2, and on
64-bit ARM processors such as Apple's and AWS Graviton. Both make exactly the
same pictures in the tests. The ARM code was tested in an emulator, so its speed
on a real machine is not known yet. Other processors use plain Go code.

## Differences from the original

- Pictures look the same but are not identical byte for byte. `compare` checks this.
- Pixels with a colour number outside the palette, as in damaged files, become transparent. The original crashes on them.
- `MaxPixels` is new. It refuses files that claim to hold a gigantic picture.
- `ShrinkFor` is new. It opens a JPEG at reduced size when only a small picture is needed, which saves memory.
- JPEG colours can differ by one or two steps of 255 from Go's own reader, which rounds differently.
- `AutoOrientation` also finds the tag when other metadata comes first.

## Credits

The functions and their behaviour follow disintegration/imaging by Grigory Dryapak (MIT licence). The code was written anew.
