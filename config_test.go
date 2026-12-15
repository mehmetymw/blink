package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestConfigNormalizeBounds(t *testing.T) {
	cfg := Config{
		BlinkIntervalSec:     1,
		BlinkDurationMs:      100,
		BlinkCount:           99,
		TwentyIntervalMin:    0,
		TwentyDurationSec:    2,
		PostureIntervalMin:   1,
		PostureDurationMs:    500,
		IdleThresholdSec:     -10,
		Opacity:              10,
		Scale:                0.2,
		Corner:               "invalid",
		Hotkey:               "invalid",
		MarginX:              -5,
		MarginY:              -5,
		HumidityPollSec:      1,
		HumidityLowThreshold: 120,
	}.Normalize()

	if cfg.BlinkIntervalSec != 5 {
		t.Fatalf("expected min blink interval 5, got %d", cfg.BlinkIntervalSec)
	}
	if cfg.BlinkDurationMs != 1500 {
		t.Fatalf("expected min blink duration 1500, got %d", cfg.BlinkDurationMs)
	}
	if cfg.BlinkCount != 6 {
		t.Fatalf("expected max blink count 6, got %d", cfg.BlinkCount)
	}
	if cfg.TwentyIntervalMin != 20 {
		t.Fatalf("expected default 20-20-20 interval 20, got %d", cfg.TwentyIntervalMin)
	}
	if cfg.TwentyDurationSec != 5 {
		t.Fatalf("expected min 20-20-20 duration 5, got %d", cfg.TwentyDurationSec)
	}
	if cfg.PostureIntervalMin != 5 {
		t.Fatalf("expected min posture interval 5, got %d", cfg.PostureIntervalMin)
	}
	if cfg.PostureDurationMs != 2000 {
		t.Fatalf("expected min posture duration 2000, got %d", cfg.PostureDurationMs)
	}
	if cfg.IdleThresholdSec != 60 {
		t.Fatalf("expected default idle threshold 60, got %d", cfg.IdleThresholdSec)
	}
	if cfg.Opacity != 80 {
		t.Fatalf("expected min opacity 80, got %d", cfg.Opacity)
	}
	if cfg.Scale != 0.8 {
		t.Fatalf("expected min scale 0.8, got %v", cfg.Scale)
	}
	if cfg.Corner != CornerTopCenter {
		t.Fatalf("expected default corner top-center, got %s", cfg.Corner)
	}
	if cfg.Hotkey != "Ctrl+F7" {
		t.Fatalf("expected default hotkey Ctrl+F7 for invalid input, got %q", cfg.Hotkey)
	}
	if off := (Config{Hotkey: "off"}).Normalize(); off.Hotkey != "" {
		t.Fatalf("expected 'off' hotkey to normalize to empty, got %q", off.Hotkey)
	}
	if cfg.HumidityPollSec != 5 {
		t.Fatalf("expected min humidity poll 5, got %d", cfg.HumidityPollSec)
	}
	if cfg.HumidityLowThreshold != 35 {
		t.Fatalf("expected default humidity threshold 35, got %d", cfg.HumidityLowThreshold)
	}
}

func TestConfigStoreCreateUpdateReload(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Blink", "config.json")

	store, err := NewConfigStore(path)
	if err != nil {
		t.Fatalf("NewConfigStore failed: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected config file to be created: %v", err)
	}

	updated, err := store.Update(func(c *Config) {
		c.BlinkIntervalSec = 45
		c.HumidityEnabled = true
	})
	if err != nil {
		t.Fatalf("Update failed: %v", err)
	}
	if updated.BlinkIntervalSec != 45 || !updated.HumidityEnabled {
		t.Fatalf("unexpected updated config: %+v", updated)
	}

	// Simulate external edit
	time.Sleep(20 * time.Millisecond)
	ext := []byte(`{"blink_interval_sec": 25, "twenty_twenty_enabled": false}`)
	if err := os.WriteFile(path, ext, 0o644); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}
	future := time.Now().Add(2 * time.Second)
	_ = os.Chtimes(path, future, future)

	reloaded, changed, err := store.ReloadIfChanged()
	if err != nil {
		t.Fatalf("ReloadIfChanged failed: %v", err)
	}
	if !changed {
		t.Fatalf("expected config reload to detect file change")
	}
	if reloaded.BlinkIntervalSec != 25 || reloaded.TwentyTwentyEnabled {
		t.Fatalf("unexpected reloaded config: %+v", reloaded)
	}
}

func TestConfigStoreHandlesUTF8BOM(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	bomJSON := append([]byte{0xEF, 0xBB, 0xBF}, []byte(`{"corner":"top-center","scale":1.5}`)...)
	if err := os.WriteFile(path, bomJSON, 0o644); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	store, err := NewConfigStore(path)
	if err != nil {
		t.Fatalf("NewConfigStore failed on UTF-8 BOM: %v", err)
	}
	cfg := store.Get()
	if cfg.Corner != CornerTopCenter || cfg.Scale != 1.5 {
		t.Fatalf("unexpected config parsed from BOM JSON: %+v", cfg)
	}
}
