//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

var (
	puSetWindowRgn   = user32.NewProc("SetWindowRgn")
	puSetCursor      = user32.NewProc("SetCursor")
	puIsIconic       = user32.NewProc("IsIconic")
	puIsVisible      = user32.NewProc("IsWindowVisible")
	puGetMonitorInfo = user32.NewProc("GetMonitorInfoW")
	puRoundRgn       = gdi32.NewProc("CreateRoundRectRgn")
)

const (
	uiFrameClass = appName + "Frame"
	uiRadius     = 16
	uiMargin     = 10 // the shadow, and the place to take the window by to resize it
)

// uiFrame is the window behind the main one that draws its smooth corners.
type uiFrame struct {
	hwnd uintptr
	w, h int32 // the size it was drawn for
	r, m int32
	lit  bool
	cut  bool // the main window is cut by a region now
}

func (u *uiHost) makeFrame(inst uintptr) {
	cls := u16(uiFrameClass)
	wc := wndClassEx{WndProc: syscall.NewCallback(frameProc), Instance: inst, ClassName: cls}
	wc.Size = uint32(unsafe.Sizeof(wc))
	pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))
	ex := uintptr(0x00080000 | 0x00000080 | 0x08000000) // layered, not in the taskbar, never active
	if u.setup {
		ex |= 0x20 // clicks go through
	}
	u.frame.hwnd, _, _ = pCreateWindowEx.Call(ex, uintptr(unsafe.Pointer(cls)), 0, 0x80000000, 0, 0, 0, 0, 0, 0, inst, 0)
	u.shape()
}

func frameProc(hwnd, msg, wp, lp uintptr) uintptr {
	u := theUI
	if u != nil && !u.setup {
		grip := func(sx, sy int32) int {
			var rc [4]int32
			puGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
			return FrameGrip(int(sx-rc[0]), int(sy-rc[1]), int(u.frame.w), int(u.frame.h), int(u.frame.r), int(u.frame.m))
		}
		switch uint32(msg) {
		case 0x0020: // WM_SETCURSOR
			var p point
			pGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
			id := [...]uintptr{32512, 32644, 32644, 32645, 32642, 32643, 32645, 32643, 32642}[grip(p.X, p.Y)]
			c, _, _ := puLoadCursor.Call(0, id)
			puSetCursor.Call(c)
			return 1
		case 0x0021: // WM_MOUSEACTIVATE
			return 3 // no activation, the click counts
		case 0x0201: // WM_LBUTTONDOWN
			var p point
			pGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
			if g := grip(p.X, p.Y); g != 0 {
				pSetForegroundWindow.Call(u.hwnd)
				pPostMessage.Call(u.hwnd, 0x0112, uintptr(0xF000+g), uintptr(uint16(p.X))|uintptr(uint16(p.Y))<<16) // SC_SIZE
			}
			return 0
		}
	}
	r, _, _ := pDefWindowProc.Call(hwnd, msg, wp, lp)
	return r
}

// shape cuts the corners of the window and keeps the frame right behind it.
// A maximized window fills the screen and has neither.
func (u *uiHost) shape() {
	f := &u.frame
	if f.hwnd == 0 {
		return
	}
	is := func(p *syscall.LazyProc) bool { r, _, _ := p.Call(u.hwnd); return r != 0 }
	zoomed := is(puIsZoomed)
	if zoomed || is(puIsIconic) || !is(puIsVisible) {
		pShowWindow.Call(f.hwnd, 0)
		if zoomed && f.cut {
			f.cut, f.w = false, 0
			puSetWindowRgn.Call(u.hwnd, 0, 1)
		}
		return
	}
	var rc [4]int32
	puGetWindowRect.Call(u.hwnd, uintptr(unsafe.Pointer(&rc)))
	w, h, r, m := rc[2]-rc[0], rc[3]-rc[1], u.px(uiRadius), u.px(uiMargin)
	if w < 4*r || h < 4*r {
		return
	}
	if w != f.w || h != f.h || r != f.r || f.lit != u.light {
		if u.drawFrame(rc[0]-m, rc[1]-m, w, h, r, m) {
			f.w, f.h, f.r, f.m, f.lit, f.cut = w, h, r, m, u.light, true
			rgn, _, _ := puRoundRgn.Call(0, 0, uintptr(w+1), uintptr(h+1), uintptr(2*r), uintptr(2*r))
			puSetWindowRgn.Call(u.hwnd, rgn, 1) // Windows owns the region from here on
		}
	}
	// next to the main window in the order, without touching what is active
	pSetWindowPos.Call(f.hwnd, u.hwnd, uintptr(rc[0]-m), uintptr(rc[1]-m), 0, 0, 0x0001|0x0010|0x0040|0x0200)
}

func (u *uiHost) drawFrame(x, y, w, h, r, m int32) bool {
	tw, th := w+2*m, h+2*m
	bi := bitmapInfoHeader{Width: tw, Height: -th, Planes: 1, BitCount: 32}
	bi.Size = uint32(unsafe.Sizeof(bi))
	dc, _, _ := pCreateCompatDC.Call(0)
	if dc == 0 {
		return false
	}
	defer pDeleteDC.Call(dc)
	var bits unsafe.Pointer
	bmp, _, _ := pCreateDIBSection.Call(dc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 || bits == nil {
		return false
	}
	defer pDeleteObject.Call(bmp)
	old, _, _ := pSelectObject.Call(dc, bmp)
	defer pSelectObject.Call(dc, old)
	c := FrameColors{Ground: 0x1b1606, Border: 0x40381d}
	if u.light {
		c = FrameColors{Ground: 0xfffaf0, Border: 0xddd2b0}
	}
	PaintFrame(unsafe.Slice((*byte)(bits), int(tw)*int(th)*4), int(w), int(h), int(r), int(m), c)
	pos, size, from, blend := point{x, y}, point{tw, th}, point{}, uint32(0x01FF0000) // the picture's own alpha
	ok, _, err := pUpdateLayered.Call(u.frame.hwnd, 0, uintptr(unsafe.Pointer(&pos)), uintptr(unsafe.Pointer(&size)), dc,
		uintptr(unsafe.Pointer(&from)), 0, uintptr(unsafe.Pointer(&blend)), 2)
	if ok == 0 {
		uiLog("frame: %v", err)
	}
	return ok != 0
}

// fitScreen moves a saved place back within the screen it is on.
func fitScreen(mon uintptr, s winPos) winPos {
	info := struct {
		Size          uint32
		Monitor, Work [4]int32
		Flags         uint32
	}{Size: 40}
	if r, _, _ := puGetMonitorInfo.Call(mon, uintptr(unsafe.Pointer(&info))); r != 0 {
		s.X, s.Y, s.W, s.H = FitRect(s.X, s.Y, s.W, s.H, info.Work)
	}
	return s
}
