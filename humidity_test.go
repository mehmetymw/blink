package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseHumidityPayload(t *testing.T) {
	cases := []struct {
		name     string
		body     string
		wantRH   float64
		wantTemp bool
		wantErr  bool
	}{
		{name: "json humidity", body: `{"humidity": 40.5, "temp": 23.2}`, wantRH: 40.5, wantTemp: true},
		{name: "json rh", body: `{"rh": 38}`, wantRH: 38},
		{name: "plain number", body: `42`, wantRH: 42},
		{name: "plain percent", body: `41.5%`, wantRH: 41.5},
		{name: "out of range", body: `{"humidity": 150}`, wantErr: true},
		{name: "missing field", body: `{"temp": 22}`, wantErr: true},
		{name: "empty", body: ``, wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rh, temp, err := parseHumidityPayload([]byte(tc.body))
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got rh=%.1f", rh)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if rh != tc.wantRH {
				t.Fatalf("expected %.1f, got %.1f", tc.wantRH, rh)
			}
			if tc.wantTemp && temp == nil {
				t.Fatalf("expected temperature to be parsed")
			}
		})
	}
}

func TestHumidityMonitorPollOnce(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"humidity": 40, "temp": 22.5}`))
	}))
	defer srv.Close()

	cfg := DefaultConfig()
	cfg.HumidityEnabled = true
	cfg.HumidityURL = srv.URL

	mon := NewHumidityMonitor(cfg)
	mon.pollOnce(srv.URL)

	reading := mon.Latest()
	if !reading.Available || reading.Percent != 40 {
		t.Fatalf("expected available reading of 40%%, got %+v", reading)
	}
	if reading.TempC == nil || *reading.TempC != 22.5 {
		t.Fatalf("expected TempC 22.5, got %v", reading.TempC)
	}
}
