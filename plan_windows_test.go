//go:build windows

package main

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testApp(t *testing.T) *app {
	a := &app{cfg: DefaultConfig(), batOK: true, prevAC: -1, jobs: make(chan func(), 64), dir: t.TempDir(), tables: t.TempDir()}
	a.cfg.SetBrightness = false // no screen to dim on a server
	a.cfg.Schedule = false
	a.st.Schemes = map[string][]savedSetting{}
	a.bat = batteryState{BatteryPresent: 1, MaxCapacity: 60000, RemainingCapacity: 30000, Rate: -16000}
	return a
}

// A goal limits the processor in the real power plan and gives it back.
func TestGoalPowerPlan(t *testing.T) {
	a := testApp(t)
	scheme, ok := activeScheme()
	if !ok {
		t.Skip("no power plan")
	}
	limit := func() (uint32, uint32) {
		ac, ok1 := readIdx(true, scheme, mustGUID(subProcessor), mustGUID(setMaxFreq))
		dc, ok2 := readIdx(false, scheme, mustGUID(subProcessor), mustGUID(setMaxFreq))
		if !ok1 || !ok2 {
			t.Fatal("the limit of the processor cannot be read")
		}
		return ac, dc
	}
	ac0, dc0 := limit()
	if a.setGoal("23:59") == nil {
		t.Error("a goal without blackout mode")
	}
	a.st.Mode = modeBlackout
	a.outageBegins()
	a.applyPower()
	for i := 0; i < 12; i++ {
		a.draws = append(a.draws, 16)
	}
	if err := a.setGoal(time.Now().Add(4 * time.Hour).Format("15:04")); err != nil || a.st.GoalLevel != 1 {
		t.Fatalf("the goal: %v, step %d", err, a.st.GoalLevel)
	}
	for want := 2; want <= 3; want++ {
		a.goalAt = time.Now().Add(-4 * time.Minute)
		a.goalTick()
		if ac, dc := limit(); a.st.GoalLevel != want || int(dc) != goalCap[want] || int(ac) != goalCap[want] {
			t.Errorf("step %d, want %d: limit %d/%d", a.st.GoalLevel, want, ac, dc)
		}
	}
	if s, short := a.lastsAdvice(); !short || s == "" {
		t.Errorf("advice: %q", s)
	}
	if err := a.setGoal(""); err != nil {
		t.Error(err)
	}
	if ac, dc := limit(); ac != ac0 || dc != dc0 || a.st.Goal != "" || a.st.GoalLevel != 0 {
		t.Errorf("after the goal: %d/%d, was %d/%d", ac, dc, ac0, dc0)
	}
	a.st.GoalLevel = 3
	a.reapply()
	a.goalOver()
	a.restorePower()
	if ac, dc := limit(); ac != ac0 || dc != dc0 {
		t.Errorf("after the outage: %d/%d, was %d/%d", ac, dc, ac0, dc0)
	}
}

func TestOutageRecord(t *testing.T) {
	a := testApp(t)
	a.st.Mode = modeBlackout
	a.outageBegins()
	a.st.OutageStart, a.st.OutagePct, a.st.OutageWh = time.Now().Add(-time.Hour).Format(time.RFC3339), 80, 15
	a.countShares("brave", 50)
	a.countShares("svchost", 30)
	a.countShares("dwm", 20)
	a.journal()
	data, _ := os.ReadFile(filepath.Join(a.tables, "outages.csv"))
	if !strings.Contains(string(data), ";15;brave 50%, windows 50%") || !strings.Contains(a.summary, "Ноутбук потратил ≈15") {
		t.Errorf("%s\n%s", data, a.summary)
	}
}

func TestEndOfCharge(t *testing.T) {
	a := testApp(t)
	off, asked := 0, 0
	oldOff, oldBox := powerOffNow, askEndBox
	keep := make(chan bool, 1)
	powerOffNow = func() error { off++; return nil }
	askEndBox = func(int) bool { asked++; return <-keep }
	defer func() { powerOffNow, askEndBox = oldOff, oldBox }()
	run := func(n int) {
		for i := 0; i < n; i++ {
			a.endTick()
		}
		for len(a.jobs) > 0 {
			(<-a.jobs)()
		}
	}
	a.bat.RemainingCapacity = 1200 // 2%
	run(20)
	if a.endState != endNone {
		t.Fatal("it works while switched off in the settings")
	}
	a.cfg.SoftEnd = true
	run(2)
	if a.endState != endNone {
		t.Error("one odd reading is enough")
	}
	a.bat.RemainingCapacity = 3000 // 5%
	run(1)
	if a.endState != endWarned {
		t.Errorf("5%%: %d", a.endState)
	}
	a.bat.RemainingCapacity = 1800
	run(5)
	if a.endState != endSoon || off != 0 {
		t.Errorf("3%%: %d, off %d", a.endState, off)
	}
	a.bat.AcOnLine = 1 // the charger saves the day
	run(1)
	a.endAt = time.Now().Add(-time.Second)
	run(5)
	if a.endState != endNone || off != 0 {
		t.Errorf("with the charger: %d, off %d", a.endState, off)
	}
	a.bat.AcOnLine = 0
	run(4)
	a.keepOn() // the user says no
	a.endAt = time.Now().Add(-time.Second)
	run(5)
	if off != 0 || a.endState != endKept {
		t.Errorf("the user said no: %d, off %d", a.endState, off)
	}
	a.bat.AcOnLine = 1
	run(1)
	a.bat.AcOnLine = 0
	run(4)
	a.endAt = time.Now().Add(-time.Second)
	run(5)
	if off != 1 {
		t.Errorf("switched off %d times", off)
	}
	close(keep)
}

func TestProblemReport(t *testing.T) {
	a := testApp(t)
	a.cfg.TgToken, a.cfg.TgChat = "123456789:AAHfiqksKZ8WmR2zSjiQ7_v4TMAKdiHm9T0", "55501234"
	a.saveConfig()
	home := os.Getenv("USERPROFILE")
	a.st.Games = []string{home + `\Games\x.exe`}
	a.saveState()
	path, err := a.writeReport(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	names := ""
	for _, f := range z.File {
		r, _ := f.Open()
		data, _ := io.ReadAll(r)
		r.Close()
		names += f.Name + " "
		for _, bad := range []string{"AAHfiqks", "55501234", home, strings.ReplaceAll(home, `\`, `\\`)} {
			if strings.Contains(string(data), bad) {
				t.Errorf("%s contains %q", f.Name, bad)
			}
		}
		if f.Name == "about.txt" {
			t.Logf("%s", data)
		}
	}
	if !strings.Contains(names, "about.txt config.ini") || !strings.Contains(names, "state.json") {
		t.Error(names)
	}
}
