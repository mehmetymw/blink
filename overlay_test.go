package main

import (
	"math"
	"testing"
)

func TestComputeFadeAlpha(t *testing.T) {
	if got := computeFadeAlpha(OverlaySnapshot{Mode: ModeBlink, Progress: 0}); got != 0 {
		t.Fatalf("expected 0 at start, got %v", got)
	}
	if got := computeFadeAlpha(OverlaySnapshot{Mode: ModeBlink, Progress: 0.5}); got != 1 {
		t.Fatalf("expected 1 in middle, got %v", got)
	}
	if got := computeFadeAlpha(OverlaySnapshot{Mode: ModeBlink, Progress: 1}); got != 0 {
		t.Fatalf("expected 0 at end, got %v", got)
	}
	midFadeOut := computeFadeAlpha(OverlaySnapshot{Mode: ModeBlink, Progress: 0.92})
	if midFadeOut <= 0 || midFadeOut >= 1 {
		t.Fatalf("expected partial fade out at 0.92, got %v", midFadeOut)
	}
}

func TestComputeBlinkOpenness(t *testing.T) {
	// Before blink window: wide open
	if got := computeBlinkOpenness(0.05, 3); got != 1.0 {
		t.Fatalf("expected 1.0 before blink window, got %v", got)
	}
	// Midpoint of first blink out of 3: 0.12 + (0.84-0.12)*(0.5/3) = 0.24 -> eye closed (0.0)
	if got := computeBlinkOpenness(0.24, 3); math.Abs(float64(got)) > 0.02 {
		t.Fatalf("expected ~0.0 at first blink peak, got %v", got)
	}
	// After blink window: wide open
	if got := computeBlinkOpenness(0.90, 3); got != 1.0 {
		t.Fatalf("expected 1.0 after blink window, got %v", got)
	}
}

func TestComputeSlideOffsetY(t *testing.T) {
	// At start of top-center blink, offset should slide down from negative Y
	startOff := computeSlideOffsetY(OverlaySnapshot{Mode: ModeBlink, Progress: 0.0}, 100, CornerTopCenter)
	if startOff >= 0 {
		t.Fatalf("expected negative slide-in offset at start for top-center, got %d", startOff)
	}
	// At midpoint, resting offset should be 0
	midOff := computeSlideOffsetY(OverlaySnapshot{Mode: ModeBlink, Progress: 0.5}, 100, CornerTopCenter)
	if midOff != 0 {
		t.Fatalf("expected 0 offset in middle, got %d", midOff)
	}
	// At start of bottom-right blink, offset should slide up from positive Y
	botOff := computeSlideOffsetY(OverlaySnapshot{Mode: ModeBlink, Progress: 0.0}, 100, CornerBottomRight)
	if botOff <= 0 {
		t.Fatalf("expected positive slide-in offset at start for bottom-right, got %d", botOff)
	}
}
