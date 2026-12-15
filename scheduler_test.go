package main

import (
	"testing"
	"time"
)

func TestSchedulerBlinkAndTwentyFlow(t *testing.T) {
	cfg := DefaultConfig()
	cfg.BlinkIntervalSec = 30
	cfg.BlinkDurationMs = 4000
	cfg.TwentyIntervalMin = 20
	cfg.TwentyDurationSec = 20
	cfg.IdleThresholdSec = 60

	t0 := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	sched := NewScheduler(cfg, t0)

	// Before 30s: hidden
	snap := sched.Tick(t0.Add(29*time.Second), 0)
	if snap.Mode != ModeNone {
		t.Fatalf("expected ModeNone at 29s, got %v", snap.Mode)
	}

	// At 30s: Blink triggers
	snap = sched.Tick(t0.Add(30*time.Second), 0)
	if snap.Mode != ModeBlink {
		t.Fatalf("expected ModeBlink at 30s, got %v", snap.Mode)
	}

	// Midway through blink (32s)
	snap = sched.Tick(t0.Add(32*time.Second), 0)
	if snap.Mode != ModeBlink || snap.Progress < 0.49 || snap.Progress > 0.51 {
		t.Fatalf("expected ModeBlink ~0.5 progress, got mode=%v progress=%v", snap.Mode, snap.Progress)
	}

	// After 4s blink duration (34s): hides
	snap = sched.Tick(t0.Add(34*time.Second), 0)
	if snap.Mode != ModeNone {
		t.Fatalf("expected ModeNone after blink finishes, got %v", snap.Mode)
	}

	// At 20m: 20-20-20 takes priority over blink
	snap = sched.Tick(t0.Add(20*time.Minute), 0)
	if snap.Mode != ModeTwentyTwenty {
		t.Fatalf("expected ModeTwentyTwenty at 20m, got %v", snap.Mode)
	}
	if snap.RemainingSeconds != 20 {
		t.Fatalf("expected 20 remaining seconds, got %d", snap.RemainingSeconds)
	}

	// At 20m + 20s: 20-20-20 completes and pushes nextBlink out by BlinkIntervalSec
	snap = sched.Tick(t0.Add(20*time.Minute+20*time.Second), 0)
	if snap.Mode != ModeNone {
		t.Fatalf("expected ModeNone after 20-20-20 finishes, got %v", snap.Mode)
	}
	if snap.NextBlinkIn != 30*time.Second {
		t.Fatalf("expected next blink reset to 30s after 20-20-20, got %v", snap.NextBlinkIn)
	}
}

func TestSchedulerIdleAndPause(t *testing.T) {
	cfg := DefaultConfig()
	cfg.BlinkIntervalSec = 30
	cfg.IdleThresholdSec = 60

	t0 := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	sched := NewScheduler(cfg, t0)

	// Trigger blink at 30s
	snap := sched.Tick(t0.Add(30*time.Second), 0)
	if snap.Mode != ModeBlink {
		t.Fatalf("expected ModeBlink, got %v", snap.Mode)
	}

	// User goes idle -> immediately clears overlay
	snap = sched.Tick(t0.Add(31*time.Second), 61*time.Second)
	if snap.Mode != ModeNone || !snap.Idle {
		t.Fatalf("expected ModeNone and Idle=true, got mode=%v idle=%v", snap.Mode, snap.Idle)
	}

	// User returns -> resets timers instead of firing immediately
	snap = sched.Tick(t0.Add(5*time.Minute), 0)
	if snap.Mode != ModeNone || snap.Idle {
		t.Fatalf("expected ModeNone and Idle=false on return, got mode=%v idle=%v", snap.Mode, snap.Idle)
	}
	if snap.NextBlinkIn != 30*time.Second {
		t.Fatalf("expected fresh 30s blink timer on return from idle, got %v", snap.NextBlinkIn)
	}

	// Timed pause for 10m
	tReturn := t0.Add(5 * time.Minute)
	sched.PauseFor(10*time.Minute, tReturn)
	snap = sched.Tick(tReturn.Add(5*time.Minute), 0)
	if !snap.Paused || snap.Mode != ModeNone {
		t.Fatalf("expected paused during timed pause, got %+v", snap)
	}

	// Timed pause expires at +10m
	snap = sched.Tick(tReturn.Add(10*time.Minute), 0)
	if snap.Paused {
		t.Fatalf("expected timed pause to auto-resume at expiry")
	}
}

func TestSchedulerPostureFlow(t *testing.T) {
	cfg := DefaultConfig()
	cfg.BlinkIntervalSec = 30
	cfg.TwentyTwentyEnabled = false
	cfg.PostureEnabled = true
	cfg.PostureIntervalMin = 30
	cfg.PostureDurationMs = 6000

	t0 := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	sched := NewScheduler(cfg, t0)

	// At 30m: Posture reminder triggers
	snap := sched.Tick(t0.Add(30*time.Minute), 0)
	if snap.Mode != ModePosture {
		t.Fatalf("expected ModePosture at 30m, got %v", snap.Mode)
	}

	// Midway through 6s posture reminder
	snap = sched.Tick(t0.Add(30*time.Minute+3*time.Second), 0)
	if snap.Mode != ModePosture || snap.Progress < 0.49 || snap.Progress > 0.51 {
		t.Fatalf("expected ModePosture ~0.5 progress, got mode=%v progress=%v", snap.Mode, snap.Progress)
	}

	// After 6s: Posture ends and resets nextBlink out by BlinkIntervalSec
	snap = sched.Tick(t0.Add(30*time.Minute+6*time.Second), 0)
	if snap.Mode != ModeNone {
		t.Fatalf("expected ModeNone after posture ends, got %v", snap.Mode)
	}
	if snap.NextBlinkIn != 30*time.Second {
		t.Fatalf("expected next blink reset to 30s after posture, got %v", snap.NextBlinkIn)
	}
}

func TestSchedulerTogglePauseWithBanner(t *testing.T) {
	cfg := DefaultConfig()
	t0 := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	sched := NewScheduler(cfg, t0)

	// Toggle pause on -> shows paused banner for 1.8s
	paused := sched.TogglePauseWithBanner(t0, "Ctrl+F7")
	if !paused {
		t.Fatalf("expected paused=true on first toggle")
	}
	snap := sched.Tick(t0.Add(500*time.Millisecond), 0)
	if snap.Mode != ModeStatus || !snap.StatusPaused || snap.StatusTitle != "Reminders Paused" {
		t.Fatalf("expected paused ModeStatus banner, got %+v", snap)
	}

	// After 1.8s: banner hides while staying paused
	snap = sched.Tick(t0.Add(1900*time.Millisecond), 0)
	if snap.Mode != ModeNone || !snap.Paused {
		t.Fatalf("expected ModeNone and Paused=true after banner expires, got %+v", snap)
	}

	// Toggle pause off -> shows resumed banner and clears pause
	paused = sched.TogglePauseWithBanner(t0.Add(3*time.Second), "Ctrl+F7")
	if paused {
		t.Fatalf("expected paused=false on second toggle")
	}
	snap = sched.Tick(t0.Add(3500*time.Millisecond), 0)
	if snap.Mode != ModeStatus || snap.StatusPaused || snap.StatusTitle != "Reminders Resumed" {
		t.Fatalf("expected resumed ModeStatus banner, got %+v", snap)
	}
}
