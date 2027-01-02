package main

import (
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

func TestGoal(t *testing.T) {
	now := time.Date(2027, 1, 2, 18, 0, 0, 0, kyiv())
	if at, ok := ParseGoal("20:30", now); !ok || at.Sub(now) != 150*time.Minute {
		t.Errorf("ParseGoal today: %v %v", at, ok)
	}
	if at, ok := ParseGoal("07:00", now); !ok || at.Sub(now) != 13*time.Hour {
		t.Errorf("ParseGoal tomorrow: %v %v", at, ok)
	}
	for _, bad := range []string{"", "25:00", "abc"} {
		if _, ok := ParseGoal(bad, now); ok {
			t.Errorf("ParseGoal(%q) is accepted", bad)
		}
	}
	off := schedStatus{Known: true, Usable: true, State: powerOff, ChangeAt: now.Add(2 * time.Hour)}
	if _, h, ok := GoalNeed(goalLight, off, now); !ok || h != 2.5 {
		t.Errorf("until the power: %v %v", h, ok)
	}
	off.Usable = false
	if _, _, ok := GoalNeed(goalLight, off, now); ok {
		t.Error("an old schedule is trusted")
	}
	if _, _, ok := GoalNeed(now.Add(-time.Minute).Format(time.RFC3339), off, now); ok {
		t.Error("a moment in the past")
	}
	if w := GoalTarget(33, 60, 3); w != 10 {
		t.Errorf("GoalTarget: %v", w)
	}
	for _, c := range []struct {
		level        int
		draw, target float64
		measured     bool
		min          int
		want         int
	}{
		{0, 14, 10, true, 5, 1}, {1, 14, 10, true, 1, 1}, {3, 14, 10, true, 60, 3}, // one step at a time, never past the last
		{2, 9, 10, true, 60, 2}, {2, 7, 10, true, 5, 2}, {2, 7, 10, true, 11, 1}, {0, 2, 10, true, 60, 0},
		{0, 0, 10, true, 60, 0}, {1, 14, 0, true, 0, 3},
		{0, 9, 10, false, 0, 0}, {0, 11, 10, false, 0, 1}, {0, 12.5, 10, false, 0, 2}, {0, 20, 10, false, 0, 3},
		{1, 9.8, 10, false, 0, 1}, {1, 8, 10, false, 0, 0}, // no swinging at the edge
	} {
		if got := GoalStep(c.level, c.draw, c.target, c.measured, time.Duration(c.min)*time.Minute); got != c.want {
			t.Errorf("GoalStep %+v = %d", c, got)
		}
	}
	// a laptop whose draw follows the steps does last until the moment
	draws := [...]float64{16, 14, 11.5, 9}
	wh, level, since := 40.0, 0, time.Hour
	steps := 0
	for m := 0; m < 180; m++ { // three hours on 37 W*h: 16 W would not do
		next := GoalStep(level, draws[level], GoalTarget(wh, 60, (180-float64(m))/60), true, since)
		if next != level {
			level, since = next, 0
			steps++
		}
		wh -= draws[level] / 60
		since += time.Minute
	}
	if wh < 2 || steps > 20 {
		t.Errorf("simulated evening: %.1f Wh left after %d steps", wh, steps)
	}
	if s, short := GoalVerdict(33, 60, 15, now.Add(time.Hour), now); short || s != "до 19:00 хватит, запас ≈1 ч 00 мин" {
		t.Errorf("verdict: %q %v", s, short)
	}
	if s, short := GoalVerdict(33, 60, 15, now.Add(4*time.Hour), now); !short || !strings.Contains(s, "20:00") {
		t.Errorf("verdict: %q %v", s, short)
	}
}

func TestReady(t *testing.T) {
	now := time.Date(2027, 1, 2, 17, 15, 0, 0, kyiv())
	r := schedRegion{Days: []schedDay{{Date: "2027-01-02", Groups: map[string][]schedInterval{"2.1": {
		{From: "18:00", To: "21:30", Type: powerOff}}}}}}
	at := now.Add(45 * time.Minute)
	end := OffEnd(r, "2.1", at, now)
	if end.Format("15:04") != "21:30" {
		t.Errorf("OffEnd: %v", end)
	}
	if !OffEnd(r, "2.1", now, now).IsZero() {
		t.Error("OffEnd of a moment with power")
	}
	v := ReadyFor(now, at, end, 72, 55, "FiiO BTR", 20, 50, 14)
	if v.Mins != 45 || v.Need != 4 || len(v.Charge) != 3 || v.Have > v.Need {
		t.Errorf("ReadyFor: %+v", v)
	}
	text := ReadyText(v)
	if !strings.Contains(text, "может не хватить") || !strings.Contains(text, "ноутбук, павербанк, наушники") {
		t.Error(text)
	}
	if n := len(utf16.Encode([]rune(text))); n > 250 {
		t.Errorf("too long for a notification: %d", n)
	}
	v = ReadyFor(now, at, time.Time{}, 95, -1, "", -1, 50, 14)
	if v.Have != -1 || len(v.Charge) != 0 || strings.Contains(ReadyText(v), "павербанк") {
		t.Errorf("without the end: %+v %s", v, ReadyText(v))
	}
}

func TestOutageSummary(t *testing.T) {
	sec := map[string]float64{"brave": 340, "telegram": 120, windowsProcs: 400, "code; x, 50%": 100, "tiny": 5}
	top := TopShares(sec, 3)
	if len(top) != 3 || top[0].Name != windowsProcs || top[1] != (share{"brave", 35}) {
		t.Errorf("TopShares: %+v", top)
	}
	all := TopShares(sec, 9)
	back := ParseShares(SharesText(all))
	if len(back) != 4 || back[1] != all[1] || back[3].Pct != all[3].Pct {
		t.Errorf("there and back: %+v", back)
	}
	if TopShares(nil, 3) != nil || ParseShares("") != nil || SharesText(nil) != "" {
		t.Error("nothing is not nothing")
	}
	big := map[string]float64{}
	for i := 0; i < 100; i++ {
		big[strings.Repeat("x", i+1)] = float64(i)
	}
	PruneShares(big, 60)
	sum := 0.0
	for _, s := range big {
		sum += s
	}
	if len(big) != 31 || sum != 4950 {
		t.Errorf("PruneShares: %d, %v", len(big), sum)
	}
	s := OutageSummary(200, 84, 35, 42, 18, top)
	if s != "Без света 3 ч 20 мин, батарея 84% → 35%. Ноутбук потратил ≈42 Вт·ч, павербанк отдал ≈18. Процессор грузили: windows 41%, brave 35%, telegram 12%." {
		t.Error(s)
	}
	if n := len(utf16.Encode([]rune(s))); n > 250 {
		t.Errorf("too long for a notification: %d", n)
	}
	old := "\xef\xbb\xbfначало;конец;минут;заряд в начале, %;заряд в конце, %;расход от батареи, Вт;взято у павербанка, Вт*ч\r\n2026-12-30 10:00;2026-12-30 12:00;120;90;60;14.0;0\r\n"
	up, ok := UpgradeHead([]byte(old))
	if !ok || !strings.HasPrefix(string(up), "\xef\xbb\xbf"+outagesHead+"\r\n2026-12-30 10:00") {
		t.Errorf("UpgradeHead: %v %q", ok, up)
	}
	if _, again := UpgradeHead(up); again {
		t.Error("the head is upgraded twice")
	}
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.Local)
	d := BuildStats("", string(up)+"2026-12-31 08:00;2026-12-31 10:00;120;90;50;14.0;0;28;brave 34%, telegram 12%\r\n", now)
	if len(d.Outages) != 2 || d.Outages[0].Wh != 28 || len(d.Outages[0].Top) != 2 || d.Outages[1].Top != nil {
		t.Errorf("BuildStats: %+v", d.Outages)
	}
}

func TestEndStep(t *testing.T) {
	cur := endNone
	for _, c := range []struct {
		pct  int
		bat  bool
		want int
	}{{9, true, endNone}, {5, true, endWarned}, {4, true, endWarned}, {3, true, endSoon}, {2, true, endSoon}, {2, false, endNone}, {3, true, endSoon}} {
		if cur = EndStep(cur, c.pct, 3, c.bat); cur != c.want {
			t.Fatalf("%+v: %d", c, cur)
		}
	}
	if EndStep(endKept, 1, 3, true) != endKept {
		t.Error("the user said no")
	}
	c := ParseConfig("soft_end = 1\nsoft_end_pct = 50\n")
	if !c.SoftEnd || c.SoftEndPct != 20 || DefaultConfig().SoftEnd || ParseConfig(c.Serialize()).SoftEndPct != 20 {
		t.Errorf("settings: %v %d", c.SoftEnd, c.SoftEndPct)
	}
}

func TestRedact(t *testing.T) {
	in := `token 123456789:AAHfiqksKZ8WmR2zSjiQ7_v4TMAKdiHm9T0 chat 55501234 c:\users\kardin\Docs "C:\\Users\\Kardin\\x" other 987654321:BBHfiqksKZ8WmR2zSjiQ7_v4TMAKdiHm9T0 Київ`
	out := Redact(in, []string{"", "55501234"}, `C:\Users\Kardin`)
	for _, bad := range []string{"AAH", "BBH", "55501234", "ardin"} {
		if strings.Contains(out, bad) {
			t.Errorf("%q is left in %s", bad, out)
		}
	}
	if !strings.Contains(out, `%USERPROFILE%\Docs`) || !strings.HasSuffix(out, "Київ") {
		t.Error(out)
	}
}
