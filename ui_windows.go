//go:build windows

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/jchv/go-webview2/pkg/edge"
	"golang.org/x/sys/windows"
)

// The window and the small panel run as a second copy of the program
// (started with --ui=...), so nothing of them stays in memory once they
// are closed and a problem there never touches the tray application.

var (
	dwmapi             = syscall.NewLazyDLL("dwmapi.dll")
	puDwmSetAttr       = dwmapi.NewProc("DwmSetWindowAttribute")
	puDestroyWindow    = user32.NewProc("DestroyWindow")
	puGetAncestor      = user32.NewProc("GetAncestor")
	puLoadImage        = user32.NewProc("LoadImageW")
	puLoadCursor       = user32.NewProc("LoadCursorW")
	puGetWindowRect    = user32.NewProc("GetWindowRect")
	puUpdateWindow     = user32.NewProc("UpdateWindow")
	puCreateSolidBrush = gdi32.NewProc("CreateSolidBrush")
	puCreateFont       = gdi32.NewProc("CreateFontW")
	puSelectObject     = gdi32.NewProc("SelectObject")
	puSetBkMode        = gdi32.NewProc("SetBkMode")
	puSetTextColor     = gdi32.NewProc("SetTextColor")
	puDrawText         = user32.NewProc("DrawTextW")
	puFillRect         = user32.NewProc("FillRect")
	puBeginPaint       = user32.NewProc("BeginPaint")
	puEndPaint         = user32.NewProc("EndPaint")
	puGetPlacement     = user32.NewProc("GetWindowPlacement")
	puMonitorFromPoint = user32.NewProc("MonitorFromPoint")
	puIsZoomed         = user32.NewProc("IsZoomed")
	puScreenToClient   = user32.NewProc("ScreenToClient")
	puGetClientRect    = user32.NewProc("GetClientRect")
	pInvalidateRect    = user32.NewProc("InvalidateRect")
	puTrackMouse       = user32.NewProc("TrackMouseEvent")
)

const (
	uiClass      = appName + "UI"
	uiTitleMain  = "BlackoutMode"
	uiTitlePanel = "BlackoutMode panel"
	uiTitleSetup = "BlackoutMode setup"
	uiExitFailed = 3 // the browser component did not start
	uiExitStuck  = 5 // it started, but the page stopped answering
	uiBarHeight  = 34
	uiBtnWidth   = 46
)

type uiHost struct {
	hwnd    uintptr
	panel   bool
	setup   bool
	web     *edge.Chromium
	shownAt time.Time
	scale   float64
	ready   int32 // the page has drawn itself

	// the title bar is drawn here and not by the page, so its buttons work
	// even when the page is loading, busy or gone
	light   bool
	hot     int // the button under the mouse
	down    int // the button being pressed
	link    string
	alive   time.Time // the page's last sign of life
	checked time.Time
	retried bool
	frame   uiFrame
}

func (u *uiHost) px(v int) int32 { return int32(float64(v)*u.scale + 0.5) }

func (u *uiHost) bar() int32 {
	if u.panel {
		return 0
	}
	return u.px(uiBarHeight)
}

func uiLogPath() string {
	if here().Kind == kindSetup {
		return filepath.Join(here().Logs, "BlackoutMode-setup.log")
	}
	return filepath.Join(here().Logs, "ui.log")
}

// uiLog keeps a short journal of the window process next to the main one.
func uiLog(format string, args ...any) {
	path := uiLogPath()
	if fi, err := os.Stat(path); err == nil && fi.Size() > 100*1024 {
		os.Remove(path)
	}
	if f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		fmt.Fprintf(f, time.Now().Format("2006-01-02 15:04:05")+"  "+format+"\r\n", args...)
		f.Close()
	}
}

var theUI *uiHost

func uiWorkArea() (l, t, r, b int32) {
	var rc struct{ L, T, R, B int32 }
	pSystemParametersInf.Call(0x30, 0, uintptr(unsafe.Pointer(&rc)), 0)
	return rc.L, rc.T, rc.R, rc.B
}

func uiWndProc(hwnd, msg, wp, lp uintptr) uintptr {
	u := theUI
	switch uint32(msg) {
	case 0x0083: // WM_NCCALCSIZE: the whole window is ours, no caption and no frame
		if wp == 0 {
			break
		}
		if z, _, _ := puIsZoomed.Call(hwnd); z != 0 {
			// a maximized window sticks out of the screen by its frame
			rc := (*[4]int32)(*(*unsafe.Pointer)(unsafe.Pointer(&lp)))
			fx, _, _ := pGetSystemMetrics.Call(32) // SM_CXSIZEFRAME
			fy, _, _ := pGetSystemMetrics.Call(33) // SM_CYSIZEFRAME
			pad, _, _ := pGetSystemMetrics.Call(92)
			x, y := int32(fx+pad), int32(fy+pad)
			rc[0], rc[1], rc[2], rc[3] = rc[0]+x, rc[1]+y, rc[2]-x, rc[3]-y
		}
		return 0
	case 0x0085, 0x00AE, 0x00AF: // WM_NCPAINT, WM_NCUAHDRAWCAPTION, WM_NCUAHDRAWFRAME: there is no frame of Windows to draw
		if u != nil && !u.panel {
			return 0
		}
	case 0x0086: // WM_NCACTIVATE
		if u != nil && !u.panel {
			r, _, _ := pDefWindowProc.Call(hwnd, msg, wp, ^uintptr(0))
			return r
		}
	case 0x000C, 0x0080, 0x007D, 0x0112: // WM_SETTEXT, WM_SETICON, WM_STYLECHANGED, WM_SYSCOMMAND
		// Windows may draw its own caption right here, past WM_NCPAINT
		if u != nil && !u.panel && u.hwnd != 0 {
			r, _, _ := pDefWindowProc.Call(hwnd, msg, wp, lp)
			u.repaintBar()
			return r
		}
	case 0x0047: // WM_WINDOWPOSCHANGED
		if u != nil && !u.panel {
			r, _, _ := pDefWindowProc.Call(hwnd, msg, wp, lp)
			u.shape()
			return r
		}
	case 0x0084: // WM_NCHITTEST
		r, _, _ := pDefWindowProc.Call(hwnd, msg, wp, lp)
		if u == nil || u.panel || r != hitClient {
			return r
		}
		return uintptr(u.hit(int32(int16(lp)), int32(int16(lp>>16))))
	case 0x00A0: // WM_NCMOUSEMOVE
		if u != nil && !u.panel {
			u.setHot(int(wp))
			t := struct {
				Size, Flags uint32
				Hwnd        uintptr
				Hover       uint32
			}{24, 0x2 | 0x10, hwnd, 0}
			puTrackMouse.Call(uintptr(unsafe.Pointer(&t)))
			return 0 // or Windows lights up buttons of its own
		}
	case 0x02A2: // WM_NCMOUSELEAVE
		if u != nil && !u.panel {
			u.down = 0
			u.setHot(0)
			return 0
		}
	case 0x00A1, 0x00A3: // WM_NCLBUTTONDOWN, WM_NCLBUTTONDBLCLK
		if u != nil && !u.panel && (wp == hitMin || wp == hitMax || wp == hitClose) {
			u.down = int(wp)
			u.repaintBar()
			return 0
		}
	case 0x00A2: // WM_NCLBUTTONUP
		if u != nil && !u.panel && (wp == hitMin || wp == hitMax || wp == hitClose) {
			d := u.down
			u.down = 0
			u.repaintBar()
			if d == int(wp) {
				u.press(d)
			}
			return 0
		}
	case 0x0014: // WM_ERASEBKGND
		if u != nil && !u.panel {
			return 1
		}
	case 0x000F: // WM_PAINT
		if u != nil && !u.panel {
			u.paint()
			return 0
		}
	case 0x0024: // WM_GETMINMAXINFO
		if u != nil && !u.panel && !u.setup {
			pDefWindowProc.Call(hwnd, msg, wp, lp)
			mm := (*[10]int32)(*(*unsafe.Pointer)(unsafe.Pointer(&lp)))
			mm[6], mm[7] = u.px(560), u.px(420)
			return 0
		}
	case 0x02E0: // WM_DPICHANGED: moved to a screen with another scale
		if u != nil && !u.panel {
			u.scale = float64(wp&0xffff) / 96
			rc := (*[4]int32)(*(*unsafe.Pointer)(unsafe.Pointer(&lp)))
			if u.web != nil {
				u.web.Top = u.bar()
			}
			pSetWindowPos.Call(hwnd, 0, uintptr(rc[0]), uintptr(rc[1]), uintptr(rc[2]-rc[0]), uintptr(rc[3]-rc[1]), 0x0004|0x0010)
			pInvalidateRect.Call(hwnd, 0, 0)
			return 0
		}
	case wmTimer:
		if u != nil {
			u.watch()
		}
		return 0
	case 0x0005: // WM_SIZE
		if u != nil && u.web != nil {
			u.web.Resize()
		}
		if u != nil && !u.panel {
			u.repaintBar()
		}
	case 0x0003, 0x0216: // WM_MOVE, WM_MOVING
		if u != nil && u.web != nil {
			u.web.NotifyParentWindowPositionChanged()
		}
	case 0x0006: // WM_ACTIVATE
		if u == nil || u.web == nil {
			break
		}
		if wp&0xffff != 0 {
			u.web.Focus()
			break
		}
		if u.panel && time.Since(u.shownAt) > 700*time.Millisecond {
			fg, _, _ := pGetForegroundWindow.Call()
			root, _, _ := puGetAncestor.Call(fg, 2)
			if fg != hwnd && root != hwnd {
				puDestroyWindow.Call(hwnd)
			}
		}
	case 0x0232: // WM_EXITSIZEMOVE
		if u != nil {
			u.saveWinPos()
		}
	case wmClose:
		if u != nil {
			u.saveWinPos()
		}
		puDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		pPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProc.Call(hwnd, msg, wp, lp)
	return r
}

// winPos is the place of the window, kept between the times it is open.
type winPos struct {
	X, Y, W, H int32
	Max        bool
}

func winPosPath() string { return filepath.Join(here().Data, "window.json") }

func (u *uiHost) saveWinPos() {
	if u.panel || u.setup {
		return
	}
	p := struct {
		Size, Flags, Show uint32
		Min, Max          point
		Normal            [4]int32
	}{Size: 44}
	if r, _, _ := puGetPlacement.Call(u.hwnd, uintptr(unsafe.Pointer(&p))); r == 0 {
		return
	}
	n := p.Normal
	z, _, _ := puIsZoomed.Call(u.hwnd)
	data, _ := json.Marshal(winPos{n[0], n[1], n[2] - n[0], n[3] - n[1], z != 0})
	os.WriteFile(winPosPath(), data, 0o644)
}

// loadWinPos gives the saved place, unless the screen it was on is gone.
func loadWinPos() (winPos, bool) {
	var s winPos
	data, err := os.ReadFile(winPosPath())
	if err != nil || json.Unmarshal(data, &s) != nil || s.W < 300 || s.H < 200 || s.W > 20000 || s.H > 20000 {
		return s, false
	}
	cx, cy := s.X+s.W/2, s.Y+20 // the title bar has to be within reach
	mon, _, _ := puMonitorFromPoint.Call(uintptr(uint32(cx))|uintptr(uint32(cy))<<32, 0)
	if mon == 0 {
		return s, false
	}
	return fitScreen(mon, s), true
}

func (u *uiHost) hit(sx, sy int32) int {
	p := point{sx, sy}
	puScreenToClient.Call(u.hwnd, uintptr(unsafe.Pointer(&p)))
	var rc [4]int32
	puGetClientRect.Call(u.hwnd, uintptr(unsafe.Pointer(&rc)))
	edge := int(u.px(5))
	if z, _, _ := puIsZoomed.Call(u.hwnd); z != 0 || u.setup {
		edge = 0
	}
	return CaptionHit(int(p.X), int(p.Y), int(rc[2]), int(u.bar()), int(u.px(uiBtnWidth)), edge, !u.setup)
}

func (u *uiHost) press(button int) {
	cmd := uintptr(0xF060) // SC_CLOSE
	switch button {
	case hitMin:
		cmd = 0xF020
	case hitMax:
		cmd = 0xF030
		if z, _, _ := puIsZoomed.Call(u.hwnd); z != 0 {
			cmd = 0xF120
		}
	}
	pPostMessage.Call(u.hwnd, 0x0112, cmd, 0) // WM_SYSCOMMAND
}

func (u *uiHost) setHot(h int) {
	if h != hitMin && h != hitMax && h != hitClose {
		h = 0
	}
	if h != u.hot {
		u.hot = h
		u.repaintBar()
	}
}

func (u *uiHost) repaintBar() {
	var rc [4]int32
	puGetClientRect.Call(u.hwnd, uintptr(unsafe.Pointer(&rc)))
	rc[3] = u.bar()
	pInvalidateRect.Call(u.hwnd, uintptr(unsafe.Pointer(&rc)), 0)
}

// paint draws the title bar with the system's own icons for the buttons.
func (u *uiHost) paint() {
	var ps [128]byte
	dc, _, _ := puBeginPaint.Call(u.hwnd, uintptr(unsafe.Pointer(&ps)))
	defer puEndPaint.Call(u.hwnd, uintptr(unsafe.Pointer(&ps)))
	var rc [4]int32
	puGetClientRect.Call(u.hwnd, uintptr(unsafe.Pointer(&rc)))
	bg, fg, over := uintptr(0x06161b), uintptr(0xa8cbd5), uintptr(0x162d34) // 0xBBGGRR, the colours of the page
	if u.light {
		bg, fg, over = 0xf0faff, 0x27444c, 0xc3e1eb
	}
	fill := func(r [4]int32, c uintptr) {
		b, _, _ := puCreateSolidBrush.Call(c)
		puFillRect.Call(dc, uintptr(unsafe.Pointer(&r)), b)
		pDeleteObject.Call(b)
	}
	fill(rc, bg)
	font, _, _ := puCreateFont.Call(uintptr(-u.px(10)), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(u16("Segoe MDL2 Assets"))))
	old, _, _ := puSelectObject.Call(dc, font)
	puSetBkMode.Call(dc, 1)
	list := []struct {
		id    int
		glyph string
	}{{hitClose, "\uE8BB"}, {hitMax, "\uE922"}, {hitMin, "\uE921"}}
	if z, _, _ := puIsZoomed.Call(u.hwnd); z != 0 {
		list[1].glyph = "\uE923"
	}
	if u.setup {
		list = append(list[:1], list[2])
	}
	x := rc[2]
	for _, b := range list {
		r := [4]int32{x - u.px(uiBtnWidth), 0, x, u.bar()}
		x = r[0]
		col := fg
		if u.hot == b.id {
			c := over
			if b.id == hitClose {
				c, col = 0x2d37c4, 0xffffff
			}
			fill(r, c)
		}
		puSetTextColor.Call(dc, col)
		puDrawText.Call(dc, uintptr(unsafe.Pointer(u16(b.glyph))), 1, uintptr(unsafe.Pointer(&r)), 0x1|0x4|0x20) // centred, one line
	}
	puSelectObject.Call(dc, old)
	pDeleteObject.Call(font)
}

// watch notices a page that has stopped answering while the window is in
// use: it is loaded again, and if that does not help, the window is
// started anew by the tray application.
func (u *uiHost) watch() {
	now := time.Now()
	gap := now.Sub(u.checked)
	u.checked = now
	fg, _, _ := pGetForegroundWindow.Call()
	if u.web == nil || atomic.LoadInt32(&u.ready) == 0 || fg != u.hwnd || gap > 10*time.Second {
		u.alive = now // not in use, or the laptop has been asleep
		return
	}
	switch quiet := now.Sub(u.alive); {
	case quiet > 45*time.Second:
		uiLog("the page does not answer, the window starts anew")
		os.Exit(uiExitStuck)
	case quiet > 20*time.Second && !u.retried:
		u.retried = true
		uiLog("the page does not answer, loading it again")
		u.web.Navigate(u.link)
	}
}

// uiMessage handles what the page asks the window to do.
func (u *uiHost) uiMessage(m string) {
	u.alive, u.retried = time.Now(), false
	switch {
	case m == "alive":
	case strings.HasPrefix(m, "theme:"):
		if l := m == "theme:light"; l != u.light {
			u.light = l
			u.repaintBar()
			u.shape()
		}
	case m == "ready":
		if atomic.CompareAndSwapInt32(&u.ready, 0, 1) {
			uiLog("the page is drawn")
		}
	case strings.HasPrefix(m, "err:"):
		uiLog("page: %s", m[4:])
	case m == "close":
		pPostMessage.Call(u.hwnd, wmClose, 0, 0)
	case strings.HasPrefix(m, "h:") && u.panel:
		// the panel is as tall as its content and stays glued to its bottom edge
		n, err := strconv.Atoi(m[2:])
		if err != nil || n < 120 || n > 900 {
			return
		}
		var rc struct{ L, T, R, B int32 }
		puGetWindowRect.Call(u.hwnd, uintptr(unsafe.Pointer(&rc)))
		h := int32(float64(n)*u.scale + 0.5)
		pSetWindowPos.Call(u.hwnd, 0, uintptr(rc.L), uintptr(rc.B-h), uintptr(rc.R-rc.L), uintptr(h), 0x0004|0x0010)
	}
}

// runUI is the whole life of the window process. It returns uiExitFailed
// when the built-in browser component is missing, and the tray application
// then falls back to a browser window.
func runUI(view, link string) int {
	runtime.LockOSThread()
	u := &uiHost{panel: view == "panel", setup: view == "setup", scale: 1}
	title := uiTitleMain
	if u.panel {
		title = uiTitlePanel
	} else if u.setup {
		title = uiTitleSetup
	}
	cls := u16(uiClass)
	if h, _, _ := pFindWindow.Call(uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(u16(title)))); h != 0 {
		if u.panel {
			pPostMessage.Call(h, wmClose, 0, 0)
		} else {
			pShowWindow.Call(h, 9)
			pSetForegroundWindow.Call(h)
		}
		return 0
	}
	if pSetDpiAwarenessCtx.Find() == nil {
		pSetDpiAwarenessCtx.Call(^uintptr(3))
	}
	if pGetDpiForSystem.Find() == nil {
		if d, _, _ := pGetDpiForSystem.Call(); d >= 96 {
			u.scale = float64(d) / 96
		}
	}
	inst, _, _ := pGetModuleHandle.Call(0)
	icon, _, _ := puLoadImage.Call(inst, 1, 1, 0, 0, 0x0040|0x8000)
	cursor, _, _ := puLoadCursor.Call(0, 32512)
	brush, _, _ := puCreateSolidBrush.Call(0x06161b)
	wc := wndClassEx{WndProc: syscall.NewCallback(uiWndProc), Instance: inst, ClassName: cls, Icon: icon, IconSm: icon, Cursor: cursor, Background: brush}
	wc.Size = uint32(unsafe.Sizeof(wc))
	if r, _, _ := pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		return uiExitFailed
	}

	l, t, r, b := uiWorkArea()
	px := u.px
	var x, y, w, h int32
	show := false // maximized
	// No WS_SYSMENU: a window cut by a region loses the theme, and Windows
	// would now and then draw the old grey buttons over ours.
	style, ex := uintptr(0x00C00000|0x00040000|0x00020000|0x00010000|0x02000000), uintptr(0x00040000)
	if u.panel {
		w, h = px(340), px(430)
		x, y = r-w-px(12), b-h-px(12)
		style, ex = 0x80000000|0x00C00000|0x00040000|0x02000000, 0x00000080|0x00000008
	} else {
		w, h = px(1080), px(860)
		if u.setup {
			w, h, style = px(560), px(600), style&^(0x00040000|0x00010000)
		}
		if w > r-l {
			w = r - l
		}
		if h > (b-t)*94/100 && !u.setup {
			h = (b - t) * 94 / 100
		} else if h > b-t {
			h = b - t
		}
		x, y = l+(r-l-w)/2, t+(b-t-h)/2
		if !u.setup {
			if s, ok := loadWinPos(); ok {
				x, y, w, h = s.X, s.Y, s.W, s.H
				show = s.Max
			}
		}
	}
	theUI = u
	hwnd, _, _ := pCreateWindowEx.Call(ex, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(u16(title))), style,
		uintptr(x), uintptr(y), uintptr(w), uintptr(h), 0, 0, inst, 0)
	if hwnd == 0 {
		return uiExitFailed
	}
	u.hwnd = hwnd
	if puDwmSetAttr.Find() == nil {
		dark, round, border := uint32(1), uint32(2), uint32(0x0036302b)
		if !u.panel {
			round, border = 1, 0xFFFFFFFE // the corners and the border are drawn by the frame
		}
		puDwmSetAttr.Call(hwnd, 20, uintptr(unsafe.Pointer(&dark)), 4)
		puDwmSetAttr.Call(hwnd, 33, uintptr(unsafe.Pointer(&round)), 4)
		puDwmSetAttr.Call(hwnd, 34, uintptr(unsafe.Pointer(&border)), 4)
	}
	// make the frame change take effect
	pSetWindowPos.Call(hwnd, 0, 0, 0, 0, 0, 0x0001|0x0002|0x0004|0x0010|0x0020)

	if !u.panel {
		u.makeFrame(inst)
	}

	uiLog("---- window %q, scale %.2f, %dx%d at %d,%d", view, u.scale, w, h, x, y)
	// The browser component is created in a window that is already on the
	// screen: created in a hidden one, it may stay blank.
	u.shownAt = time.Now()
	if show {
		pShowWindow.Call(hwnd, 3)
	} else {
		pShowWindow.Call(hwnd, 5)
	}
	puUpdateWindow.Call(hwnd)
	pSetForegroundWindow.Call(hwnd)

	var embedded int32
	go func() {
		// no component, or a page that never drew itself: the tray
		// application opens a browser window instead
		time.Sleep(30 * time.Second)
		if atomic.LoadInt32(&embedded) == 0 || atomic.LoadInt32(&u.ready) == 0 {
			uiLog("giving up: embedded=%d ready=%d", atomic.LoadInt32(&embedded), atomic.LoadInt32(&u.ready))
			os.Exit(uiExitFailed)
		}
	}()
	web := edge.NewChromium()
	// a folder of its own for copies with rights: the component refuses to
	// share one between them and ordinary ones
	name := "webview"
	if isElevated() {
		name = "webview-admin"
	}
	web.DataPath = filepath.Join(knownDir(windows.FOLDERID_LocalAppData, "LOCALAPPDATA"), appName, name)
	web.Top = u.bar()
	web.MessageCallback = u.uiMessage
	web.NavigationCompletedCallback = func(_ *edge.ICoreWebView2, _ *edge.ICoreWebView2NavigationCompletedEventArgs) {
		uiLog("navigation completed")
	}
	if !web.Embed(hwnd) {
		uiLog("the browser component could not be created")
		return uiExitFailed
	}
	atomic.StoreInt32(&embedded, 1)
	uiLog("the browser component is ready")
	u.web = web
	if s, err := web.GetSettings(); err == nil {
		s.PutAreDefaultContextMenusEnabled(false)
		s.PutAreDevToolsEnabled(false)
		s.PutIsStatusBarEnabled(false)
	}
	web.Show()
	web.Resize()
	u.link = strings.Replace(link, "?", "?host=1&", 1)
	web.Navigate(u.link)
	web.Focus()
	u.alive, u.checked = time.Now(), time.Now()
	pSetTimer.Call(hwnd, 1, 5000, 0)

	var m msgT
	for {
		r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
	return 0
}

// closeUIWindows closes the window and the panel when the tray application exits.
func closeUIWindows() {
	cls := u16(uiClass)
	for _, t := range []string{uiTitleMain, uiTitlePanel} {
		if h, _, _ := pFindWindow.Call(uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(u16(t)))); h != 0 {
			pPostMessage.Call(h, wmClose, 0, 0)
		}
	}
}
