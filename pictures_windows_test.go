//go:build windows

package main

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Pictures of the tray panel and the widget with made-up figures:
// BM_PICTURES=folder go test -run Pictures .
func TestPictures(t *testing.T) {
	dir := os.Getenv("BM_PICTURES")
	if dir == "" {
		t.Skip("BM_PICTURES is not set")
	}
	os.MkdirAll(dir, 0o755)
	name := ""
	onPaint = func(px []byte, w, h int) {
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		for i := 0; i < w*h; i++ {
			img.Set(i%w, i/w, color.RGBA{px[i*4+2], px[i*4+1], px[i*4], px[i*4+3]})
		}
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		png.Encode(f, img)
	}
	defer func() { onPaint = nil }()

	now := time.Now().In(kyiv())
	hm := func(d time.Duration) string { return now.Add(d).Format("15:04") }
	day := func(d time.Time, iv ...schedInterval) schedDay {
		return schedDay{Date: d.Format("2006-01-02"), Groups: map[string][]schedInterval{"1.1": iv}}
	}
	make := func(mode string, pct int, ac bool) *app {
		a := &app{cfg: DefaultConfig(), batOK: true, prevAC: -1}
		a.cfg.Region, a.cfg.Group, a.cfg.Schedule, a.cfg.PowerbankWh, a.cfg.BuildMode = "test", "1.1", true, 150, true
		a.st.Mode = mode
		a.bat = batteryState{BatteryPresent: 1, MaxCapacity: 65000, RemainingCapacity: uint32(650 * pct), Rate: -11000}
		if ac {
			a.bat.AcOnLine, a.bat.Charging, a.bat.Rate = 1, 1, 32000
		}
		a.draws = []float64{11, 11, 11}
		a.drawsLong = a.draws
		a.sched.loaded, a.sched.id = true, "test"
		a.sched.region = schedRegion{ID: "test", Status: "ok", FetchedAt: now.UTC().Format(time.RFC3339), Days: []schedDay{
			day(now, schedInterval{From: hm(-time.Hour), To: hm(2 * time.Hour), Type: powerOff})}}
		return a
	}
	off := make(modeBlackout, 78, false)
	off.track = &tracked{Kind: modeLite}
	on := make("", 34, true)
	on.sched.region.Days[0].Groups["1.1"][0].From = hm(90 * time.Minute)
	on.sched.region.Days[0].Groups["1.1"][0].To = hm(4 * time.Hour)
	on.update = "v9.9.9"
	low := make(modeBlackout, 9, false)
	for _, c := range []struct {
		name string
		a    *app
	}{{"panel-off", off}, {"panel-on", on}, {"panel-low", low}} {
		name = c.name
		c.a.fly.shown, c.a.fly.frame = true, 9
		c.a.drawFly(true)
		name = "widget" + c.name[5:]
		c.a.drawWidget(WidgetView(c.a.widgetInput(), c.a.schedStatus(), c.a.schedAhead(widgetAheadHours), now), c.a.widgetBars())
	}
	name = "hud"
	low.widgetKey = ""
	low.drawHud(HudView(hudSample{FPS: 58, CPULoad: 45, CPUW: 44, GPULoad: 97, GPUTemp: 71, GPUW: 80, TotalW: 145},
		low.cfg.HudShow, 230), rect{0, 0, 1920, 1080})
	name = "hud-small"
	low.cfg.HudOpacity, low.cfg.HudBg, low.cfg.HudScale = 42, 15, 85
	low.drawHud(HudView(hudSample{FPS: 33, CPULoad: 62, CPUW: 43, GPULoad: 21, GPUTemp: 54, GPUW: 27, TotalW: 93},
		low.cfg.HudShow, 230), rect{0, 0, 1920, 1200})
	for kind := 0; kind < 4; kind++ {
		name = "badge-" + string(rune('0'+kind))
		onPaint(RenderIcon(64, kind), 64, 64)
	}
}
