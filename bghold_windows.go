//go:build windows

package main

import (
	"os"
	"sort"
	"strings"
)

// Without power, programs that keep the processor busy in the background
// are held back: low priority and the efficiency mode of Windows. The
// browsers and the messenger the user works in are left alone, and so is
// whatever is in front. Everything comes back when the power does.

// systemProcs are never touched: holding them back would make Windows,
// the sound or the screen stutter.
var systemProcs = []string{"system", "registry", "smss", "csrss", "wininit", "winlogon", "services", "lsass", "svchost",
	"dwm", "explorer", "audiodg", "fontdrvhost", "ctfmon", "sihost", "taskhostw", "runtimebroker", "searchhost",
	"startmenuexperiencehost", "shellexperiencehost", "textinputhost", "msmpeng", "securityhealthservice", "conhost",
	"dllhost", "applicationframehost", "lockapp", "memcompression", "wudfhost", "spoolsv", "nissrv", "smartscreen"}

type heldProc struct {
	Name string
	Prio uint32
}

// holdBackground runs on the slow tick.
func (a *app) holdBackground(procs []procInfo) {
	want := a.st.Mode == modeBlackout && a.cfg.BgHold
	if !want {
		a.releaseBackground()
		return
	}
	if a.held == nil {
		a.held = map[uint32]heldProc{}
	}
	self, fg := uint32(os.Getpid()), foregroundPID()
	busy := map[string]bool{}
	for _, h := range a.hogs {
		if h.CPU >= 0.5 {
			busy[h.Name] = true
		}
	}
	for _, p := range procs {
		if h, ok := a.held[p.PID]; ok {
			if p.PID == fg || (a.st.GoalLevel < goalMax && inList(a.cfg.Keep, p.Name)) { // the user came to it, or there is no need any more: let it run
				setPriority(p.PID, h.Prio)
				setEco(p.PID, false)
				delete(a.held, p.PID)
			}
			continue
		}
		if !busy[p.Name] || p.PID == self || p.PID == fg || (inList(a.cfg.Keep, p.Name) && a.st.GoalLevel < goalMax) || inList(systemProcs, p.Name) || isNvidiaProc(p.Name) ||
			(a.track != nil && (p.PID == a.track.PID || p.Name == a.track.Name)) {
			continue
		}
		old, ok := setPriority(p.PID, prioBelowNormal)
		if !ok {
			continue
		}
		setEco(p.PID, true)
		a.held[p.PID] = heldProc{p.Name, old}
	}
	for pid, h := range a.held {
		if !procAlive(procs, pid, h.Name) {
			delete(a.held, pid)
		}
	}
	if names := a.heldNames(); strings.Join(names, ",") != a.heldLogged {
		a.heldLogged = strings.Join(names, ",")
		if len(names) > 0 {
			a.log("held back without power: %s", a.heldLogged)
		}
	}
}

func (a *app) releaseBackground() {
	if len(a.held) == 0 {
		return
	}
	procs := listProcs()
	for pid, h := range a.held {
		if procAlive(procs, pid, h.Name) {
			setPriority(pid, h.Prio)
			setEco(pid, false)
		}
	}
	a.log("background programs released: %d processes", len(a.held))
	a.held, a.heldLogged = nil, ""
}

// heldNames are the programs held back now, each once.
func (a *app) heldNames() []string {
	seen := map[string]bool{}
	var out []string
	for _, h := range a.held {
		if !seen[h.Name] {
			seen[h.Name] = true
			out = append(out, h.Name)
		}
	}
	sort.Strings(out)
	return out
}
