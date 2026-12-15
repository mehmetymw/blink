package main

import (
	"fmt"
	"math"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

const (
	timerTickID       = 1
	idleTickInterval  = 250 // ms when overlay is hidden
	animTickInterval  = 33  // ~30 fps when overlay is visible
	overlayClassName  = "BlinkReminderOverlayClass"
	trayHostClassName = "BlinkReminderTrayHostClass"
)

var (
	procRegisterWindowMessageW = user32.NewProc("RegisterWindowMessageW")
	globalApp                  *blinkApp
)

type blinkApp struct {
	store             *ConfigStore
	sched             *Scheduler
	humidity          *HumidityMonitor
	overlay           *overlayWindow
	tray              *trayController
	overlayHwnd       uintptr
	trayHwnd          uintptr
	fastTimer         bool
	lastConfigCheck   time.Time
	registeredHotkey  string
	taskbarCreatedMsg uint32
}

func main() {
	runtime.LockOSThread()

	mutex, ok := acquireSingleInstance()
	if !ok {
		return
	}
	defer releaseSingleInstance(mutex)

	enableDPIAwareness()
	syncStartupPath()

	gdiToken, err := initGDIPlus()
	if err != nil {
		return
	}
	defer shutdownGDIPlus(gdiToken)

	cfgPath, err := DefaultConfigPath()
	if err != nil {
		return
	}
	store, err := NewConfigStore(cfgPath)
	if err != nil {
		return
	}

	cfg := store.Get()
	hum := NewHumidityMonitor(cfg)
	hum.Start()
	defer hum.Stop()

	app := &blinkApp{
		store:           store,
		sched:           NewScheduler(cfg, time.Now()),
		humidity:        hum,
		lastConfigCheck: time.Now(),
	}
	// Show an immediate initial blink cue on launch so the user confirms it is active.
	app.sched.TriggerBlink(time.Now())
	globalApp = app

	msgID, _, _ := procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(utf16Ptr("TaskbarCreated"))))
	app.taskbarCreatedMsg = uint32(msgID)

	if err := app.createWindows(); err != nil {
		return
	}
	defer app.cleanup()

	app.setTickRate(false)
	app.onTick()

	var msg MSG
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

func (a *blinkApp) createWindows() error {
	hInst := getModuleHandle()

	// 1. Hidden message-only host window for tray & timers
	trayWC := WNDCLASSEXW{
		CbSize:        uint32(unsafe.Sizeof(WNDCLASSEXW{})),
		LpfnWndProc:   syscall.NewCallback(trayWndProc),
		HInstance:     hInst,
		LpszClassName: utf16Ptr(trayHostClassName),
	}
	if atom, _, _ := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&trayWC))); atom == 0 {
		return fmt.Errorf("RegisterClassExW tray failed")
	}

	trayHwnd, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(utf16Ptr(trayHostClassName))),
		uintptr(unsafe.Pointer(utf16Ptr("Blink Tray"))),
		0,
		0, 0, 0, 0,
		0, 0, hInst, 0,
	)
	if trayHwnd == 0 {
		return fmt.Errorf("CreateWindowExW tray failed")
	}
	a.trayHwnd = trayHwnd

	// 2. Transparent, always-on-top, click-through, non-activating overlay window
	ovWC := WNDCLASSEXW{
		CbSize:        uint32(unsafe.Sizeof(WNDCLASSEXW{})),
		LpfnWndProc:   syscall.NewCallback(overlayWndProc),
		HInstance:     hInst,
		LpszClassName: utf16Ptr(overlayClassName),
	}
	if atom, _, _ := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&ovWC))); atom == 0 {
		return fmt.Errorf("RegisterClassExW overlay failed")
	}

	exStyle := uintptr(WS_EX_LAYERED | WS_EX_TOPMOST | WS_EX_TRANSPARENT | WS_EX_TOOLWINDOW | WS_EX_NOACTIVATE)
	ovHwnd, _, _ := procCreateWindowExW.Call(
		exStyle,
		uintptr(unsafe.Pointer(utf16Ptr(overlayClassName))),
		uintptr(unsafe.Pointer(utf16Ptr("Blink Overlay"))),
		WS_POPUP,
		0, 0, 1, 1,
		0, 0, hInst, 0,
	)
	if ovHwnd == 0 {
		return fmt.Errorf("CreateWindowExW overlay failed")
	}
	a.overlayHwnd = ovHwnd
	a.overlay = newOverlayWindow(ovHwnd)

	a.tray = newTrayController(trayHwnd)
	a.tray.add("Blink — " + a.sched.StatusSummary(time.Now()))
	a.syncHotkey(a.store.Get().Hotkey)
	return nil
}

func (a *blinkApp) syncHotkey(spec string) {
	if a.trayHwnd == 0 || spec == a.registeredHotkey {
		return
	}
	if spec == "" {
		unregisterGlobalHotkey(a.trayHwnd)
		a.registeredHotkey = ""
		return
	}
	registerGlobalHotkey(a.trayHwnd, spec)
	a.registeredHotkey = spec
}

func (a *blinkApp) cleanup() {
	_, _, _ = procKillTimer.Call(a.trayHwnd, timerTickID)
	unregisterGlobalHotkey(a.trayHwnd)
	if a.tray != nil {
		a.tray.close()
	}
	if a.overlay != nil {
		a.overlay.close()
	}
	if a.overlayHwnd != 0 {
		_, _, _ = procDestroyWindow.Call(a.overlayHwnd)
	}
	if a.trayHwnd != 0 {
		_, _, _ = procDestroyWindow.Call(a.trayHwnd)
	}
}

func (a *blinkApp) setTickRate(fast bool) {
	if a.trayHwnd == 0 {
		return
	}
	interval := uintptr(idleTickInterval)
	if fast {
		interval = uintptr(animTickInterval)
	}
	_, _, _ = procSetTimer.Call(a.trayHwnd, timerTickID, interval, 0)
	a.fastTimer = fast
}

func (a *blinkApp) onTick() {
	now := time.Now()

	// Hot-reload config.json every ~2 seconds if user edited it
	if now.Sub(a.lastConfigCheck) >= 2*time.Second {
		a.lastConfigCheck = now
		if newCfg, changed, err := a.store.ReloadIfChanged(); err == nil && changed {
			a.sched.ApplyConfig(newCfg, now)
			a.humidity.ApplyConfig(newCfg)
			a.syncHotkey(newCfg.Hotkey)
		}
	}

	cfg := a.store.Get()
	snap := a.sched.Tick(now, getIdleDuration())

	wantFast := snap.Mode != ModeNone
	if wantFast != a.fastTimer {
		a.setTickRate(wantFast)
	}

	hum := a.humidity.Latest()
	a.overlay.render(snap, cfg, hum)

	tip := "Blink — " + a.sched.StatusSummary(now)
	if cfg.HumidityEnabled && hum.Available {
		tip += fmt.Sprintf(" · %.0f%%", math.Round(hum.Percent))
	}
	active := !snap.Paused && !snap.Idle
	a.tray.update(active, tip)
}

func (a *blinkApp) handleCommand(cmd uint16) {
	now := time.Now()
	switch cmd {
	case cmdTriggerBlink:
		a.sched.TriggerBlink(now)
		a.onTick()
	case cmdTriggerTwenty:
		a.sched.TriggerTwenty(now)
		a.onTick()
	case cmdTriggerPosture:
		a.sched.TriggerPosture(now)
		a.onTick()
	case cmdTogglePause:
		a.sched.SetPaused(!a.sched.IsPaused(now), now)
		a.onTick()
	case cmdPause30Min:
		a.sched.PauseFor(30*time.Minute, now)
		a.onTick()
	case cmdPause1Hour:
		a.sched.PauseFor(1*time.Hour, now)
		a.onTick()
	case cmdBlink15:
		a.updateCfg(func(c *Config) { c.BlinkIntervalSec = 15 })
	case cmdBlink20:
		a.updateCfg(func(c *Config) { c.BlinkIntervalSec = 20 })
	case cmdBlink30:
		a.updateCfg(func(c *Config) { c.BlinkIntervalSec = 30 })
	case cmdBlink45:
		a.updateCfg(func(c *Config) { c.BlinkIntervalSec = 45 })
	case cmdBlink60:
		a.updateCfg(func(c *Config) { c.BlinkIntervalSec = 60 })
	case cmdTwenty15:
		a.updateCfg(func(c *Config) { c.TwentyTwentyEnabled = true; c.TwentyIntervalMin = 15 })
	case cmdTwenty20:
		a.updateCfg(func(c *Config) { c.TwentyTwentyEnabled = true; c.TwentyIntervalMin = 20 })
	case cmdTwenty30:
		a.updateCfg(func(c *Config) { c.TwentyTwentyEnabled = true; c.TwentyIntervalMin = 30 })
	case cmdTwenty45:
		a.updateCfg(func(c *Config) { c.TwentyTwentyEnabled = true; c.TwentyIntervalMin = 45 })
	case cmdTwentyOff:
		a.updateCfg(func(c *Config) { c.TwentyTwentyEnabled = false })
	case cmdPosture15:
		a.updateCfg(func(c *Config) { c.PostureEnabled = true; c.PostureIntervalMin = 15 })
	case cmdPosture30:
		a.updateCfg(func(c *Config) { c.PostureEnabled = true; c.PostureIntervalMin = 30 })
	case cmdPosture45:
		a.updateCfg(func(c *Config) { c.PostureEnabled = true; c.PostureIntervalMin = 45 })
	case cmdPosture60:
		a.updateCfg(func(c *Config) { c.PostureEnabled = true; c.PostureIntervalMin = 60 })
	case cmdPostureOff:
		a.updateCfg(func(c *Config) { c.PostureEnabled = false })
	case cmdScale100:
		a.updateCfg(func(c *Config) { c.Scale = 1.0 })
		a.sched.TriggerBlink(now)
		a.onTick()
	case cmdScale125:
		a.updateCfg(func(c *Config) { c.Scale = 1.3 })
		a.sched.TriggerBlink(now)
		a.onTick()
	case cmdScale160:
		a.updateCfg(func(c *Config) { c.Scale = 1.6 })
		a.sched.TriggerBlink(now)
		a.onTick()
	case cmdScale200:
		a.updateCfg(func(c *Config) { c.Scale = 2.0 })
		a.sched.TriggerBlink(now)
		a.onTick()
	case cmdPosTopCenter:
		a.updateCfg(func(c *Config) { c.Corner = CornerTopCenter; c.MarginY = 16 })
		a.sched.TriggerBlink(now)
		a.onTick()
	case cmdPosTopRight:
		a.updateCfg(func(c *Config) { c.Corner = CornerTopRight; c.MarginY = 32 })
		a.sched.TriggerBlink(now)
		a.onTick()
	case cmdPosTopLeft:
		a.updateCfg(func(c *Config) { c.Corner = CornerTopLeft; c.MarginY = 32 })
		a.sched.TriggerBlink(now)
		a.onTick()
	case cmdPosBottomRight:
		a.updateCfg(func(c *Config) { c.Corner = CornerBottomRight; c.MarginY = 32 })
		a.sched.TriggerBlink(now)
		a.onTick()
	case cmdPosBottomLeft:
		a.updateCfg(func(c *Config) { c.Corner = CornerBottomLeft; c.MarginY = 32 })
		a.sched.TriggerBlink(now)
		a.onTick()
	case cmdHotkeyF7:
		a.updateCfg(func(c *Config) { c.Hotkey = "Ctrl+F7" })
	case cmdHotkeyCtrlAltB:
		a.updateCfg(func(c *Config) { c.Hotkey = "Ctrl+Alt+B" })
	case cmdHotkeyCtrlShiftB:
		a.updateCfg(func(c *Config) { c.Hotkey = "Ctrl+Shift+B" })
	case cmdHotkeyOff:
		a.updateCfg(func(c *Config) { c.Hotkey = "" })
	case cmdToggleHum:
		a.updateCfg(func(c *Config) { c.HumidityEnabled = !c.HumidityEnabled })
	case cmdToggleStartup:
		_ = setStartupEnabled(!isStartupEnabled())
	case cmdOpenConfig:
		openFileInDefaultApp(a.store.Path())
	case cmdQuit:
		_, _, _ = procPostQuitMessage.Call(0)
	}
}

func (a *blinkApp) updateCfg(fn func(*Config)) {
	cfg, err := a.store.Update(fn)
	if err != nil {
		return
	}
	a.sched.ApplyConfig(cfg, time.Now())
	a.humidity.ApplyConfig(cfg)
	a.syncHotkey(cfg.Hotkey)
	a.onTick()
}

func (a *blinkApp) togglePauseHotkey() {
	now := time.Now()
	cfg := a.store.Get()
	a.sched.TogglePauseWithBanner(now, cfg.Hotkey)
	a.onTick()
}

func overlayWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return ret
}

func trayWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	app := globalApp
	if app != nil && app.taskbarCreatedMsg != 0 && msg == app.taskbarCreatedMsg {
		app.tray.reAdd()
		return 0
	}

	switch msg {
	case WM_TIMER:
		if app != nil && wParam == timerTickID {
			app.onTick()
		}
		return 0
	case WM_HOTKEY:
		if app != nil && wParam == globalHotkeyID {
			app.togglePauseHotkey()
		}
		return 0
	case wmTrayCallback:
		if app != nil {
			ev := uint32(lParam)
			if ev == WM_RBUTTONUP || ev == WM_CONTEXTMENU || ev == WM_LBUTTONUP {
				app.tray.showMenu(app)
			}
		}
		return 0
	case WM_COMMAND:
		if app != nil {
			app.handleCommand(loword(wParam))
		}
		return 0
	case WM_DESTROY:
		_, _, _ = procPostQuitMessage.Call(0)
		return 0
	}

	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return ret
}
