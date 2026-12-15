package main

import (
	"fmt"
	"math"
	"unsafe"
)

// overlayWindow manages the transparent, always-on-top, click-through Win32 layered window.
type overlayWindow struct {
	hwnd    uintptr
	visible bool
	scale   float64
	surf    *surface32
	surfW   int
	surfH   int
}

func newOverlayWindow(hwnd uintptr) *overlayWindow {
	return &overlayWindow{
		hwnd:  hwnd,
		scale: 1.0,
	}
}

func (o *overlayWindow) close() {
	if o.surf != nil {
		o.surf.close()
		o.surf = nil
	}
}

func (o *overlayWindow) hide() {
	if o.visible {
		_, _, _ = procShowWindow.Call(o.hwnd, SW_HIDE)
		o.visible = false
	}
}

func (o *overlayWindow) render(snap OverlaySnapshot, cfg Config, hum HumidityReading) {
	if snap.Mode == ModeNone {
		o.hide()
		return
	}

	dpiScale := getWindowScale(o.hwnd)
	userScale := cfg.Scale
	if userScale <= 0 {
		userScale = 1.3
	}
	o.scale = dpiScale * userScale
	showHum := cfg.HumidityEnabled && hum.Available

	var baseW, baseH int
	switch snap.Mode {
	case ModeBlink:
		baseW = 360
		baseH = 82
	case ModePosture:
		baseW = 415
		baseH = 92
	case ModeStatus:
		baseW = 350
		baseH = 84
	default:
		baseW = 430
		baseH = 98
	}
	if showHum && snap.Mode != ModeStatus {
		baseW += 88
	}

	w := int(math.Round(float64(baseW) * o.scale))
	h := int(math.Round(float64(baseH) * o.scale))

	if o.surf == nil || o.surfW != w || o.surfH != h {
		if o.surf != nil {
			o.surf.close()
		}
		surf, err := newSurface32(w, h)
		if err != nil {
			return
		}
		o.surf = surf
		o.surfW = w
		o.surfH = h
	}

	// Compute smooth fade envelope (0..1)
	fade := computeFadeAlpha(snap)
	globalAlpha := byte(math.Round(fade * float64(cfg.Opacity)))

	o.surf.draw(func(g uintptr, hdc uintptr) {
		s := float32(o.scale)
		switch snap.Mode {
		case ModeBlink:
			o.drawBlinkCard(g, hdc, s, float32(w), float32(h), snap, cfg, hum, showHum)
		case ModePosture:
			o.drawPostureCard(g, hdc, s, float32(w), float32(h), snap, cfg, hum, showHum)
		case ModeStatus:
			o.drawStatusCard(g, hdc, s, float32(w), float32(h), snap)
		default:
			o.drawTwentyCard(g, hdc, s, float32(w), float32(h), snap, cfg, hum, showHum)
		}
	})

	x, y := computeOverlayPosition(w, h, cfg, o.scale)
	y += computeSlideOffsetY(snap, h, cfg.Corner)

	if !o.visible {
		_, _, _ = procSetWindowPos.Call(
			o.hwnd,
			HWND_TOPMOST,
			uintptr(x), uintptr(y), uintptr(w), uintptr(h),
			SWP_NOACTIVATE|SWP_SHOWWINDOW,
		)
		o.visible = true
	}

	screenDC, _, _ := procGetDC.Call(0)
	defer procReleaseDC.Call(0, screenDC)

	ptDst := POINT{X: int32(x), Y: int32(y)}
	sz := SIZE{CX: int32(w), CY: int32(h)}
	ptSrc := POINT{X: 0, Y: 0}
	blend := BLENDFUNCTION{
		BlendOp:             AC_SRC_OVER,
		BlendFlags:          0,
		SourceConstantAlpha: globalAlpha,
		AlphaFormat:         AC_SRC_ALPHA,
	}

	_, _, _ = procUpdateLayeredWindow.Call(
		o.hwnd,
		screenDC,
		uintptr(unsafe.Pointer(&ptDst)),
		uintptr(unsafe.Pointer(&sz)),
		o.surf.memDC,
		uintptr(unsafe.Pointer(&ptSrc)),
		0,
		uintptr(unsafe.Pointer(&blend)),
		ULW_ALPHA,
	)

	// Re-assert topmost without activating so fullscreen/active apps don't bury it
	_, _, _ = procSetWindowPos.Call(
		o.hwnd,
		HWND_TOPMOST,
		0, 0, 0, 0,
		SWP_NOMOVE|SWP_NOSIZE|SWP_NOACTIVATE,
	)
}

func (o *overlayWindow) drawBlinkCard(g, hdc uintptr, s, w, h float32, snap OverlaySnapshot, cfg Config, hum HumidityReading, showHum bool) {
	radius := h * 0.5
	// High-contrast luminous cyan rim + deep slate-navy glass body for clear peripheral visibility
	fillRoundedRect(g, argb(215, 56, 189, 248), 0, 0, w, h, radius)
	fillRoundedRect(g, argb(250, 13, 20, 32), 2.2*s, 2.2*s, w-4.4*s, h-4.4*s, radius-2.2*s)

	// Compute smooth multi-blink eye openness: N smooth dips across [0.12, 0.85]
	openness := computeBlinkOpenness(snap.Progress, snap.BlinkCount)
	eyeCX := 48 * s
	eyeCY := h * 0.5

	// Soft glowing halo behind the eye that gently pulses during each blink
	haloAlpha := uint8(38 + 48*(1.0-openness))
	fillCircle(g, argb(haloAlpha, 56, 189, 248), eyeCX, eyeCY, 25*s)

	drawBlinkEye(
		g,
		eyeCX, eyeCY,
		20.0*s, 12.5*s,
		openness, 3.3*s,
		argb(255, 255, 255, 255),
		argb(255, 56, 198, 255),
	)

	fontMain := newFont(hdc, "Segoe UI", int32(math.Round(24*float64(s))), 600)
	defer deleteFont(fontMain)
	textBrush := newBrush(argb(255, 255, 255, 255))
	defer deleteBrush(textBrush)

	textRight := w - 24*s
	if showHum {
		textRight = w - 98*s
	}

	label := fmt.Sprintf("Blink slowly · %d×", snap.BlinkCount)
	drawText(g, fontMain, textBrush, label, rectF{
		X:      84 * s,
		Y:      0,
		Width:  textRight - 84*s,
		Height: h,
	}, stringAlignmentNear, stringAlignmentCenter)

	if showHum {
		drawHumidityBadge(g, hdc, s, w-92*s, h, hum, cfg.HumidityLowThreshold)
	}
}

func (o *overlayWindow) drawTwentyCard(g, hdc uintptr, s, w, h float32, snap OverlaySnapshot, cfg Config, hum HumidityReading, showHum bool) {
	radius := 24 * s
	fillRoundedRect(g, argb(225, 56, 189, 248), 0, 0, w, h, radius)
	fillRoundedRect(g, argb(250, 12, 20, 34), 2.2*s, 2.2*s, w-4.4*s, h-4.4*s, radius-2.2*s)

	// Progress ring on the left
	cx := float64(48 * s)
	cy := float64(h * 0.5)
	rOut := float64(24 * s)
	rIn := float64(18.5 * s)

	// Background track ring
	fillRingArc(g, argb(65, 148, 163, 184), cx, cy, rOut, rIn, 0, 360)
	// Remaining progress arc
	remFrac := 1.0 - snap.Progress
	if remFrac < 0 {
		remFrac = 0
	}
	fillRingArc(g, argb(255, 56, 189, 248), cx, cy, rOut, rIn, -90, 360*remFrac)

	// Remaining seconds inside ring
	fontSmall := newFont(hdc, "Segoe UI", int32(math.Round(17*float64(s))), 700)
	defer deleteFont(fontSmall)
	secBrush := newBrush(argb(255, 224, 242, 254))
	defer deleteBrush(secBrush)
	drawText(g, fontSmall, secBrush, fmt.Sprintf("%d", snap.RemainingSeconds), rectF{
		X:      float32(cx - rOut),
		Y:      float32(cy - rOut),
		Width:  float32(rOut * 2),
		Height: float32(rOut * 2),
	}, stringAlignmentCenter, stringAlignmentCenter)

	fontTitle := newFont(hdc, "Segoe UI", int32(math.Round(24*float64(s))), 600)
	defer deleteFont(fontTitle)
	fontSub := newFont(hdc, "Segoe UI", int32(math.Round(17.5*float64(s))), 400)
	defer deleteFont(fontSub)

	titleBrush := newBrush(argb(255, 255, 255, 255))
	defer deleteBrush(titleBrush)
	subBrush := newBrush(argb(225, 186, 204, 224))
	defer deleteBrush(subBrush)

	textRight := w - 24*s
	if showHum {
		textRight = w - 98*s
	}

	drawText(g, fontTitle, titleBrush, fmt.Sprintf("Look 6m away · %ds", snap.RemainingSeconds), rectF{
		X:      86 * s,
		Y:      16 * s,
		Width:  textRight - 86*s,
		Height: 34 * s,
	}, stringAlignmentNear, stringAlignmentCenter)

	drawText(g, fontSub, subBrush, "20-20-20 · Relax your eyes", rectF{
		X:      86 * s,
		Y:      52 * s,
		Width:  textRight - 86*s,
		Height: 28 * s,
	}, stringAlignmentNear, stringAlignmentCenter)

	if showHum {
		drawHumidityBadge(g, hdc, s, w-92*s, h, hum, cfg.HumidityLowThreshold)
	}
}

func (o *overlayWindow) drawPostureCard(g, hdc uintptr, s, w, h float32, snap OverlaySnapshot, cfg Config, hum HumidityReading, showHum bool) {
	radius := 24 * s
	// Luminous emerald-mint rim + deep dark slate-emerald body to distinguish posture checks at a glance
	fillRoundedRect(g, argb(225, 52, 211, 153), 0, 0, w, h, radius)
	fillRoundedRect(g, argb(250, 12, 24, 22), 2.2*s, 2.2*s, w-4.4*s, h-4.4*s, radius-2.2*s)

	uprightness := computePostureUprightness(snap.Progress)
	iconCX := 44 * s
	iconCY := h * 0.5

	haloAlpha := uint8(34 + 44*uprightness)
	fillCircle(g, argb(haloAlpha, 52, 211, 153), iconCX, iconCY, 27*s)

	drawPostureIcon(
		g,
		iconCX, iconCY, s,
		uprightness,
		argb(255, 244, 252, 248),
		argb(255, 52, 211, 153),
	)

	fontTitle := newFont(hdc, "Segoe UI", int32(math.Round(23*float64(s))), 600)
	defer deleteFont(fontTitle)
	fontSub := newFont(hdc, "Segoe UI", int32(math.Round(16.5*float64(s))), 400)
	defer deleteFont(fontSub)

	titleBrush := newBrush(argb(255, 255, 255, 255))
	defer deleteBrush(titleBrush)
	subBrush := newBrush(argb(225, 180, 224, 206))
	defer deleteBrush(subBrush)

	textRight := w - 24*s
	if showHum {
		textRight = w - 98*s
	}

	drawText(g, fontTitle, titleBrush, "Sit tall · Relax shoulders", rectF{
		X:      84 * s,
		Y:      14 * s,
		Width:  textRight - 84*s,
		Height: 34 * s,
	}, stringAlignmentNear, stringAlignmentCenter)

	drawText(g, fontSub, subBrush, "Posture check · Straighten neck", rectF{
		X:      84 * s,
		Y:      49 * s,
		Width:  textRight - 84*s,
		Height: 26 * s,
	}, stringAlignmentNear, stringAlignmentCenter)

	if showHum {
		drawHumidityBadge(g, hdc, s, w-92*s, h, hum, cfg.HumidityLowThreshold)
	}
}

func (o *overlayWindow) drawStatusCard(g, hdc uintptr, s, w, h float32, snap OverlaySnapshot) {
	radius := 22 * s
	rimCol := argb(225, 56, 189, 248)
	bgCol := argb(250, 13, 20, 32)
	accentCol := argb(255, 56, 189, 248)
	haloCol := argb(46, 56, 189, 248)
	subCol := argb(225, 180, 206, 232)
	if snap.StatusPaused {
		rimCol = argb(225, 251, 191, 36)
		bgCol = argb(250, 26, 22, 14)
		accentCol = argb(255, 251, 191, 36)
		haloCol = argb(46, 251, 191, 36)
		subCol = argb(225, 236, 214, 168)
	}

	fillRoundedRect(g, rimCol, 0, 0, w, h, radius)
	fillRoundedRect(g, bgCol, 2.2*s, 2.2*s, w-4.4*s, h-4.4*s, radius-2.2*s)

	cx := 42 * s
	cy := h * 0.5
	fillCircle(g, haloCol, cx, cy, 22*s)
	if snap.StatusPaused {
		fillRoundedRect(g, accentCol, cx-7*s, cy-9*s, 5*s, 18*s, 2.2*s)
		fillRoundedRect(g, accentCol, cx+2*s, cy-9*s, 5*s, 18*s, 2.2*s)
	} else {
		fillPolygon(g, accentCol, []pointF{
			{X: cx - 6*s, Y: cy - 10*s},
			{X: cx - 6*s, Y: cy + 10*s},
			{X: cx + 10*s, Y: cy},
		})
	}

	fontTitle := newFont(hdc, "Segoe UI", int32(math.Round(21*float64(s))), 600)
	defer deleteFont(fontTitle)
	fontSub := newFont(hdc, "Segoe UI", int32(math.Round(15.5*float64(s))), 400)
	defer deleteFont(fontSub)

	titleBrush := newBrush(argb(255, 255, 255, 255))
	defer deleteBrush(titleBrush)
	subBrush := newBrush(subCol)
	defer deleteBrush(subBrush)

	drawText(g, fontTitle, titleBrush, snap.StatusTitle, rectF{
		X:      76 * s,
		Y:      12 * s,
		Width:  w - 96*s,
		Height: 32 * s,
	}, stringAlignmentNear, stringAlignmentCenter)

	drawText(g, fontSub, subBrush, snap.StatusSubtitle, rectF{
		X:      76 * s,
		Y:      44 * s,
		Width:  w - 96*s,
		Height: 24 * s,
	}, stringAlignmentNear, stringAlignmentCenter)
}

func drawHumidityBadge(g, hdc uintptr, s, x, cardH float32, hum HumidityReading, lowThreshold int) {
	// Subtle vertical divider
	fillRoundedRect(g, argb(58, 255, 255, 255), x-6*s, 18*s, 1.5*s, cardH-36*s, 0.75*s)

	pillBg := argb(52, 56, 189, 248)
	textCol := argb(255, 125, 211, 252)
	if int(math.Round(hum.Percent)) < lowThreshold {
		pillBg = argb(62, 251, 191, 36)
		textCol = argb(255, 253, 224, 71)
	}

	pillW := 68 * s
	pillH := 38 * s
	pillY := (cardH - pillH) * 0.5
	fillRoundedRect(g, pillBg, x+5*s, pillY, pillW, pillH, 19*s)

	fontHum := newFont(hdc, "Segoe UI", int32(math.Round(18.5*float64(s))), 600)
	defer deleteFont(fontHum)
	brush := newBrush(textCol)
	defer deleteBrush(brush)

	txt := fmt.Sprintf("%.0f%%", math.Round(hum.Percent))
	drawText(g, fontHum, brush, txt, rectF{
		X:      x + 5*s,
		Y:      pillY,
		Width:  pillW,
		Height: pillH,
	}, stringAlignmentCenter, stringAlignmentCenter)
}

func computeFadeAlpha(snap OverlaySnapshot) float64 {
	p := snap.Progress
	if p <= 0 {
		return 0
	}
	if p >= 1 {
		return 0
	}
	inEnd := 0.10
	outStart := 0.84
	switch snap.Mode {
	case ModeTwentyTwenty:
		inEnd = 0.03
		outStart = 0.96
	case ModePosture:
		inEnd = 0.08
		outStart = 0.88
	case ModeStatus:
		inEnd = 0.14
		outStart = 0.78
	}
	if p < inEnd {
		return p / inEnd
	}
	if p > outStart {
		return (1.0 - p) / (1.0 - outStart)
	}
	return 1.0
}

func computeBlinkOpenness(progress float64, count int) float32 {
	if count <= 0 {
		count = 3
	}
	const start = 0.12
	const end = 0.84
	if progress < start || progress > end {
		return 1.0
	}
	local := (progress - start) / (end - start)
	phase := local * float64(count)
	frac := phase - math.Floor(phase)
	// Gentle full blink curve: open -> smooth close at 0.45 -> smooth open
	// Using cosine bell so lids stay closed slightly longer for a "slow" blink feel.
	dip := 0.5 * (1.0 - math.Cos(2.0*math.Pi*frac))
	openness := 1.0 - math.Pow(dip, 0.8)
	if openness < 0 {
		openness = 0
	}
	return float32(openness)
}

func computePostureUprightness(progress float64) float32 {
	if progress <= 0.12 {
		return 0.0
	}
	if progress >= 0.55 {
		return 1.0
	}
	t := (progress - 0.12) / (0.55 - 0.12)
	// Smooth cubic ease-out into upright alignment
	return float32(1.0 - math.Pow(1.0-t, 3))
}

func computeSlideOffsetY(snap OverlaySnapshot, h int, corner Corner) int {
	p := snap.Progress
	inEnd := 0.14
	outStart := 0.85
	switch snap.Mode {
	case ModeTwentyTwenty:
		inEnd = 0.04
		outStart = 0.95
	case ModePosture:
		inEnd = 0.10
		outStart = 0.88
	case ModeStatus:
		inEnd = 0.16
		outStart = 0.78
	}

	dir := -1.0
	if corner == CornerBottomLeft || corner == CornerBottomRight {
		dir = 1.0
	}
	travel := float64(h) * 0.7

	if p < inEnd {
		t := p / inEnd
		// Cubic ease-out from off-edge into resting spot
		ease := 1.0 - math.Pow(1.0-t, 3)
		return int(math.Round(dir * travel * (1.0 - ease)))
	}
	if p > outStart {
		t := (p - outStart) / (1.0 - outStart)
		ease := math.Pow(t, 2)
		return int(math.Round(dir * travel * ease))
	}
	return 0
}

func computeOverlayPosition(w, h int, cfg Config, scale float64) (int, int) {
	wa := getWorkArea()
	mx := int(math.Round(float64(cfg.MarginX) * scale))
	my := int(math.Round(float64(cfg.MarginY) * scale))

	switch cfg.Corner {
	case CornerTopCenter:
		return (int(wa.Left)+int(wa.Right)-w)/2, int(wa.Top) + my
	case CornerTopLeft:
		return int(wa.Left) + mx, int(wa.Top) + my
	case CornerBottomRight:
		return int(wa.Right) - w - mx, int(wa.Bottom) - h - my
	case CornerBottomLeft:
		return int(wa.Left) + mx, int(wa.Bottom) - h - my
	default: // CornerTopRight
		return int(wa.Right) - w - mx, int(wa.Top) + my
	}
}
