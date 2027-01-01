package main

import (
	"fmt"
	"strings"
)

// hudSample is one second of a game as the overlay shows it. Zero watts and
// a load below zero mean that the figure could not be read.
type hudSample struct {
	FPS     float64 // below zero: not known
	CPULoad float64
	CPUW    float64
	GPULoad float64
	GPUTemp int
	GPUW    float64
	TotalW  float64 // the estimate for the whole laptop
	HelpW   float64 // what the battery adds because the charger is not enough
}

// hudCell is a caption and a figure of the overlay.
type hudCell struct {
	Label, Value string
	Color        [3]byte
}

const (
	hudRestW  = 15   // the screen, fans, memory, drive and board while a game runs
	hudCPUEff = 0.88 // the processor meter stands behind its power converters, they lose the rest
	hudBatEff = 0.9  // the same for charging the battery
)

// TotalWatts estimates what the laptop takes from its charger. Windows has
// no meter on that wire: the processor and the video card report their own
// draw, charging is known from the battery, the rest is a typical figure.
// Without one of the two big parts there is nothing to build on.
func TotalWatts(cpuW, gpuW, chargeW, hubW float64) float64 {
	if cpuW <= 0 || gpuW <= 0 {
		return 0
	}
	t := cpuW/hudCPUEff + gpuW + hudRestW + hubW
	if chargeW > 0 {
		t += chargeW / hudBatEff
	}
	return t
}

// HudView lays the figures out as cells, only the ones that are known.
func HudView(s hudSample, show []string, chargerW int) []hudCell {
	var out []hudCell
	join := func(parts ...string) string {
		var p []string
		for _, x := range parts {
			if x != "" {
				p = append(p, x)
			}
		}
		return strings.Join(p, "  ")
	}
	part := func(ok bool, format string, v float64) string {
		if !ok {
			return ""
		}
		return fmt.Sprintf(format, v)
	}
	for _, k := range show {
		c := hudCell{Color: wPlain}
		switch k {
		case "fps":
			c.Label, c.Value, c.Color = "FPS", part(s.FPS >= 0, "%.0f", s.FPS), colorOK
		case "cpu":
			c.Label, c.Value = "CPU", join(part(s.CPULoad >= 0, "%.0f%%", s.CPULoad), part(s.CPUW > 0, "%.0f Вт", s.CPUW))
		case "gpu":
			c.Label, c.Value = "GPU", join(part(s.GPULoad >= 0, "%.0f%%", s.GPULoad), part(s.GPUTemp > 0, "%.0f°", float64(s.GPUTemp)),
				part(s.GPUW > 0, "%.0f Вт", s.GPUW))
		case "total":
			c.Label = "Всего"
			if s.TotalW > 0 {
				c.Value = fmt.Sprintf("≈%.0f Вт", s.TotalW)
				if chargerW > 0 {
					c.Value = fmt.Sprintf("≈%.0f из %d Вт", s.TotalW, chargerW)
					if s.TotalW >= float64(chargerW)*0.95 {
						c.Color = colorBank
					}
				}
			}
			if s.HelpW >= 1 {
				c.Value, c.Color = join(c.Value, fmt.Sprintf("батарея −%.0f Вт", s.HelpW)), colorBank
			}
		}
		if c.Value != "" {
			out = append(out, c)
		}
	}
	return out
}

// hudGap is how far the line stands from the corner of the screen, in pixels.
const hudGap = 1

// HudBgAlpha gives the panel its own opacity. The whole line is then drawn
// with the opacity of the text, so the panel cannot be denser than the text.
func HudBgAlpha(bg, text int) float64 {
	if text <= 0 {
		return 0
	}
	return min(1, float64(max(0, bg))/float64(text))
}

var wPlain = [3]byte{0xff, 0xf5, 0xd6}

// SteamShowsFPS tells from Steam's localconfig.vdf whether its own
// performance monitor is on: the setting is the corner it stands in, 0 is off.
func SteamShowsFPS(vdf string) bool {
	const key = `"ingameoverlayshowfpscorner"`
	i := strings.Index(strings.ToLower(vdf), key)
	if i < 0 || i+len(key) > len(vdf) {
		return false
	}
	p := strings.SplitN(vdf[i+len(key):], `"`, 3)
	return len(p) == 3 && strings.TrimSpace(p[0]) == "" && p[1] != "" && p[1] != "0"
}

const second100ns = 10_000_000

// FrameRate counts frames per second over the last second of the frame
// times (in 100 ns). They arrive in batches, so the second ends at the
// newest frame and not at the clock. A picture that stands still gives 0.
func FrameRate(times []int64, now int64) float64 {
	n := len(times)
	if n < 2 || now-times[n-1] > 3*second100ns {
		return 0
	}
	last, first := times[n-1], n-1
	for first > 0 && last-times[first-1] <= second100ns {
		first--
	}
	if first == n-1 { // slower than one frame a second
		first--
	}
	span := last - times[first]
	if span <= 0 {
		return 0
	}
	return float64(n-1-first) * second100ns / float64(span)
}
