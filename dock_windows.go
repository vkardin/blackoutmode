//go:build windows

package main

import (
	"errors"
	"fmt"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// DEVPKEY_Device_InLocalMachineContainer: the device is a part of the computer
var keyInMachine = windows.DEVPROPKEY{FmtID: windows.DEVPROPGUID{Data1: 0x8c7ed206, Data2: 0x3f8a, Data3: 0x4827, Data4: [8]byte{0xb3, 0xab, 0xae, 0x9e, 0x1f, 0xae, 0xfc, 0x6c}}, PID: 4}

func devInMachine(set windows.DevInfo, d *windows.DevInfoData) int {
	var typ, need uint32
	var buf [8]byte
	r, _, _ := pSetupDiGetDevPropW.Call(uintptr(set), uintptr(unsafe.Pointer(d)), uintptr(unsafe.Pointer(&keyInMachine)),
		uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), uintptr(unsafe.Pointer(&need)), 0)
	if r == 0 || typ != 0x11 || need < 1 { // DEVPROP_TYPE_BOOLEAN
		return -1
	}
	if buf[0] != 0 {
		return 1
	}
	return 0
}

// usbHubsNow lists the external USB hubs that are connected.
func usbHubsNow() []usbHub {
	var hubs []usbHub
	devNames(nil, "USB", windows.DIGCF_ALLCLASSES|windows.DIGCF_PRESENT, func(set windows.DevInfo, d *windows.DevInfoData, _ string) {
		id, err := set.DeviceInstanceID(d)
		if err != nil {
			return
		}
		var compat []string
		if v, err := set.DeviceRegistryProperty(d, windows.SPDRP_COMPATIBLEIDS); err == nil {
			compat, _ = v.([]string)
		}
		service := ""
		if v, err := set.DeviceRegistryProperty(d, windows.SPDRP_SERVICE); err == nil {
			service, _ = v.(string)
		}
		removal := 0
		if v, err := set.DeviceRegistryProperty(d, windows.SPDRP_REMOVAL_POLICY); err == nil {
			if n, ok := v.(uint32); ok {
				removal = int(n)
			}
		}
		if h, ok := ParseHub(id, compat, service, removal, devInMachine(set, d)); ok {
			hubs = append(hubs, h)
		}
	})
	return hubs
}

// dockScan looks which hubs are connected. The device list is read only
// when Windows said that it has changed, and once a minute to be sure. A
// change counts after two equal answers: a dock shows its parts one by one.
func (a *app) dockScan() {
	if !a.dockDue && a.dockSeen && a.ticks%12 != 7 {
		return
	}
	a.hubs = SkipHubs(usbHubsNow(), a.st.DockIgnore)
	d := DockOf(a.hubs)
	switch {
	case !a.dockSeen:
		a.dockSeen = true
	case d == a.dock:
		a.dockDue, a.dockNext = false, d
		return
	case d != a.dockNext:
		a.dockDue, a.dockNext = true, d
		return
	}
	a.dockDue, a.dockNext, a.dock = false, d, d
	w, measured := DockWatts(a.st.Docks, d)
	a.log("usb hubs: %q, about %.1f W, measured=%v", d.Key, w, measured)
	// what was measured with other things connected says nothing about now
	a.draws, a.drawsLong = nil, nil
}

// dockWatts is the draw of the dock that is connected now.
func (a *app) dockWatts() float64 {
	w, _ := DockWatts(a.st.Docks, a.dock)
	return w
}

// withDock corrects a remembered draw for the dock that is connected now.
func (a *app) withDock(key string, w float64) float64 {
	return AdjustDraw(w, a.st.DrawDocks[key], a.dockWatts(), func(k string) float64 {
		v, _ := DockWatts(a.st.Docks, dockInfo{Key: k, Super: true})
		return v
	})
}

func (a *app) learnShare(key string) {
	if a.st.DrawDocks == nil {
		a.st.DrawDocks = map[string]map[string]float64{}
	}
	a.st.DrawDocks[key] = LearnShare(a.st.DrawDocks[key], a.dock.Key)
}

// lastShare marks the draw of the last minute on battery.
const lastShare = "last"

// dockGain is how many hours the charge gains without the dock, 0 while it
// is not known or the laptop is on the grid.
func (a *app) dockGain() float64 {
	if a.dock.Key == "" || a.onAC() && a.st.Mode != modeBlackout {
		return 0
	}
	wh, w := a.energyLeft()
	return HoursGained(wh, w, a.dockWatts())
}

// dockText is "≈2 Вт, без него +45 мин".
func (a *app) dockText() string {
	if a.dock.Key == "" {
		return ""
	}
	s := fmt.Sprintf("≈%.1f Вт", a.dockWatts())
	if g := a.dockGain(); g >= 1.0/12 {
		s += ", без него +" + FmtDur(g)
	}
	return s
}

// dockAdvice tells once in an outage what the hub costs, when it is worth it.
func (a *app) dockAdvice() {
	if !a.cfg.HubTip || a.st.Mode != modeBlackout || a.st.OutageStart == "" || a.dockTold == a.st.OutageStart || a.dockRun != nil {
		return
	}
	if t, err := time.Parse(time.RFC3339, a.st.OutageStart); err != nil || time.Since(t) < 2*time.Minute {
		return // the draw has not settled yet
	}
	g := a.dockGain()
	if g < 0.25 {
		return
	}
	a.dockTold = a.st.OutageStart
	_, measured := DockWatts(a.st.Docks, a.dock)
	msg := fmt.Sprintf("Он тратит около %.1f Вт. Без него заряда хватит примерно на %s дольше.", a.dockWatts(), FmtDur(g))
	if !measured {
		msg += " Это средняя цифра для таких хабов, точную даст замер в окне программы."
	}
	a.balloon("Подключён USB-хаб", msg, false)
}

type dockView struct {
	On       bool    `json:"on"`
	Watts    float64 `json:"watts"`
	Measured bool    `json:"measured"`
	Gain     float64 `json:"gain"` // hours
	Phase    int     `json:"phase"`
	Left     int     `json:"left"` // seconds
	Err      string  `json:"err,omitempty"`
}

func (a *app) dockNow() dockView {
	v := dockView{On: a.dock.Key != "", Gain: a.dockGain(), Err: a.dockErr}
	v.Watts, v.Measured = DockWatts(a.st.Docks, a.dock)
	if r := a.dockRun; r != nil {
		v.On, v.Phase, v.Left = true, r.Phase, r.SecondsLeft()
	}
	return v
}

func (a *app) dockStart() error {
	switch {
	case a.dockRun != nil || a.meas != nil:
		return errors.New("busy")
	case a.dock.Key == "":
		return errors.New("nodock")
	case !a.batOK || a.onAC():
		return errors.New("needbattery")
	case a.track != nil:
		return errors.New("needidle")
	}
	a.dockErr = ""
	a.dockRun = &dockRun{Key: a.dock.Key, Phase: 1}
	a.dockMode = a.st.Mode
	a.log("hub measurement started: %q", a.dock.Key)
	return nil
}

func (a *app) dockStop(why string) {
	if a.dockRun == nil {
		return
	}
	a.dockRun = nil
	a.log("hub measurement ended: %s", why)
}

func (a *app) dockTick(rate float64) {
	r := a.dockRun
	if r == nil {
		return
	}
	if a.onAC() || a.track != nil || a.st.Mode != a.dockMode {
		a.dockErr = "dockmoved"
		a.dockStop("the charger, the mode or a game got in the way")
		return
	}
	w := 0.0
	if rate < -0.5 && rate > -300 {
		w = -rate
	}
	was := r.Phase
	r.Step(w, a.dock.Key)
	switch {
	case r.Err != "":
		a.dockErr = r.Err
		a.dockStop(fmt.Sprintf("%s, with %.1f W, without %.1f W", r.Err, r.A, r.B))
		a.balloon("Замер хаба не получился", "Открой окно программы: там написано, почему.", false)
	case r.Done:
		if a.st.Docks == nil {
			a.st.Docks = map[string]dockSaved{}
		}
		a.st.Docks[r.Key] = dockSaved{Watts: r.Watts, At: time.Now().Format(time.RFC3339)}
		a.dockStop(fmt.Sprintf("%.1f W", r.Watts))
		a.saveState()
		a.balloon("Хаб замерен", fmt.Sprintf("Он тратит %.1f Вт. Прогноз теперь учитывает это.", r.Watts), false)
	case was != r.Phase && r.Phase == 2:
		a.balloon("Отключи USB-хаб", "Замер с хабом готов. Теперь вынь его из ноутбука.", false)
	case was != r.Phase && r.Phase == 4:
		a.balloon("Подключи USB-хаб обратно", "Осталось проверить, что ноутбук работал ровно.", false)
	}
}
