package nimblepix

import "math"

// ResampleFilter decides how source pixels are weighted when an image is
// scaled. Support is the distance, in pixels, beyond which Kernel is zero.
//
// Lanczos gives the sharpest photos, CatmullRom is nearly as good and faster,
// Linear and Box are faster still, and NearestNeighbor does no smoothing.
type ResampleFilter struct {
	Support float64
	Kernel  func(float64) float64
}

// The available filters.
var (
	// NearestNeighbor picks the closest pixel. It has no kernel.
	NearestNeighbor = ResampleFilter{}
	// Box averages the covered pixels.
	Box = ResampleFilter{0.5, func(x float64) float64 {
		if math.Abs(x) <= 0.5 {
			return 1
		}
		return 0
	}}
	// Linear is a triangle filter.
	Linear = within(1, func(x float64) float64 { return 1 - x })
	// Hermite is a cubic filter with B=0, C=0.
	Hermite = within(1, cubic(0, 0))
	// MitchellNetravali is a cubic filter with B=1/3, C=1/3.
	MitchellNetravali = within(2, cubic(1.0/3, 1.0/3))
	// CatmullRom is a sharp cubic filter with B=0, C=1/2.
	CatmullRom = within(2, cubic(0, 0.5))
	// BSpline is a smooth cubic filter with B=1, C=0.
	BSpline = within(2, cubic(1, 0))
	// Gaussian is a blurring filter.
	Gaussian = within(2, func(x float64) float64 { return math.Exp(-2 * x * x) })
	// Lanczos is a sinc filter with a sinc window.
	Lanczos = windowed(func(t float64) float64 { return sinc(t) })
	// Bartlett is a sinc filter with a triangle window.
	Bartlett = windowed(func(t float64) float64 { return 1 - t })
	// Hann is a sinc filter with a raised cosine window.
	Hann = windowed(func(t float64) float64 { return 0.5 + 0.5*math.Cos(math.Pi*t) })
	// Hamming is a sinc filter with a Hamming window.
	Hamming = windowed(func(t float64) float64 { return 0.54 + 0.46*math.Cos(math.Pi*t) })
	// Blackman is a sinc filter with a Blackman window.
	Blackman = windowed(func(t float64) float64 {
		return 0.42 + 0.5*math.Cos(math.Pi*t) + 0.08*math.Cos(2*math.Pi*t)
	})
	// Welch is a sinc filter with a parabolic window.
	Welch = windowed(func(t float64) float64 { return 1 - t*t })
	// Cosine is a sinc filter with a cosine window.
	Cosine = windowed(func(t float64) float64 { return math.Cos(math.Pi / 2 * t) })
)

// within builds a symmetric filter that is f(|x|) up to support and then zero.
func within(support float64, f func(float64) float64) ResampleFilter {
	return ResampleFilter{support, func(x float64) float64 {
		if x = math.Abs(x); x < support {
			return f(x)
		}
		return 0
	}}
}

// windowed builds a three-lobed sinc filter. window gets values from 0 to 1.
func windowed(window func(float64) float64) ResampleFilter {
	return within(3, func(x float64) float64 { return sinc(x) * window(x/3) })
}

func sinc(x float64) float64 {
	if x == 0 {
		return 1
	}
	return math.Sin(math.Pi*x) / (math.Pi * x)
}

// cubic is the Mitchell-Netravali family of piecewise cubics for x >= 0.
func cubic(b, c float64) func(float64) float64 {
	return func(x float64) float64 {
		if x < 1 {
			return (((12-9*b-6*c)*x+(-18+12*b+6*c))*x*x + 6 - 2*b) / 6
		}
		return ((((-b-6*c)*x+(6*b+30*c))*x+(-12*b-48*c))*x + 8*b + 24*c) / 6
	}
}
