//go:build windows

package main

import (
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

// Frames are counted from the events Windows itself writes when a program
// shows a picture. Nothing is put inside the game, so anti-cheat programs
// have nothing to object to. Reading the events needs administrator rights.

var (
	pStartTrace    = advapi32.NewProc("StartTraceW")
	pControlTrace  = advapi32.NewProc("ControlTraceW")
	pEnableTraceEx = advapi32.NewProc("EnableTraceEx2")
	pOpenTrace     = advapi32.NewProc("OpenTraceW")
	pProcessTrace  = advapi32.NewProc("ProcessTrace")
	pCloseTrace    = advapi32.NewProc("CloseTrace")
)

const framesSession = appName + "-frames"

type traceProps struct {
	BufferSize, ProviderID uint32 // WNODE_HEADER
	Context                uint64
	TimeStamp              int64
	GUID                   syscall.GUID
	ClientContext, Flags   uint32

	BufKB, MinBufs, MaxBufs, MaxFile, Mode, FlushSec, Enable uint32 // EVENT_TRACE_PROPERTIES
	Counters                                                 [7]uint32
	Thread                                                   uintptr
	LogOff, NameOff                                          uint32

	Name [64]uint16
}

func newTraceProps() *traceProps {
	p := &traceProps{Flags: 0x20000, ClientContext: 1, BufKB: 64, MinBufs: 4, MaxBufs: 32, Mode: 0x100, FlushSec: 1}
	p.BufferSize = uint32(unsafe.Sizeof(*p))
	p.NameOff = uint32(unsafe.Offsetof(p.Name))
	return p
}

type eventRecord struct {
	Size, Type, Flags, Property uint16
	Thread, PID                 uint32
	Time                        int64
	Provider                    syscall.GUID
	ID                          uint16
	_                           [14]byte
	_                           [24]byte // processor time, activity
	_                           uint32
	ExtCount, DataLen           uint16
	Ext, Data                   unsafe.Pointer
	Context                     uintptr
}

// traceLogfile is EVENT_TRACE_LOGFILEW; what is not used here is padding.
type traceLogfile struct {
	LogName, SessionName *uint16
	Time                 int64
	Read, Mode           uint32
	_                    [88 + 280]byte
	BufferCallback       uintptr
	_                    [16]byte
	EventCallback        uintptr
	_                    [8]byte
	Context              uintptr
}

type traceFilter struct {
	Ptr        uint64
	Size, Type uint32
}

type traceParams struct {
	Version, Property, Control uint32
	Source                     syscall.GUID
	Filters                    *traceFilter
	Count                      uint32
}

// frameSource is one of the places a frame can be seen at. The first two
// are the graphics libraries, the last is the system below them: it also
// sees Vulkan and OpenGL, but may see one frame twice, so it comes last.
type frameSource struct {
	guid    syscall.GUID
	keyword uint64
	ids     []uint16
}

var frameSources = [3]frameSource{
	{mustGUID("ca11c036-0102-4a2d-a6ad-f03cfed5d3c9"), 0, []uint16{42, 55}},      // DXGI
	{mustGUID("783aca0a-790e-4d7f-8451-aa850511c6b9"), 0, []uint16{1}},           // Direct3D 9
	{mustGUID("802ec45a-1e99-4b83-9920-87c98277ba9d"), 0x8000000, []uint16{184}}, // DxgKrnl
}

const framesKept = 1200 // enough for a second at any rate that matters

type frameKey struct {
	pid    uint32
	source int
}

type frameCounter struct {
	session, reader uint64
	done            chan struct{}
}

var (
	framesMu sync.Mutex
	framesAt = map[frameKey][]int64{}
)

var frameCallback = sync.OnceValue(func() uintptr { return syscall.NewCallback(onFrame) })

func onFrame(r *eventRecord) uintptr {
	for i := range frameSources {
		s := &frameSources[i]
		if r.Provider != s.guid {
			continue
		}
		known := false
		for _, id := range s.ids {
			known = known || id == r.ID
		}
		if !known {
			return 0
		}
		// a test call shows nothing: the flags follow the pointer to the swap chain
		if i == 0 && r.ID == 42 && r.DataLen >= 12 && *(*uint32)(unsafe.Add(r.Data, 8))&1 != 0 {
			return 0
		}
		k := frameKey{r.PID, i}
		framesMu.Lock()
		at := append(framesAt[k], r.Time)
		if len(at) > 2*framesKept {
			at = append(at[:0], at[len(at)-framesKept:]...)
		}
		framesAt[k] = at
		framesMu.Unlock()
		return 0
	}
	return 0
}

func startFrames() (*frameCounter, error) {
	name := u16(framesSession)
	// a session outlives a program that crashed
	pControlTrace.Call(0, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(newTraceProps())), 1)

	f := &frameCounter{done: make(chan struct{})}
	if r, _, _ := pStartTrace.Call(uintptr(unsafe.Pointer(&f.session)), uintptr(unsafe.Pointer(name)),
		uintptr(unsafe.Pointer(newTraceProps()))); r != 0 {
		return nil, fmt.Errorf("StartTrace: %w", syscall.Errno(r))
	}
	on := 0
	var last uintptr
	for i := range frameSources {
		s := &frameSources[i]
		ids := append([]uint16{1, uint16(len(s.ids))}, s.ids...) // EVENT_FILTER_EVENT_ID, "only these"
		flt := &traceFilter{Ptr: uint64(uintptr(unsafe.Pointer(&ids[0]))), Size: uint32(len(ids) * 2), Type: 0x80000200}
		par := &traceParams{Version: 2, Filters: flt, Count: 1}
		r, _, _ := pEnableTraceEx.Call(uintptr(f.session), uintptr(unsafe.Pointer(&s.guid)), 1, 5, uintptr(s.keyword), 0, 0,
			uintptr(unsafe.Pointer(par)))
		runtime.KeepAlive(ids)
		if r == 0 {
			on++
		} else {
			last = r
		}
	}
	if on == 0 {
		f.stopSession()
		return nil, fmt.Errorf("EnableTraceEx2: %w", syscall.Errno(last))
	}
	lf := &traceLogfile{SessionName: name, Mode: 0x100 | 0x10000000, EventCallback: frameCallback()}
	h, _, err := pOpenTrace.Call(uintptr(unsafe.Pointer(lf)))
	if h == ^uintptr(0) {
		f.stopSession()
		return nil, fmt.Errorf("OpenTrace: %w", err)
	}
	f.reader = uint64(h)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		pProcessTrace.Call(uintptr(unsafe.Pointer(&f.reader)), 1, 0, 0) // until the session stops
		runtime.KeepAlive(lf)
		close(f.done)
	}()
	return f, nil
}

func (f *frameCounter) stopSession() {
	pControlTrace.Call(uintptr(f.session), 0, uintptr(unsafe.Pointer(newTraceProps())), 1)
}

func (f *frameCounter) stop() {
	f.stopSession()
	pCloseTrace.Call(uintptr(f.reader))
	framesMu.Lock()
	framesAt = map[frameKey][]int64{}
	framesMu.Unlock()
}

// rate is the frame rate of a program, by the first source that sees it.
func (f *frameCounter) rate(pid uint32) (fps float64, source int) {
	var ft syscall.Filetime
	syscall.GetSystemTimeAsFileTime(&ft)
	now := int64(ft.HighDateTime)<<32 | int64(ft.LowDateTime)
	framesMu.Lock()
	defer framesMu.Unlock()
	for k, at := range framesAt { // programs that are gone or quiet
		if now-at[len(at)-1] > 30*second100ns {
			delete(framesAt, k)
		}
	}
	for i := range frameSources {
		if v := FrameRate(framesAt[frameKey{pid, i}], now); v > 0 {
			return v, i
		}
	}
	return 0, -1
}
