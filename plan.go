package main

import (
	"bytes"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// The plain logic behind "make it last until", the word before an outage,
// the summary after one, the last per cents of the battery and the problem
// report. Nothing here talks to Windows, so all of it is covered by tests.

// ---------------------------------------------------------------- make it last until

const (
	goalLight   = "light" // until the power is back by the schedule
	goalMax     = 3
	goalReserve = 0.05 // of the battery stays untouched
)

// goalBright and goalCap are the brightness and the limit of the processor,
// per cent, at every step of saving. Step 0 is plain blackout mode.
var (
	goalBright = [goalMax + 1]int{0, 30, 20, 10}
	goalCap    = [goalMax + 1]int{100, 100, 80, 60}
)

// ParseGoal turns "HH:MM" into the nearest such moment ahead.
func ParseGoal(hm string, now time.Time) (time.Time, bool) {
	t, err := time.Parse("15:04", strings.TrimSpace(hm))
	if err != nil {
		return time.Time{}, false
	}
	at := time.Date(now.Year(), now.Month(), now.Day(), t.Hour(), t.Minute(), 0, 0, now.Location())
	if !at.After(now) {
		at = at.AddDate(0, 0, 1)
	}
	return at, true
}

// GoalNeed is the moment to last until and how many hours that takes. The
// schedule may be off by half an hour, so that is added to it.
func GoalNeed(goal string, st schedStatus, now time.Time) (until time.Time, hours float64, ok bool) {
	if goal == goalLight {
		if !st.Known || !st.Usable || st.State != powerOff || !st.ChangeAt.After(now) {
			return time.Time{}, 0, false
		}
		return st.ChangeAt, st.ChangeAt.Sub(now).Hours() + 0.5, true
	}
	t, err := time.Parse(time.RFC3339, goal)
	if err != nil || !t.After(now) {
		return time.Time{}, 0, false
	}
	return t, t.Sub(now).Hours(), true
}

// GoalTarget is the draw the laptop may afford, W.
func GoalTarget(wh, fullWh, hours float64) float64 {
	if hours <= 0 {
		return 0
	}
	return math.Max(0, wh-fullWh*goalReserve) / hours
}

// GoalStep picks the next step of saving. On battery the draw is measured,
// so it goes one step at a time and looks at what came of it. From a power
// bank there is nothing to measure, and the step follows from the shortage.
func GoalStep(level int, draw, target float64, measured bool, since time.Duration) int {
	if draw <= 0 {
		return level
	}
	if target <= 0 {
		return goalMax
	}
	r := draw / target
	if !measured {
		pick := func(r float64) int {
			switch {
			case r <= 1:
				return 0
			case r <= 1.12:
				return 1
			case r <= 1.3:
				return 2
			}
			return goalMax
		}
		want := pick(r)
		if want < level && pick(r*1.1) >= level {
			return level
		}
		return want
	}
	switch {
	case r > 1.05 && level < goalMax && since >= 3*time.Minute:
		return level + 1
	case r < 0.75 && level > 0 && since >= 10*time.Minute:
		return level - 1
	}
	return level
}

// GoalVerdict says whether the charge lasts until the chosen moment.
func GoalVerdict(wh, fullWh, draw float64, until, now time.Time) (text string, short bool) {
	if draw <= 0 || !until.After(now) {
		return "", false
	}
	have := math.Max(0, wh-fullWh*goalReserve) / draw
	if need := until.Sub(now).Hours(); have >= need {
		return "до " + until.Format("15:04") + " хватит, запас ≈" + FmtDur(have-need), false
	}
	end := now.Add(time.Duration(have * float64(time.Hour)))
	return "до " + until.Format("15:04") + " пока не хватает: заряда до ≈" + end.Format("15:04"), true
}

// ---------------------------------------------------------------- before an outage

// readyView is how ready the laptop is for the next outage.
type readyView struct {
	At     string   `json:"at"`
	End    string   `json:"end,omitempty"`
	Mins   int      `json:"mins"` // until it starts
	Pct    int      `json:"pct"`
	Bank   int      `json:"bank"` // per cent, -1 when there is none or the charge is not known
	Hp     string   `json:"hp,omitempty"`
	HpPct  int      `json:"hpPct"`
	Need   float64  `json:"need"`             // hours, with half an hour for the schedule
	Have   float64  `json:"have"`             // hours, -1 when the draw or the end is not known
	Charge []string `json:"charge,omitempty"` // what to put on the charger: laptop, bank, headphones
}

// OffEnd is when the outage that starts at the given moment ends; zero when
// the schedule does not reach that far.
func OffEnd(r schedRegion, group string, start, now time.Time) time.Time {
	line, midnight := minuteLine(r, group, now)
	from := int(start.Sub(midnight).Minutes())
	if from < 0 || from >= len(line) || line[from] != powerOff {
		return time.Time{}
	}
	for m := from; m < len(line); m++ {
		if line[m] != powerOff {
			return midnight.Add(time.Duration(m) * time.Minute)
		}
	}
	return time.Time{}
}

// ReadyFor sums up the charge before an outage. wh is the energy of the
// battery and the power bank together, draw is the usual draw without power.
func ReadyFor(now, at, end time.Time, pct, bank int, hp string, hpPct int, wh, draw float64) readyView {
	v := readyView{At: at.Format("15:04"), Mins: int(at.Sub(now).Minutes() + 0.5), Pct: pct, Bank: bank, Hp: hp, HpPct: hpPct, Have: -1}
	if !end.IsZero() {
		v.End = end.Format("15:04")
		v.Need = end.Sub(at).Hours() + 0.5
		if draw > 1 && wh > 0 {
			v.Have = wh / draw
		}
	}
	if pct < 80 {
		v.Charge = append(v.Charge, "laptop")
	}
	if bank >= 0 && bank < 80 {
		v.Charge = append(v.Charge, "bank")
	}
	if hp != "" && hpPct >= 0 && hpPct < 40 {
		v.Charge = append(v.Charge, "headphones")
	}
	return v
}

// ReadyText is the same in words, short enough for a Windows notification.
func ReadyText(v readyView) string {
	s := "Около " + v.At
	if v.End != "" {
		s += ", дадут ≈" + v.End
	}
	s += fmt.Sprintf(", сдвиг до получаса. Батарея %d%%", v.Pct)
	if v.Bank >= 0 {
		s += fmt.Sprintf(", павербанк ≈%d%%", v.Bank)
	}
	if v.Hp != "" && v.HpPct >= 0 {
		s += fmt.Sprintf(", наушники %d%%", v.HpPct)
	}
	s += "."
	if v.Have >= 0 {
		if v.Have >= v.Need {
			s += " До света должно хватить."
		} else {
			s += " До света может не хватить ≈" + FmtDur(v.Need-v.Have) + "."
		}
	}
	var list []string
	for _, c := range v.Charge {
		list = append(list, map[string]string{"laptop": "ноутбук", "bank": "павербанк", "headphones": "наушники"}[c])
	}
	if len(list) > 0 {
		s += " Стоит зарядить: " + strings.Join(list, ", ") + "."
	}
	return s
}

// ---------------------------------------------------------------- after an outage

// share is a program and its part of all the work of the processor.
type share struct {
	Name string `json:"name"`
	Pct  int    `json:"pct"`
}

// TopShares are the programs that kept the processor busy the most.
func TopShares(sec map[string]float64, n int) []share {
	total := 0.0
	for _, s := range sec {
		total += s
	}
	if total < 1 {
		return nil
	}
	var out []share
	for name, s := range sec {
		if p := int(s*100/total + 0.5); p >= 3 {
			out = append(out, share{name, p})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Pct != out[j].Pct {
			return out[i].Pct > out[j].Pct
		}
		return out[i].Name < out[j].Name
	})
	if len(out) > n {
		out = out[:n]
	}
	return out
}

// PruneShares keeps the list small: a long outage sees hundreds of programs.
func PruneShares(sec map[string]float64, max int) {
	if len(sec) <= max {
		return
	}
	names := make([]string, 0, len(sec))
	for n := range sec {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool { return sec[names[i]] > sec[names[j]] })
	rest := 0.0
	for _, n := range names[max/2:] {
		rest += sec[n]
		delete(sec, n)
	}
	sec[otherProcs] += rest
}

const (
	windowsProcs = "windows" // everything that belongs to the system itself
	otherProcs   = "other"
)

// SharesText is the list as it goes to outages.csv: "brave 34%, telegram 12%".
func SharesText(list []share) string {
	var p []string
	for _, s := range list {
		name := strings.NewReplacer(";", " ", ",", " ", "%", " ").Replace(s.Name)
		p = append(p, fmt.Sprintf("%s %d%%", name, s.Pct))
	}
	return strings.Join(p, ", ")
}

// ParseShares reads that list back.
func ParseShares(text string) []share {
	var out []share
	for _, p := range strings.Split(text, ",") {
		p = strings.TrimSpace(p)
		i := strings.LastIndex(p, " ")
		n := 0
		if i < 1 {
			continue
		}
		if _, err := fmt.Sscanf(p[i+1:], "%d%%", &n); err != nil || n <= 0 {
			continue
		}
		out = append(out, share{p[:i], n})
	}
	return out
}

const outagesHead = "начало;конец;минут;заряд в начале, %;заряд в конце, %;расход от батареи, Вт;взято у павербанка, Вт*ч;потратил ноутбук, Вт*ч;кто грузил процессор"

// UpgradeHead names the two columns added in 3.5.0 in a table begun earlier.
func UpgradeHead(data []byte) ([]byte, bool) {
	const old = "взято у павербанка, Вт*ч"
	line, rest, _ := bytes.Cut(data, []byte("\n"))
	if !strings.HasSuffix(strings.TrimRight(string(line), "\r"), old) {
		return data, false
	}
	return append([]byte("\xef\xbb\xbf"+outagesHead+"\r\n"), rest...), true
}

// OutageSummary is the word after an outage.
func OutageSummary(mins, pctA, pctB int, wh, bankWh float64, top []share) string {
	s := fmt.Sprintf("Без света %s, батарея %d%% → %d%%.", FmtDur(float64(mins)/60), pctA, pctB)
	if wh >= 1 {
		s += fmt.Sprintf(" Ноутбук потратил ≈%.0f Вт·ч", wh)
		if bankWh >= 1 {
			s += fmt.Sprintf(", павербанк отдал ≈%.0f", bankWh)
		}
		s += "."
	}
	if len(top) > 0 {
		if len(top) > 3 {
			top = top[:3]
		}
		s += " Процессор грузили: " + SharesText(top) + "."
	}
	return s
}

// ---------------------------------------------------------------- the last per cents

const (
	endNone   = iota
	endWarned // heavy programs were asked to close
	endSoon   // the laptop switches off in a minute
	endKept   // the user said no, or it is done: quiet until the charger is back
)

// EndStep is what to do about the last per cents of the battery.
func EndStep(cur, pct, limit int, onBattery bool) int {
	switch {
	case !onBattery:
		return endNone
	case cur < endSoon && pct <= limit:
		return endSoon
	case cur < endWarned && pct <= limit+2:
		return endWarned
	}
	return cur
}

// ---------------------------------------------------------------- the problem report

var botToken = regexp.MustCompile(`\d{6,}:[A-Za-z0-9_-]{30,}`)

// Redact takes out what nobody else should see: the token and the number of
// the Telegram chat, and the name of the user in the paths of files.
func Redact(text string, secrets []string, home string) string {
	text = botToken.ReplaceAllString(text, "***") // one used before is a secret too
	for _, s := range secrets {
		if len(s) >= 4 {
			text = strings.ReplaceAll(text, s, "***")
		}
	}
	if len(home) > 3 {
		for _, h := range []string{home, strings.ReplaceAll(home, `\`, `\\`), strings.ReplaceAll(home, `\`, "/")} {
			text = replaceFold(text, h, "%USERPROFILE%")
		}
	}
	return text
}

// replaceFold is ReplaceAll that does not care about the case of letters.
func replaceFold(s, old, new string) string {
	n := utf8.RuneCountInString(old)
	r := []rune(s)
	if n == 0 || len(r) < n {
		return s
	}
	first := strings.ToLower(string([]rune(old)[0]))
	var b strings.Builder
	for i := 0; i < len(r); {
		if i+n <= len(r) && strings.ToLower(string(r[i])) == first && strings.EqualFold(string(r[i:i+n]), old) {
			b.WriteString(new)
			i += n
			continue
		}
		b.WriteRune(r[i])
		i++
	}
	return b.String()
}
