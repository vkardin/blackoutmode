package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestPlaces(t *testing.T) {
	j := filepath.Join
	homes := []string{j("pf", "BlackoutMode"), j("local", "Programs", "BlackoutMode")}
	p := PlacesFor(j("PF", "blackoutmode"), homes, false, "roam", "docs")
	if p.Kind != kindInstall || p.Data != j("roam", "BlackoutMode") || p.Tables != j("docs", "BlackoutMode") || p.Logs != j("roam", "BlackoutMode", "logs") {
		t.Errorf("installed: %+v", p)
	}
	if q := PlacesFor(homes[1], homes, false, "roam", ""); q.Tables != q.Data {
		t.Errorf("no access to Documents: %+v", q)
	}
	if q := PlacesFor(j("usb", "bm"), homes, true, "roam", "docs"); q.Kind != kindPortable || q.Data != j("usb", "bm", "data") || q.Tables != q.Data {
		t.Errorf("portable: %+v", q)
	}
	old := j("docs", "BlackoutMode")
	if q := PlacesFor(old, homes, false, "roam", "docs"); q.Kind != kindSetup {
		t.Errorf("old copy: %+v", q)
	}

	// the folder from a real laptop: only our own files move, the tables stay
	names := []string{"notes", "battery.html", "BlackoutMode-2.4.0.exe.sha256", "BlackoutMode-3.2.1.exe", "bt-diagnose.ps1", "bt-fix-1.0.0.ps1", "config.ini",
		"hw-info.txt", "log.txt", "outages.csv", "power.csv", "schedule.json", "state.json", "ui.log", "BlackoutMode-notes.exe"}
	got := map[string]string{}
	for _, m := range MovePlan(old, names, p) {
		got[filepath.Base(m.From)] = m.To
	}
	want := map[string]string{"BlackoutMode-2.4.0.exe.sha256": "", "BlackoutMode-3.2.1.exe": "", "config.ini": j(p.Data, "config.ini"),
		"log.txt": j(p.Logs, "log.txt"), "ui.log": j(p.Logs, "ui.log"), "schedule.json": j(p.Data, "schedule.json"), "state.json": j(p.Data, "state.json")}
	if len(got) != len(want) {
		t.Errorf("MovePlan: %v", got)
	}
	for k, v := range want {
		if g, ok := got[k]; !ok || g != v {
			t.Errorf("%s goes to %q, want %q", k, g, v)
		}
	}
}

func TestTask(t *testing.T) {
	exe := `C:\Program Files\A & B\BlackoutMode.exe`
	for _, logon := range []bool{true, false} {
		x := TaskXML(exe, `PC\Вася`, logon)
		if i := ParseTask(x); !i.Exists || i.Logon != logon || i.Exe != exe {
			t.Errorf("task: %+v", i)
		}
		if !strings.Contains(x, "HighestAvailable") || !strings.Contains(x, "--task") {
			t.Error("the task has to ask for rights and mark the start")
		}
	}
	if ParseTask("ERROR: not found").Exists {
		t.Error("ParseTask on an error")
	}
	if VersionCode("3.10.0") <= VersionCode("3.9.9") || VersionCode("3.3.0") != 3003000 {
		t.Error("VersionCode")
	}
}

func TestCaptionHit(t *testing.T) {
	for _, c := range []struct {
		x, y, edge int
		max        bool
		want       int
	}{
		{990, 15, 5, true, hitClose}, {999, 15, 5, true, hitClose}, {940, 15, 5, true, hitMax}, {900, 15, 5, true, hitMin}, {500, 15, 5, true, hitCaption},
		{940, 15, 0, false, hitMin}, {900, 15, 0, false, hitCaption}, {500, 2, 5, true, hitTop}, {500, 0, 0, true, hitCaption}, {1, 1, 5, true, hitTopLeft},
		{999, 0, 5, true, hitTopRight}, {999, 0, 0, true, hitClose}, {940, 2, 5, true, hitMax}, {500, 40, 5, true, hitClient},
	} {
		if got := CaptionHit(c.x, c.y, 1000, 34, 46, c.edge, c.max); got != c.want {
			t.Errorf("%+v: %d", c, got)
		}
	}
}

func TestFrame(t *testing.T) {
	const w, h, r, m = 120, 90, 18, 10
	px := make([]byte, (w+2*m)*(h+2*m)*4)
	PaintFrame(px, w, h, r, m, FrameColors{Ground: 0x1b1606, Border: 0x40381d})
	at := func(x, y int) [4]byte { i := ((y+m)*(w+2*m) + x + m) * 4; return [4]byte(px[i : i+4]) }
	ground := [4]byte{0x06, 0x16, 0x1b, 255}
	if at(60, 45) != ground || at(60, 1) != ground || at(9, 9) != ground {
		t.Errorf("inside: %v %v %v", at(60, 45), at(60, 1), at(9, 9))
	}
	if at(-1, 45) != [4]byte{0x1d, 0x38, 0x40, 255} || at(60, -1) != at(-1, 45) || at(w, 45) != at(-1, 45) {
		t.Errorf("border: %v", at(-1, 45))
	}
	if a := at(0, 0)[3]; a > 60 {
		t.Errorf("the corner is not cut: alpha %d", a)
	}
	if at(-m, 45)[3] >= at(-3, 45)[3] || at(0, 0) != at(w-1, h-1) || at(2, 5) != at(5, 2) {
		t.Error("the shadow fades and all corners are the same")
	}
	for i := 0; i < len(px); i += 4 {
		if px[i] > px[i+3] || px[i+1] > px[i+3] || px[i+2] > px[i+3] {
			t.Fatal("colours have to be multiplied by alpha")
		}
	}
	for _, c := range [][3]int{{2, 50, 1}, {135, 50, 2}, {60, 3, 3}, {3, 3, 4}, {136, 4, 5}, {60, 105, 6}, {5, 100, 7}, {134, 104, 8}, {60, 50, 0}} {
		if g := FrameGrip(c[0], c[1], w, h, r, m); g != c[2] {
			t.Errorf("grip at %d,%d: %d, want %d", c[0], c[1], g, c[2])
		}
	}
	area := [4]int32{0, 0, 1024, 720}
	if x, y, a, b := FitRect(120, 82, 964, 676, area); x != 60 || y != 44 || a != 964 || b != 676 {
		t.Errorf("FitRect: %d %d %d %d", x, y, a, b)
	}
	if x, y, a, b := FitRect(-500, -90, 3000, 300, area); x != 0 || y != 0 || a != 1024 || b != 300 {
		t.Errorf("FitRect of a large one: %d %d %d %d", x, y, a, b)
	}
}
