package main

import (
	"math"
	"testing"
)

func TestDockDetect(t *testing.T) {
	c2, c3 := []string{`USB\Class_09&SubClass_00&Prot_01`, `USB\USB20_HUB`}, []string{`USB\USB30_HUB`}
	for _, c := range []struct {
		id      string
		compat  []string
		service string
		removal int
		builtin int
		want    string
	}{
		{`USB\VID_05E3&PID_0610\5&1A2B&0&3`, c2, "USBHUB3", 3, 0, "05E3:0610"},
		{`usb\vid_05e3&pid_0625\6&1a2b&0&1`, c3, "", 3, -1, "05E3:0625"},
		{`USB\VID_2109&PID_2813\7`, nil, "usbhub", 3, 0, "2109:2813"},
		{`USB\ROOT_HUB30\4&123&0&0`, c3, "USBHUB3", 1, 1, ""},
		{`USB\VID_05E3&PID_0610\5&INTERNAL`, c2, "USBHUB3", 1, -1, ""}, // soldered to the board
		{`USB\VID_05E3&PID_0610\5&INTERNAL`, c2, "USBHUB3", 3, 1, ""},
		{`USB\VID_046D&PID_C547\5&1`, []string{`USB\Class_03`}, "usbccgp", 3, 0, ""}, // a mouse
		{`USB\VID_046D&PID_C547&MI_00\5&1`, c2, "USBHUB3", 3, 0, ""},
	} {
		h, ok := ParseHub(c.id, c.compat, c.service, c.removal, c.builtin)
		if ok != (c.want != "") || h.HW != c.want {
			t.Errorf("%s: %+v %v", c.id, h, ok)
		}
	}
	a := DockOf([]usbHub{{"05E3:0625", true}, {"05E3:0610", false}, {"05E3:0610", false}})
	if a.Key != "05E3:0610+05E3:0625" || !a.Super || DockOf(nil).Key != "" {
		t.Errorf("DockOf: %+v", a)
	}
	if w, m := DockWatts(nil, a); w != dockGuessSuper || m {
		t.Error("typical draw of a dock")
	}
	if w, m := DockWatts(nil, dockInfo{Key: "1:1"}); w != dockGuessPlain || m {
		t.Error("typical draw of a plain hub")
	}
	if l := SkipHubs([]usbHub{{"a", false}, {"a", false}, {"b", true}}, []string{"a", "c"}); len(l) != 2 || l[0].HW != "a" || l[1].HW != "b" {
		t.Errorf("SkipHubs: %v", l)
	}
	saved := map[string]dockSaved{a.Key: {Watts: 1.3}}
	if w, m := DockWatts(saved, a); w != 1.3 || !m {
		t.Error("a measured dock")
	}
	if w, m := DockWatts(saved, dockInfo{Key: "05E3:0610"}); w != 1.3 || m {
		t.Error("a part of a measured dock is a guess")
	}
	if w, _ := DockWatts(saved, dockInfo{Key: "05E3:0610+1111:2222"}); w != dockGuessPlain {
		t.Error("another dock with one common chip must not take its figure")
	}
	if w, _ := DockWatts(saved, dockInfo{}); w != 0 {
		t.Error("no dock draws nothing")
	}
}

func TestDockDraw(t *testing.T) {
	watts := func(string) float64 { return 2 }
	with := map[string]float64{"d": 1}
	eq := func(got, want float64, what string) {
		if math.Abs(got-want) > 1e-9 {
			t.Errorf("%s: %v, want %v", what, got, want)
		}
	}
	eq(AdjustDraw(18, with, 2, watts), 18, "learned with it, connected")
	eq(AdjustDraw(18, with, 0, watts), 16, "learned with it, taken out")
	eq(AdjustDraw(18, map[string]float64{}, 2, watts), 20, "learned without it, connected")
	eq(AdjustDraw(18, map[string]float64{}, 0, watts), 18, "learned without it, not connected")
	eq(AdjustDraw(18, nil, 2, watts), 18, "a file of an older version")
	eq(AdjustDraw(18, map[string]float64{"d": 0.5}, 0, watts), 17, "half of the time")
	eq(AdjustDraw(3, with, 0, func(string) float64 { return 9 }), 1.5, "never below a half")

	// the record follows the draw: a change of habit leads to the same place
	w, s := 18.0, LearnShare(nil, "d")
	for i := 0; i < 80; i++ {
		w, s = LearnDraw(w, 16), LearnShare(s, "")
		if got := AdjustDraw(w, s, 0, watts); math.Abs(got-16) > 0.05 {
			t.Fatalf("minute %d: %v", i, got)
		}
	}
	if len(s) != 0 {
		t.Errorf("an old dock is not forgotten: %v", s)
	}
	if g := HoursGained(150, 20, 2); math.Abs(g-0.8333) > 0.001 {
		t.Errorf("HoursGained: %v", g)
	}
	if HoursGained(150, 2.5, 2) != 0 || HoursGained(0, 20, 2) != 0 {
		t.Error("HoursGained on odd input")
	}
}

func TestDockRun(t *testing.T) {
	run := func(draw func(phase, tick int) float64, dock func(phase, tick int) string) *dockRun {
		r := &dockRun{Key: "d", Phase: 1}
		for i := 0; i < 400 && !r.Done; i++ {
			r.Step(draw(r.Phase, r.Ticks), dock(r.Phase, r.Ticks))
		}
		return r
	}
	good := func(p, tick int) string {
		if p == 3 || p == 2 && tick > 3 || p == 4 && tick < 3 {
			return ""
		}
		return "d"
	}
	level := func(p, tick int) float64 {
		w := 16.0 + float64(tick%3)*0.2
		if p != 3 {
			w += 2
		}
		if tick == 9 {
			w += 25 // a spike
		}
		return w
	}
	if r := run(level, good); r.Err != "" || math.Abs(r.Watts-2) > 0.11 {
		t.Errorf("a clean run: %+v", r)
	}
	if r := run(func(p, tick int) float64 {
		if p == 5 {
			return 26
		}
		return level(p, tick)
	}, good); r.Err != "docknoise" {
		t.Errorf("other work at the end: %+v", r)
	}
	if r := run(func(int, int) float64 { return 0 }, good); r.Err != "docknoread" {
		t.Errorf("a laptop that does not tell its draw: %+v", r)
	}
	if r := run(level, func(int, int) string { return "d" }); r.Err != "docktime" {
		t.Errorf("never taken out: %+v", r)
	}
	if r := run(level, func(int, int) string { return "" }); r.Err != "dockmoved" {
		t.Errorf("taken out too early: %+v", r)
	}
	if r := run(func(int, int) float64 { return 15 }, good); r.Err != "" || r.Watts != 0 {
		t.Errorf("a dock with its own power: %+v", r)
	}
}
