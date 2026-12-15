package main

import "testing"

func TestParseHotkey(t *testing.T) {
	mods, vk, label, ok := parseHotkey("ctrl + f7")
	if !ok {
		t.Fatalf("expected ctrl+f7 to parse")
	}
	if mods != (MOD_CONTROL|MOD_NOREPEAT) || vk != 0x76 || label != "Ctrl+F7" {
		t.Fatalf("unexpected result for ctrl+f7: mods=%#x vk=%#x label=%q", mods, vk, label)
	}

	mods, vk, label, ok = parseHotkey("Ctrl+Alt+b")
	if !ok || mods != (MOD_CONTROL|MOD_ALT|MOD_NOREPEAT) || vk != 'B' || label != "Ctrl+Alt+B" {
		t.Fatalf("unexpected result for Ctrl+Alt+b: ok=%v mods=%#x vk=%#x label=%q", ok, mods, vk, label)
	}

	if _, _, _, ok := parseHotkey(""); ok {
		t.Fatalf("expected empty hotkey to be disabled")
	}
	if _, _, _, ok := parseHotkey("off"); ok {
		t.Fatalf("expected 'off' hotkey to be disabled")
	}
	if _, _, _, ok := parseHotkey("A"); ok {
		t.Fatalf("expected bare letter without modifier to be rejected")
	}
	if _, _, _, ok := parseHotkey("Ctrl+InvalidKey"); ok {
		t.Fatalf("expected invalid key to be rejected")
	}
}
