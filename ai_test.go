package nimblepix

import (
	"image"
	"testing"
)

func TestAIModel(t *testing.T) {
	// The examples in the guides of Anthropic and OpenAI. Anthropic's table has
	// 1269 by 952 for the fourth, but its reference code gives 1270 by 952.
	for _, c := range []struct {
		m                  AIModel
		w, h, max          int
		wantW, wantH, cost int
	}{
		{ClaudeStandard, 200, 200, 0, 200, 200, 64},
		{ClaudeStandard, 1092, 1092, 0, 1092, 1092, 1521},
		{ClaudeStandard, 1920, 1080, 0, 1456, 819, 1560},
		{ClaudeStandard, 2000, 1500, 0, 1270, 952, 1564},
		{ClaudeStandard, 1075, 1520, 0, 924, 1307, 1551},
		{ClaudeHighRes, 1920, 1080, 0, 1920, 1080, 2691},
		{ClaudeHighRes, 2000, 1500, 0, 2000, 1500, 3888},
		{ClaudeHighRes, 3840, 2160, 0, 2576, 1449, 4784},
		{OpenAIHigh, 1024, 1024, 0, 1024, 1024, 1229},
		{OpenAIHigh, 2048, 2048, 0, 1600, 1600, 3000},
		// With a budget.
		{ClaudeHighRes, 1920, 1080, 1200, 1288, 724, 1196},
		{ClaudeHighRes, 1920, 1080, 1, 28, 16, 1},
		{OpenAIHigh, 1920, 1080, 1, 32, 18, 2},
		{ClaudeHighRes, 1 << 30, 1, 0, 2576, 1, 92},
	} {
		w, h := c.m.Size(c.w, c.h, c.max)
		if w != c.wantW || h != c.wantH || c.m.Tokens(w, h) != c.cost {
			t.Errorf("%dx%d for %d: %dx%d, %d tokens, want %dx%d, %d", c.w, c.h, c.max, w, h, c.m.Tokens(w, h), c.wantW, c.wantH, c.cost)
		}
	}
	if got := ClaudeStandard.Tokens(3840, 2160); got != 1560 {
		t.Errorf("a large screenshot costs %d, want 1560", got)
	}
	if w, h := (AIModel{}).Size(5, 7, 1); w != 5 || h != 7 {
		t.Error(w, h)
	}
}

func TestFitForAI(t *testing.T) {
	for _, size := range [][2]int{{1920, 1080}, {333, 2000}, {100, 50}, {3001, 2}} {
		img := image.NewGray(image.Rect(0, 0, size[0], size[1]))
		for _, m := range []AIModel{ClaudeStandard, ClaudeHighRes, OpenAIHigh} {
			for _, most := range []int{0, 2, 100, 777, 1200} {
				got := FitForAI(img, m, most, Linear).Rect.Size()
				w, h := m.Size(size[0], size[1], most)
				if got.X != w || got.Y != h {
					t.Errorf("%v: %v, want %dx%d", size, got, w, h)
				}
				if cost := m.Tokens(w, h); most > 0 && cost > most {
					t.Errorf("%v: %d tokens, over %d", size, cost, most)
				}
			}
		}
	}
	if !FitForAI(&image.Gray{}, ClaudeStandard, 100, Box).Rect.Empty() {
		t.Error("want an empty image")
	}
}
