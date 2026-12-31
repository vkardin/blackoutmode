package main

import (
	"path/filepath"
	"strings"
)

// Where the program lives and where it keeps its files.
//
// Installed: the program alone in its folder, settings and logs in AppData,
// the tables with the history in Documents. Portable: a "data" folder next
// to the program holds everything. A copy that is neither has just been
// downloaded, or is an old version that kept its files around itself: it
// shows the setup window.

const (
	exeName      = appID + ".exe"
	appID        = "BlackoutMode"
	portableDir  = "data"
	kindSetup    = "setup"
	kindPortable = "portable"
	kindInstall  = "installed"
)

type places struct {
	Kind   string
	Data   string // config.ini, state.json, schedule.json
	Tables string // power.csv, outages.csv
	Logs   string
}

func samePath(a, b string) bool {
	return a != "" && b != "" && strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

// PlacesFor tells what kind of copy lies in exeDir. homes are the folders
// the program is installed to.
func PlacesFor(exeDir string, homes []string, portable bool, appData, documents string) places {
	for _, h := range homes {
		if samePath(exeDir, h) {
			d := filepath.Join(appData, appID)
			p := places{Kind: kindInstall, Data: d, Tables: d, Logs: filepath.Join(d, "logs")}
			if documents != "" {
				p.Tables = filepath.Join(documents, appID)
			}
			return p
		}
	}
	if portable {
		d := filepath.Join(exeDir, portableDir)
		return places{Kind: kindPortable, Data: d, Tables: d, Logs: filepath.Join(d, "logs")}
	}
	return places{Kind: kindSetup, Data: exeDir, Tables: exeDir, Logs: exeDir}
}

// moveItem is one file of an old copy: where it goes, "" for the ones that
// are not needed any more.
type moveItem struct{ From, To string }

// MovePlan lays the files of an old copy out over the new places. names is
// what lies in the old folder; only the program's own files are touched.
func MovePlan(oldDir string, names []string, to places) []moveItem {
	var plan []moveItem
	for _, n := range names {
		dst := ""
		switch strings.ToLower(n) {
		case "config.ini", "state.json", "schedule.json":
			dst = filepath.Join(to.Data, n)
		case "power.csv", "outages.csv":
			dst = filepath.Join(to.Tables, n)
		case "log.txt", "ui.log":
			dst = filepath.Join(to.Logs, n)
		case "state.json.tmp", ".write-test":
		default:
			if !ownVersionFile(n) {
				continue
			}
		}
		from := filepath.Join(oldDir, n)
		if !samePath(from, dst) {
			plan = append(plan, moveItem{from, dst})
		}
	}
	return plan
}

// ownVersionFile tells the files older versions left behind: programs with
// a version in the name, their checksums and sources.
func ownVersionFile(name string) bool {
	rest, ok := strings.CutPrefix(name, appID+"-")
	if !ok {
		return false
	}
	for _, end := range []string{".exe", ".exe.sha256", "-src.zip", ".exe.part"} {
		if v, ok := strings.CutSuffix(rest, end); ok {
			return strings.Count(v, ".") == 2 && strings.Trim(v, "0123456789.") == ""
		}
	}
	return false
}

// TaskXML describes the task that starts the program with administrator
// rights without a question. logon adds the start together with Windows.
func TaskXML(exe, user string, logon bool) string {
	esc := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
	trigger := "<Triggers />"
	if logon {
		trigger = "<Triggers><LogonTrigger><Enabled>true</Enabled><UserId>" + esc.Replace(user) + "</UserId></LogonTrigger></Triggers>"
	}
	return `<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.2" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  ` + trigger + `
  <Principals><Principal id="Author"><UserId>` + esc.Replace(user) + `</UserId><LogonType>InteractiveToken</LogonType><RunLevel>HighestAvailable</RunLevel></Principal></Principals>
  <Settings>
    <MultipleInstancesPolicy>Parallel</MultipleInstancesPolicy>
    <DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>
    <StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>
    <AllowHardTerminate>true</AllowHardTerminate>
    <StartWhenAvailable>false</StartWhenAvailable>
    <AllowStartOnDemand>true</AllowStartOnDemand>
    <Enabled>true</Enabled>
    <Hidden>false</Hidden>
    <ExecutionTimeLimit>PT0S</ExecutionTimeLimit>
    <Priority>5</Priority>
  </Settings>
  <Actions Context="Author"><Exec><Command>` + esc.Replace(exe) + `</Command><Arguments>--task</Arguments></Exec></Actions>
</Task>`
}

// taskInfo is what the Task Scheduler says about our task.
type taskInfo struct {
	Exists bool
	Logon  bool   // starts together with Windows
	Exe    string // the program it starts
}

func ParseTask(xml string) taskInfo {
	t := taskInfo{Exists: strings.Contains(xml, "<Task "), Logon: strings.Contains(xml, "<LogonTrigger>")}
	if _, s, ok := strings.Cut(xml, "<Command>"); ok {
		s, _, _ = strings.Cut(s, "</Command>")
		s = strings.NewReplacer("&lt;", "<", "&gt;", ">", "&quot;", `"`, "&apos;", "'", "&amp;", "&").Replace(s)
		t.Exe = strings.Trim(strings.TrimSpace(s), `"`)
	}
	return t
}

// VersionCode packs "3.3.0" into a number that can be compared.
func VersionCode(v string) int {
	n := 0
	for i, p := range strings.SplitN(v, ".", 3) {
		x := 0
		for _, c := range p {
			if c >= '0' && c <= '9' {
				x = x*10 + int(c-'0')
			}
		}
		if i < 3 {
			n = n*1000 + x
		}
	}
	return n
}

// Buttons of the window's own title bar, as Windows calls them.
const (
	hitClient   = 1
	hitCaption  = 2
	hitMin      = 8
	hitMax      = 9
	hitTop      = 12
	hitTopLeft  = 13
	hitTopRight = 14
	hitClose    = 20
)

// CaptionHit tells what lies under a point of the title bar. x and y are in
// the window's client area, bar is the height of the bar, btn the width of
// a button and edge the strip for resizing, 0 when the window cannot be.
func CaptionHit(x, y, width, bar, btn, edge int, canMax bool) int {
	if y >= bar || y < 0 {
		return hitClient
	}
	if y < edge {
		switch {
		case x < edge:
			return hitTopLeft
		case x >= width-edge:
			return hitTopRight
		case x < width-3*btn:
			return hitTop
		}
	}
	n := (width - 1 - x) / btn
	switch {
	case x >= width || n == 0:
		return hitClose
	case n == 1 && canMax:
		return hitMax
	case n == 1 || n == 2 && canMax:
		return hitMin
	}
	return hitCaption
}
