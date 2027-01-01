package main

import (
	"math"
	"strings"
	"testing"
)

func TestFrameRate(t *testing.T) {
	var at []int64
	for i := int64(0); i < 300; i++ {
		at = append(at, i*second100ns/60)
	}
	last := at[len(at)-1]
	if f := FrameRate(at, last+second100ns); math.Abs(f-60) > 0.5 {
		t.Errorf("steady 60: %v", f)
	}
	if f := FrameRate(at, last+4*second100ns); f != 0 {
		t.Errorf("stopped: %v", f)
	}
	if f := FrameRate([]int64{0, 2 * second100ns}, 2*second100ns); math.Abs(f-0.5) > 0.01 {
		t.Errorf("a slide show: %v", f)
	}
	if FrameRate(nil, 0) != 0 || FrameRate([]int64{5}, 5) != 0 || FrameRate([]int64{5, 5}, 5) != 0 {
		t.Error("too few frames")
	}
}

func TestHudBgAlpha(t *testing.T) {
	for _, c := range []struct {
		bg, text int
		want     float64
	}{{0, 60, 0}, {15, 60, 0.25}, {60, 60, 1}, {90, 40, 1}, {10, 0, 0}, {-5, 50, 0}} {
		if got := HudBgAlpha(c.bg, c.text); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("HudBgAlpha(%d, %d) = %v, want %v", c.bg, c.text, got, c.want)
		}
	}
}

func TestSteamShowsFPS(t *testing.T) {
	for vdf, want := range map[string]bool{
		"\"system\"\n{\n\t\"InGameOverlayShowFPSCorner\"\t\t\"1\"\n}": true,
		"\"InGameOverlayShowFPSCorner\"\t\t\"0\"":                     false,
		"\"InGameOverlayShowFPSContrast\"\t\t\"1\"":                   false,
		"\"InGameOverlayShowFPSCorner\"":                              false,
		"":                                                            false,
	} {
		if SteamShowsFPS(vdf) != want {
			t.Errorf("%q: want %v", vdf, want)
		}
	}
}

func TestHud(t *testing.T) {
	if w := TotalWatts(44, 80, 0, 0); math.Abs(w-145) > 0.1 {
		t.Errorf("total %v", w)
	}
	if w := TotalWatts(44, 80, 45, 2); math.Abs(w-197) > 0.1 {
		t.Errorf("total while charging %v", w)
	}
	if TotalWatts(0, 80, 0, 0) != 0 || TotalWatts(44, 0, 0, 0) != 0 {
		t.Error("a total without one of the parts")
	}
	text := func(s hudSample, charger int) string {
		var p []string
		for _, c := range HudView(s, DefaultConfig().HudShow, charger) {
			p = append(p, c.Label+" "+c.Value)
		}
		return strings.Join(p, " | ")
	}
	full := hudSample{FPS: 58.4, CPULoad: 45, CPUW: 44, GPULoad: 97, GPUTemp: 71, GPUW: 80, TotalW: 145}
	if s := text(full, 0); s != "FPS 58 | CPU 45%  44 Вт | GPU 97%  71°  80 Вт | Всего ≈145 Вт" {
		t.Error(s)
	}
	full.HelpW = 12
	if s := text(full, 230); !strings.HasSuffix(s, "Всего ≈145 из 230 Вт  батарея −12 Вт") {
		t.Error(s)
	}
	if s := text(hudSample{FPS: -1, CPULoad: 10, GPULoad: -1}, 230); s != "CPU 10%" {
		t.Error(s)
	}
	c := ParseConfig("hud = on\nhud_corner = br\nhud_opacity = 5\nhud_bg = 12\nhud_scale = 65\ncharger_w = 9999\nhud_show = fps, total\n")
	if g := ParseConfig(c.Serialize()); g.Hud != "on" || g.HudCorner != "br" || g.HudOpacity != 20 || g.HudBg != 12 || g.HudScale != 65 || g.ChargerW != 400 || len(g.HudShow) != 2 {
		t.Errorf("%+v", g)
	}
	if d := DefaultConfig(); d.Hud != "auto" || d.HudCorner != "tl" {
		t.Error("defaults")
	}
}
