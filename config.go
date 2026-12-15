package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Corner identifies which screen corner displays the overlay.
type Corner string

const (
	CornerTopCenter   Corner = "top-center"
	CornerTopRight    Corner = "top-right"
	CornerTopLeft     Corner = "top-left"
	CornerBottomRight Corner = "bottom-right"
	CornerBottomLeft  Corner = "bottom-left"
)

// Config holds all user-configurable settings for Blink.
type Config struct {
	// Blink reminder settings
	BlinkIntervalSec int `json:"blink_interval_sec"`
	BlinkDurationMs  int `json:"blink_duration_ms"`
	BlinkCount       int `json:"blink_count"`

	// 20-20-20 rule settings
	TwentyTwentyEnabled bool `json:"twenty_twenty_enabled"`
	TwentyIntervalMin   int  `json:"twenty_interval_min"`
	TwentyDurationSec   int  `json:"twenty_duration_sec"`

	// Posture reminder settings
	PostureEnabled     bool `json:"posture_enabled"`
	PostureIntervalMin int  `json:"posture_interval_min"`
	PostureDurationMs  int  `json:"posture_duration_ms"`

	// System behavior
	IdleThresholdSec int     `json:"idle_threshold_sec"`
	Opacity          uint8   `json:"opacity"`
	Scale            float64 `json:"scale"`
	Corner           Corner  `json:"corner"`
	MarginX          int     `json:"margin_x"`
	MarginY          int     `json:"margin_y"`
	Hotkey           string  `json:"hotkey"`

	// Optional ESP32 humidity monitor
	HumidityEnabled      bool   `json:"humidity_enabled"`
	HumidityURL          string `json:"humidity_url"`
	HumidityPollSec      int    `json:"humidity_poll_sec"`
	HumidityLowThreshold int    `json:"humidity_low_threshold"`
}

// DefaultConfig returns sensible, non-intrusive starting defaults.
func DefaultConfig() Config {
	return Config{
		BlinkIntervalSec:     30,
		BlinkDurationMs:      4200,
		BlinkCount:           3,
		TwentyTwentyEnabled:  true,
		TwentyIntervalMin:    20,
		TwentyDurationSec:    20,
		PostureEnabled:       true,
		PostureIntervalMin:   30,
		PostureDurationMs:    6000,
		IdleThresholdSec:     60,
		Opacity:              248,
		Scale:                1.3,
		Corner:               CornerTopCenter,
		MarginX:              32,
		MarginY:              16,
		Hotkey:               "Ctrl+F7",
		HumidityEnabled:      false,
		HumidityURL:          "http://192.168.1.50/humidity",
		HumidityPollSec:      30,
		HumidityLowThreshold: 35,
	}
}

// Normalize clamps fields to safe ranges and fills missing defaults.
func (c Config) Normalize() Config {
	def := DefaultConfig()
	if c.BlinkIntervalSec < 5 {
		if c.BlinkIntervalSec <= 0 {
			c.BlinkIntervalSec = def.BlinkIntervalSec
		} else {
			c.BlinkIntervalSec = 5
		}
	}
	if c.BlinkIntervalSec > 3600 {
		c.BlinkIntervalSec = 3600
	}

	if c.BlinkDurationMs <= 0 {
		c.BlinkDurationMs = def.BlinkDurationMs
	} else if c.BlinkDurationMs < 1500 {
		c.BlinkDurationMs = 1500
	} else if c.BlinkDurationMs > 15000 {
		c.BlinkDurationMs = 15000
	}

	if c.BlinkCount <= 0 {
		c.BlinkCount = def.BlinkCount
	} else if c.BlinkCount > 6 {
		c.BlinkCount = 6
	}

	if c.TwentyIntervalMin <= 0 {
		c.TwentyIntervalMin = def.TwentyIntervalMin
	} else if c.TwentyIntervalMin > 180 {
		c.TwentyIntervalMin = 180
	}

	if c.TwentyDurationSec <= 0 {
		c.TwentyDurationSec = def.TwentyDurationSec
	} else if c.TwentyDurationSec < 5 {
		c.TwentyDurationSec = 5
	} else if c.TwentyDurationSec > 120 {
		c.TwentyDurationSec = 120
	}

	if c.PostureIntervalMin <= 0 {
		c.PostureIntervalMin = def.PostureIntervalMin
	} else if c.PostureIntervalMin < 5 {
		c.PostureIntervalMin = 5
	} else if c.PostureIntervalMin > 240 {
		c.PostureIntervalMin = 240
	}

	if c.PostureDurationMs <= 0 {
		c.PostureDurationMs = def.PostureDurationMs
	} else if c.PostureDurationMs < 2000 {
		c.PostureDurationMs = 2000
	} else if c.PostureDurationMs > 20000 {
		c.PostureDurationMs = 20000
	}

	if c.IdleThresholdSec < 0 {
		c.IdleThresholdSec = def.IdleThresholdSec
	}

	if c.Opacity < 80 {
		if c.Opacity == 0 {
			c.Opacity = def.Opacity
		} else {
			c.Opacity = 80
		}
	}

	if c.Scale <= 0 {
		c.Scale = def.Scale
	} else if c.Scale < 0.8 {
		c.Scale = 0.8
	} else if c.Scale > 2.5 {
		c.Scale = 2.5
	}

	switch c.Corner {
	case CornerTopCenter, CornerTopRight, CornerTopLeft, CornerBottomRight, CornerBottomLeft:
	default:
		c.Corner = def.Corner
	}

	if c.MarginX < 0 {
		c.MarginX = def.MarginX
	}
	if c.MarginY < 0 {
		c.MarginY = def.MarginY
	}

	trimmedHK := strings.TrimSpace(c.Hotkey)
	if trimmedHK == "" || strings.EqualFold(trimmedHK, "none") || strings.EqualFold(trimmedHK, "off") || strings.EqualFold(trimmedHK, "disabled") {
		c.Hotkey = ""
	} else if _, _, label, ok := parseHotkey(trimmedHK); ok {
		c.Hotkey = label
	} else {
		c.Hotkey = def.Hotkey
	}

	if c.HumidityURL == "" {
		c.HumidityURL = def.HumidityURL
	}
	if c.HumidityPollSec < 5 {
		if c.HumidityPollSec <= 0 {
			c.HumidityPollSec = def.HumidityPollSec
		} else {
			c.HumidityPollSec = 5
		}
	}
	if c.HumidityLowThreshold <= 0 || c.HumidityLowThreshold > 90 {
		c.HumidityLowThreshold = def.HumidityLowThreshold
	}
	return c
}

// DefaultConfigPath returns %APPDATA%\Blink\config.json (or local fallback).
func DefaultConfigPath() (string, error) {
	appData, err := os.UserConfigDir()
	if err != nil || appData == "" {
		exe, exeErr := os.Executable()
		if exeErr != nil {
			return "config.json", nil
		}
		return filepath.Join(filepath.Dir(exe), "config.json"), nil
	}
	return filepath.Join(appData, "Blink", "config.json"), nil
}

// ConfigStore manages reading, writing, and thread-safe access to Config.
type ConfigStore struct {
	mu      sync.RWMutex
	path    string
	cfg     Config
	modTime time.Time
}

// NewConfigStore loads config from path or creates it with defaults if missing.
func NewConfigStore(path string) (*ConfigStore, error) {
	s := &ConfigStore{
		path: path,
		cfg:  DefaultConfig(),
	}
	if err := s.LoadOrCreate(); err != nil {
		return nil, err
	}
	return s, nil
}

// Path returns the backing JSON file path.
func (s *ConfigStore) Path() string {
	return s.path
}

// Get returns a copy of the current configuration.
func (s *ConfigStore) Get() Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg
}

// Update atomically transforms, normalizes, and persists the configuration.
func (s *ConfigStore) Update(fn func(*Config)) (Config, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	next := s.cfg
	fn(&next)
	next = next.Normalize()
	if err := s.writeLocked(next); err != nil {
		return s.cfg, err
	}
	s.cfg = next
	return next, nil
}

// LoadOrCreate loads an existing config file or writes defaults if it doesn't exist.
func (s *ConfigStore) LoadOrCreate() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			def := DefaultConfig()
			if writeErr := s.writeLocked(def); writeErr != nil {
				return writeErr
			}
			s.cfg = def
			return nil
		}
		return err
	}

	cfg := DefaultConfig()
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	if err := json.Unmarshal(data, &cfg); err != nil {
		return err
	}
	s.cfg = cfg.Normalize()
	if info, statErr := os.Stat(s.path); statErr == nil {
		s.modTime = info.ModTime()
	}
	return nil
}

// ReloadIfChanged reloads the config file if its modification time changed.
// Returns (newCfg, true, nil) when reloaded.
func (s *ConfigStore) ReloadIfChanged() (Config, bool, error) {
	info, err := os.Stat(s.path)
	if err != nil {
		return Config{}, false, err
	}

	s.mu.RLock()
	last := s.modTime
	s.mu.RUnlock()

	if !info.ModTime().After(last) {
		return Config{}, false, nil
	}

	data, err := os.ReadFile(s.path)
	if err != nil {
		return Config{}, false, err
	}

	cfg := DefaultConfig()
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, false, err
	}
	cfg = cfg.Normalize()

	s.mu.Lock()
	s.cfg = cfg
	s.modTime = info.ModTime()
	s.mu.Unlock()

	return cfg, true, nil
}

func (s *ConfigStore) writeLocked(cfg Config) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.WriteFile(s.path, data, 0o644); err != nil {
		return err
	}
	if info, err := os.Stat(s.path); err == nil {
		s.modTime = info.ModTime()
	}
	return nil
}
