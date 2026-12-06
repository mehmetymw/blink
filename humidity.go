package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// HumidityReading holds the latest parsed ESP32 humidity measurement.
type HumidityReading struct {
	Available bool
	Percent   float64
	TempC     *float64
	UpdatedAt time.Time
	Err       string
}

// HumidityMonitor periodically polls an ESP32 HTTP endpoint for room humidity.
type HumidityMonitor struct {
	mu      sync.RWMutex
	cfg     Config
	client  *http.Client
	reading HumidityReading
	stopCh  chan struct{}
	wakeCh  chan struct{}
}

// NewHumidityMonitor creates a monitor for optional ESP32 HTTP polling.
func NewHumidityMonitor(cfg Config) *HumidityMonitor {
	return &HumidityMonitor{
		cfg: cfg.Normalize(),
		client: &http.Client{
			Timeout: 2500 * time.Millisecond,
		},
		stopCh: make(chan struct{}),
		wakeCh: make(chan struct{}, 1),
	}
}

// Start launches the background polling goroutine.
func (m *HumidityMonitor) Start() {
	go m.loop()
}

// Stop terminates background polling.
func (m *HumidityMonitor) Stop() {
	select {
	case <-m.stopCh:
	default:
		close(m.stopCh)
	}
}

// ApplyConfig updates URL / polling interval and wakes the poller if enabled.
func (m *HumidityMonitor) ApplyConfig(cfg Config) {
	m.mu.Lock()
	m.cfg = cfg.Normalize()
	if !m.cfg.HumidityEnabled {
		m.reading = HumidityReading{}
	}
	m.mu.Unlock()

	select {
	case m.wakeCh <- struct{}{}:
	default:
	}
}

// Latest returns the most recent humidity reading.
func (m *HumidityMonitor) Latest() HumidityReading {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.reading
}

func (m *HumidityMonitor) loop() {
	for {
		m.mu.RLock()
		enabled := m.cfg.HumidityEnabled
		url := m.cfg.HumidityURL
		pollSec := m.cfg.HumidityPollSec
		m.mu.RUnlock()

		if enabled && url != "" {
			m.pollOnce(url)
		}

		wait := time.Duration(pollSec) * time.Second
		if !enabled {
			wait = 30 * time.Second
		}
		timer := time.NewTimer(wait)
		select {
		case <-m.stopCh:
			timer.Stop()
			return
		case <-m.wakeCh:
			timer.Stop()
		case <-timer.C:
		}
	}
}

func (m *HumidityMonitor) pollOnce(url string) {
	ctx, cancel := context.WithTimeout(context.Background(), 2500*time.Millisecond)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		m.setError(err.Error())
		return
	}

	resp, err := m.client.Do(req)
	if err != nil {
		m.setError(err.Error())
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		m.setError(fmt.Sprintf("HTTP %d", resp.StatusCode))
		return
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if err != nil {
		m.setError(err.Error())
		return
	}

	rh, temp, err := parseHumidityPayload(body)
	if err != nil {
		m.setError(err.Error())
		return
	}

	m.mu.Lock()
	m.reading = HumidityReading{
		Available: true,
		Percent:   rh,
		TempC:     temp,
		UpdatedAt: time.Now(),
	}
	m.mu.Unlock()
}

func (m *HumidityMonitor) setError(msg string) {
	m.mu.Lock()
	// Keep previous reading stale if recent (<3m), otherwise mark unavailable.
	if m.reading.Available && time.Since(m.reading.UpdatedAt) > 3*time.Minute {
		m.reading.Available = false
	}
	m.reading.Err = msg
	m.mu.Unlock()
}

// parseHumidityPayload accepts common ESP32 JSON formats or a plain numeric string.
// Supported JSON keys: "humidity", "rh", "hum", "value" (plus optional "temp", "temperature").
func parseHumidityPayload(raw []byte) (float64, *float64, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return 0, nil, fmt.Errorf("empty humidity payload")
	}

	// Try plain numeric format like "40" or "40.5%"
	plain := strings.TrimSuffix(trimmed, "%")
	plain = strings.TrimSpace(plain)
	if val, err := strconv.ParseFloat(plain, 64); err == nil {
		if val < 0 || val > 100 {
			return 0, nil, fmt.Errorf("humidity out of range: %.1f", val)
		}
		return val, nil, nil
	}

	var obj map[string]any
	if err := json.Unmarshal([]byte(trimmed), &obj); err != nil {
		return 0, nil, fmt.Errorf("invalid humidity payload: %w", err)
	}

	var rhVal *float64
	for _, k := range []string{"humidity", "rh", "hum", "value"} {
		if v, ok := obj[k]; ok {
			if f, okNum := toFloat(v); okNum {
				rhVal = &f
				break
			}
		}
	}
	if rhVal == nil {
		return 0, nil, fmt.Errorf("missing humidity field in JSON")
	}
	if *rhVal < 0 || *rhVal > 100 {
		return 0, nil, fmt.Errorf("humidity out of range: %.1f", *rhVal)
	}

	var tempVal *float64
	for _, k := range []string{"temp", "temperature", "temp_c"} {
		if v, ok := obj[k]; ok {
			if f, okNum := toFloat(v); okNum {
				tempVal = &f
				break
			}
		}
	}

	return *rhVal, tempVal, nil
}

func toFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(n, "%")), 64)
		return f, err == nil
	default:
		return 0, false
	}
}
