//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	pMonitorFromWindow = user32.NewProc("MonitorFromWindow")
	pGetMonitorInfo    = user32.NewProc("GetMonitorInfoW")
	pGetSystemTimes    = kernel32.NewProc("GetSystemTimes")

	pdh                = syscall.NewLazyDLL("pdh.dll")
	pPdhOpenQuery      = pdh.NewProc("PdhOpenQueryW")
	pPdhAddEnglish     = pdh.NewProc("PdhAddEnglishCounterW")
	pPdhCollect        = pdh.NewProc("PdhCollectQueryData")
	pPdhFormattedValue = pdh.NewProc("PdhGetFormattedCounterValue")
	pPdhCloseQuery     = pdh.NewProc("PdhCloseQuery")
	nvml               = syscall.NewLazyDLL(filepath.Join(os.Getenv("SystemRoot"), "System32", "nvml.dll"))
	pNvmlInit          = nvml.NewProc("nvmlInit_v2")
	pNvmlShutdown      = nvml.NewProc("nvmlShutdown")
	pNvmlHandle        = nvml.NewProc("nvmlDeviceGetHandleByIndex_v2")
	pNvmlPower         = nvml.NewProc("nvmlDeviceGetPowerUsage")
	pNvmlTemp          = nvml.NewProc("nvmlDeviceGetTemperature")
	pNvmlLoad          = nvml.NewProc("nvmlDeviceGetUtilizationRates")
)

// ---------------------------------------------------------------- meters

// cpuMeter reads the power meter of the processor, which Windows 11 and
// late Windows 10 offer to every program, and the processor load.
type cpuMeter struct {
	query, counter uintptr
	idle, total    int64
}

const cpuPowerPath = `\Energy Meter(RAPL_Package0_PKG)\Power`

func openCPUMeter(path string) (*cpuMeter, uintptr) {
	m := &cpuMeter{}
	m.load()
	if r, _, _ := pPdhOpenQuery.Call(0, 0, uintptr(unsafe.Pointer(&m.query))); r != 0 {
		m.query = 0
		return m, r
	}
	r, _, _ := pPdhAddEnglish.Call(m.query, uintptr(unsafe.Pointer(u16(path))), 0,
		uintptr(unsafe.Pointer(&m.counter)))
	if r != 0 {
		m.close()
		return m, r
	}
	pPdhCollect.Call(m.query)
	return m, 0
}

func (m *cpuMeter) close() {
	if m.query != 0 {
		pPdhCloseQuery.Call(m.query)
		m.query = 0
	}
}

func (m *cpuMeter) watts() float64 {
	if v, code := m.value(); code == 0 {
		if w := v / 1000; w > 0.3 && w < 400 { // the counter is in milliwatts
			return w
		}
	}
	return 0
}

// value is the plain figure of the counter, with the error of the system.
func (m *cpuMeter) value() (float64, uintptr) {
	if m.query == 0 {
		return 0, 1
	}
	if r, _, _ := pPdhCollect.Call(m.query); r != 0 {
		return 0, r
	}
	var v struct {
		Status uint32
		Value  float64
	}
	if r, _, _ := pPdhFormattedValue.Call(m.counter, 0x200, 0, uintptr(unsafe.Pointer(&v))); r != 0 {
		return 0, r
	}
	if v.Status > 1 {
		return 0, uintptr(v.Status)
	}
	return v.Value, 0
}

func (m *cpuMeter) load() float64 {
	var idle, kernel, user int64 // the kernel time includes the idle time
	if r, _, _ := pGetSystemTimes.Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kernel)),
		uintptr(unsafe.Pointer(&user))); r == 0 {
		return -1
	}
	total := kernel + user
	di, dt := idle-m.idle, total-m.total
	m.idle, m.total = idle, total
	if dt <= 0 {
		return -1
	}
	return min(100, max(0, 100*(1-float64(di)/float64(dt))))
}

// gpuMeter asks the NVIDIA driver directly. The question keeps the card
// awake, so the meter is only open while a game runs on the charger.
type gpuMeter struct{ dev uintptr }

func openGPUMeter() *gpuMeter {
	for _, p := range []*syscall.LazyProc{pNvmlInit, pNvmlShutdown, pNvmlHandle, pNvmlPower, pNvmlTemp, pNvmlLoad} {
		if p.Find() != nil {
			return nil
		}
	}
	if r, _, _ := pNvmlInit.Call(); r != 0 {
		return nil
	}
	g := &gpuMeter{}
	if r, _, _ := pNvmlHandle.Call(0, uintptr(unsafe.Pointer(&g.dev))); r != 0 {
		pNvmlShutdown.Call()
		return nil
	}
	return g
}

func (g *gpuMeter) read(s *hudSample) {
	var mw, temp uint32
	var load struct{ GPU, Mem uint32 }
	if r, _, _ := pNvmlPower.Call(g.dev, uintptr(unsafe.Pointer(&mw))); r == 0 && mw < 400_000 {
		s.GPUW = float64(mw) / 1000
	}
	if r, _, _ := pNvmlTemp.Call(g.dev, 0, uintptr(unsafe.Pointer(&temp))); r == 0 && temp < 150 {
		s.GPUTemp = int(temp)
	}
	if r, _, _ := pNvmlLoad.Call(g.dev, uintptr(unsafe.Pointer(&load))); r == 0 && load.GPU <= 100 {
		s.GPULoad = float64(load.GPU)
	}
}

// ---------------------------------------------------------------- Steam

func steamDir() string {
	var h windows.Handle
	if windows.RegOpenKeyEx(windows.HKEY_CURRENT_USER, u16(`Software\Valve\Steam`), 0, windows.KEY_QUERY_VALUE, &h) != nil {
		return ""
	}
	defer windows.RegCloseKey(h)
	var buf [600]uint16
	n, typ := uint32(len(buf)*2-2), uint32(0)
	if windows.RegQueryValueEx(h, u16("SteamPath"), nil, &typ, (*byte)(unsafe.Pointer(&buf[0])), &n) != nil || typ != windows.REG_SZ {
		return ""
	}
	return filepath.FromSlash(windows.UTF16ToString(buf[:]))
}

// steamWatch knows whether Steam draws its own performance monitor: its
// overlay is in a game now and the monitor is switched on in its settings.
type steamWatch struct {
	path string
	mod  time.Time
	on   bool
}

func (w *steamWatch) shows() bool {
	overlay := false
	for _, p := range listProcs() {
		overlay = overlay || p.Name == "gameoverlayui" || p.Name == "gameoverlayui64"
	}
	if !overlay {
		return false
	}
	dir := steamDir()
	if dir == "" {
		return false
	}
	// the account used last is the one whose settings changed last
	var path string
	var mod time.Time
	files, _ := filepath.Glob(filepath.Join(dir, "userdata", "*", "config", "localconfig.vdf"))
	for _, f := range files {
		if st, err := os.Stat(f); err == nil && st.ModTime().After(mod) {
			path, mod = f, st.ModTime()
		}
	}
	if path != w.path || !mod.Equal(w.mod) {
		data, err := os.ReadFile(path)
		if err != nil {
			return w.on
		}
		w.path, w.mod, w.on = path, mod, SteamShowsFPS(string(data))
	}
	return w.on
}

// ---------------------------------------------------------------- the overlay

// hudRun reads the figures once a second while a game is on.
type hudRun struct {
	quit   chan struct{}
	pid    uint32 // the game; 0 when the profile was chosen by hand
	always atomic.Bool
	hubW   float64
	cfg    Config
}

// hudSync starts and stops the overlay together with the game mode.
func (a *app) hudSync() {
	want := !a.closing && a.hudWin != 0 && a.track != nil && a.track.Kind == modeGame && a.cfg.Hud != "off"
	if a.hud != nil && (!want || a.hud.pid != a.track.PID) {
		close(a.hud.quit)
		a.hud = nil
		a.hudHide()
	}
	if !want {
		return
	}
	if a.hud == nil {
		a.hud = &hudRun{quit: make(chan struct{}), pid: a.track.PID, cfg: a.cfg, hubW: a.dockWatts()}
		a.hud.always.Store(a.cfg.Hud == "on")
		prev := a.hudDone
		a.hudDone = make(chan struct{})
		go a.hudLoop(a.hud, prev, a.hudDone)
		return
	}
	a.hud.always.Store(a.cfg.Hud == "on")
}

func (a *app) hudHide() {
	if a.hudShown {
		pShowWindow.Call(a.hudWin, 0)
		a.hudShown = false
	}
	a.hudKey = ""
}

// isGame tells whether the window in front belongs to the game. A launcher
// may have started it as another program.
func (r *hudRun) isGame(front uint32) bool {
	return front != 0 && front != uint32(os.Getpid()) && (r.pid == 0 || front == r.pid || IsGamePath(procPath(front), r.cfg))
}

func (a *app) hudLoop(r *hudRun, prev, done chan struct{}) {
	defer close(done)
	if prev != nil {
		<-prev // the frame session has one name, the previous run has to let it go
	}
	say := func(format string, args ...any) { a.post(func() { a.log(format, args...) }) }
	cpu, code := openCPUMeter(cpuPowerPath)
	defer cpu.close()
	gpu := openGPUMeter()
	if gpu != nil {
		defer pNvmlShutdown.Call()
	}
	say("overlay: processor meter=%v (%#x), NVIDIA meter=%v", code == 0, code, gpu != nil)
	frames, err := startFrames()
	if err != nil {
		say("overlay: frames cannot be counted: %v", err)
	} else {
		defer frames.stop()
	}

	var steam steamWatch
	steamOn, told, source := false, false, -2
	var sum, peak float64
	n := 0
	defer func() {
		if n > 0 {
			say("overlay: the laptop took about %.0f W on average, %.0f W at most", sum/float64(n), peak)
		}
	}()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for i := 0; ; i++ {
		select {
		case <-r.quit:
			return
		case <-tick.C:
		}
		if i%5 == 0 {
			if on := steam.shows(); on != steamOn {
				steamOn = on
				say("overlay: Steam shows its own monitor: %v", on)
			}
		}
		front := foregroundPID()
		if (steamOn && !r.always.Load()) || !r.isGame(front) {
			a.post(func() {
				if a.hud == r {
					a.hudHide()
				}
			})
			continue
		}
		if !told {
			told = true
			v, c := cpu.value()
			say("overlay: processor meter says %.0f mW (%#x)", v, c)
		}
		s := hudSample{FPS: -1, CPULoad: cpu.load(), CPUW: cpu.watts(), GPULoad: -1}
		if frames != nil {
			var from int
			s.FPS, from = frames.rate(front)
			if from != source && from >= 0 {
				source = from
				say("overlay: frames of pid %d come from source %d", front, from)
			}
		}
		if gpu != nil {
			gpu.read(&s)
		}
		charge := 0.0
		if b, ok := readBattery(); ok && b.BatteryPresent != 0 && b.AcOnLine != 0 {
			if w := float64(b.Rate) / 1000; w > 0 && w < 300 {
				charge = w
			} else if w < 0 && w > -300 {
				s.HelpW = -w
			}
		}
		if s.TotalW = TotalWatts(s.CPUW, s.GPUW, charge, r.hubW); s.TotalW > 0 {
			sum, peak, n = sum+s.TotalW, max(peak, s.TotalW), n+1
		}
		a.post(func() {
			if a.hud == r && !a.closing {
				a.hudShow(HudView(s, a.cfg.HudShow, a.cfg.ChargerW))
			}
		})
	}
}

func (a *app) hudShow(cells []hudCell) {
	if len(cells) == 0 {
		a.hudHide()
		return
	}
	scr := frontScreen()
	key := fmt.Sprintf("%v|%v|%s|%d|%d|%d|%v", cells, scr, a.cfg.HudCorner, a.cfg.HudOpacity, a.cfg.HudBg, a.cfg.HudScale, a.widgetKey != "")
	if key != a.hudKey && a.drawHud(cells, scr) {
		a.hudKey = key
	}
	if !a.hudShown {
		pShowWindow.Call(a.hudWin, 4)
		a.hudShown = true
	}
	pSetWindowPos.Call(a.hudWin, ^uintptr(0), 0, 0, 0, 0, 0x0001|0x0002|0x0010)
}

// frontScreen is the display the game is on, all of it.
func frontScreen() rect {
	hwnd, _, _ := pGetForegroundWindow.Call()
	mi := struct {
		Size          uint32
		Monitor, Work rect
		Flags         uint32
	}{}
	mi.Size = uint32(unsafe.Sizeof(mi))
	m, _, _ := pMonitorFromWindow.Call(hwnd, 1)
	if r, _, _ := pGetMonitorInfo.Call(m, uintptr(unsafe.Pointer(&mi))); r == 0 {
		cx, _, _ := pGetSystemMetrics.Call(0)
		cy, _, _ := pGetSystemMetrics.Call(1)
		return rect{0, 0, int32(cx), int32(cy)}
	}
	return mi.Monitor
}

// drawHud draws one short line: captions in grey, figures in white.
func (a *app) drawHud(cells []hudCell, scr rect) bool {
	k := float64(clamp(a.cfg.HudScale, 60, 200)) / 100 * float64(systemDPI()) / 96
	sc := func(f float64) int { return int(f*k + 0.5) }
	dc, _, _ := pCreateCompatDC.Call(0)
	if dc == 0 {
		return false
	}
	defer pDeleteDC.Call(dc)
	fLab, fVal := newWFont(dc, sc(10.5), 400), newWFont(dc, sc(12.5), 600)
	defer pDeleteObject.Call(fLab.h)
	defer pDeleteObject.Call(fVal.h)
	old, _, _ := pSelectObject.Call(dc, fVal.h)
	defer pSelectObject.Call(dc, old)
	width := func(f *wFont, s string) int {
		pSelectObject.Call(dc, f.h)
		w, _ := textSize(dc, s)
		return w
	}
	padX, padY := sc(6), sc(2)
	x, y := padX, padY+fVal.asc
	var items []wItem
	for i, c := range cells {
		if i > 0 {
			x += sc(12)
		}
		items = append(items, wItem{f: &fLab, s: c.Label, x: x, y: y, color: wGrey})
		x += width(&fLab, c.Label) + sc(4)
		items = append(items, wItem{f: &fVal, s: c.Value, x: x, y: y, color: c.Color})
		x += width(&fVal, c.Value)
	}
	w, h := x+padX, y+fVal.desc+padY
	if w > 4000 || h > 400 {
		return false
	}
	corner := a.cfg.HudCorner
	if a.widgetKey != "" && corner == a.cfg.WidgetCorner { // the battery widget stands there
		corner = map[string]string{"tl": "tr", "tr": "tl", "bl": "br", "br": "bl"}[corner]
	}
	const mg = int32(hudGap)
	pos := point{scr.Left + mg, scr.Top + mg}
	if corner == "tr" || corner == "br" {
		pos.X = scr.Right - mg - int32(w)
	}
	if corner == "bl" || corner == "br" {
		pos.Y = scr.Bottom - mg - int32(h)
	}
	opacity := clamp(a.cfg.HudOpacity, 20, 100)
	return paintLayered(a.hudWin, dc, w, h, items, width, widgetScene{Radius: float64(sc(4)), BgA: HudBgAlpha(a.cfg.HudBg, opacity), Halo: float64(sc(1.5))},
		pos, byte(opacity*255/100), a)
}
