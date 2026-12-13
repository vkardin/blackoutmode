//go:build windows

package main

import (
	"fmt"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Bluetooth headphones: without power Bluetooth is switched off to save
// energy, but not while headphones are connected and playing. The check
// goes through the device list of Windows directly, without PowerShell,
// so it costs next to nothing.

var pSetupDiGetDevPropW = windows.NewLazySystemDLL("setupapi.dll").NewProc("SetupDiGetDevicePropertyW")

var (
	guidBluetooth     = windows.GUID{Data1: 0xe0cbf06c, Data2: 0xcd8b, Data3: 0x4647, Data4: [8]byte{0xbb, 0x8a, 0x26, 0x3b, 0x43, 0xf0, 0xf9, 0x74}}
	guidAudioEndpoint = windows.GUID{Data1: 0xc166523c, Data2: 0xfe0c, Data3: 0x4a94, Data4: [8]byte{0xa5, 0x86, 0xf1, 0xa8, 0x0c, 0xfb, 0xbf, 0x3e}}
	// DEVPKEY_Bluetooth_Battery: the charge some headphones report
	keyBTBattery = windows.DEVPROPKEY{FmtID: windows.DEVPROPGUID{Data1: 0x104ea319, Data2: 0x6ee2, Data3: 0x4701, Data4: [8]byte{0xbd, 0x47, 0x8d, 0xdb, 0xf4, 0x25, 0xbb, 0xe5}}, PID: 2}
)

type audioCache struct {
	name string // connected Bluetooth headphones, empty when none
	bat  int    // their charge in per cent, -1 when they do not say
	at   time.Time
	kept bool // told the user that Bluetooth stays on for them
}

func devNames(guid *windows.GUID, enumerator string, flags windows.DIGCF, each func(set windows.DevInfo, d *windows.DevInfoData, name string)) {
	set, err := windows.SetupDiGetClassDevsEx(guid, enumerator, 0, flags, 0, "")
	if err != nil {
		return
	}
	defer set.Close()
	for i := 0; i < 512; i++ {
		d, err := set.EnumDeviceInfo(i)
		if err != nil {
			break
		}
		v, err := set.DeviceRegistryProperty(d, windows.SPDRP_FRIENDLYNAME)
		if err != nil {
			v, err = set.DeviceRegistryProperty(d, windows.SPDRP_DEVICEDESC)
		}
		if s, ok := v.(string); ok && err == nil && s != "" {
			each(set, d, s)
		}
	}
}

func devBattery(set windows.DevInfo, d *windows.DevInfoData) int {
	var typ uint32
	var buf [8]byte
	var need uint32
	r, _, _ := pSetupDiGetDevPropW.Call(uintptr(set), uintptr(unsafe.Pointer(d)), uintptr(unsafe.Pointer(&keyBTBattery)),
		uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), uintptr(unsafe.Pointer(&need)), 0)
	if r == 0 || typ != 0x3 || need < 1 { // DEVPROP_TYPE_BYTE
		return -1
	}
	return int(buf[0])
}

// btAudioNow finds Bluetooth headphones that are connected now: a sound
// output of Windows that carries the name of a paired Bluetooth device.
func btAudioNow() (string, int) {
	var paired []string
	devNames(&guidBluetooth, "", 0, func(_ windows.DevInfo, _ *windows.DevInfoData, name string) {
		if len([]rune(name)) >= 3 && !strings.Contains(strings.ToLower(name), "bluetooth") {
			paired = append(paired, name)
		}
	})
	if len(paired) == 0 {
		return "", -1
	}
	found := ""
	devNames(&guidAudioEndpoint, "", windows.DIGCF_PRESENT, func(_ windows.DevInfo, _ *windows.DevInfoData, name string) {
		low := strings.ToLower(name)
		for _, p := range paired {
			if found == "" && strings.Contains(low, strings.ToLower(p)) {
				found = p
			}
		}
	})
	if found == "" {
		return "", -1
	}
	bat := -1
	devNames(nil, "BTHENUM", windows.DIGCF_ALLCLASSES|windows.DIGCF_PRESENT, func(set windows.DevInfo, d *windows.DevInfoData, name string) {
		if bat < 0 && strings.Contains(strings.ToLower(name), strings.ToLower(found)) {
			if b := devBattery(set, d); b >= 0 && b <= 100 {
				bat = b
			}
		}
	})
	return found, bat
}

// audioNow is btAudioNow with a short memory.
func (a *app) audioNow() (string, int) {
	if time.Since(a.audio.at) > 30*time.Second {
		a.audio.name, a.audio.bat = btAudioNow()
		a.audio.at = time.Now()
	}
	return a.audio.name, a.audio.bat
}

// headphones is the line of the quick panel, empty when there are none.
func (a *app) headphones() string {
	name, bat := a.audioNow()
	if name == "" {
		return ""
	}
	if bat >= 0 {
		return fmt.Sprintf("%s · %d%%", name, bat)
	}
	return name
}

// keepBTForAudio says whether Bluetooth should stay on without power.
func (a *app) keepBTForAudio() bool {
	if !a.cfg.BTKeepAudio {
		return false
	}
	name, _ := a.audioNow()
	if name != "" && !a.audio.kept && a.st.Mode == modeBlackout {
		a.audio.kept = true
		a.log("bluetooth stays on: headphones %q are connected", name)
		a.balloon("Bluetooth оставлен включённым", "Подключены наушники "+name+". Выключу Bluetooth, когда они отключатся. Если звук рвётся, подключи наушники только к ноутбуку, без второго устройства.", false)
	}
	return name != ""
}
