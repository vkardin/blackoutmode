package main

import "unsafe"

// The setting "Leave touchpad on when a mouse is connected" of Windows
// Precision Touchpad. With it off, Windows itself silences the touchpad
// while an external mouse is plugged in and wakes it up when the mouse is
// gone, so there is no device to find and nothing to switch off by hand.
const (
	touchpadKey = `Software\Microsoft\Windows\CurrentVersion\PrecisionTouchPad`
	touchpadVal = "LeaveOnWithMouse"

	keyQueryValue = 0x0001
	keySetValue   = 0x0002
	regDword      = 4
)

func openTouchpadKey() (uintptr, bool) {
	var h uintptr
	r, _, _ := pRegCreateKeyEx.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(u16(touchpadKey))), 0, 0, 0,
		keyQueryValue|keySetValue, 0, uintptr(unsafe.Pointer(&h)), 0)
	return h, r == 0
}

// touchpadRead returns the stored value; had is false while the value has
// never been written, which Windows reads as "leave it on".
func touchpadRead() (val uint32, had, ok bool) {
	h, ok := openTouchpadKey()
	if !ok {
		return 0, false, false
	}
	defer pRegCloseKey.Call(h)
	var typ uint32
	size := uint32(4)
	r, _, _ := pRegQueryValueEx.Call(h, uintptr(unsafe.Pointer(u16(touchpadVal))), 0,
		uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&val)), uintptr(unsafe.Pointer(&size)))
	if r == 2 { // ERROR_FILE_NOT_FOUND
		return 0, false, true
	}
	if r != 0 || typ != regDword {
		return 0, false, false
	}
	return val, true, true
}

func touchpadWrite(v uint32) bool {
	h, ok := openTouchpadKey()
	if !ok {
		return false
	}
	defer pRegCloseKey.Call(h)
	r, _, _ := pRegSetValueEx.Call(h, uintptr(unsafe.Pointer(u16(touchpadVal))), 0, regDword,
		uintptr(unsafe.Pointer(&v)), 4)
	return r == 0
}

func touchpadDelete() bool {
	h, ok := openTouchpadKey()
	if !ok {
		return false
	}
	defer pRegCloseKey.Call(h)
	r, _, _ := pRegDeleteValue.Call(h, uintptr(unsafe.Pointer(u16(touchpadVal))))
	return r == 0 || r == 2
}

// ---------------------------------------------------------------- live switch
//
// The registry value above is read by Windows only when the Settings app
// writes it, so changing it by hand did nothing until the next sign-in. On
// Windows 11 the touchpad is switched for real through
// SPI_GET/SETTOUCHPADPARAMETERS, the same call the Settings app makes.

const (
	spiGetTouchpad = 0x00AE
	spiSetTouchpad = 0x00AF

	tpPresent  = 1 << 0
	tpMouse    = 1 << 2 // an external mouse is connected
	tpEnabled  = 1 << 3
	tpVersion1 = 1
)

type touchpadParams struct {
	Version     uint32
	MaxContacts uint32
	Legacy      uint32
	Flags       uint32 // touchpadPresent ... clickForceSupported
	Flags2      uint32 // allowActiveWhenMousePresent ... scrollDirectionReversed
	Sensitivity uint32
	CursorSpeed uint32
	Feedback    uint32
	ClickForce  uint32
	ZoneWidth   uint32
	ZoneHeight  uint32
}

func touchpadGet() (touchpadParams, bool) {
	p := touchpadParams{Version: tpVersion1}
	r, _, _ := pSysParamsInfo.Call(spiGetTouchpad, unsafe.Sizeof(p), uintptr(unsafe.Pointer(&p)), 0)
	return p, r != 0
}

func touchpadSetOn(on bool) bool {
	p, ok := touchpadGet()
	if !ok {
		return false
	}
	if on {
		p.Flags |= tpEnabled
	} else {
		p.Flags &^= tpEnabled
	}
	r, _, _ := pSysParamsInfo.Call(spiSetTouchpad, unsafe.Sizeof(p), uintptr(unsafe.Pointer(&p)), 3)
	if r == 0 {
		return false
	}
	q, ok := touchpadGet()
	return ok && (q.Flags&tpEnabled != 0) == on
}

// touchpadApply switches the touchpad off for the time of a game, but only
// while a mouse is connected, so the laptop never ends up without a pointer.
// What the user had is remembered in state.json and also comes back after a
// crash.
func (a *app) touchpadApply() {
	if !a.cfg.GameTouchpad || a.st.TouchpadSaved {
		return
	}
	if p, ok := touchpadGet(); ok && p.Flags&tpPresent != 0 {
		if p.Flags&tpMouse == 0 {
			a.log("touchpad: no mouse connected, left on")
			return
		}
		if p.Flags&tpEnabled == 0 {
			a.log("touchpad: already off")
			return
		}
		if !touchpadSetOn(false) {
			a.log("touchpad: could not switch it off")
			return
		}
		a.st.TouchpadSaved, a.st.TouchpadLive = true, true
		a.saveState()
		a.log("touchpad: off for the game (mouse connected)")
		return
	}
	// older Windows: the setting "leave on with a mouse"
	cur, had, ok := touchpadRead()
	if !ok {
		a.log("touchpad: the setting is not readable")
		return
	}
	if had && cur == 0 {
		a.log("touchpad: already switched off while a mouse is connected")
		return
	}
	if !touchpadWrite(0) {
		a.log("touchpad: could not change the setting")
		return
	}
	a.st.TouchpadSaved, a.st.TouchpadHad, a.st.TouchpadPrev = true, had, cur
	a.saveState()
	a.log("touchpad: leave on with mouse %d -> 0 (off only while a mouse is connected)", cur)
}

// touchpadWatch gives the touchpad back at once when the mouse is unplugged
// in the middle of a game.
func (a *app) touchpadWatch() {
	if !a.st.TouchpadSaved || !a.st.TouchpadLive {
		return
	}
	if p, ok := touchpadGet(); ok && p.Flags&tpMouse == 0 && p.Flags&tpEnabled == 0 {
		ok := touchpadSetOn(true)
		a.log("touchpad: mouse unplugged, back on ok=%v", ok)
		a.st.TouchpadSaved, a.st.TouchpadLive = false, false
		a.saveState()
	}
}

// touchpadRestore puts the user's own choice back.
func (a *app) touchpadRestore() {
	if !a.st.TouchpadSaved {
		return
	}
	a.st.TouchpadSaved = false
	ok := false
	switch {
	case a.st.TouchpadLive:
		ok = touchpadSetOn(true)
		a.st.TouchpadLive = false
	case a.st.TouchpadHad:
		ok = touchpadWrite(a.st.TouchpadPrev)
	default:
		ok = touchpadDelete()
	}
	a.saveState()
	a.log("touchpad restored: ok=%v", ok)
}
