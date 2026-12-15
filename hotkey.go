package main

import (
	"fmt"
	"strings"
)

const globalHotkeyID = 1

// parseHotkey parses specs like "Ctrl+F7", "Ctrl+Alt+B", or "Ctrl+Shift+Space".
// Returns Win32 modifier flags (including MOD_NOREPEAT), virtual-key code, canonical label, and ok.
func parseHotkey(spec string) (uint32, uint32, string, bool) {
	trimmed := strings.TrimSpace(spec)
	if trimmed == "" || strings.EqualFold(trimmed, "none") || strings.EqualFold(trimmed, "off") || strings.EqualFold(trimmed, "disabled") {
		return 0, 0, "", false
	}

	parts := strings.Split(trimmed, "+")
	var mods uint32
	var modLabels []string
	var seenCtrl, seenAlt, seenShift, seenWin bool
	var keyToken string

	for _, raw := range parts {
		tok := strings.TrimSpace(raw)
		if tok == "" {
			return 0, 0, "", false
		}
		upper := strings.ToUpper(tok)
		switch upper {
		case "CTRL", "CONTROL":
			if !seenCtrl {
				mods |= MOD_CONTROL
				modLabels = append(modLabels, "Ctrl")
				seenCtrl = true
			}
		case "ALT":
			if !seenAlt {
				mods |= MOD_ALT
				modLabels = append(modLabels, "Alt")
				seenAlt = true
			}
		case "SHIFT":
			if !seenShift {
				mods |= MOD_SHIFT
				modLabels = append(modLabels, "Shift")
				seenShift = true
			}
		case "WIN", "WINDOWS", "SUPER":
			if !seenWin {
				mods |= MOD_WIN
				modLabels = append(modLabels, "Win")
				seenWin = true
			}
		default:
			if keyToken != "" {
				return 0, 0, "", false
			}
			keyToken = upper
		}
	}

	if keyToken == "" {
		return 0, 0, "", false
	}

	vk, keyLabel, ok := parseVirtualKey(keyToken)
	if !ok {
		return 0, 0, "", false
	}
	// Require at least one modifier unless it's a function key (F1..F12)
	if mods == 0 && (vk < 0x70 || vk > 0x7B) {
		return 0, 0, "", false
	}

	label := keyLabel
	if len(modLabels) > 0 {
		label = strings.Join(modLabels, "+") + "+" + keyLabel
	}
	return mods | MOD_NOREPEAT, vk, label, true
}

func parseVirtualKey(upper string) (uint32, string, bool) {
	if len(upper) == 1 {
		c := upper[0]
		if c >= 'A' && c <= 'Z' {
			return uint32(c), upper, true
		}
		if c >= '0' && c <= '9' {
			return uint32(c), upper, true
		}
	}

	if strings.HasPrefix(upper, "F") && len(upper) >= 2 {
		var n int
		if _, err := fmt.Sscanf(upper, "F%d", &n); err == nil && n >= 1 && n <= 12 {
			return uint32(0x70 + n - 1), fmt.Sprintf("F%d", n), true
		}
	}

	switch upper {
	case "SPACE":
		return 0x20, "Space", true
	case "PAUSE":
		return 0x13, "Pause", true
	case "INSERT", "INS":
		return 0x2D, "Insert", true
	case "DELETE", "DEL":
		return 0x2E, "Delete", true
	case "HOME":
		return 0x24, "Home", true
	case "END":
		return 0x23, "End", true
	case "SCROLL", "SCROLLLOCK":
		return 0x91, "ScrollLock", true
	}

	return 0, "", false
}

func registerGlobalHotkey(hwnd uintptr, spec string) bool {
	unregisterGlobalHotkey(hwnd)
	if hwnd == 0 {
		return false
	}
	mods, vk, _, ok := parseHotkey(spec)
	if !ok {
		return false
	}
	ret, _, _ := procRegisterHotKey.Call(hwnd, globalHotkeyID, uintptr(mods), uintptr(vk))
	return ret != 0
}

func unregisterGlobalHotkey(hwnd uintptr) {
	if hwnd != 0 {
		_, _, _ = procUnregisterHotKey.Call(hwnd, globalHotkeyID)
	}
}
