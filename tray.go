package main

import (
	"fmt"
	"math"
	"time"
	"unsafe"
)

const (
	wmTrayCallback = WM_APP + 1
	trayIconID     = 1

	cmdTriggerBlink   = 1001
	cmdTriggerTwenty  = 1002
	cmdTogglePause    = 1003
	cmdPause30Min     = 1004
	cmdPause1Hour     = 1005
	cmdToggleStartup  = 1006
	cmdToggleHum      = 1007
	cmdOpenConfig     = 1008
	cmdQuit           = 1009
	cmdTriggerPosture = 1010

	cmdBlink15 = 1101
	cmdBlink20 = 1102
	cmdBlink30 = 1103
	cmdBlink45 = 1104
	cmdBlink60 = 1105

	cmdTwenty15  = 1201
	cmdTwenty20  = 1202
	cmdTwenty30  = 1203
	cmdTwenty45  = 1204
	cmdTwentyOff = 1205

	cmdScale100 = 1301
	cmdScale125 = 1302
	cmdScale160 = 1303
	cmdScale200 = 1304

	cmdPosTopCenter   = 1401
	cmdPosTopRight    = 1402
	cmdPosTopLeft     = 1403
	cmdPosBottomRight = 1404
	cmdPosBottomLeft  = 1405

	cmdPosture15  = 1501
	cmdPosture30  = 1502
	cmdPosture45  = 1503
	cmdPosture60  = 1504
	cmdPostureOff = 1505

	cmdHotkeyF7         = 1601
	cmdHotkeyCtrlAltB   = 1602
	cmdHotkeyCtrlShiftB = 1603
	cmdHotkeyOff        = 1604
)

type trayController struct {
	hwnd        uintptr
	iconActive  uintptr
	iconPaused  uintptr
	currentIcon uintptr
	lastTip     string
	added       bool
}

func newTrayController(hwnd uintptr) *trayController {
	return &trayController{
		hwnd:       hwnd,
		iconActive: createTrayHICON(true),
		iconPaused: createTrayHICON(false),
	}
}

func (t *trayController) add(tip string) {
	t.currentIcon = t.iconActive
	t.lastTip = tip
	nid := t.makeData(NIF_MESSAGE|NIF_ICON|NIF_TIP, t.currentIcon, tip)
	ret, _, _ := procShellNotifyIconW.Call(NIM_ADD, uintptr(unsafe.Pointer(&nid)))
	t.added = ret != 0
}

func (t *trayController) reAdd() {
	if t.currentIcon == 0 {
		t.currentIcon = t.iconActive
	}
	nid := t.makeData(NIF_MESSAGE|NIF_ICON|NIF_TIP, t.currentIcon, t.lastTip)
	ret, _, _ := procShellNotifyIconW.Call(NIM_ADD, uintptr(unsafe.Pointer(&nid)))
	t.added = ret != 0
}

func (t *trayController) update(active bool, tip string) {
	if !t.added {
		t.reAdd()
		if !t.added {
			return
		}
	}
	wantIcon := t.iconActive
	if !active && t.iconPaused != 0 {
		wantIcon = t.iconPaused
	}
	if wantIcon == t.currentIcon && tip == t.lastTip {
		return
	}
	t.currentIcon = wantIcon
	t.lastTip = tip
	nid := t.makeData(NIF_ICON|NIF_TIP, t.currentIcon, tip)
	_, _, _ = procShellNotifyIconW.Call(NIM_MODIFY, uintptr(unsafe.Pointer(&nid)))
}

func (t *trayController) close() {
	if t.added {
		nid := NOTIFYICONDATAW{
			CbSize: uint32(unsafe.Sizeof(NOTIFYICONDATAW{})),
			HWnd:   t.hwnd,
			UID:    trayIconID,
		}
		_, _, _ = procShellNotifyIconW.Call(NIM_DELETE, uintptr(unsafe.Pointer(&nid)))
		t.added = false
	}
	if t.iconActive != 0 {
		_, _, _ = procDestroyIcon.Call(t.iconActive)
		t.iconActive = 0
	}
	if t.iconPaused != 0 {
		_, _, _ = procDestroyIcon.Call(t.iconPaused)
		t.iconPaused = 0
	}
}

func (t *trayController) makeData(flags uint32, icon uintptr, tip string) NOTIFYICONDATAW {
	nid := NOTIFYICONDATAW{
		CbSize:           uint32(unsafe.Sizeof(NOTIFYICONDATAW{})),
		HWnd:             t.hwnd,
		UID:              trayIconID,
		UFlags:           flags,
		UCallbackMessage: wmTrayCallback,
		HIcon:            icon,
	}
	copyUTF16(nid.SzTip[:], tip)
	return nid
}

func (t *trayController) showMenu(app *blinkApp) {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)

	now := time.Now()
	cfg := app.store.Get()
	hum := app.humidity.Latest()
	statusText := "Blink — " + app.sched.StatusSummary(now)

	appendMenuString(menu, MF_STRING|MF_GRAYED|MF_DISABLED, 0, statusText)
	if cfg.HumidityEnabled {
		humText := "Room Humidity: waiting for ESP32..."
		if hum.Available {
			if hum.TempC != nil {
				humText = fmt.Sprintf("Room Humidity: %.0f%% (%.1f°C)", math.Round(hum.Percent), *hum.TempC)
			} else {
				humText = fmt.Sprintf("Room Humidity: %.0f%%", math.Round(hum.Percent))
			}
		} else if hum.Err != "" {
			humText = "Room Humidity: offline"
		}
		appendMenuString(menu, MF_STRING|MF_GRAYED|MF_DISABLED, 0, humText)
	}

	appendMenuSeparator(menu)
	appendMenuString(menu, MF_STRING, cmdTriggerBlink, "Blink Now")
	appendMenuString(menu, MF_STRING, cmdTriggerTwenty, "20-20-20 Break Now")
	appendMenuString(menu, MF_STRING, cmdTriggerPosture, "Posture Check Now")
	appendMenuSeparator(menu)

	pauseSuffix := ""
	if cfg.Hotkey != "" {
		pauseSuffix = "\t" + cfg.Hotkey
	}
	if app.sched.IsPaused(now) {
		appendMenuString(menu, MF_STRING, cmdTogglePause, "Resume Reminders"+pauseSuffix)
	} else {
		appendMenuString(menu, MF_STRING, cmdTogglePause, "Pause Reminders"+pauseSuffix)
		appendMenuString(menu, MF_STRING, cmdPause30Min, "Pause for 30 Minutes")
		appendMenuString(menu, MF_STRING, cmdPause1Hour, "Pause for 1 Hour")
	}
	appendMenuSeparator(menu)

	// Blink interval submenu
	blinkSub, _, _ := procCreatePopupMenu.Call()
	if blinkSub != 0 {
		appendChecked(blinkSub, cmdBlink15, "Every 15 seconds", cfg.BlinkIntervalSec == 15)
		appendChecked(blinkSub, cmdBlink20, "Every 20 seconds", cfg.BlinkIntervalSec == 20)
		appendChecked(blinkSub, cmdBlink30, "Every 30 seconds (Default)", cfg.BlinkIntervalSec == 30)
		appendChecked(blinkSub, cmdBlink45, "Every 45 seconds", cfg.BlinkIntervalSec == 45)
		appendChecked(blinkSub, cmdBlink60, "Every 60 seconds", cfg.BlinkIntervalSec == 60)
		appendMenuString(menu, MF_POPUP, blinkSub, "Blink Interval")
	}

	// 20-20-20 interval submenu
	twentySub, _, _ := procCreatePopupMenu.Call()
	if twentySub != 0 {
		appendChecked(twentySub, cmdTwenty15, "Every 15 minutes", cfg.TwentyTwentyEnabled && cfg.TwentyIntervalMin == 15)
		appendChecked(twentySub, cmdTwenty20, "Every 20 minutes (Default)", cfg.TwentyTwentyEnabled && cfg.TwentyIntervalMin == 20)
		appendChecked(twentySub, cmdTwenty30, "Every 30 minutes", cfg.TwentyTwentyEnabled && cfg.TwentyIntervalMin == 30)
		appendChecked(twentySub, cmdTwenty45, "Every 45 minutes", cfg.TwentyTwentyEnabled && cfg.TwentyIntervalMin == 45)
		appendChecked(twentySub, cmdTwentyOff, "Disabled", !cfg.TwentyTwentyEnabled)
		appendMenuString(menu, MF_POPUP, twentySub, "20-20-20 Reminder")
	}

	// Posture reminder submenu
	postureSub, _, _ := procCreatePopupMenu.Call()
	if postureSub != 0 {
		appendChecked(postureSub, cmdPosture15, "Every 15 minutes", cfg.PostureEnabled && cfg.PostureIntervalMin == 15)
		appendChecked(postureSub, cmdPosture30, "Every 30 minutes (Default)", cfg.PostureEnabled && cfg.PostureIntervalMin == 30)
		appendChecked(postureSub, cmdPosture45, "Every 45 minutes", cfg.PostureEnabled && cfg.PostureIntervalMin == 45)
		appendChecked(postureSub, cmdPosture60, "Every 60 minutes", cfg.PostureEnabled && cfg.PostureIntervalMin == 60)
		appendChecked(postureSub, cmdPostureOff, "Disabled", !cfg.PostureEnabled)
		appendMenuString(menu, MF_POPUP, postureSub, "Posture Reminder")
	}

	// Overlay size submenu
	sizeSub, _, _ := procCreatePopupMenu.Call()
	if sizeSub != 0 {
		appendChecked(sizeSub, cmdScale100, "Small (1.0×)", math.Abs(cfg.Scale-1.0) < 0.08)
		appendChecked(sizeSub, cmdScale125, "Medium (1.3× Default)", math.Abs(cfg.Scale-1.3) < 0.08)
		appendChecked(sizeSub, cmdScale160, "Large (1.6×)", math.Abs(cfg.Scale-1.6) < 0.08)
		appendChecked(sizeSub, cmdScale200, "Extra Large (2.0×)", math.Abs(cfg.Scale-2.0) < 0.08)
		appendMenuString(menu, MF_POPUP, sizeSub, "Overlay Size")
	}

	// Position submenu
	posSub, _, _ := procCreatePopupMenu.Call()
	if posSub != 0 {
		appendChecked(posSub, cmdPosTopCenter, "Top-Center (Dynamic Island)", cfg.Corner == CornerTopCenter)
		appendChecked(posSub, cmdPosTopRight, "Top-Right", cfg.Corner == CornerTopRight)
		appendChecked(posSub, cmdPosTopLeft, "Top-Left", cfg.Corner == CornerTopLeft)
		appendChecked(posSub, cmdPosBottomRight, "Bottom-Right", cfg.Corner == CornerBottomRight)
		appendChecked(posSub, cmdPosBottomLeft, "Bottom-Left", cfg.Corner == CornerBottomLeft)
		appendMenuString(menu, MF_POPUP, posSub, "Position")
	}

	// Hotkey submenu
	hkSub, _, _ := procCreatePopupMenu.Call()
	if hkSub != 0 {
		appendChecked(hkSub, cmdHotkeyF7, "Ctrl+F7 (Default)", cfg.Hotkey == "Ctrl+F7")
		appendChecked(hkSub, cmdHotkeyCtrlAltB, "Ctrl+Alt+B", cfg.Hotkey == "Ctrl+Alt+B")
		appendChecked(hkSub, cmdHotkeyCtrlShiftB, "Ctrl+Shift+B", cfg.Hotkey == "Ctrl+Shift+B")
		appendChecked(hkSub, cmdHotkeyOff, "Disabled", cfg.Hotkey == "")
		appendMenuString(menu, MF_POPUP, hkSub, "Pause Hotkey")
	}

	appendChecked(menu, cmdToggleHum, "ESP32 Humidity Monitor", cfg.HumidityEnabled)
	appendChecked(menu, cmdToggleStartup, "Start with Windows", isStartupEnabled())
	appendMenuString(menu, MF_STRING, cmdOpenConfig, "Open Config (config.json)")
	appendMenuSeparator(menu)
	appendMenuString(menu, MF_STRING, cmdQuit, "Quit Blink")

	var pt POINT
	_, _, _ = procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	_, _, _ = procSetForegroundWindow.Call(t.hwnd)
	_, _, _ = procTrackPopupMenu.Call(
		menu,
		TPM_RIGHTBUTTON|TPM_BOTTOMALIGN|TPM_RIGHTALIGN,
		uintptr(pt.X),
		uintptr(pt.Y),
		0,
		t.hwnd,
		0,
	)
	_, _, _ = procPostMessageW.Call(t.hwnd, 0, 0, 0)
}

func appendMenuString(menu uintptr, flags uintptr, id uintptr, label string) {
	_, _, _ = procAppendMenuW.Call(menu, flags, id, uintptr(unsafe.Pointer(utf16Ptr(label))))
}

func appendChecked(menu uintptr, id uintptr, label string, checked bool) {
	flags := uintptr(MF_STRING)
	if checked {
		flags |= MF_CHECKED
	}
	appendMenuString(menu, flags, id, label)
}

func appendMenuSeparator(menu uintptr) {
	_, _, _ = procAppendMenuW.Call(menu, MF_SEPARATOR, 0, 0)
}
