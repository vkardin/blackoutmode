//go:build windows

package main

import (
	"embed"
	"fmt"
	"math"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

var (
	pUpdateLayered   = user32.NewProc("UpdateLayeredWindow")
	pShowWindow      = user32.NewProc("ShowWindow")
	pSetWindowPos    = user32.NewProc("SetWindowPos")
	pSysParamsInfo   = user32.NewProc("SystemParametersInfoW")
	pGetDpiForSystem = user32.NewProc("GetDpiForSystem")
	pCreateCompatDC  = gdi32.NewProc("CreateCompatibleDC")
	pDeleteDC        = gdi32.NewProc("DeleteDC")
	pSelectObject    = gdi32.NewProc("SelectObject")
	pCreateFont      = gdi32.NewProc("CreateFontW")
	pSetBkMode       = gdi32.NewProc("SetBkMode")
	pSetTextColor    = gdi32.NewProc("SetTextColor")
	pTextOut         = gdi32.NewProc("TextOutW")
	pTextExtent      = gdi32.NewProc("GetTextExtentPoint32W")
	pGdiFlush        = gdi32.NewProc("GdiFlush")
	pSetTextAlign    = gdi32.NewProc("SetTextAlign")
	_                = math.Pi
	pGetTextMetrics  = gdi32.NewProc("GetTextMetricsW")
)

const widgetClass = appName + "Widget"

type rect struct{ Left, Top, Right, Bottom int32 }

func widgetProc(hwnd, msg, wparam, lparam uintptr) uintptr {
	r, _, _ := pDefWindowProc.Call(hwnd, msg, wparam, lparam)
	return r
}

// createWidget makes a small always-on-top window that lets clicks through.
func (a *app) createWidget(inst uintptr) {
	cls := u16(widgetClass)
	wc := wndClassEx{WndProc: syscall.NewCallback(widgetProc), Instance: inst, ClassName: cls}
	wc.Size = uint32(unsafe.Sizeof(wc))
	if r, _, err := pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		a.log("widget: RegisterClassEx failed: %v", err)
		return
	}
	// layered, click-through, topmost, no taskbar button, never takes focus
	const ex = 0x00080000 | 0x00000020 | 0x00000008 | 0x00000080 | 0x08000000
	h, _, err := pCreateWindowEx.Call(ex, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(u16(appTitle))),
		0x80000000, 0, 0, 0, 0, 0, 0, inst, 0)
	if h == 0 {
		a.log("widget: CreateWindowEx failed: %v", err)
	}
	a.widget = h
	a.hudWin, _, _ = pCreateWindowEx.Call(ex, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(u16(appTitle))),
		0x80000000, 0, 0, 0, 0, 0, 0, inst, 0)
}

func (a *app) widgetWanted() bool {
	switch a.cfg.Widget {
	case "on":
		return true
	case "auto":
		return a.st.Mode == modeBlackout
	}
	return false
}

func (a *app) widgetInput() widgetInput {
	in := widgetInput{BatOK: a.batOK, Percent: a.percent(), OnAC: a.onAC(), Blackout: a.st.Mode == modeBlackout,
		LastW: a.lastDraw(), BankWh: a.bankLeft() / BankFactor(a.st.BankFactor)}
	if a.batOK {
		in.Charging = a.bat.Charging != 0
		in.RateW = float64(a.bat.Rate) / 1000
		in.RemainWh = float64(a.bat.RemainingCapacity) / 1000
	}
	if avg, ok := a.avgDraw(); ok {
		in.AvgW, in.EtaW = avg, a.etaDraw()
	}
	return in
}

// widgetBars are the thin bars under the text: the battery, and the power
// bank while it matters.
func (a *app) widgetBars() []widgetBar {
	if !a.batOK {
		return nil
	}
	pct := a.percent()
	bars := []widgetBar{{Frac: float64(pct) / 100, Color: BatteryColor(pct)}}
	if full := float64(a.cfg.PowerbankWh); full > 0 && (a.st.Mode == modeBlackout || a.st.BankKnown) {
		bars = append(bars, widgetBar{Frac: math.Min(1, a.bankLeft()/full), Color: colorOK})
	}
	return bars
}

// updateWidget shows, hides or redraws the widget as needed.
func (a *app) updateWidget() {
	if a.widget == 0 {
		return
	}
	if a.closing || !a.widgetWanted() {
		if a.widgetKey != "" {
			pShowWindow.Call(a.widget, 0)
			a.widgetKey = ""
		}
		return
	}
	now := time.Now()
	v := WidgetView(a.widgetInput(), a.schedStatus(), a.schedAhead(widgetAheadHours), now)
	bars := a.widgetBars()
	key := fmt.Sprintf("%v|%v|%s%d|%d%v", v, bars, a.cfg.WidgetCorner, a.cfg.WidgetOpacity, a.cfg.WidgetScale, a.cfg.WidgetShow)
	if len(v.Ahead) > 0 {
		key += now.Format("15:04") // the timeline moves every minute
	}
	if key != a.widgetKey {
		if a.drawWidget(v, bars) {
			if a.widgetKey == "" {
				pShowWindow.Call(a.widget, 4) // show without taking focus
			}
			a.widgetKey = key
		}
	}
	// stay above full-screen players
	pSetWindowPos.Call(a.widget, ^uintptr(0), 0, 0, 0, 0, 0x0001|0x0002|0x0010)
}

// makeFont gives Onest, and Geologica for the headings (weight 600 and up).
// The regular face of the built-in Geologica is its SemiBold.
func makeFont(px int, weight int) uintptr {
	loadFonts()
	face := "Onest"
	if weight >= 600 {
		face, weight = "Geologica", weight-200
		if weight > 400 {
			weight = 700
		}
	}
	h, _, _ := pCreateFont.Call(uintptr(uint32(int32(-px))), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0,
		uintptr(unsafe.Pointer(u16(face))))
	return h
}

func textSize(dc uintptr, s string) (int, int) {
	u := utf16.Encode([]rune(s))
	if len(u) == 0 {
		return 0, 0
	}
	var sz point
	pTextExtent.Call(dc, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)), uintptr(unsafe.Pointer(&sz)))
	return int(sz.X), int(sz.Y)
}

func textOut(dc uintptr, x, y int, s string) {
	u := utf16.Encode([]rune(s))
	if len(u) == 0 {
		return
	}
	pTextOut.Call(dc, uintptr(x), uintptr(y), uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)))
}

// The fonts of the window, built in: they only live inside this process.
//
//go:embed res/fonts/*.ttf
var fontFiles embed.FS

var pAddFontMem = gdi32.NewProc("AddFontMemResourceEx")

var loadFonts = sync.OnceFunc(func() {
	files, _ := fontFiles.ReadDir("res/fonts")
	for _, f := range files {
		if b, err := fontFiles.ReadFile("res/fonts/" + f.Name()); err == nil && len(b) > 0 {
			var n uint32
			pAddFontMem.Call(uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), 0, uintptr(unsafe.Pointer(&n)))
		}
	}
})

// wFont is one font of the widget with its ascent and descent, in pixels.
type wFont struct {
	h         uintptr
	asc, desc int
}

func newWFont(dc uintptr, px, weight int) wFont {
	f := wFont{h: makeFont(px, weight)}
	var tm [64]byte // TEXTMETRICW starts with tmHeight, tmAscent, tmDescent
	old, _, _ := pSelectObject.Call(dc, f.h)
	if r, _, _ := pGetTextMetrics.Call(dc, uintptr(unsafe.Pointer(&tm[0]))); r != 0 {
		f.asc = int(*(*int32)(unsafe.Pointer(&tm[4])))
		f.desc = int(*(*int32)(unsafe.Pointer(&tm[8])))
	} else {
		f.asc, f.desc = px, px/4
	}
	pSelectObject.Call(dc, old)
	return f
}

// wItem is one piece of text placed on the baseline.
type wItem struct {
	f      *wFont
	s      string
	x, y   int // y is the baseline
	right  bool
	mid    bool
	color  [3]byte
	split  int // from this column on the text is in color2
	color2 [3]byte
}

var (
	wWhite = [3]byte{0xff, 0xf5, 0xd6}
	wSoft  = [3]byte{0xf3, 0xe9, 0xca}
	wGrey  = [3]byte{0xcf, 0xc5, 0xa1}
	wTick  = [3]byte{0xb9, 0xaf, 0x8c}
)

// schedInk is the colour of the schedule line: plain while all is well.
func schedInk(c [3]byte) [3]byte {
	if c == colorOK {
		return wWhite
	}
	return c
}

func (a *app) drawWidget(v widgetView, bars []widgetBar) bool {
	dpi := systemDPI()
	k := float64(clamp(a.cfg.WidgetScale, 70, 160)) / 100
	sc := func(f float64) int { return int(f*k*float64(dpi)/96 + 0.5) }
	show := func(part string) bool { return inList(a.cfg.WidgetShow, part) }
	if !show("time") {
		v.Right = ""
	}
	if !show("bars") {
		bars = nil
	}
	if !show("sub") {
		v.Sub = ""
	}
	if !show("schedule") {
		v.Sched, v.SchedRight, v.Ahead = "", "", nil
	}
	if !show("timeline") {
		v.Ahead = nil
	}

	dc, _, _ := pCreateCompatDC.Call(0)
	if dc == 0 {
		return false
	}
	defer pDeleteDC.Call(dc)
	fBig, fRight := newWFont(dc, sc(30), 600), newWFont(dc, sc(16), 600)
	fSub, fSched, fTick := newWFont(dc, sc(12.5), 400), newWFont(dc, sc(13.5), 600), newWFont(dc, sc(11), 400)
	for _, f := range []wFont{fBig, fRight, fSub, fSched, fTick} {
		defer pDeleteObject.Call(f.h)
	}
	old, _, _ := pSelectObject.Call(dc, fBig.h)
	defer pSelectObject.Call(dc, old)
	width := func(f *wFont, s string) int {
		pSelectObject.Call(dc, f.h)
		w, _ := textSize(dc, s)
		return w
	}

	padX, padY := sc(15), sc(10)
	inner := sc(226)
	if w := width(&fBig, v.Big) + sc(14) + width(&fRight, v.Right); w > inner {
		inner = w
	}
	if w := width(&fSub, v.Sub); w > inner {
		inner = w
	}
	if v.Sched != "" {
		if w := width(&fSched, v.Sched) + sc(12) + width(&fSub, v.SchedRight); w > inner {
			inner = w
		}
	}
	w := inner + 2*padX

	// the layout, top to bottom
	var items []wItem
	var shapes []wShape
	y := padY + fBig.asc
	items = append(items, wItem{f: &fBig, s: v.Big, x: padX, y: y, color: wWhite})
	if v.Right != "" {
		items = append(items, wItem{f: &fRight, s: v.Right, x: w - padX, y: y, right: true, color: wSoft})
	}
	y += sc(9)
	barH, barGap := float64(sc(8)), float64(sc(4))
	for i, b := range bars {
		y0 := float64(y) + float64(i)*(barH+barGap)
		x0, x1 := float64(padX), float64(w-padX)
		shapes = append(shapes, wShape{X0: x0, Y0: y0, X1: x1, Y1: y0 + barH, R: 1.5, Color: wWhite, A: 0.18})
		if f := math.Max(0, math.Min(1, b.Frac)); f > 0 {
			shapes = append(shapes, wShape{X0: x0, Y0: y0, X1: x0 + (x1-x0)*f, Y1: y0 + barH, R: 1.5, Color: b.Color, A: 1})
		}
	}
	if len(bars) > 0 {
		y += int(float64(len(bars))*(barH+barGap) - barGap)
	}
	if v.Sub != "" {
		y += sc(7) + fSub.asc
		items = append(items, wItem{f: &fSub, s: v.Sub, x: padX, y: y, color: wGrey})
		y += fSub.desc
	}
	if v.Sched != "" {
		y += sc(11) + fSched.asc
		items = append(items, wItem{f: &fSched, s: v.Sched, x: padX, y: y, color: schedInk(v.SchedColor)})
		if v.SchedRight != "" {
			items = append(items, wItem{f: &fSub, s: v.SchedRight, x: w - padX, y: y, right: true, color: wGrey})
		}
		y += fSched.desc
		if len(v.Ahead) > 0 {
			y += sc(7)
			x0, x1 := float64(padX), float64(w-padX)
			y0, y1 := float64(y), float64(y+sc(7))
			for _, sg := range v.Ahead {
				c, alpha := wWhite, 0.10 // not published yet
				switch sg.State {
				case powerOn:
					c, alpha = colorOK, 1
				case powerOff:
					c, alpha = colorOut, 1
				case powerMaybe:
					c, alpha = colorMay, 1
				}
				shapes = append(shapes, wShape{X0: x0, Y0: y0, X1: x1, Y1: y1, R: 1.5, ClipX0: x0 + (x1-x0)*sg.From, ClipX1: x0 + (x1-x0)*sg.To, Color: c, A: alpha})
			}
			y += sc(7) + sc(5) + fTick.asc
			items = append(items, wItem{f: &fTick, s: v.Ticks[0], x: padX, y: y, color: wTick},
				wItem{f: &fTick, s: v.Ticks[1], x: w / 2, y: y, mid: true, color: wTick},
				wItem{f: &fTick, s: v.Ticks[2], x: w - padX, y: y, right: true, color: wTick})
			y += fTick.desc
		}
	}
	h := y + padY + sc(2)
	if w <= 0 || h <= 0 || w > 4000 || h > 1500 {
		return false
	}

	var wa rect
	pSysParamsInfo.Call(0x0030, 0, uintptr(unsafe.Pointer(&wa)), 0)
	if wa.Right <= wa.Left || wa.Bottom <= wa.Top {
		cx, _, _ := pGetSystemMetrics.Call(0)
		cy, _, _ := pGetSystemMetrics.Call(1)
		wa = rect{0, 0, int32(cx), int32(cy)}
	}
	mg := int32(sc(16))
	pos := point{wa.Left + mg, wa.Top + mg}
	if a.cfg.WidgetCorner == "tr" || a.cfg.WidgetCorner == "br" {
		pos.X = wa.Right - mg - int32(w)
	}
	if a.cfg.WidgetCorner == "bl" || a.cfg.WidgetCorner == "br" {
		pos.Y = wa.Bottom - mg - int32(h)
	}
	return paintLayered(a.widget, dc, w, h, items, width, widgetScene{
		Radius: float64(sc(8)), BgA: WidgetBgAlpha(a.cfg.WidgetOpacity), Halo: float64(sc(2.5)),
		Shapes: shapes}, pos, 255, a)
}
