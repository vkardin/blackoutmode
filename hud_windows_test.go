//go:build windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// demoGame shows about 60 pictures a second through Direct3D 11.
func demoGame() {
	inst, _, _ := pGetModuleHandle.Call(0)
	cls := u16("DemoGame")
	wc := wndClassEx{WndProc: syscall.NewCallback(widgetProc), Instance: inst, ClassName: cls}
	wc.Size = uint32(unsafe.Sizeof(wc))
	pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))
	hwnd, _, _ := pCreateWindowEx.Call(0, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(cls)), 0x90000000,
		0, 0, 900, 500, 0, 0, inst, 0)
	pSetForegroundWindow.Call(hwnd)
	desc := struct {
		W, H, Num, Den, Format, Order, Scaling, Samples, Quality, Usage, Buffers uint32
		Window                                                                   uintptr
		Windowed, Effect, Flags                                                  uint32
	}{W: 900, H: 500, Format: 28, Samples: 1, Usage: 0x20, Buffers: 2, Window: hwnd, Windowed: 1, Effect: 4}
	var swap, dev, ctx unsafe.Pointer
	r, _, _ := syscall.NewLazyDLL("d3d11.dll").NewProc("D3D11CreateDeviceAndSwapChain").Call(0, 5, 0, 0, 0, 0, 7,
		uintptr(unsafe.Pointer(&desc)), uintptr(unsafe.Pointer(&swap)), uintptr(unsafe.Pointer(&dev)), 0, uintptr(unsafe.Pointer(&ctx)))
	if swap == nil {
		println("no swap chain", r)
		os.Exit(3)
	}
	present := (*(**[9]uintptr)(swap))[8]
	peek := user32.NewProc("PeekMessageW")
	next := time.Now()
	for end := next.Add(40 * time.Second); time.Now().Before(end); {
		var m msgT
		for {
			if r, _, _ := peek.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, 1); r == 0 {
				break
			}
			pDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
		}
		syscall.SyscallN(present, uintptr(swap), 0, 1) // a test call, must not be counted
		syscall.SyscallN(present, uintptr(swap), 0, 0)
		next = next.Add(time.Second / 60)
		time.Sleep(time.Until(next))
	}
}

// The overlay over a real picture: BM_HUD=folder go test -run Overlay .
// Needs administrator rights.
func TestOverlay(t *testing.T) {
	runtime.LockOSThread() // windows belong to their thread
	defer runtime.UnlockOSThread()
	if os.Getenv("BM_DEMO") != "" {
		demoGame()
		return
	}
	dir := os.Getenv("BM_HUD")
	if dir == "" {
		t.Skip("BM_HUD is not set")
	}
	os.MkdirAll(dir, 0o755)
	game := exec.Command(os.Args[0], "-test.run=TestOverlay")
	game.Env = append(os.Environ(), "BM_DEMO=1")
	game.Stderr = os.Stderr
	if err := game.Start(); err != nil {
		t.Fatal(err)
	}
	defer game.Process.Kill()
	time.Sleep(3 * time.Second)

	pSetDpiAwarenessCtx.Call(^uintptr(3))
	a := &app{cfg: DefaultConfig(), prevAC: -1, jobs: make(chan func(), 16)}
	a.logf, _ = os.Create(filepath.Join(dir, "overlay.txt"))
	defer a.logf.Close()
	theApp = a
	inst, _, _ := pGetModuleHandle.Call(0)
	cls := u16("OverlayTest")
	wc := wndClassEx{WndProc: syscall.NewCallback(wndProc), Instance: inst, ClassName: cls}
	wc.Size = uint32(unsafe.Sizeof(wc))
	pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))
	a.hwnd, _, _ = pCreateWindowEx.Call(0, uintptr(unsafe.Pointer(cls)), 0, 0, 0, 0, 0, 0, 0, 0, inst, 0)
	a.createWidget(inst)

	peek := user32.NewProc("PeekMessageW")
	pump := func(d time.Duration) {
		for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			var m msgT
			for {
				if r, _, _ := peek.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, 1); r == 0 {
					break
				}
				pDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
			}
		}
	}
	a.track = &tracked{Kind: modeGame, PID: uint32(game.Process.Pid)}
	for run := 1; run <= 2; run++ { // the second run takes the frame session over
		a.track.Manual = run == 2
		a.hudSync()
		pump(7 * time.Second)
		a.log("run %d: front=%d game=%d shown=%v %s", run, foregroundPID(), game.Process.Pid, a.hudShown, a.hudKey)
		fps := 0
		for _, c := range strings.TrimPrefix(a.hudKey, "[{FPS ") {
			if c < '0' || c > '9' {
				break
			}
			fps = fps*10 + int(c-'0')
		}
		if !a.hudShown || fps < 50 || fps > 66 {
			t.Errorf("run %d: shown=%v, %s", run, a.hudShown, a.hudKey)
		}
		if run == 1 {
			out, err := exec.Command("powershell", "-NoProfile", "-Command", `Add-Type -AssemblyName System.Windows.Forms,System.Drawing;`+
				`$i=New-Object System.Drawing.Bitmap 900,500;[System.Drawing.Graphics]::FromImage($i).CopyFromScreen(0,0,0,0,$i.Size);$i.Save('`+
				filepath.Join(dir, "overlay.png")+`')`).CombinedOutput()
			a.log("picture: %v %s", err, out)
		}
		tr := a.track
		a.track = nil
		a.hudSync()
		if a.hudShown {
			t.Error("the overlay stays after the game")
		}
		a.track = tr
	}
	a.track = nil
	a.hudSync()
	select {
	case <-a.hudDone:
	case <-time.After(5 * time.Second):
		t.Error("the overlay did not let go")
	}
	a.drain()
	if out, err := exec.Command("logman", "query", framesSession, "-ets").CombinedOutput(); err == nil {
		t.Errorf("the frame session is still there: %s", out)
	}
	// the same reading on counters every Windows has
	for path, ok := range map[string]func(float64) bool{
		`\System\Processes`:                   func(v float64) bool { return v > 20 && v < 5000 },
		`\Processor(_Total)\% Processor Time`: func(v float64) bool { return v >= 0 && v <= 100 },
	} {
		m, code := openCPUMeter(path)
		time.Sleep(time.Second)
		v, c := m.value()
		m.close()
		a.log("counter %s: %v (%#x %#x)", path, v, code, c)
		if code != 0 || c != 0 || !ok(v) {
			t.Errorf("counter %s: %v (%#x %#x)", path, v, code, c)
		}
	}
	var s steamWatch
	a.log("steam: %v, folder %q", s.shows(), steamDir())
}
