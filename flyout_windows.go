//go:build windows

package main

import (
	"fmt"
	"math"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
	"unsafe"
)

// The quick panel opens on a click of the tray icon, left or right. It is
// drawn by the program itself, like the widget, so it is on the screen at
// once and costs nothing while closed: no browser behind it.

var (
	pKillTimer       = user32.NewProc("KillTimer")
	pTrackMouseEvent = user32.NewProc("TrackMouseEvent")
	pSetCursor       = user32.NewProc("SetCursor")
	pLoadCursorW     = user32.NewProc("LoadCursorW")
	pGetKeyState     = user32.NewProc("GetKeyState")
	pIsWindowVisible = user32.NewProc("IsWindowVisible")
)

const (
	flyClass     = appName + "Panel"
	flyTimerAnim = 1
	flyTimerLook = 2
	flyW         = 344 // width at 96 dpi
)

// flyHit is a clickable part of the panel.
type flyHit struct {
	id             string
	x0, y0, x1, y1 int
}

type flyState struct {
	hwnd    uintptr
	shown   bool
	shownAt time.Time
	hidAt   time.Time
	hover   string
	hits    []flyHit
	key     string
	pos     point
	w, h    int
	frame   int
	tracked bool
	active  bool // has had the focus since it was shown
}

var (
	flyOrange = [3]byte{0xf5, 0xc8, 0x42}
	flyInk    = [3]byte{0x1b, 0x16, 0x06} // text on the yellow
)

func flyProc(hwnd, msg, wparam, lparam uintptr) uintptr {
	a := theApp
	if a == nil || a.fly.hwnd != hwnd {
		r, _, _ := pDefWindowProc.Call(hwnd, msg, wparam, lparam)
		return r
	}
	switch uint32(msg) {
	case 0x0200: // WM_MOUSEMOVE
		if !a.fly.tracked {
			tme := struct {
				Size, Flags uint32
				Hwnd        uintptr
				Hover       uint32
			}{Flags: 0x2, Hwnd: hwnd} // TME_LEAVE
			tme.Size = uint32(unsafe.Sizeof(tme))
			pTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
			a.fly.tracked = true
		}
		x, y := int(int16(lparam&0xffff)), int(int16((lparam>>16)&0xffff))
		if id := a.flyHitAt(x, y); id != a.fly.hover {
			a.fly.hover = id
			a.drawFly(false)
		}
		return 0
	case 0x02A3: // WM_MOUSELEAVE
		a.fly.tracked = false
		if a.fly.hover != "" {
			a.fly.hover = ""
			a.drawFly(false)
		}
		return 0
	case 0x0020: // WM_SETCURSOR
		if a.fly.hover != "" {
			c, _, _ := pLoadCursorW.Call(0, 32649) // the hand
			pSetCursor.Call(c)
			return 1
		}
	case 0x0201: // WM_LBUTTONDOWN: the panel takes the click itself
		return 0
	case 0x0202: // WM_LBUTTONUP
		x, y := int(int16(lparam&0xffff)), int(int16((lparam>>16)&0xffff))
		if id := a.flyHitAt(x, y); id != "" {
			a.flyAction(id)
		}
		return 0
	case 0x0100: // WM_KEYDOWN
		if wparam == 0x1B { // Esc
			a.hideFly()
		}
		return 0
	case 0x0006: // WM_ACTIVATE
		if wparam&0xffff != 0 {
			a.fly.active = true
		} else if a.fly.active {
			a.hideFly()
		}
		return 0
	case wmTimer:
		switch wparam {
		case flyTimerAnim:
			a.flyAnimate()
		case flyTimerLook:
			// the safety net for a panel that never got focus: close it
			// once something else is in front
			fg, _, _ := pGetForegroundWindow.Call()
			switch {
			case fg == hwnd:
				a.fly.active = true
			case a.fly.active:
				a.hideFly()
			case time.Since(a.fly.shownAt) < 2*time.Second:
				pSetForegroundWindow.Call(hwnd) // Windows did not let it in front at once
			}
		}
		return 0
	}
	r, _, _ := pDefWindowProc.Call(hwnd, msg, wparam, lparam)
	return r
}

func (a *app) createFly(inst uintptr) {
	cls := u16(flyClass)
	wc := wndClassEx{WndProc: syscall.NewCallback(flyProc), Instance: inst, ClassName: cls}
	wc.Size = uint32(unsafe.Sizeof(wc))
	if r, _, err := pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		a.log("panel: RegisterClassEx failed: %v", err)
		return
	}
	// layered, topmost, no taskbar button
	const ex = 0x00080000 | 0x00000008 | 0x00000080
	h, _, err := pCreateWindowEx.Call(ex, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(u16(appTitle))),
		0x80000000, 0, 0, 0, 0, 0, 0, inst, 0)
	if h == 0 {
		a.log("panel: CreateWindowEx failed: %v", err)
	}
	a.fly.hwnd = h
}

// trayClick answers a click on the tray icon.
func (a *app) trayClick(right bool) {
	a.reloadConfigIfChanged()
	if right {
		if s, _, _ := pGetKeyState.Call(0x10); int16(s) < 0 { // Shift: the classic menu
			a.showMenu()
			return
		}
	} else if a.cfg.Click == "toggle" {
		a.toggle()
		return
	}
	if a.fly.hwnd == 0 {
		a.showMenu()
		return
	}
	switch {
	case a.fly.shown:
		a.hideFly()
	case time.Since(a.fly.hidAt) < 350*time.Millisecond:
		// this very click took the focus away from the panel and closed it
	default:
		a.showFly()
	}
}

func (a *app) showFly() {
	a.fly.shown, a.fly.shownAt, a.fly.hover, a.fly.frame, a.fly.active = true, time.Now(), "", 0, false
	a.fly.key = ""
	if !a.drawFly(true) {
		a.fly.shown = false
		a.showMenu()
		return
	}
	pShowWindow.Call(a.fly.hwnd, 5)
	pSetForegroundWindow.Call(a.fly.hwnd)
	pSetTimer.Call(a.fly.hwnd, flyTimerAnim, 12, 0)
	pSetTimer.Call(a.fly.hwnd, flyTimerLook, 250, 0)
}

func (a *app) hideFly() {
	if !a.fly.shown {
		return
	}
	a.fly.shown, a.fly.hidAt, a.fly.hover = false, time.Now(), ""
	pKillTimer.Call(a.fly.hwnd, flyTimerAnim)
	pKillTimer.Call(a.fly.hwnd, flyTimerLook)
	pShowWindow.Call(a.fly.hwnd, 0)
}

// flyAnimate fades the panel in and lifts it by a few pixels.
func (a *app) flyAnimate() {
	const frames = 9
	a.fly.frame++
	t := math.Min(1, float64(a.fly.frame)/frames)
	e := 1 - math.Pow(1-t, 3)
	pos := a.fly.pos
	pos.Y += int32((1 - e) * float64(a.scaled(10)))
	blend := [4]byte{0, 0, byte(255 * e), 1}
	pUpdateLayered.Call(a.fly.hwnd, 0, uintptr(unsafe.Pointer(&pos)), 0, 0, 0, 0, uintptr(unsafe.Pointer(&blend)), 2)
	if t >= 1 {
		pKillTimer.Call(a.fly.hwnd, flyTimerAnim)
	}
}

func (a *app) flyHitAt(x, y int) string {
	for _, h := range a.fly.hits {
		if x >= h.x0 && x < h.x1 && y >= h.y0 && y < h.y1 {
			return h.id
		}
	}
	return ""
}

// updateFly redraws an open panel when what it shows has changed.
func (a *app) updateFly() {
	if a.fly.shown {
		a.drawFly(false)
	}
}

func systemDPI() uintptr {
	if pGetDpiForSystem.Find() == nil {
		if d, _, _ := pGetDpiForSystem.Call(); d >= 96 && d <= 480 {
			return d
		}
	}
	return 96
}

func (a *app) scaled(v float64) int { return int(v*float64(systemDPI())/96 + 0.5) }

// modeTitle is the title of the panel.
func (a *app) modeTitle() string {
	switch a.st.Mode {
	case modeBlackout:
		s := "Без света"
		if a.track != nil {
			if a.track.Kind == modeLite {
				s += ", игра"
			} else if a.track.Kind == modeFilm {
				s += ", кино"
			}
		}
		return s
	case modeGame:
		return "Игра"
	case modeFilm:
		return "Кино"
	case modeBuild:
		return "Сборка"
	case modeCall:
		return "Созвон"
	case modeQuiet:
		return "Тишина"
	case modeWork:
		return "Работа, экономно"
	}
	return "Обычный режим"
}

func (a *app) curProfile() string {
	if a.track != nil && a.track.Manual {
		for name, kind := range profileKinds {
			if kind == a.track.Kind {
				return name
			}
		}
	}
	return "auto"
}

func (a *app) flyHogs() []hog {
	var hogs []hog
	for _, h := range a.hogs {
		if h.CPU >= trayHogCPU {
			hogs = append(hogs, h)
		}
	}
	if len(hogs) > 3 {
		hogs = hogs[:3]
	}
	return hogs
}

// drawFly lays the panel out and puts it on the screen. place moves it to
// the tray corner, otherwise it stays glued to its edge near the taskbar.
func (a *app) drawFly(place bool) bool {
	dpi := systemDPI()
	sc := func(f float64) int { return int(f*float64(dpi)/96 + 0.5) }
	scf := func(f float64) float64 { return f * float64(dpi) / 96 }

	dc, _, _ := pCreateCompatDC.Call(0)
	if dc == 0 {
		return false
	}
	defer pDeleteDC.Call(dc)
	fTitle, fBig, fRight := newWFont(dc, sc(18), 600), newWFont(dc, sc(42), 800), newWFont(dc, sc(17), 600)
	fText, fSmall, fSemi := newWFont(dc, sc(13.5), 400), newWFont(dc, sc(12.5), 400), newWFont(dc, sc(13.5), 600)
	fTick, fIcon := newWFont(dc, sc(11), 400), wFont{}
	fIcon = wFont{h: iconFont(sc(15))}
	fIcon.asc, fIcon.desc = sc(15), sc(3)
	for _, f := range []wFont{fTitle, fBig, fRight, fText, fSmall, fSemi, fTick, fIcon} {
		defer pDeleteObject.Call(f.h)
	}
	old, _, _ := pSelectObject.Call(dc, fText.h)
	defer pSelectObject.Call(dc, old)
	width := func(f *wFont, s string) int {
		pSelectObject.Call(dc, f.h)
		w, _ := textSize(dc, s)
		return w
	}
	fit := func(f *wFont, s string, max int) string {
		if width(f, s) <= max {
			return s
		}
		for len(s) > 0 && width(f, s+"…") > max {
			_, n := utf8.DecodeLastRuneInString(s)
			s = s[:len(s)-n]
		}
		return strings.TrimSpace(s) + "…"
	}

	w := sc(flyW)
	pad := sc(16)
	inner := w - 2*pad
	var items []wItem
	var shapes []wShape
	var hits []flyHit
	white := wWhite
	hoverBox := func(id string, x0, y0, x1, y1 int, r float64, base float64) {
		alpha := base
		if a.fly.hover == id {
			alpha += 0.07
		}
		if alpha > 0 {
			shapes = append(shapes, wShape{X0: float64(x0), Y0: float64(y0), X1: float64(x1), Y1: float64(y1), R: r, Color: white, A: alpha})
		}
		hits = append(hits, flyHit{id, x0, y0, x1, y1})
	}

	// the header: what mode it is, and the round buttons on the right
	y := pad
	title := a.modeTitle()
	hb := sc(30)
	icons := []struct{ id, glyph string }{{"open", ""}, {"settings", ""}, {"update", ""}}
	bx := w - pad + sc(4)
	for _, ic := range icons {
		bx -= hb
		hoverBox(ic.id, bx, y, bx+hb, y+hb, scf(8), 0)
		gw := width(&fIcon, ic.glyph)
		col := wSoft
		if ic.id == "update" && a.update != "" {
			col = flyOrange
			shapes = append(shapes, wShape{X0: float64(bx + hb - sc(9)), Y0: float64(y + sc(5)), X1: float64(bx + hb - sc(4)), Y1: float64(y + sc(10)),
				Color: flyOrange, A: 1, Circle: true})
		}
		items = append(items, wItem{f: &fIcon, s: ic.glyph, x: bx + (hb-gw)/2, y: y + hb/2 + sc(7), color: col})
		bx -= sc(2)
	}
	items = append(items, wItem{f: &fTitle, s: fit(&fTitle, title, bx-pad-sc(6)), x: pad, y: y + hb/2 + sc(6), color: white})
	y += hb + sc(10)

	// the battery and the schedule, as on the widget
	now := time.Now()
	v := WidgetView(a.widgetInput(), a.schedStatus(), a.schedAhead(widgetAheadHours), now)
	// the battery itself: a large cell, lit as far as it is charged, with the
	// figures on it. The power bank is a thinner cell below.
	bars := a.widgetBars()
	cell := sc(96)
	nub := sc(5)
	x0, x1 := float64(pad), float64(w-pad-nub-sc(2))
	split := w
	shapes = append(shapes, wShape{X0: x0, Y0: float64(y), X1: x1, Y1: float64(y + cell), R: scf(8), Color: colorOut, A: 0.75},
		wShape{X0: x1 + scf(2), Y0: float64(y) + scf(30), X1: float64(w - pad), Y1: float64(y+cell) - scf(30), R: scf(2), Color: colorOut, A: 0.75})
	if len(bars) > 0 {
		lit := x0 + (x1-x0)*math.Max(0, math.Min(1, bars[0].Frac))
		split = int(lit + 0.5)
		if lit > x0 {
			shapes = append(shapes, wShape{X0: x0, Y0: float64(y), X1: x1, Y1: float64(y + cell), R: scf(8), ClipX0: x0 - 1, ClipX1: lit, Color: bars[0].Color, A: 1})
		}
	} else {
		split = pad
	}
	on := func(it wItem) { // dark on the lit part, light on the rest
		it.color, it.split, it.color2 = flyInk, split, white
		items = append(items, it)
	}
	on(wItem{f: &fBig, s: v.Big, x: pad + sc(14), y: y + sc(12) + fBig.asc - sc(4)})
	if v.Right != "" {
		on(wItem{f: &fRight, s: v.Right, x: int(x1) - sc(14), y: y + sc(12) + fBig.asc - sc(4), right: true})
	}
	if v.Sub != "" {
		on(wItem{f: &fSmall, s: fit(&fSmall, v.Sub, int(x1-x0)-sc(28)), x: pad + sc(14), y: y + cell - sc(13)})
	}
	y += cell
	if len(bars) > 1 {
		y += sc(6)
		for _, b := range bars[1:] {
			shapes = append(shapes, wShape{X0: x0, Y0: float64(y), X1: x1, Y1: float64(y) + scf(10), R: scf(3), Color: colorOut, A: 0.75})
			if fr := math.Min(1, b.Frac); fr > 0 {
				shapes = append(shapes, wShape{X0: x0, Y0: float64(y), X1: x1, Y1: float64(y) + scf(10), R: scf(3), ClipX0: x0 - 1, ClipX1: x0 + (x1-x0)*fr, Color: colorOK, A: 1})
			}
			y += sc(10)
		}
	}
	if v.Sched != "" {
		y += sc(14) + fSemi.asc
		rw := 0
		if v.SchedRight != "" {
			rw = width(&fSmall, v.SchedRight) + sc(10)
			items = append(items, wItem{f: &fSmall, s: v.SchedRight, x: w - pad, y: y, right: true, color: wGrey})
		}
		items = append(items, wItem{f: &fSemi, s: fit(&fSemi, v.Sched, inner-rw), x: pad, y: y, color: schedInk(v.SchedColor)})
		y += fSemi.desc
		if len(v.Ahead) > 0 {
			y += sc(8)
			x0, x1 := float64(pad), float64(w-pad)
			y0, y1 := float64(y), float64(y+sc(14))
			for _, sg := range v.Ahead {
				c, alpha := white, 0.08
				switch sg.State {
				case powerOn:
					c, alpha = colorOK, 1
				case powerOff:
					c, alpha = colorOut, 1
				case powerMaybe:
					c, alpha = colorMay, 1
				}
				shapes = append(shapes, wShape{X0: x0, Y0: y0, X1: x1, Y1: y1, R: scf(3), ClipX0: x0 + (x1-x0)*sg.From, ClipX1: x0 + (x1-x0)*sg.To, Color: c, A: alpha})
			}
			y += sc(14) + sc(5) + fTick.asc
			items = append(items, wItem{f: &fTick, s: v.Ticks[0], x: pad, y: y, color: wTick},
				wItem{f: &fTick, s: v.Ticks[1], x: w / 2, y: y, mid: true, color: wTick},
				wItem{f: &fTick, s: v.Ticks[2], x: w - pad, y: y, right: true, color: wTick})
			y += fTick.desc
		}
	}
	if adv, short := a.lastsAdvice(); adv != "" {
		col := colorOK
		if short {
			col = flyOrange
		}
		y += sc(12) + fSmall.asc
		items = append(items, wItem{f: &fSmall, s: fit(&fSmall, adv, inner), x: pad, y: y, color: col})
		y += fSmall.desc
	}

	// the main button
	y += sc(16)
	bh := sc(42)
	label, fill, ink, base := "Включить режим без света", flyOrange, flyInk, 1.0
	if a.st.Mode == modeBlackout {
		label, fill, ink, base = "Выключить режим без света", white, white, 0.10
	}
	if a.fly.hover == "toggle" {
		if base == 1 {
			fill = [3]byte{0xff, 0xd8, 0x66}
		} else {
			base += 0.06
		}
	}
	shapes = append(shapes, wShape{X0: float64(pad), Y0: float64(y), X1: float64(w - pad), Y1: float64(y + bh), R: scf(8), Color: fill, A: base})
	hits = append(hits, flyHit{"toggle", pad, y, w - pad, y + bh})
	items = append(items, wItem{f: &fSemi, s: label, x: w / 2, y: y + bh/2 + sc(5), mid: true, color: ink})
	y += bh

	// the profiles, without power they are chosen by themselves
	if a.st.Mode != modeBlackout {
		y += sc(14) + fSmall.asc
		items = append(items, wItem{f: &fSmall, s: "Профиль", x: pad, y: y, color: wTick})
		y += fSmall.desc + sc(6)
		cur := a.curProfile()
		cols, gap, ch := 3, sc(6), sc(34)
		cw := (inner - gap*(cols-1)) / cols
		profs := a.shownProfiles()
		for i, p := range profs {
			cx0 := pad + (i%cols)*(cw+gap)
			cy0 := y + (i/cols)*(ch+gap)
			id := "prof:" + p[0]
			col := wSoft
			if p[0] == cur {
				shapes = append(shapes, wShape{X0: float64(cx0), Y0: float64(cy0), X1: float64(cx0 + cw), Y1: float64(cy0 + ch), R: scf(8), Color: flyOrange, A: 1})
				col = flyInk
				hits = append(hits, flyHit{id, cx0, cy0, cx0 + cw, cy0 + ch})
			} else {
				hoverBox(id, cx0, cy0, cx0+cw, cy0+ch, scf(8), 0.08)
			}
			items = append(items, wItem{f: &fText, s: p[1], x: cx0 + cw/2, y: cy0 + ch/2 + sc(5), mid: true, color: col})
		}
		rows := (len(profs) + cols - 1) / cols
		y += rows*ch + (rows-1)*gap
	}

	// lines worth a click
	type line struct {
		id, left, right string
		rc              [3]byte
	}
	var lines []line
	if a.cfg.PowerbankWh > 0 && a.batOK {
		left := a.bankLeft()
		s := fmt.Sprintf("Павербанк ≈%.0f%%", math.Min(100, left*100/float64(a.cfg.PowerbankWh)))
		draw := a.lastDraw()
		if avg, ok := a.avgDraw(); ok {
			draw = avg
		}
		if draw > 1 && a.st.Mode != modeGame {
			s += ", ≈" + FmtDur(left/(draw*BankFactor(a.st.BankFactor)))
		}
		lines = append(lines, line{"bank", s, "Уточнить", flyOrange})
	}
	if s := a.dockText(); s != "" && (a.st.Mode == modeBlackout || !a.onAC()) {
		lines = append(lines, line{"", "USB-хаб " + s, "", wGrey})
	}
	if hp := a.headphones(); hp != "" {
		lines = append(lines, line{"", "Наушники: " + hp, "", wGrey})
	}
	if names := a.heldNames(); len(names) > 0 {
		lines = append(lines, line{"", "Приглушено в фоне: " + strings.Join(names, ", "), "", wGrey})
	}
	if a.update != "" {
		r := "Обновить"
		if a.updating {
			r = "Скачиваю…"
		}
		lines = append(lines, line{"update", "Вышла версия " + strings.TrimPrefix(a.update, "v"), r, flyOrange})
	}
	if a.gpu == gpuAwake && a.st.Mode == modeBlackout {
		lines = append(lines, line{"", a.gpuLine(), "", wGrey})
	}
	for i, h := range a.flyHogs() {
		lines = append(lines, line{fmt.Sprintf("hog:%d", i), fmt.Sprintf("%s, %.0f%% процессора", h.Exe, h.CPU), "Завершить", colorLow})
	}
	if len(lines) > 0 {
		y += sc(10)
		lh := sc(38)
		for _, l := range lines {
			rw := 0
			if l.right != "" {
				rw = width(&fText, l.right) + sc(12)
			}
			if l.id != "" {
				hoverBox(l.id, pad-sc(8), y, w-pad+sc(8), y+lh, scf(8), 0)
			}
			items = append(items, wItem{f: &fText, s: fit(&fText, l.left, inner-rw), x: pad, y: y + lh/2 + sc(5), color: wSoft})
			if l.right != "" {
				items = append(items, wItem{f: &fText, s: l.right, x: w - pad, y: y + lh/2 + sc(5), right: true, color: l.rc})
			}
			y += lh
		}
	}

	// the footer
	y += sc(10)
	shapes = append(shapes, wShape{X0: float64(pad), Y0: float64(y), X1: float64(w - pad), Y1: float64(y) + scf(1), R: 0.01, Color: white, A: 0.08})
	y += sc(8)
	fh := sc(32)
	ow := width(&fText, "Открыть окно") + sc(20)
	hoverBox("open", pad-sc(8), y, pad-sc(8)+ow, y+fh, scf(8), 0)
	items = append(items, wItem{f: &fText, s: "Открыть окно", x: pad + sc(2), y: y + fh/2 + sc(5), color: wSoft})
	ew := width(&fText, "Выход") + sc(20)
	hoverBox("exit", w-pad+sc(8)-ew, y, w-pad+sc(8), y+fh, scf(8), 0)
	items = append(items, wItem{f: &fText, s: "Выход", x: w - pad - sc(2), y: y + fh/2 + sc(5), right: true, color: wGrey})
	y += fh
	h := y + pad - sc(4)
	if h <= 0 || h > 2000 {
		return false
	}

	a.fly.hits = hits
	var kb strings.Builder
	for _, it := range items {
		fmt.Fprintf(&kb, "%s@%d,%d,%v;", it.s, it.x, it.y, it.color)
	}
	key := fmt.Sprintf("%s|%v|%s|%d", kb.String(), shapes, a.fly.hover, h)
	if key == a.fly.key && !place {
		return true
	}
	a.fly.key = key

	var wa rect
	pSysParamsInfo.Call(0x0030, 0, uintptr(unsafe.Pointer(&wa)), 0)
	if wa.Right <= wa.Left || wa.Bottom <= wa.Top {
		cx, _, _ := pGetSystemMetrics.Call(0)
		cy, _, _ := pGetSystemMetrics.Call(1)
		wa = rect{0, 0, int32(cx), int32(cy)}
	}
	mg := int32(sc(12))
	if place {
		var pt point
		pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
		x := wa.Right - mg - int32(w)
		if pt.X < wa.Left { // taskbar on the left
			x = wa.Left + mg
		}
		a.fly.pos = point{x, wa.Bottom - mg - int32(h)}
		if pt.Y < wa.Top { // taskbar on top
			a.fly.pos.Y = wa.Top + mg
		}
	} else if a.fly.pos.Y+int32(a.fly.h) >= wa.Bottom-mg-2 {
		a.fly.pos.Y = wa.Bottom - mg - int32(h) // keep the bottom edge where it was
	}
	a.fly.w, a.fly.h = w, h

	alpha := byte(255)
	if a.fly.frame < 9 && a.fly.shown {
		alpha = byte(255 * (1 - math.Pow(1-math.Min(1, float64(a.fly.frame)/9), 3)))
	}
	pos := a.fly.pos
	if alpha < 255 {
		pos.Y += int32((1 - float64(alpha)/255) * float64(sc(10)))
	}
	scene := widgetScene{Radius: scf(10), BgA: 1, Shapes: append([]wShape{{X0: 0, Y0: 0, X1: float64(w), Y1: float64(h),
		R: scf(10), Color: white, A: 0.14, Stroke: scf(1)}}, shapes...)}
	return paintLayered(a.fly.hwnd, dc, w, h, items, width, scene, pos, alpha, a)
}

func iconFont(px int) uintptr {
	h, _, _ := pCreateFont.Call(uintptr(uint32(int32(-px))), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 4, 0,
		uintptr(unsafe.Pointer(u16("Segoe MDL2 Assets"))))
	return h
}

// flyAction does what a click on the panel asks for.
func (a *app) flyAction(id string) {
	switch {
	case id == "toggle":
		a.lastToggle = time.Time{}
		a.toggle()
		a.refresh()
	case strings.HasPrefix(id, "prof:"):
		if err := a.setProfile(strings.TrimPrefix(id, "prof:")); err != nil {
			switch err.Error() {
			case "battery":
				a.balloon("Только на зарядке", "Этот профиль работает, когда ноутбук на зарядке.", false)
			case "blackout":
				a.balloon("Профиль выбирается сам", "Без света профиль выбирается сам.", false)
			}
		}
		a.refresh()
	case id == "bank":
		a.hideFly()
		a.uiAsk = time.Now()
		a.openUI("")
	case id == "open":
		a.hideFly()
		a.openUI("")
	case id == "settings":
		a.hideFly()
		a.openUI("settings")
	case id == "update":
		switch {
		case a.update != "" && a.updateRel.URL != "":
			if err := a.selfUpdate(); err != nil && err.Error() != "busy" {
				msg := err.Error()
				if msg == "admin" {
					msg = "Нужны права администратора: перезапусти программу с ними, кнопка есть в окне на странице «Обзор»."
				}
				a.balloon("Обновиться не получилось", msg, true)
			}
			a.refresh()
		case a.update != "":
			a.hideFly()
			a.openUI("")
		default:
			a.checkUpdateNow(true)
		}
	case id == "exit":
		a.hideFly()
		a.exit()
	case strings.HasPrefix(id, "hog:"):
		var i int
		fmt.Sscanf(id, "hog:%d", &i)
		hogs := a.flyHogs()
		a.hideFly()
		if i >= 0 && i < len(hogs) {
			a.askKillHog(hogs[i])
		}
	}
}

// askKillHog closes a program that loads the processor, after a question.
func (a *app) askKillHog(h hog) {
	q := fmt.Sprintf("Завершить %s (процессов: %d)?\n\nНесохранённые данные в этой программе пропадут.", h.Exe, h.Count)
	if msgBox(q, mbYesNo|mbIconWarning) == idYes {
		k, f := killByName(h.Name)
		a.log("manual kill %s: %d closed, %d failed", h.Name, k, f)
		if f > 0 {
			msgBox(fmt.Sprintf("Закрыто: %d, не удалось закрыть: %d (нужны права администратора).", k, f), mbIconWarning)
		}
		a.hogs = nil
	}
	a.refresh()
}

// onPaint, set by a test, gets every finished picture.
var onPaint func(px []byte, w, h int)

// paintLayered draws the text items into a picture, finishes it with the
// scene and puts it into a layered window.
func paintLayered(hwnd, dc uintptr, w, h int, items []wItem, width func(*wFont, string) int, scene widgetScene,
	pos point, alpha byte, a *app) bool {
	bi := bitmapInfoHeader{Width: int32(w), Height: -int32(h), Planes: 1, BitCount: 32}
	bi.Size = uint32(unsafe.Sizeof(bi))
	var bits unsafe.Pointer
	dib, _, _ := pCreateDIBSection.Call(0, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if dib == 0 || bits == nil {
		return false
	}
	defer pDeleteObject.Call(dib)
	oldBmp, _, _ := pSelectObject.Call(dc, dib)
	defer pSelectObject.Call(dc, oldBmp)

	pSetBkMode.Call(dc, 1)
	pSetTextColor.Call(dc, 0x00FFFFFF)
	pSetTextAlign.Call(dc, 24) // TA_BASELINE
	var texts []wText
	for _, it := range items {
		if it.s == "" {
			continue
		}
		tw := width(it.f, it.s)
		x := it.x
		switch {
		case it.right:
			x -= tw
		case it.mid:
			x -= tw / 2
		}
		textOut(dc, x, it.y, it.s)
		texts = append(texts, wText{X0: x - 2, Y0: it.y - it.f.asc - 2, X1: x + tw + 2, Y1: it.y + it.f.desc + 2, Color: it.color, Split: it.split, Color2: it.color2})
	}
	pGdiFlush.Call()
	scene.Texts = texts
	ComposeScene(unsafe.Slice((*byte)(bits), w*h*4), w, h, scene)
	if onPaint != nil {
		onPaint(unsafe.Slice((*byte)(bits), w*h*4), w, h)
	}

	size := point{int32(w), int32(h)}
	var src point
	blend := [4]byte{0, 0, alpha, 1}
	r, _, err := pUpdateLayered.Call(hwnd, 0, uintptr(unsafe.Pointer(&pos)), uintptr(unsafe.Pointer(&size)),
		dc, uintptr(unsafe.Pointer(&src)), 0, uintptr(unsafe.Pointer(&blend)), 2)
	if r == 0 && a != nil && !a.widgetErr {
		a.widgetErr = true
		a.log("layered window: UpdateLayeredWindow failed: %v", err)
	}
	return r != 0
}
