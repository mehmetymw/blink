package main

import (
	"testing"
	"unsafe"
)

func TestGDIPlusRenderingAndTrayIcons(t *testing.T) {
	token, err := initGDIPlus()
	if err != nil {
		t.Fatalf("initGDIPlus failed: %v", err)
	}
	defer shutdownGDIPlus(token)

	// Verify tray HICON creation for both active and paused states
	iconActive := createTrayHICON(true)
	if iconActive == 0 {
		t.Fatalf("createTrayHICON(true) returned 0")
	}
	_, _, _ = procDestroyIcon.Call(iconActive)

	iconPaused := createTrayHICON(false)
	if iconPaused == 0 {
		t.Fatalf("createTrayHICON(false) returned 0")
	}
	_, _, _ = procDestroyIcon.Call(iconPaused)

	// Verify overlay surface rendering for both Blink and 20-20-20 cards
	ov := newOverlayWindow(0)
	defer ov.close()

	cfg := DefaultConfig()
	cfg.HumidityEnabled = true
	hum := HumidityReading{Available: true, Percent: 40}

	surf, err := newSurface32(520, 104)
	if err != nil {
		t.Fatalf("newSurface32 failed: %v", err)
	}
	defer surf.close()

	// 1. Render Blink card
	surf.draw(func(g uintptr, hdc uintptr) {
		ov.drawBlinkCard(g, hdc, 1.0, 448, 82, OverlaySnapshot{
			Mode:       ModeBlink,
			Progress:   0.5,
			BlinkCount: 3,
		}, cfg, hum, true)
	})
	if countNonZeroPixels(surf.bits, surf.width*surf.height) < 500 {
		t.Fatalf("expected non-trivial rendered pixels for Blink card")
	}

	// 2. Render 20-20-20 card
	surf.draw(func(g uintptr, hdc uintptr) {
		ov.drawTwentyCard(g, hdc, 1.0, 518, 98, OverlaySnapshot{
			Mode:             ModeTwentyTwenty,
			Progress:         0.4,
			RemainingSeconds: 12,
			TotalSeconds:     20,
		}, cfg, hum, true)
	})
	if countNonZeroPixels(surf.bits, surf.width*surf.height) < 500 {
		t.Fatalf("expected non-trivial rendered pixels for 20-20-20 card")
	}

	// 3. Render Posture card
	surf.draw(func(g uintptr, hdc uintptr) {
		ov.drawPostureCard(g, hdc, 1.0, 503, 92, OverlaySnapshot{
			Mode:     ModePosture,
			Progress: 0.45,
		}, cfg, hum, true)
	})
	if countNonZeroPixels(surf.bits, surf.width*surf.height) < 500 {
		t.Fatalf("expected non-trivial rendered pixels for Posture card")
	}

	// 4. Render Status banner card
	surf.draw(func(g uintptr, hdc uintptr) {
		ov.drawStatusCard(g, hdc, 1.0, 350, 84, OverlaySnapshot{
			Mode:           ModeStatus,
			Progress:       0.5,
			StatusTitle:    "Reminders Paused",
			StatusSubtitle: "Press Ctrl+F7 to resume",
			StatusPaused:   true,
		})
	})
	if countNonZeroPixels(surf.bits, surf.width*surf.height) < 500 {
		t.Fatalf("expected non-trivial rendered pixels for Status card")
	}

	// Verify work area & idle query
	wa := getWorkArea()
	if wa.Right <= wa.Left || wa.Bottom <= wa.Top {
		t.Fatalf("invalid work area: %+v", wa)
	}
	_ = getIdleDuration()
}

func countNonZeroPixels(bits unsafe.Pointer, count int) int {
	pixels := unsafe.Slice((*uint32)(bits), count)
	n := 0
	for _, p := range pixels {
		if p != 0 {
			n++
		}
	}
	return n
}
