package nimblepix

import (
	"image"
	"math"
)

// AIModel tells how an AI service measures pictures. Services cut a picture
// into square patches and charge for each, and shrink pictures that are over
// their limits. The rules change now and then: if the ones below are out of
// date, fill in your own.
type AIModel struct {
	Patch      int // width and height of a patch in pixels
	MaxEdge    int // longest side in pixels, rounded up to whole patches
	MaxPatches int // most patches in one picture
	// Percent is the number of tokens for 100 patches. Zero means 100.
	Percent int
}

// Rules published by Anthropic and OpenAI, as of January 2027.
var (
	// ClaudeHighRes is for Claude 4.7 and later models.
	// See https://platform.claude.com/docs/en/build-with-claude/vision.
	ClaudeHighRes = AIModel{Patch: 28, MaxEdge: 2576, MaxPatches: 4784}
	// ClaudeStandard is for the other Claude models.
	ClaudeStandard = AIModel{Patch: 28, MaxEdge: 1568, MaxPatches: 1568}
	// OpenAIHigh is for GPT-5.4 and later models with the detail setting
	// "high". Newer ones use another setting unless asked, which allows larger
	// pictures at a higher price.
	// See https://developers.openai.com/api/docs/guides/images-vision.
	OpenAIHigh = AIModel{Patch: 32, MaxEdge: 2048, MaxPatches: 2500, Percent: 120}
)

func (m AIModel) percent() int {
	if m.Percent <= 0 {
		return 100
	}
	return m.Percent
}

// Tokens estimates what a picture of this size costs, after the service has
// shrunk it if it is over the limits.
func (m AIModel) Tokens(width, height int) int {
	if m.Patch <= 0 || width <= 0 || height <= 0 {
		return 0
	}
	width, height = m.Size(width, height, 0)
	return (m.patches(width)*m.patches(height)*m.percent() + 99) / 100
}

func (m AIModel) patches(side int) int { return (side-1)/m.Patch + 1 }

// Size returns the largest size with the shape of width by height that costs
// no more than maxTokens and is within the limits of the model. If maxTokens
// is zero, only the limits count. It never enlarges. For the Claude models it
// gives the size that the service itself would choose, so that positions in
// its answers match the pixels of the picture.
func (m AIModel) Size(width, height, maxTokens int) (w, h int) {
	if m.Patch <= 0 || width <= 0 || height <= 0 {
		return max(width, 0), max(height, 0)
	}
	budget := m.MaxPatches
	if maxTokens > 0 {
		// At least one patch, or no picture would do.
		budget = max(1, min(budget, int(int64(maxTokens)*100/int64(m.percent()))))
	}
	// This is the reference method of Anthropic's guide, rounding included.
	fits := func(w, h int) bool {
		x, y := m.patches(w), m.patches(h)
		return x*m.Patch <= m.MaxEdge && y*m.Patch <= m.MaxEdge && x*y <= budget
	}
	if fits(width, height) {
		return width, height
	}
	long, short := max(width, height), min(width, height)
	shape := float64(long) / float64(short)
	other := func(side int) int { return max(1, int(math.RoundToEven(float64(side)/shape))) }
	lo, hi := 1, long
	for lo+1 < hi {
		if mid := (lo + hi) / 2; fits(mid, other(mid)) {
			lo = mid
		} else {
			hi = mid
		}
	}
	if width < height {
		return other(lo), lo
	}
	return lo, other(lo)
}

// FitForAI shrinks img until it costs no more than maxTokens and is within the
// limits of the model. Zero maxTokens means as large as the model can use. An
// image that already fits is copied unchanged.
//
//	small := nimblepix.FitForAI(img, nimblepix.ClaudeHighRes, 1200, nimblepix.Lanczos)
func FitForAI(img image.Image, model AIModel, maxTokens int, filter ResampleFilter) *image.NRGBA {
	w, h := size(img)
	width, height := model.Size(w, h, maxTokens)
	if width == w && height == h {
		return Clone(img)
	}
	return Resize(img, width, height, filter)
}
