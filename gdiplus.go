package main

import (
	"fmt"
	"math"
	"syscall"
	"unsafe"
)

var (
	procGdiplusStartup             = gdiplus.NewProc("GdiplusStartup")
	procGdiplusShutdown            = gdiplus.NewProc("GdiplusShutdown")
	procGdipCreateBitmapFromScan0  = gdiplus.NewProc("GdipCreateBitmapFromScan0")
	procGdipDisposeImage           = gdiplus.NewProc("GdipDisposeImage")
	procGdipGetImageGraphicsCtx    = gdiplus.NewProc("GdipGetImageGraphicsContext")
	procGdipDeleteGraphics         = gdiplus.NewProc("GdipDeleteGraphics")
	procGdipGraphicsClear          = gdiplus.NewProc("GdipGraphicsClear")
	procGdipSetSmoothingMode       = gdiplus.NewProc("GdipSetSmoothingMode")
	procGdipSetTextRenderingHint   = gdiplus.NewProc("GdipSetTextRenderingHint")
	procGdipCreateSolidFill        = gdiplus.NewProc("GdipCreateSolidFill")
	procGdipDeleteBrush            = gdiplus.NewProc("GdipDeleteBrush")
	procGdipCreatePath             = gdiplus.NewProc("GdipCreatePath")
	procGdipDeletePath             = gdiplus.NewProc("GdipDeletePath")
	procGdipClosePathFigure        = gdiplus.NewProc("GdipClosePathFigure")
	procGdipStartPathFigure        = gdiplus.NewProc("GdipStartPathFigure")
	procGdipAddPathBeziers         = gdiplus.NewProc("GdipAddPathBeziers")
	procGdipAddPathPolygon         = gdiplus.NewProc("GdipAddPathPolygon")
	procGdipFillPath               = gdiplus.NewProc("GdipFillPath")
	procGdipFillEllipseI           = gdiplus.NewProc("GdipFillEllipseI")
	procGdipCreateFontFromLogfontW = gdiplus.NewProc("GdipCreateFontFromLogfontW")
	procGdipDeleteFont             = gdiplus.NewProc("GdipDeleteFont")
	procGdipCreateStringFormat     = gdiplus.NewProc("GdipCreateStringFormat")
	procGdipDeleteStringFormat     = gdiplus.NewProc("GdipDeleteStringFormat")
	procGdipSetStringFormatAlign   = gdiplus.NewProc("GdipSetStringFormatAlign")
	procGdipSetStringFormatLineAln = gdiplus.NewProc("GdipSetStringFormatLineAlign")
	procGdipDrawString             = gdiplus.NewProc("GdipDrawString")
	procGdipCreateHICONFromBitmap  = gdiplus.NewProc("GdipCreateHICONFromBitmap")
)

const (
	pixelFormat32bppPARGB      = 0x000E200B
	smoothingModeAntiAlias     = 4
	textRenderingHintAntiAlias = 3 // AntiAliasGridFit
	fillModeWinding            = 1
	stringAlignmentNear        = 0
	stringAlignmentCenter      = 1
	stringAlignmentFar         = 2
)

type gdiplusStartupInput struct {
	GdiplusVersion           uint32
	DebugEventCallback       uintptr
	SuppressBackgroundThread int32
	SuppressExternalCodecs   int32
}

type pointF struct {
	X float32
	Y float32
}

type rectF struct {
	X      float32
	Y      float32
	Width  float32
	Height float32
}

func argb(a, r, g, b uint8) uint32 {
	return (uint32(a) << 24) | (uint32(r) << 16) | (uint32(g) << 8) | uint32(b)
}

func initGDIPlus() (uintptr, error) {
	var token uintptr
	input := gdiplusStartupInput{GdiplusVersion: 1}
	status, _, err := procGdiplusStartup.Call(
		uintptr(unsafe.Pointer(&token)),
		uintptr(unsafe.Pointer(&input)),
		0,
	)
	if status != 0 {
		return 0, fmt.Errorf("GdiplusStartup failed: status=%d err=%v", status, err)
	}
	return token, nil
}

func shutdownGDIPlus(token uintptr) {
	if token != 0 {
		_, _, _ = procGdiplusShutdown.Call(token)
	}
}

// surface32 holds a 32-bit premultiplied ARGB DIBSection ready for UpdateLayeredWindow.
type surface32 struct {
	width   int
	height  int
	memDC   uintptr
	hBitmap uintptr
	oldBmp  uintptr
	bits    unsafe.Pointer
}

func newSurface32(width, height int) (*surface32, error) {
	screenDC, _, _ := procGetDC.Call(0)
	defer procReleaseDC.Call(0, screenDC)

	memDC, _, _ := procCreateCompatibleDC.Call(screenDC)
	if memDC == 0 {
		return nil, fmt.Errorf("CreateCompatibleDC failed")
	}

	var bmi BITMAPINFO
	bmi.BmiHeader = BITMAPINFOHEADER{
		BiSize:        uint32(unsafe.Sizeof(BITMAPINFOHEADER{})),
		BiWidth:       int32(width),
		BiHeight:      -int32(height), // top-down
		BiPlanes:      1,
		BiBitCount:    32,
		BiCompression: BI_RGB,
	}

	var bits unsafe.Pointer
	hBmp, _, _ := procCreateDIBSection.Call(
		memDC,
		uintptr(unsafe.Pointer(&bmi)),
		DIB_RGB_COLORS,
		uintptr(unsafe.Pointer(&bits)),
		0,
		0,
	)
	if hBmp == 0 || bits == nil {
		_, _, _ = procDeleteDC.Call(memDC)
		return nil, fmt.Errorf("CreateDIBSection failed")
	}

	oldBmp, _, _ := procSelectObject.Call(memDC, hBmp)
	return &surface32{
		width:   width,
		height:  height,
		memDC:   memDC,
		hBitmap: hBmp,
		oldBmp:  oldBmp,
		bits:    bits,
	}, nil
}

func (s *surface32) close() {
	if s.memDC != 0 {
		if s.oldBmp != 0 {
			_, _, _ = procSelectObject.Call(s.memDC, s.oldBmp)
		}
		if s.hBitmap != 0 {
			_, _, _ = procDeleteObject.Call(s.hBitmap)
		}
		_, _, _ = procDeleteDC.Call(s.memDC)
		s.memDC = 0
		s.hBitmap = 0
	}
}

func (s *surface32) draw(fn func(g uintptr, hdc uintptr)) {
	var bmp uintptr
	status, _, _ := procGdipCreateBitmapFromScan0.Call(
		uintptr(s.width),
		uintptr(s.height),
		uintptr(s.width*4),
		pixelFormat32bppPARGB,
		uintptr(s.bits),
		uintptr(unsafe.Pointer(&bmp)),
	)
	if status != 0 || bmp == 0 {
		return
	}
	defer procGdipDisposeImage.Call(bmp)

	var g uintptr
	status, _, _ = procGdipGetImageGraphicsCtx.Call(bmp, uintptr(unsafe.Pointer(&g)))
	if status != 0 || g == 0 {
		return
	}
	defer procGdipDeleteGraphics.Call(g)

	_, _, _ = procGdipGraphicsClear.Call(g, 0x00000000)
	_, _, _ = procGdipSetSmoothingMode.Call(g, smoothingModeAntiAlias)
	_, _, _ = procGdipSetTextRenderingHint.Call(g, textRenderingHintAntiAlias)

	fn(g, s.memDC)
}

func newBrush(color uint32) uintptr {
	var b uintptr
	_, _, _ = procGdipCreateSolidFill.Call(uintptr(color), uintptr(unsafe.Pointer(&b)))
	return b
}

func deleteBrush(b uintptr) {
	if b != 0 {
		_, _, _ = procGdipDeleteBrush.Call(b)
	}
}

func newFont(hdc uintptr, family string, pixelHeight int32, weight int32) uintptr {
	var lf LOGFONTW
	lf.LfHeight = -pixelHeight
	lf.LfWeight = weight
	lf.LfCharSet = DEFAULT_CHARSET
	lf.LfQuality = ANTIALIASED_QUALITY
	copyUTF16(lf.LfFaceName[:], family)

	var font uintptr
	_, _, _ = procGdipCreateFontFromLogfontW.Call(
		hdc,
		uintptr(unsafe.Pointer(&lf)),
		uintptr(unsafe.Pointer(&font)),
	)
	return font
}

func deleteFont(font uintptr) {
	if font != 0 {
		_, _, _ = procGdipDeleteFont.Call(font)
	}
}

func drawText(g, font, brush uintptr, text string, box rectF, hAlign, vAlign int32) {
	if font == 0 || brush == 0 || text == "" {
		return
	}
	u16, _ := syscall.UTF16FromString(text)
	if len(u16) <= 1 {
		return
	}
	var sf uintptr
	_, _, _ = procGdipCreateStringFormat.Call(0, 0, uintptr(unsafe.Pointer(&sf)))
	if sf != 0 {
		defer procGdipDeleteStringFormat.Call(sf)
		_, _, _ = procGdipSetStringFormatAlign.Call(sf, uintptr(hAlign))
		_, _, _ = procGdipSetStringFormatLineAln.Call(sf, uintptr(vAlign))
	}
	_, _, _ = procGdipDrawString.Call(
		g,
		uintptr(unsafe.Pointer(&u16[0])),
		uintptr(len(u16)-1),
		font,
		uintptr(unsafe.Pointer(&box)),
		sf,
		brush,
	)
}

// fillRoundedRect draws a crisp anti-aliased rounded rectangle using cubic Beziers.
// Avoids GdipAddPathArc (which takes float32 by value in XMM registers on Win64).
func fillRoundedRect(g uintptr, color uint32, x, y, w, h, r float32) {
	if w <= 0 || h <= 0 {
		return
	}
	if r > w/2 {
		r = w / 2
	}
	if r > h/2 {
		r = h / 2
	}
	if r < 0 {
		r = 0
	}

	const k = float32(0.55228475)
	kr := k * r

	// 13 points = 4 cubic Bezier segments forming a closed rounded rectangle
	// Wait: edges between corners can just be degenerate straight Beziers or a 16-pt polygon/bezier.
	// Using 13 points with GdipAddPathBeziers would round corners only if sides are lines.
	// Let's build 4 corner Beziers + 4 straight-line Beziers (total 1 + 8*3 = 25 points):
	// Each segment is 3 control points from previous endpoint.
	pts := []pointF{
		{x + r, y}, // start top-left end of arc
		// Top edge -> (x+w-r, y)
		{x + r + (w-2*r)*0.33, y}, {x + r + (w-2*r)*0.66, y}, {x + w - r, y},
		// Top-right corner -> (x+w, y+r)
		{x + w - r + kr, y}, {x + w, y + r - kr}, {x + w, y + r},
		// Right edge -> (x+w, y+h-r)
		{x + w, y + r + (h-2*r)*0.33}, {x + w, y + r + (h-2*r)*0.66}, {x + w, y + h - r},
		// Bottom-right corner -> (x+w-r, y+h)
		{x + w, y + h - r + kr}, {x + w - r + kr, y + h}, {x + w - r, y + h},
		// Bottom edge -> (x+r, y+h)
		{x + w - r - (w-2*r)*0.33, y + h}, {x + w - r - (w-2*r)*0.66, y + h}, {x + r, y + h},
		// Bottom-left corner -> (x, y+h-r)
		{x + r - kr, y + h}, {x, y + h - r + kr}, {x, y + h - r},
		// Left edge -> (x, y+r)
		{x, y + h - r - (h-2*r)*0.33}, {x, y + h - r - (h-2*r)*0.66}, {x, y + r},
		// Top-left corner -> (x+r, y)
		{x, y + r - kr}, {x + r - kr, y}, {x + r, y},
	}

	var path uintptr
	_, _, _ = procGdipCreatePath.Call(fillModeWinding, uintptr(unsafe.Pointer(&path)))
	if path == 0 {
		return
	}
	defer procGdipDeletePath.Call(path)

	_, _, _ = procGdipStartPathFigure.Call(path)
	_, _, _ = procGdipAddPathBeziers.Call(path, uintptr(unsafe.Pointer(&pts[0])), uintptr(len(pts)))
	_, _, _ = procGdipClosePathFigure.Call(path)

	b := newBrush(color)
	defer deleteBrush(b)
	_, _, _ = procGdipFillPath.Call(g, b, path)
}

func fillCircle(g uintptr, color uint32, cx, cy, r float32) {
	if r <= 0 {
		return
	}
	b := newBrush(color)
	defer deleteBrush(b)
	_, _, _ = procGdipFillEllipseI.Call(
		g, b,
		uintptr(int32(math.Round(float64(cx-r)))),
		uintptr(int32(math.Round(float64(cy-r)))),
		uintptr(int32(math.Round(float64(r*2)))),
		uintptr(int32(math.Round(float64(r*2)))),
	)
}

// fillRingArc draws an anti-aliased circular arc ribbon (progress ring) from startDeg clockwise by sweepDeg.
func fillRingArc(g uintptr, color uint32, cx, cy, rOuter, rInner, startDeg, sweepDeg float64) {
	if sweepDeg <= 0.5 {
		return
	}
	if sweepDeg > 360 {
		sweepDeg = 360
	}
	steps := int(math.Ceil(sweepDeg / 6.0))
	if steps < 4 {
		steps = 4
	}
	pts := make([]pointF, 0, (steps+1)*2)
	for i := 0; i <= steps; i++ {
		ang := (startDeg + sweepDeg*float64(i)/float64(steps)) * math.Pi / 180.0
		pts = append(pts, pointF{
			X: float32(cx + rOuter*math.Cos(ang)),
			Y: float32(cy + rOuter*math.Sin(ang)),
		})
	}
	for i := steps; i >= 0; i-- {
		ang := (startDeg + sweepDeg*float64(i)/float64(steps)) * math.Pi / 180.0
		pts = append(pts, pointF{
			X: float32(cx + rInner*math.Cos(ang)),
			Y: float32(cy + rInner*math.Sin(ang)),
		})
	}

	var path uintptr
	_, _, _ = procGdipCreatePath.Call(fillModeWinding, uintptr(unsafe.Pointer(&path)))
	if path == 0 {
		return
	}
	defer procGdipDeletePath.Call(path)

	_, _, _ = procGdipStartPathFigure.Call(path)
	_, _, _ = procGdipAddPathPolygon.Call(path, uintptr(unsafe.Pointer(&pts[0])), uintptr(len(pts)))
	_, _, _ = procGdipClosePathFigure.Call(path)

	b := newBrush(color)
	defer deleteBrush(b)
	_, _, _ = procGdipFillPath.Call(g, b, path)
}

// drawBlinkEye renders an animated minimal eye icon.
// openness ranges from 0.0 (closed gentle lid curve) to 1.0 (fully open).
func drawBlinkEye(g uintptr, cx, cy, halfW, maxHalfH, openness, strokeW float32, strokeColor, irisColor uint32) {
	if openness < 0 {
		openness = 0
	} else if openness > 1 {
		openness = 1
	}

	// Draw soft iris/pupil when eye is sufficiently open
	if openness > 0.22 {
		irisAlpha := uint8(math.Min(1.0, float64((openness-0.22)/0.5)) * float64((irisColor>>24)&0xFF))
		col := (uint32(irisAlpha) << 24) | (irisColor & 0x00FFFFFF)
		irisR := maxHalfH * 0.62 * (0.55 + 0.45*openness)
		fillCircle(g, col, cx, cy, irisR)
	}

	// Build thick upper & lower eyelid curves as closed filled ribbons
	lidLift := maxHalfH * openness
	const samples = 20

	// Upper lid curve: quadratic Bezier from (-halfW, 0) via (0, -lidLift*1.85) to (+halfW, 0)
	// Lower lid curve: from (-halfW, 0) via (0, +lidLift*1.55) to (+halfW, 0)
	// When openness == 0, upper and lower collapse into a gentle downward-resting closed-lash arc.
	closedDroop := maxHalfH * 0.28 * (1 - openness)
	upperCtrlY := -lidLift*1.8 + closedDroop
	lowerCtrlY := lidLift*1.65 + closedDroop

	drawQuadRibbon := func(ctrlY float32) {
		pts := make([]pointF, 0, (samples+1)*2)
		halfT := strokeW * 0.5
		for i := 0; i <= samples; i++ {
			t := float32(i) / float32(samples)
			u := 1 - t
			px := cx + (2*t-1)*halfW
			py := cy + 2*u*t*ctrlY
			pts = append(pts, pointF{X: px, Y: py - halfT})
		}
		for i := samples; i >= 0; i-- {
			t := float32(i) / float32(samples)
			u := 1 - t
			px := cx + (2*t-1)*halfW
			py := cy + 2*u*t*ctrlY
			pts = append(pts, pointF{X: px, Y: py + halfT})
		}

		var path uintptr
		_, _, _ = procGdipCreatePath.Call(fillModeWinding, uintptr(unsafe.Pointer(&path)))
		if path == 0 {
			return
		}
		defer procGdipDeletePath.Call(path)
		_, _, _ = procGdipStartPathFigure.Call(path)
		_, _, _ = procGdipAddPathPolygon.Call(path, uintptr(unsafe.Pointer(&pts[0])), uintptr(len(pts)))
		_, _, _ = procGdipClosePathFigure.Call(path)

		b := newBrush(strokeColor)
		defer deleteBrush(b)
		_, _, _ = procGdipFillPath.Call(g, b, path)
	}

	drawQuadRibbon(upperCtrlY)
	if openness > 0.08 {
		drawQuadRibbon(lowerCtrlY)
	}
}

func fillPolygon(g uintptr, color uint32, pts []pointF) {
	if len(pts) < 3 {
		return
	}
	var path uintptr
	_, _, _ = procGdipCreatePath.Call(fillModeWinding, uintptr(unsafe.Pointer(&path)))
	if path == 0 {
		return
	}
	defer procGdipDeletePath.Call(path)

	_, _, _ = procGdipStartPathFigure.Call(path)
	_, _, _ = procGdipAddPathPolygon.Call(path, uintptr(unsafe.Pointer(&pts[0])), uintptr(len(pts)))
	_, _, _ = procGdipClosePathFigure.Call(path)

	b := newBrush(color)
	defer deleteBrush(b)
	_, _, _ = procGdipFillPath.Call(g, b, path)
}

// drawPostureIcon draws a minimal seated torso + head silhouette that straightens upright.
// uprightness ranges from 0.0 (slouched forward) to 1.0 (tall upright alignment).
func drawPostureIcon(g uintptr, cx, cy, s, uprightness float32, mainColor, accentColor uint32) {
	if uprightness < 0 {
		uprightness = 0
	} else if uprightness > 1 {
		uprightness = 1
	}

	leanX := (1.0 - uprightness) * 5.5 * s
	liftY := uprightness * 2.5 * s

	// Head
	headX := cx - 1.5*s + leanX
	headY := cy - 11.5*s - liftY*0.6
	fillCircle(g, mainColor, headX, headY, 5.2*s)

	// Spine / torso curve as a smooth ribbon from hip (cx-3*s, cy+14*s) to shoulder (cx-2*s+leanX*0.7, cy-3*s-liftY*0.3)
	hipX := cx - 3.5*s
	hipY := cy + 13.5*s
	shX := cx - 2.0*s + leanX*0.75
	shY := cy - 3.5*s - liftY*0.4
	midX := (hipX+shX)*0.5 - (1.0-uprightness)*3.2*s
	midY := (hipY + shY) * 0.5

	const samples = 12
	pts := make([]pointF, 0, (samples+1)*2)
	halfW := 3.6 * s
	for i := 0; i <= samples; i++ {
		t := float32(i) / float32(samples)
		u := 1 - t
		px := u*u*hipX + 2*u*t*midX + t*t*shX
		py := u*u*hipY + 2*u*t*midY + t*t*shY
		pts = append(pts, pointF{X: px - halfW, Y: py})
	}
	for i := samples; i >= 0; i-- {
		t := float32(i) / float32(samples)
		u := 1 - t
		px := u*u*hipX + 2*u*t*midX + t*t*shX
		py := u*u*hipY + 2*u*t*midY + t*t*shY
		pts = append(pts, pointF{X: px + halfW, Y: py})
	}
	fillPolygon(g, mainColor, pts)

	// Seated lap/base line
	fillRoundedRect(g, mainColor, hipX-3.5*s, hipY-2.2*s, 17*s, 5.0*s, 2.5*s)

	// Upward alignment arrow on the right
	arrowX := cx + 13.0*s
	arrowTop := cy - 12.0*s - liftY*0.8
	arrowBot := cy + 2.0*s - liftY*0.8
	fillRoundedRect(g, accentColor, arrowX-1.4*s, arrowTop+2.5*s, 2.8*s, arrowBot-(arrowTop+2.5*s), 1.4*s)
	fillPolygon(g, accentColor, []pointF{
		{X: arrowX, Y: arrowTop},
		{X: arrowX - 4.8*s, Y: arrowTop + 5.5*s},
		{X: arrowX + 4.8*s, Y: arrowTop + 5.5*s},
	})
}

// createTrayHICON renders a crisp 32x32 eye icon into an HICON for Shell_NotifyIconW.
func createTrayHICON(active bool) uintptr {
	const size = 32
	surf, err := newSurface32(size, size)
	if err != nil {
		return 0
	}
	defer surf.close()

	var hicon uintptr
	var bmp uintptr
	status, _, _ := procGdipCreateBitmapFromScan0.Call(
		size, size, size*4, pixelFormat32bppPARGB, uintptr(surf.bits), uintptr(unsafe.Pointer(&bmp)),
	)
	if status != 0 || bmp == 0 {
		return 0
	}
	defer procGdipDisposeImage.Call(bmp)

	var g uintptr
	status, _, _ = procGdipGetImageGraphicsCtx.Call(bmp, uintptr(unsafe.Pointer(&g)))
	if status != 0 || g == 0 {
		return 0
	}

	_, _, _ = procGdipGraphicsClear.Call(g, 0x00000000)
	_, _, _ = procGdipSetSmoothingMode.Call(g, smoothingModeAntiAlias)

	bgCol := argb(255, 22, 28, 38)
	strokeCol := argb(255, 240, 246, 252)
	irisCol := argb(255, 96, 185, 255)
	if !active {
		bgCol = argb(255, 36, 38, 44)
		strokeCol = argb(220, 155, 162, 175)
		irisCol = argb(180, 130, 138, 150)
	}

	fillRoundedRect(g, bgCol, 1, 1, 30, 30, 8)
	if active {
		drawBlinkEye(g, 16, 16, 10, 7.5, 0.92, 2.2, strokeCol, irisCol)
	} else {
		drawBlinkEye(g, 16, 16, 10, 7.5, 0.0, 2.2, strokeCol, irisCol)
	}

	_, _, _ = procGdipDeleteGraphics.Call(g)
	_, _, _ = procGdipCreateHICONFromBitmap.Call(bmp, uintptr(unsafe.Pointer(&hicon)))
	return hicon
}
