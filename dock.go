package main

import (
	"math"
	"regexp"
	"sort"
	"strings"
)

// USB hubs and docks. On battery their draw is already inside the measured
// one. On a power bank nothing can be measured, the program goes by the
// draw remembered from the battery, so it has to know whether a hub was
// connected back then and whether it is connected now.

// usbHub is one hub from the device list of Windows.
type usbHub struct {
	HW    string // vendor and product, "05E3:0610"
	Super bool   // the USB 3 half of a hub
}

var reVidPid = regexp.MustCompile(`^USB\\VID_([0-9A-F]{4})&PID_([0-9A-F]{4})\\`)

// ParseHub picks external hubs among USB devices. removal is the removal
// policy of Windows (1 means the device is never taken out), builtin is 1
// when Windows counts the device as a part of the laptop, 0 when it does
// not and -1 when it does not say.
func ParseHub(instance string, compat []string, service string, removal, builtin int) (usbHub, bool) {
	m := reVidPid.FindStringSubmatch(strings.ToUpper(instance))
	if m == nil || removal == 1 || builtin == 1 {
		return usbHub{}, false
	}
	ids := strings.ToUpper(strings.Join(compat, "|"))
	s := strings.ToUpper(service)
	if !strings.Contains(ids, `USB\CLASS_09`) && !strings.Contains(ids, "USB20_HUB") && !strings.Contains(ids, "USB30_HUB") &&
		s != "USBHUB" && s != "USBHUB3" {
		return usbHub{}, false
	}
	return usbHub{HW: m[1] + ":" + m[2], Super: strings.Contains(ids, "USB30_HUB") || strings.Contains(ids, "PROT_03")}, true
}

// dockInfo is everything that hangs on the laptop through hubs. A dock is
// several hubs in one case, so they are taken together.
type dockInfo struct {
	Key   string // the hubs in a fixed order, empty when there are none
	Super bool
}

func DockOf(hubs []usbHub) dockInfo {
	var d dockInfo
	seen := map[string]bool{}
	var ids []string
	for _, h := range hubs {
		d.Super = d.Super || h.Super
		if !seen[h.HW] {
			seen[h.HW] = true
			ids = append(ids, h.HW)
		}
	}
	sort.Strings(ids)
	d.Key = strings.Join(ids, "+")
	return d
}

// SkipHubs takes the hubs the user called a part of the laptop out of the
// list, one for one: a dock with the same chip inside still counts.
func SkipHubs(hubs []usbHub, ignore []string) []usbHub {
	left := map[string]int{}
	for _, id := range ignore {
		left[id]++
	}
	var out []usbHub
	for _, h := range hubs {
		if left[h.HW] > 0 {
			left[h.HW]--
			continue
		}
		out = append(out, h)
	}
	return out
}

// dockSaved is a measured dock.
type dockSaved struct {
	Watts float64 `json:"w"`
	At    string  `json:"at"`
}

// Typical draw until the dock is measured: docks with USB 3 and video take
// 1 to 3 W with nothing in them, a simple USB 2 hub a fraction of a watt.
const (
	dockGuessSuper = 2.0
	dockGuessPlain = 0.5
)

// DockWatts is the draw of a dock and whether it was measured.
func DockWatts(saved map[string]dockSaved, d dockInfo) (float64, bool) {
	if d.Key == "" {
		return 0, false
	}
	if s, ok := saved[d.Key]; ok {
		return s.Watts, true
	}
	// the same dock through another port or cable may show only a part of
	// its hubs: its figure is still a better guess than the typical one
	best, bestN := "", 0
	for k := range saved {
		if n := commonHubs(k, d.Key); n > bestN || n == bestN && n > 0 && k < best {
			best, bestN = k, n
		}
	}
	if bestN > 0 {
		return saved[best].Watts, false
	}
	if d.Super {
		return dockGuessSuper, false
	}
	return dockGuessPlain, false
}

// commonHubs counts the hubs of a when all of them are in b or the other
// way round, 0 otherwise.
func commonHubs(a, b string) int {
	x, y := strings.Split(a, "+"), strings.Split(b, "+")
	if len(x) > len(y) {
		x, y = y, x
	}
	for _, h := range x {
		if !inStrings(y, h) {
			return 0
		}
	}
	return len(x)
}

func inStrings(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// LearnShare keeps, next to a remembered draw, which part of it was learned
// with which dock connected. It moves at the pace of LearnDraw. A nil old
// means nothing is known, as in the files of older versions: then the
// remembered draw is taken to include what is connected now.
func LearnShare(old map[string]float64, dock string) map[string]float64 {
	out := map[string]float64{}
	if old == nil {
		if dock != "" {
			out[dock] = 1
		}
		return out
	}
	for k, v := range old {
		if v *= 0.9; v >= 0.01 {
			out[k] = v
		}
	}
	if dock != "" {
		out[dock] += 0.1
	}
	return out
}

// AdjustDraw turns a remembered draw into the draw with what is connected
// now: the docks it was learned with are taken out, the present one is
// added. Without a record of the docks the draw stays as it is.
func AdjustDraw(w float64, share map[string]float64, now float64, watts func(key string) float64) float64 {
	if share == nil || w < 1 {
		return w
	}
	base := w
	for k, v := range share {
		base -= v * watts(k)
	}
	return math.Max(base, w/2) + now
}

// HoursGained is how much longer the charge lasts without the dock.
func HoursGained(wh, w, dock float64) float64 {
	if wh <= 0 || dock <= 0 || w-dock < 1 {
		return 0
	}
	return wh/(w-dock) - wh/w
}

// Measuring a dock: with it, without it, with it again. The third part
// shows whether the laptop did the same work all along; if not, the result
// is thrown away instead of being shown as a figure.
const (
	dockSettle = 6  // ticks to let the battery gauge catch up: 30 seconds
	dockTake   = 12 // ticks of measuring: one minute
	dockWait   = 36 // ticks to wait for the dock to be taken out or put back
)

type dockRun struct {
	Key   string
	Phase int // 1 with the dock, 2 wait until it is out, 3 without it, 4 wait until it is back, 5 with it again
	Ticks int
	list  []float64
	A, B  float64
	Watts float64
	Done  bool
	Err   string // "docktime", "dockmoved", "docknoise", "docknoread"
}

// Step feeds one tick: the draw on battery (0 without a reading) and the
// key of the dock that is connected now.
func (r *dockRun) Step(w float64, dock string) {
	r.Ticks++
	switch r.Phase {
	case 2, 4:
		want := ""
		if r.Phase == 4 {
			want = r.Key
		}
		if dock == want {
			r.next()
		} else if r.Ticks >= dockWait {
			r.fail("docktime")
		}
		return
	case 1, 5:
		if dock != r.Key {
			r.fail("dockmoved")
			return
		}
	case 3:
		if dock != "" {
			r.fail("dockmoved")
			return
		}
	}
	if r.Ticks > dockSettle && w > 0.5 {
		r.list = append(r.list, w)
	}
	if r.Ticks < dockSettle+dockTake {
		return
	}
	if len(r.list) < dockTake/2 {
		r.fail("docknoread")
		return
	}
	m := median(r.list)
	switch r.Phase {
	case 1:
		r.A = m
	case 3:
		r.B = m
	case 5:
		diff := (r.A+m)/2 - r.B
		if math.Abs(r.A-m) > math.Max(1, 0.1*r.B) || diff < -0.7 || diff > 15 {
			r.fail("docknoise")
			return
		}
		r.Watts, r.Done = math.Round(math.Max(diff, 0)*10)/10, true
		return
	}
	r.next()
}

func (r *dockRun) next()           { r.Phase, r.Ticks, r.list = r.Phase+1, 0, nil }
func (r *dockRun) fail(why string) { r.Err, r.Done = why, true }

// SecondsLeft is how long the present part still takes, with 5-second ticks.
func (r *dockRun) SecondsLeft() int {
	if r.Phase == 2 || r.Phase == 4 {
		return (dockWait - r.Ticks) * 5
	}
	return (dockSettle + dockTake - r.Ticks) * 5
}

func median(list []float64) float64 {
	s := append([]float64(nil), list...)
	sort.Float64s(s)
	n := len(s)
	if n == 0 {
		return 0
	}
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}
