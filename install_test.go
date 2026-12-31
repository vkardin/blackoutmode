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
