# Blink

A minimal, non-intrusive Windows desktop eye-blink and 20-20-20 reminder overlay.  
Built with pure Go, the Win32 API, and GDI+ — zero external dependencies, zero Electron overhead, compiles into a single `blink.exe`.

## Features

- **Transparent, Always-on-Top, Click-Through Overlay**: Slides smoothly into the top-center of your screen like a Dynamic Island (`WS_EX_LAYERED | WS_EX_TOPMOST | WS_EX_TRANSPARENT | WS_EX_NOACTIVATE`), never steals focus, and lets mouse clicks pass straight through.
- **Blink Reminder**: Shows a smooth animated eye cue (`Blink slowly · 3×`) every 30 seconds by default.
- **20-20-20 Reminder**: Shows a 20-second countdown (`Look 6m away · 20s`) every 20 minutes to relax your eyes.
- **Posture Reminder**: Shows a 6-second emerald posture check (`Sit tall · Relax shoulders`) every 30 minutes by default.
- **Global Hotkey (`Ctrl+F7`)**: Quickly pause or resume all reminders from any app with a brief confirmation banner (customizable via tray menu or `config.json`).
- **System Tray Controls**: Trigger any reminder on demand, pause (30 min, 1 hour, or indefinitely), switch intervals, adjust **Overlay Size** (`1.0×` to `2.0×`) and **Position** (`Top-Center`, corners), configure **Pause Hotkey**, or open settings.
- **Idle Detection**: Uses `GetLastInputInfo` to automatically pause reminders while you are away from the keyboard and cleanly resets timers when you return.
- **Windows Startup**: Toggle launch-at-login (`HKCU\Software\Microsoft\Windows\CurrentVersion\Run`) directly from the tray menu.
- **Optional ESP32 Humidity Monitor**: Polls a local ESP32 HTTP endpoint and displays room relative humidity (e.g. `40%`) on the overlay and in the tray menu. Includes a ready-to-flash Arduino sketch in [`esp32/humidity_server.ino`](esp32/humidity_server.ino).

## Build

```powershell
go test ./...
go build -ldflags="-H windowsgui -s -w" -o blink.exe .
```

## Configuration

On first launch, Blink creates `%APPDATA%\Blink\config.json`. Any edits to this file are hot-reloaded automatically within ~2 seconds without restarting:

```json
{
  "blink_interval_sec": 30,
  "blink_duration_ms": 4200,
  "blink_count": 3,
  "twenty_twenty_enabled": true,
  "twenty_interval_min": 20,
  "twenty_duration_sec": 20,
  "posture_enabled": true,
  "posture_interval_min": 30,
  "posture_duration_ms": 6000,
  "idle_threshold_sec": 60,
  "opacity": 248,
  "scale": 1.3,
  "corner": "top-center",
  "margin_x": 32,
  "margin_y": 16,
  "hotkey": "Ctrl+F7",
  "humidity_enabled": false,
  "humidity_url": "http://192.168.1.50/humidity",
  "humidity_poll_sec": 30,
  "humidity_low_threshold": 35
}
```

## ESP32 Humidity Endpoint

Flash [`esp32/humidity_server.ino`](esp32/humidity_server.ino) onto an ESP32 with a DHT22 sensor, set `humidity_url` to your ESP32's IP (`http://<ip>/humidity`), and enable **ESP32 Humidity Monitor** from the system tray menu. Blink accepts JSON payloads such as `{"humidity": 40.2, "temp": 23.1}` or plain numbers like `40`.
