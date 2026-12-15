package main

import (
	"fmt"
	"time"
)

// OverlayMode represents what the floating overlay is currently showing.
type OverlayMode int

const (
	ModeNone OverlayMode = iota
	ModeBlink
	ModeTwentyTwenty
	ModePosture
	ModeStatus
)

// OverlaySnapshot describes the exact visual state to render at a point in time.
type OverlaySnapshot struct {
	Mode             OverlayMode
	Progress         float64 // 0.0 -> 1.0 over the active reminder duration
	BlinkCount       int
	RemainingSeconds int // used in ModeTwentyTwenty
	TotalSeconds     int
	Paused           bool
	Idle             bool
	StatusTitle      string
	StatusSubtitle   string
	StatusPaused     bool
	NextBlinkIn      time.Duration
	NextTwentyIn     time.Duration
	NextPostureIn    time.Duration
}

// Scheduler manages Blink, 20-20-20, and posture timing, idle pausing, and manual overrides.
type Scheduler struct {
	cfg Config

	paused     bool
	pauseUntil time.Time
	isIdle     bool

	mode         OverlayMode
	modeStart    time.Time
	modeEnd      time.Time
	statusTitle  string
	statusSub    string
	statusPaused bool
	nextBlink    time.Time
	nextTwenty   time.Time
	nextPosture  time.Time
	initialized  bool
}

// NewScheduler creates a scheduler initialized at now.
func NewScheduler(cfg Config, now time.Time) *Scheduler {
	s := &Scheduler{cfg: cfg.Normalize()}
	s.resetTimers(now)
	s.initialized = true
	return s
}

func (s *Scheduler) resetTimers(now time.Time) {
	s.nextBlink = now.Add(time.Duration(s.cfg.BlinkIntervalSec) * time.Second)
	s.nextTwenty = now.Add(time.Duration(s.cfg.TwentyIntervalMin) * time.Minute)
	s.nextPosture = now.Add(time.Duration(s.cfg.PostureIntervalMin) * time.Minute)
}

// ApplyConfig updates configuration while preserving remaining ratios reasonably.
func (s *Scheduler) ApplyConfig(cfg Config, now time.Time) {
	old := s.cfg
	s.cfg = cfg.Normalize()

	if old.BlinkIntervalSec != s.cfg.BlinkIntervalSec {
		s.nextBlink = now.Add(time.Duration(s.cfg.BlinkIntervalSec) * time.Second)
	}
	if old.TwentyIntervalMin != s.cfg.TwentyIntervalMin || old.TwentyTwentyEnabled != s.cfg.TwentyTwentyEnabled {
		s.nextTwenty = now.Add(time.Duration(s.cfg.TwentyIntervalMin) * time.Minute)
	}
	if old.PostureIntervalMin != s.cfg.PostureIntervalMin || old.PostureEnabled != s.cfg.PostureEnabled {
		s.nextPosture = now.Add(time.Duration(s.cfg.PostureIntervalMin) * time.Minute)
	}
	if !s.cfg.TwentyTwentyEnabled && s.mode == ModeTwentyTwenty {
		s.mode = ModeNone
	}
	if !s.cfg.PostureEnabled && s.mode == ModePosture {
		s.mode = ModeNone
	}
}

// SetPaused toggles indefinite pause.
func (s *Scheduler) SetPaused(paused bool, now time.Time) {
	s.paused = paused
	s.pauseUntil = time.Time{}
	if paused {
		s.mode = ModeNone
	} else {
		s.resetTimers(now)
	}
}

// TogglePauseWithBanner toggles pause state and shows a brief confirmation banner.
func (s *Scheduler) TogglePauseWithBanner(now time.Time, hotkeyLabel string) bool {
	nextPaused := !s.IsPaused(now)
	s.SetPaused(nextPaused, now)

	s.mode = ModeStatus
	s.modeStart = now
	s.modeEnd = now.Add(1800 * time.Millisecond)
	s.statusPaused = nextPaused
	if nextPaused {
		s.statusTitle = "Reminders Paused"
		if hotkeyLabel != "" {
			s.statusSub = "Press " + hotkeyLabel + " to resume"
		} else {
			s.statusSub = "Use tray menu to resume"
		}
	} else {
		s.statusTitle = "Reminders Resumed"
		if hotkeyLabel != "" {
			s.statusSub = "Press " + hotkeyLabel + " to pause"
		} else {
			s.statusSub = "All timers active"
		}
	}
	return nextPaused
}

// PauseFor pauses reminders for a fixed duration.
func (s *Scheduler) PauseFor(d time.Duration, now time.Time) {
	s.paused = true
	s.pauseUntil = now.Add(d)
	s.mode = ModeNone
}

// IsPaused reports whether reminders are currently paused.
func (s *Scheduler) IsPaused(now time.Time) bool {
	if !s.paused {
		return false
	}
	if !s.pauseUntil.IsZero() && !now.Before(s.pauseUntil) {
		return false
	}
	return true
}

// TriggerBlink immediately starts a blink reminder overlay.
func (s *Scheduler) TriggerBlink(now time.Time) {
	s.mode = ModeBlink
	s.modeStart = now
	s.modeEnd = now.Add(time.Duration(s.cfg.BlinkDurationMs) * time.Millisecond)
	s.nextBlink = now.Add(time.Duration(s.cfg.BlinkIntervalSec) * time.Second)
}

// TriggerTwenty immediately starts a 20-20-20 reminder overlay.
func (s *Scheduler) TriggerTwenty(now time.Time) {
	s.mode = ModeTwentyTwenty
	s.modeStart = now
	s.modeEnd = now.Add(time.Duration(s.cfg.TwentyDurationSec) * time.Second)
	s.nextTwenty = now.Add(time.Duration(s.cfg.TwentyIntervalMin) * time.Minute)
	// Avoid overlapping a blink reminder right after the 20s break.
	s.nextBlink = s.modeEnd.Add(time.Duration(s.cfg.BlinkIntervalSec) * time.Second)
}

// TriggerPosture immediately starts a posture correction reminder overlay.
func (s *Scheduler) TriggerPosture(now time.Time) {
	s.mode = ModePosture
	s.modeStart = now
	s.modeEnd = now.Add(time.Duration(s.cfg.PostureDurationMs) * time.Millisecond)
	s.nextPosture = now.Add(time.Duration(s.cfg.PostureIntervalMin) * time.Minute)
	// Avoid overlapping a blink reminder right after the posture cue.
	s.nextBlink = s.modeEnd.Add(time.Duration(s.cfg.BlinkIntervalSec) * time.Second)
}

// Tick advances the scheduler to now given the user's current OS idle duration.
func (s *Scheduler) Tick(now time.Time, idleFor time.Duration) OverlaySnapshot {
	if !s.initialized {
		s.resetTimers(now)
		s.initialized = true
	}

	// Expire timed pause if applicable.
	if s.paused && !s.pauseUntil.IsZero() && !now.Before(s.pauseUntil) {
		s.paused = false
		s.pauseUntil = time.Time{}
		s.resetTimers(now)
	}

	// Handle OS idle transitions.
	idleThreshold := time.Duration(s.cfg.IdleThresholdSec) * time.Second
	nowIdle := s.cfg.IdleThresholdSec > 0 && idleFor >= idleThreshold
	if nowIdle != s.isIdle {
		s.isIdle = nowIdle
		if s.isIdle {
			s.mode = ModeNone
		} else if !s.paused {
			s.resetTimers(now)
		}
	}

	// Expire active overlay when its duration finishes.
	if s.mode != ModeNone && !now.Before(s.modeEnd) {
		finished := s.mode
		s.mode = ModeNone
		if finished == ModeTwentyTwenty || finished == ModePosture {
			s.nextBlink = now.Add(time.Duration(s.cfg.BlinkIntervalSec) * time.Second)
		}
	}

	// Trigger due reminders if active and not already showing something.
	if !s.paused && !s.isIdle && s.mode == ModeNone {
		if s.cfg.TwentyTwentyEnabled && !now.Before(s.nextTwenty) {
			s.TriggerTwenty(now)
		} else if s.cfg.PostureEnabled && !now.Before(s.nextPosture) {
			s.TriggerPosture(now)
		} else if !now.Before(s.nextBlink) {
			s.TriggerBlink(now)
		}
	}

	return s.snapshot(now)
}

func (s *Scheduler) snapshot(now time.Time) OverlaySnapshot {
	snap := OverlaySnapshot{
		Mode:           s.mode,
		BlinkCount:     s.cfg.BlinkCount,
		TotalSeconds:   s.cfg.TwentyDurationSec,
		Paused:         s.paused,
		Idle:           s.isIdle,
		StatusTitle:    s.statusTitle,
		StatusSubtitle: s.statusSub,
		StatusPaused:   s.statusPaused,
		NextBlinkIn:    maxDuration(0, s.nextBlink.Sub(now)),
		NextTwentyIn:   maxDuration(0, s.nextTwenty.Sub(now)),
		NextPostureIn:  maxDuration(0, s.nextPosture.Sub(now)),
	}

	if s.mode != ModeNone {
		total := s.modeEnd.Sub(s.modeStart)
		if total > 0 {
			p := float64(now.Sub(s.modeStart)) / float64(total)
			if p < 0 {
				p = 0
			} else if p > 1 {
				p = 1
			}
			snap.Progress = p
		}
		if s.mode == ModeTwentyTwenty {
			rem := s.modeEnd.Sub(now)
			if rem < 0 {
				rem = 0
			}
			// Ceiling to whole seconds so 20.0 -> 20s, 19.1 -> 20s, 0.1 -> 1s
			snap.RemainingSeconds = int((rem + 999*time.Millisecond) / time.Second)
		}
	}
	return snap
}

// StatusSummary returns a concise human-readable status line for the tray tooltip/menu.
func (s *Scheduler) StatusSummary(now time.Time) string {
	if s.paused {
		if !s.pauseUntil.IsZero() {
			rem := maxDuration(0, s.pauseUntil.Sub(now)).Round(time.Minute)
			return fmt.Sprintf("Paused (%dm left)", int(rem.Minutes()))
		}
		return "Paused"
	}
	if s.isIdle {
		return "Idle (paused)"
	}
	blinkSec := int(maxDuration(0, s.nextBlink.Sub(now)).Round(time.Second).Seconds())
	parts := fmt.Sprintf("Active · Blink %ds", blinkSec)
	if s.cfg.TwentyTwentyEnabled {
		twentyMin := int(maxDuration(0, s.nextTwenty.Sub(now)).Round(time.Minute).Minutes())
		if twentyMin < 1 {
			twentySec := int(maxDuration(0, s.nextTwenty.Sub(now)).Round(time.Second).Seconds())
			parts += fmt.Sprintf(" · 20-20-20 %ds", twentySec)
		} else {
			parts += fmt.Sprintf(" · 20-20-20 %dm", twentyMin)
		}
	}
	if s.cfg.PostureEnabled {
		postureMin := int(maxDuration(0, s.nextPosture.Sub(now)).Round(time.Minute).Minutes())
		if postureMin < 1 {
			postureSec := int(maxDuration(0, s.nextPosture.Sub(now)).Round(time.Second).Seconds())
			parts += fmt.Sprintf(" · Posture %ds", postureSec)
		} else {
			parts += fmt.Sprintf(" · Posture %dm", postureMin)
		}
	}
	return parts
}

func maxDuration(a, b time.Duration) time.Duration {
	if a > b {
		return a
	}
	return b
}
