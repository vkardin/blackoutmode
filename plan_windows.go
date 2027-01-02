//go:build windows

package main

import (
	"archive/zip"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	pFindWindowEx = user32.NewProc("FindWindowExW")
	pGetWindow    = user32.NewProc("GetWindow")
)

const (
	setMaxFreq  = "bc5038f7-23e0-4960-96da-33abaf5935ec" // the highest state of the processor, per cent
	setMaxFreq1 = "bc5038f7-23e0-4960-96da-33abaf5935ed"
	endDelay    = time.Minute
)

// ---------------------------------------------------------------- make it last until

// goalTargets limits the processor on the higher steps of saving.
func goalTargets(level int) []target {
	c := goalCap[clamp(level, 0, goalMax)]
	if c >= 100 {
		return nil
	}
	return []target{
		{Name: "processor limit", Sub: subProcessor, Set: setMaxFreq, AC: c, DC: c, Dir: -1},
		{Name: "processor limit (P-cores)", Sub: subProcessor, Set: setMaxFreq1, AC: c, DC: c, Dir: -1},
	}
}

func (a *app) fullWh() float64 { return float64(a.bat.MaxCapacity) / 1000 }

// setGoal takes "light", "HH:MM" or nothing to drop the goal.
func (a *app) setGoal(val string) error {
	if val == "" {
		a.dropGoal("dropped by the user")
		return nil
	}
	if a.st.Mode != modeBlackout {
		return errors.New("goal")
	}
	now := time.Now()
	if val != goalLight {
		t, ok := ParseGoal(val, now)
		if !ok {
			return errors.New("time")
		}
		val = t.Format(time.RFC3339)
	}
	if _, _, ok := GoalNeed(val, a.schedStatus(), now); !ok {
		return errors.New("nolight")
	}
	a.st.Goal, a.goalAt, a.goalTold = val, time.Time{}, false
	a.log("goal: last until %s", val)
	a.goalTick()
	a.saveState()
	return nil
}

// goalTick runs once a minute without power and keeps the draw low enough
// to last until the chosen moment.
func (a *app) goalTick() {
	if a.st.Goal == "" || a.st.Mode != modeBlackout {
		return
	}
	now := time.Now()
	until, hours, ok := GoalNeed(a.st.Goal, a.schedStatus(), now)
	if !ok {
		if t, err := time.Parse(time.RFC3339, a.st.Goal); err == nil && !t.After(now) {
			a.dropGoal("reached")
			a.balloon("Дотянули до "+t.Format("15:04"), fmt.Sprintf("В батарее %d%%. Яркость и процессор больше не ограничены.", a.percent()), false)
		}
		return // the schedule says the power is due: hold on with what there is
	}
	wh, draw := a.energyLeft()
	if draw <= 0 {
		return
	}
	target := GoalTarget(wh, a.fullWh(), hours)
	measured := !a.onAC()
	if measured && len(a.draws) < 6 {
		return // the first half a minute on battery says little
	}
	since := now.Sub(a.goalAt)
	if next := GoalStep(a.st.GoalLevel, draw, target, measured, since); next != a.st.GoalLevel {
		a.log("goal: %.1f h to go, %.1f Wh left, %.1f W now, %.1f W affordable, step %d -> %d", hours, wh, draw, target, a.st.GoalLevel, next)
		a.goalApply(next)
		return
	}
	if a.st.GoalLevel == goalMax && since > 5*time.Minute && draw > target*1.05 && !a.goalTold {
		a.goalTold = true
		text, _ := GoalVerdict(wh, a.fullWh(), draw, until, now)
		if text != "" {
			r := []rune(text)
			msg := strings.ToUpper(string(r[:1])) + string(r[1:]) + ". Программа ужала всё, что могла, остальное за закрытыми вкладками и программами."
			a.balloon("Может не дотянуть", msg, true)
			a.tg(msg)
		}
	}
}

// goalApply moves to another step: the limit of the processor, and the
// brightness of the screen.
func (a *app) goalApply(level int) {
	old := a.st.GoalLevel
	a.st.GoalLevel, a.goalAt = level, time.Now()
	a.drawsLong = nil // the draw from before the step says nothing any more
	if goalCap[old] != goalCap[level] {
		a.reapply()
	}
	a.saveState()
	if !a.cfg.SetBrightness {
		return
	}
	want := goalBright[level]
	if a.track != nil && want > 0 && want < 30 {
		want = 30 // a film or a game in the dark is no good
	}
	a.work(func() {
		cur, ok := readBrightness()
		if !ok {
			return
		}
		a.post(func() {
			if a.st.GoalPrev == 0 {
				a.st.GoalPrev = cur
			} else if cur != a.st.GoalSet {
				if level < old { // the user has chosen the brightness since
					if level == 0 {
						a.st.GoalPrev, a.st.GoalSet = 0, 0
						a.saveState()
					}
					return
				}
			}
			v := want
			if level == 0 || v > a.st.GoalPrev {
				v = a.st.GoalPrev
			}
			if level > old && v >= cur {
				a.st.GoalSet = cur
				return
			}
			a.st.GoalSet = v
			if level == 0 {
				a.st.GoalPrev, a.st.GoalSet = 0, 0
			}
			a.saveState()
			a.log("goal: brightness %d -> %d", cur, v)
			a.work(func() { setBrightness(v) })
		})
	})
}

// dropGoal goes back to plain blackout mode.
func (a *app) dropGoal(why string) {
	if a.st.Goal == "" {
		return
	}
	a.log("goal: %s", why)
	a.st.Goal = ""
	if a.st.GoalLevel > 0 {
		a.goalApply(0)
	}
	a.saveState()
}

// goalOver forgets the goal when blackout mode ends: the power plan comes
// back with the rest, and the brightness is handed over to that return.
func (a *app) goalOver() {
	if a.st.GoalPrev > 0 && !a.st.BrightnessSaved {
		a.st.Brightness, a.st.BrightnessSaved = a.st.GoalPrev, true
	}
	a.st.Goal, a.st.GoalLevel, a.st.GoalPrev, a.st.GoalSet = "", 0, 0, 0
}

// goalView is what the window shows about the goal.
type goalView struct {
	On     bool    `json:"on"`
	Light  bool    `json:"light"`
	Until  string  `json:"until,omitempty"`
	Level  int     `json:"level"`
	Bright int     `json:"bright,omitempty"`
	Cap    int     `json:"cap"`
	Target float64 `json:"target"`             // affordable draw, W
	Can    string  `json:"canLight,omitempty"` // when the power is due, if that can be the goal
}

func (a *app) goalNow() goalView {
	now := time.Now()
	st := a.schedStatus()
	v := goalView{On: a.st.Goal != "", Light: a.st.Goal == goalLight, Level: a.st.GoalLevel, Cap: goalCap[clamp(a.st.GoalLevel, 0, goalMax)]}
	if a.cfg.SetBrightness {
		v.Bright = goalBright[clamp(a.st.GoalLevel, 0, goalMax)]
	}
	if t, _, ok := GoalNeed(goalLight, st, now); ok {
		v.Can = t.Format("15:04")
	}
	if t, h, ok := GoalNeed(a.st.Goal, st, now); ok {
		v.Until = t.Format("15:04")
		if wh, draw := a.energyLeft(); draw > 0 {
			v.Target = GoalTarget(wh, a.fullWh(), h)
		}
	}
	return v
}

// ---------------------------------------------------------------- before an outage

// readyNow is nil when no sure outage is known.
func (a *app) readyNow() *readyView {
	st := a.schedStatus()
	now := time.Now()
	if !a.batOK || a.st.Mode == modeBlackout || !st.Known || !st.Usable || !st.NextOff.After(now) || st.State == powerOff {
		return nil
	}
	_, group := a.schedPlace()
	wh, bank := float64(a.bat.RemainingCapacity)/1000, -1
	if full := float64(a.cfg.PowerbankWh); full > 0 && a.st.BankKnown {
		bank = clamp(int(a.st.BankLeftWh*100/full+0.5), 0, 100)
		wh += a.st.BankLeftWh / BankFactor(a.st.BankFactor)
	}
	draw := 0.0
	if k := modeBlackout; a.st.Draws[k] > 1 {
		draw = a.withDock(k, a.st.Draws[k])
	}
	hp, hpPct := a.audioNow()
	v := ReadyFor(now, st.NextOff, OffEnd(a.sched.region, group, st.NextOff, now), a.percent(), bank, hp, hpPct, wh, draw)
	return &v
}

// ---------------------------------------------------------------- after an outage

// countShares adds the work of a program to the running outage.
func (a *app) countShares(name string, sec float64) {
	if a.st.Mode != modeBlackout || a.st.OutageStart == "" || sec <= 0 {
		return
	}
	if protectedProcs[name] || inList(systemProcs, name) {
		name = windowsProcs
	}
	if a.st.OutageProcs == nil {
		a.st.OutageProcs = map[string]float64{}
	}
	a.st.OutageProcs[name] += sec
}

// outageBegins starts a clean record.
func (a *app) outageBegins() {
	a.st.OutageStart, a.st.OutagePct, a.st.BankUsedWh = time.Now().Format(time.RFC3339), a.percent(), 0
	a.st.OutageWh, a.st.OutageProcs = 0, nil
}

// ---------------------------------------------------------------- the last per cents

var powerOffNow = func() error { // swapped in tests
	_, err := runHidden(filepath.Join(os.Getenv("SystemRoot"), "System32", "shutdown.exe"), "/s", "/t", "0")
	return err
}

// endTick looks after the end of the battery: it asks heavy programs to
// close, and then switches the laptop off properly, if the user wants that.
func (a *app) endTick() {
	if !a.cfg.SoftEnd || !a.batOK || a.onAC() || a.bat.MaxCapacity == 0 || a.bat.RemainingCapacity == 0 {
		if a.endState == endSoon {
			a.log("end of charge: the switch-off is called off")
			if a.onAC() {
				a.balloon("Выключение отменено", "Питание подключено.", false)
			}
		}
		a.endState, a.endSeen = endNone, 0
		return
	}
	pct := a.percent()
	if pct > a.cfg.SoftEndPct+2 {
		a.endSeen = 0
		return
	}
	if a.endSeen++; a.endSeen < 3 {
		return // one odd reading is not the end
	}
	if next := EndStep(a.endState, pct, a.cfg.SoftEndPct, true); next != a.endState {
		a.endState = next
		switch next {
		case endWarned:
			names := a.closeHeavy()
			a.log("end of charge: %d%%, asked to close: %v", pct, names)
			msg := fmt.Sprintf("Сохрани работу. На %d%% ноутбук выключится сам.", a.cfg.SoftEndPct)
			if len(names) > 0 {
				msg = "Закрываю тяжёлое: " + strings.Join(names, ", ") + ". " + msg
			}
			a.balloon(fmt.Sprintf("Заряд на исходе, %d%%", pct), msg, true)
			a.tg(fmt.Sprintf("Заряд на исходе, %d%%. На %d%% ноутбук выключится.", pct, a.cfg.SoftEndPct))
		case endSoon:
			a.endAt = time.Now().Add(endDelay)
			a.log("end of charge: %d%%, the laptop switches off in a minute", pct)
			a.tg(fmt.Sprintf("В батарее %d%%, ноутбук выключается.", pct))
			a.saveState()
			a.askEnd()
		}
		return
	}
	if a.endState == endSoon && time.Now().After(a.endAt) {
		a.endState = endKept
		a.saveState()
		a.log("end of charge: switching off")
		a.work(func() {
			if err := powerOffNow(); err != nil {
				a.post(func() { a.log("the laptop could not be switched off: %v", err) })
			}
		})
	}
}

// askEnd lets the user keep the laptop on.
var askEndBox = func(pct int) bool {
	return msgBox(fmt.Sprintf("В батарее %d%%. Через минуту ноутбук выключится, чтобы не погаснуть с несохранённой работой.\n\nОставить его включённым?", pct),
		mbYesNo|mbIconWarning|0x100) == idYes // "No" is the default button
}

func (a *app) askEnd() {
	pct := a.percent()
	go func() {
		if askEndBox(pct) {
			a.post(a.keepOn)
		}
	}()
}

func (a *app) keepOn() {
	if a.endState == endSoon {
		a.endState = endKept
		a.log("end of charge: the user keeps the laptop on")
	}
}

// closeHeavy politely closes the windows of programs that load the
// processor in the background. They may still ask to save the work.
func (a *app) closeHeavy() []string {
	fg := foregroundPID()
	names := map[uint32]string{}
	front := ""
	procs := listProcs()
	for _, p := range procs {
		if p.PID == fg {
			front = p.Name
		}
	}
	for _, p := range procs {
		for _, h := range a.hogs {
			if h.Name == p.Name && h.CPU >= 3 && p.Name != front && !inList(a.cfg.Keep, p.Name) && !inList(systemProcs, p.Name) && !protectedProcs[p.Name] {
				names[p.PID] = p.Name
			}
		}
	}
	if len(names) == 0 {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	for h, n := uintptr(0), 0; n < 5000; n++ {
		h, _, _ = pFindWindowEx.Call(0, h, 0, 0)
		if h == 0 {
			break
		}
		if v, _, _ := puIsVisible.Call(h); v == 0 {
			continue
		}
		if owner, _, _ := pGetWindow.Call(h, 4); owner != 0 {
			continue
		}
		var pid uint32
		pGetWindowThreadPID.Call(h, uintptr(unsafe.Pointer(&pid)))
		if name := names[pid]; name != "" {
			pPostMessage.Call(h, wmClose, 0, 0)
			if !seen[name] {
				seen[name] = true
				out = append(out, name)
			}
		}
	}
	return out
}

// ---------------------------------------------------------------- the problem report

// windowsVersion is "10.0.26100".
func windowsVersion() string {
	v := windows.RtlGetVersion()
	return fmt.Sprintf("%d.%d.%d", v.MajorVersion, v.MinorVersion, v.BuildNumber)
}

// secrets never leave the laptop, not even in the log.
func (a *app) secrets() []string { return []string{a.cfg.TgToken, a.cfg.TgChat} }

func (c Config) public() Config {
	if c.TgToken != "" {
		c.TgToken = "***"
	}
	if c.TgChat != "" {
		c.TgChat = "***"
	}
	return c
}

// writeReport packs the logs, the settings and a page about the laptop.
func (a *app) writeReport(dir string) (string, error) {
	var b strings.Builder
	w := func(format string, arg ...any) { fmt.Fprintf(&b, format+"\r\n", arg...) }
	w("BlackoutMode %s, %s", version, here().Kind)
	w("Windows %s", windowsVersion())
	w("%s %s", a.caps.Vendor, a.caps.Model)
	w("administrator: %v, language: %s", a.elevated, a.cfg.Lang)
	w("found: %+v", a.caps)
	w("battery: ok=%v external=%v charging=%d %d%%, %d of %d mWh, rate %d mW", a.batOK, a.onAC(), a.bat.Charging, a.percent(), a.bat.RemainingCapacity, a.bat.MaxCapacity, a.bat.Rate)
	w("mode: %q, video card: %q, usb hubs: %d, power bank: %d Wh", a.modeKey(), a.gpu, len(a.hubs), a.cfg.PowerbankWh)
	st := a.schedStatus()
	w("schedule: known=%v usable=%v state=%q", st.Known, st.Usable, st.State)
	w("update: %q %q", a.update, a.updateErr)
	w("made: %s", time.Now().Format("2006-01-02 15:04:05 -0700"))

	path := filepath.Join(dir, "BlackoutMode-report-"+time.Now().Format("2006-01-02-1504")+".zip")
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	z := zip.NewWriter(f)
	home := os.Getenv("USERPROFILE")
	add := func(name, text string) {
		if err == nil {
			out, e := z.Create(name)
			if e == nil {
				_, e = out.Write([]byte(Redact(text, a.secrets(), home)))
			}
			err = e
		}
	}
	add("about.txt", b.String())
	add("config.ini", a.cfg.public().Serialize())
	for name, p := range map[string]string{"log.txt": a.logPath(), "ui.log": filepath.Join(here().Logs, "ui.log"), "state.json": a.statePath()} {
		if data, e := os.ReadFile(p); e == nil {
			add(name, string(data))
		}
	}
	if e := z.Close(); err == nil {
		err = e
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		os.Remove(path)
		return "", err
	}
	a.log("problem report written")
	return path, nil
}

// makeReport puts the report on the desktop and shows it.
func (a *app) makeReport() (string, error) {
	a.saveState()
	path, err := a.writeReport(knownDir(windows.FOLDERID_Desktop, "USERPROFILE"))
	if err != nil {
		a.log("problem report: %v", err)
		return "", errors.New("report")
	}
	cmd := exec.Command("explorer.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `explorer.exe /select,"` + path + `"`}
	cmd.Start()
	return filepath.Base(path), nil
}
