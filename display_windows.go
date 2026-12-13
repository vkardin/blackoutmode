package main

import (
	"syscall"
	"unsafe"
)

// Refresh rate of every screen on the desktop, not only the main one. With
// an external monitor set as the main display the old code changed nothing
// on the laptop panel; and Windows (or the graphics driver after the NVIDIA
// card wakes up) sometimes puts 165 Hz back on its own.

var pEnumDisplayDevices = user32.NewProc("EnumDisplayDevicesW")

type displayDevice struct {
	Cb           uint32
	DeviceName   [32]uint16
	DeviceString [128]uint16
	StateFlags   uint32
	DeviceID     [128]uint16
	DeviceKey    [128]uint16
}

const ddAttachedToDesktop = 0x1

type screen struct {
	Name string // \\.\DISPLAY1
	Mode devMode
}

// screens lists the displays that are part of the desktop with their current mode.
func screens() []screen {
	var out []screen
	for i := uintptr(0); i < 16; i++ {
		var dd displayDevice
		dd.Cb = uint32(unsafe.Sizeof(dd))
		if r, _, _ := pEnumDisplayDevices.Call(0, i, uintptr(unsafe.Pointer(&dd)), 0); r == 0 {
			break
		}
		if dd.StateFlags&ddAttachedToDesktop == 0 {
			continue
		}
		var dm devMode
		dm.Size = uint16(unsafe.Sizeof(dm))
		if r, _, _ := pEnumDisplaySettings.Call(uintptr(unsafe.Pointer(&dd.DeviceName[0])), 0xFFFFFFFF, uintptr(unsafe.Pointer(&dm))); r == 0 {
			continue
		}
		out = append(out, screen{Name: syscall.UTF16ToString(dd.DeviceName[:]), Mode: dm})
	}
	return out
}

// screenHas reports whether a display offers this frequency at its current resolution.
func screenHas(name string, cur devMode, hz uint32) bool {
	n := u16(name)
	for i := uintptr(0); i < 4000; i++ {
		var dm devMode
		dm.Size = uint16(unsafe.Sizeof(dm))
		if r, _, _ := pEnumDisplaySettings.Call(uintptr(unsafe.Pointer(n)), i, uintptr(unsafe.Pointer(&dm))); r == 0 {
			break
		}
		if dm.PelsWidth == cur.PelsWidth && dm.PelsHeight == cur.PelsHeight &&
			dm.BitsPerPel == cur.BitsPerPel && dm.Frequency == hz {
			return true
		}
	}
	return false
}

// screenSet switches one display to a frequency and keeps it after a restart.
func screenSet(name string, hz uint32) bool {
	for _, s := range screens() {
		if s.Name != name {
			continue
		}
		dm := s.Mode
		dm.Frequency = hz
		dm.Fields = 0x40000 | 0x80000 | 0x100000 | 0x400000 // bpp, width, height, frequency
		r, _, _ := pChangeDisplayEx.Call(uintptr(unsafe.Pointer(u16(name))), uintptr(unsafe.Pointer(&dm)), 0, 1, 0)
		return int32(r) == 0
	}
	return false
}

// anyScreenLowers reports whether some display can go down to hz (for the
// "this laptop" card in the window).
func anyScreenLowers(hz uint32, saved map[string]uint32) bool {
	for _, s := range screens() {
		if (s.Mode.Frequency > hz || saved[s.Name] > hz) && screenHas(s.Name, s.Mode, hz) {
			return true
		}
	}
	return false
}

// refreshApply lowers every display that runs above the wanted frequency.
// The first frequency seen on a display is remembered, so a display that
// Windows has put back up is lowered again without losing the user's own.
func (a *app) refreshApply(why string) {
	if !a.cfg.SetRefresh {
		return
	}
	want := uint32(a.cfg.RefreshHz)
	for _, s := range screens() {
		if s.Mode.Frequency <= want || !screenHas(s.Name, s.Mode, want) {
			continue
		}
		prev, known := a.st.RefreshPrevs[s.Name]
		if known && a.refreshFights[s.Name] >= 5 {
			continue // the user keeps raising it by hand: leave it
		}
		ok := screenSet(s.Name, want)
		if ok {
			if !known {
				prev = s.Mode.Frequency
				if a.st.RefreshPrevs == nil {
					a.st.RefreshPrevs = map[string]uint32{}
				}
				a.st.RefreshPrevs[s.Name] = prev
			} else {
				if a.refreshFights == nil {
					a.refreshFights = map[string]int{}
				}
				a.refreshFights[s.Name]++
			}
			a.saveState()
		}
		a.log("refresh rate (%s) %s: %d -> %d Hz, ok=%v", s.Name, why, s.Mode.Frequency, want, ok)
	}
}

// refreshRestore gives every changed display its frequency back.
func (a *app) refreshRestore() {
	for name, hz := range a.st.RefreshPrevs {
		ok := screenSet(name, hz)
		a.log("refresh rate (%s) restored to %d Hz ok=%v", name, hz, ok)
	}
	if a.st.RefreshSaved { // left by 3.0.0 and older: the main display
		ok := setRefresh(a.st.RefreshPrev)
		a.log("refresh rate restored to %d Hz ok=%v", a.st.RefreshPrev, ok)
	}
	a.st.RefreshPrevs, a.st.RefreshSaved, a.refreshFights = nil, false, nil
}
