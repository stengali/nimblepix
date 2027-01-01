#!/bin/sh
# Times every library on one core: ./run.sh photos 800 600
# govips needs libvips (apt install libvips-dev, or brew install vips pkg-config).
mkdir -p bin
for l in original boxes nao kovid oneimage gimg arezjpegn nimblepix nimbleshrink govips lilliput; do
	# arez needs GOEXPERIMENT=simd for its speed, the others ignore it.
	x=; [ $l = arezjpegn ] && x=simd
	GOEXPERIMENT=$x go build -o bin/ ./$l && GOMAXPROCS=1 VIPS_CONCURRENCY=1 ./bin/$l "$1" "$2" "$3" 3 || echo "$l did not run"
done
