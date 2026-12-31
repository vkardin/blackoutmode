//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	pShellExecuteEx      = shell32.NewProc("ShellExecuteExW")
	pSendMessageTimeout  = user32.NewProc("SendMessageTimeoutW")
	pAllowSetForeground  = user32.NewProc("AllowSetForegroundWindow")
	pWaitForSingleObject = kernel32.NewProc("WaitForSingleObject")
	pGetExitCodeProcess  = kernel32.NewProc("GetExitCodeProcess")
	pCloseHandle2        = kernel32.NewProc("CloseHandle")
	pSetFileAttributes   = kernel32.NewProc("SetFileAttributesW")
	pRegDeleteKey        = advapi32.NewProc("RegDeleteKeyW")
)

const (
	portableMark = "portable.txt"
	cleanupName  = "cleanup.json"
	uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\` + appID
)

func knownDir(id *windows.KNOWNFOLDERID, env string) string {
	if p, err := windows.KnownFolderPath(id, 0); err == nil && p != "" {
		return p
	}
	return os.Getenv(env)
}

func adminHome() string {
	return filepath.Join(knownDir(windows.FOLDERID_ProgramFiles, "ProgramFiles"), appID)
}
func userHome() string {
	return filepath.Join(knownDir(windows.FOLDERID_LocalAppData, "LOCALAPPDATA"), "Programs", appID)
}
func roaming() string { return knownDir(windows.FOLDERID_RoamingAppData, "APPDATA") }

func canWrite(dir string) bool {
	if os.MkdirAll(dir, 0o755) != nil {
		return false
	}
	f, err := os.CreateTemp(dir, ".write-test")
	if err != nil {
		return false
	}
	f.Close()
	os.Remove(f.Name())
	return true
}

func exists(path string) bool { _, err := os.Stat(path); return err == nil }

func placesOf(exeDir string) places {
	docs := ""
	if d, err := windows.KnownFolderPath(windows.FOLDERID_Documents, 0); err == nil {
		docs = d
	}
	return PlacesFor(exeDir, []string{adminHome(), userHome()}, exists(filepath.Join(exeDir, portableDir, portableMark)), roaming(), docs)
}

// here is where this copy lives. Folders that cannot be written to (a
// read-only stick, Documents closed by Windows) are replaced by AppData.
var here = sync.OnceValue(func() places {
	exe, err := os.Executable()
	if err != nil {
		exe = exeName
	}
	p := placesOf(filepath.Dir(exe))
	if p.Kind == kindSetup {
		p.Logs = os.TempDir()
		return p
	}
	if !canWrite(p.Data) {
		p.Data = filepath.Join(roaming(), appID)
		p.Tables, p.Logs = p.Data, filepath.Join(p.Data, "logs")
		os.MkdirAll(p.Data, 0o755)
	}
	if !canWrite(p.Tables) {
		p.Tables = p.Data
	}
	os.MkdirAll(p.Logs, 0o755)
	return p
})

// ---------------------------------------------------------------- one copy at a time

func msgNumber(name string) uintptr {
	n, _, _ := pRegisterWindowMsg.Call(uintptr(unsafe.Pointer(u16(appName + name))))
	return n
}

func runningWindow() uintptr {
	h, _, _ := pFindWindow.Call(uintptr(unsafe.Pointer(u16(wndClass))), 0)
	return h
}

func ask(h, msg, wp, lp uintptr) uintptr {
	var res uintptr
	pSendMessageTimeout.Call(h, msg, wp, lp, 2, 3000, uintptr(unsafe.Pointer(&res)))
	return res
}

// showRunning asks the copy that already runs to open its window. It
// refuses when this one is newer or has more rights and should replace it.
func showRunning() bool {
	h := runningWindow()
	if h == 0 {
		return false
	}
	pAllowSetForeground.Call(^uintptr(0))
	elevated := uintptr(0)
	if isElevated() {
		elevated = 1
	}
	return ask(h, msgNumber("Show"), elevated, uintptr(VersionCode(version))) == 1
}

func (a *app) onShow(callerElevated bool, callerVersion int) uintptr {
	if a.closing || callerVersion > VersionCode(version) || callerElevated && !a.elevated {
		return 0
	}
	a.post(func() { a.openUI("") })
	return 1
}

func waitWindow(up bool, limit time.Duration) bool {
	for end := time.Now().Add(limit); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
		if (runningWindow() != 0) == up {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------- the task

func taskNow() taskInfo {
	out, err := runHidden(schtasksExe(), "/Query", "/TN", appName, "/XML")
	if err != nil {
		return taskInfo{}
	}
	t := ParseTask(out)
	t.Exists = true
	return t
}

func createTask(exe, who string, logon bool) (string, bool) {
	if who == "" {
		u, err := user.Current()
		if err != nil {
			return err.Error(), false
		}
		who = u.Username
	}
	buf := []byte{0xFF, 0xFE}
	for _, c := range utf16.Encode([]rune(strings.ReplaceAll(TaskXML(exe, who, logon), "\n", "\r\n"))) {
		buf = append(buf, byte(c), byte(c>>8))
	}
	f, err := os.CreateTemp("", appName+"-task-*.xml")
	if err != nil {
		return err.Error(), false
	}
	defer os.Remove(f.Name())
	_, err = f.Write(buf)
	f.Close()
	if err != nil {
		return err.Error(), false
	}
	out, err := runHidden(schtasksExe(), "/Create", "/TN", appName, "/XML", f.Name(), "/F")
	return out, err == nil
}

func runTask() bool {
	_, err := runHidden(schtasksExe(), "/Run", "/TN", appName)
	return err == nil
}

// startByTask starts this program with administrator rights through its
// task, without a question from Windows. False when there is no such task.
func startByTask() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	if t := taskNow(); !t.Exists || !samePath(t.Exe, exe) {
		return false
	}
	return runTask() && waitWindow(true, 8*time.Second)
}

// runElevated runs this file with administrator rights and waits for it.
func runElevated(args ...string) (int, error) {
	exe, err := os.Executable()
	if err != nil {
		return -1, err
	}
	for i := range args {
		args[i] = syscall.EscapeArg(args[i])
	}
	var info struct {
		Size, Mask                    uint32
		Hwnd                          uintptr
		Verb, File, Params, Directory *uint16
		Show                          int32
		InstApp, IDList               uintptr
		Class                         *uint16
		KeyClass                      uintptr
		HotKey                        uint32
		Icon, Process                 uintptr
	}
	info.Size, info.Mask = uint32(unsafe.Sizeof(info)), 0x40|0x100 // keep the process handle, no asynchronous start
	info.Verb, info.File, info.Params, info.Show = u16("runas"), u16(exe), u16(strings.Join(args, " ")), 1
	if r, _, _ := pShellExecuteEx.Call(uintptr(unsafe.Pointer(&info))); r == 0 || info.Process == 0 {
		return -1, errors.New("norights")
	}
	defer pCloseHandle2.Call(info.Process)
	pWaitForSingleObject.Call(info.Process, 120000)
	code := uint32(1)
	pGetExitCodeProcess.Call(info.Process, uintptr(unsafe.Pointer(&code)))
	return int(code), nil
}

// ---------------------------------------------------------------- files

// putProgram writes the program into dir under its constant name. A running
// copy cannot be overwritten, but it can be renamed.
func putProgram(dir string, data []byte) (undo func(), err error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	dst, next, old := filepath.Join(dir, exeName), filepath.Join(dir, appID+".new.exe"), filepath.Join(dir, appID+".old.exe")
	if err := os.WriteFile(next, data, 0o755); err != nil {
		return nil, err
	}
	os.Remove(old)
	had := exists(dst)
	if had {
		if err := os.Rename(dst, old); err != nil {
			os.Remove(next)
			return nil, err
		}
	}
	undo = func() {
		if had {
			os.Remove(dst)
			os.Rename(old, dst)
		}
	}
	if err := os.Rename(next, dst); err != nil {
		undo()
		os.Remove(next)
		return nil, err
	}
	return undo, nil
}

// dropProgram removes the program from dir, and dir itself once it is empty.
func dropProgram(dir string) {
	for _, n := range []string{exeName, appID + ".old.exe", appID + ".new.exe"} {
		os.Remove(filepath.Join(dir, n))
	}
	os.Remove(dir)
}

func selfData() ([]byte, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	return os.ReadFile(exe)
}

// adminInstall is the part that needs administrator rights: the program in
// Program Files and the task that starts it without a question.
func adminInstall(who string, logon bool) error {
	if !takeOver() {
		return errors.New("running")
	}
	data, err := selfData()
	if err != nil {
		return errors.New("files")
	}
	if _, err := putProgram(adminHome(), data); err != nil {
		uiLog("setup: %v", err)
		return errors.New("files")
	}
	if out, ok := createTask(filepath.Join(adminHome(), exeName), who, logon); !ok {
		uiLog("setup: task: %s", out)
		return errors.New("task")
	}
	return nil
}

func adminRemove() error {
	if taskNow().Exists {
		if out, err := runHidden(schtasksExe(), "/Delete", "/TN", appName, "/F"); err != nil {
			uiLog("remove: task: %s", out)
			return errors.New("task")
		}
	}
	removeHome(adminHome())
	return nil
}

// removeHome removes an installed copy, even the one that is running now.
func removeHome(dir string) {
	exe, _ := os.Executable()
	if !samePath(filepath.Dir(exe), dir) {
		dropProgram(dir)
		return
	}
	sys := filepath.Join(os.Getenv("SystemRoot"), "System32")
	q := func(n string) string { return `"` + filepath.Join(dir, n) + `"` }
	cmd := exec.Command(filepath.Join(sys, "cmd.exe"))
	cmd.Dir = sys
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow,
		// this very file is in use until the last message is closed, so it is tried again and again
		CmdLine: `cmd.exe /d /c "for /l %i in (1,1,300) do @(ping -n 3 127.0.0.1 >nul & del /q ` + q(exeName) + " " + q(appID+".old.exe") + " " + q(appID+".new.exe") +
			` 2>nul & if not exist ` + q(exeName) + ` (rmdir "` + dir + `" & exit))"`}
	cmd.Start()
}

var adminErrors = []string{"", "running", "files", "task"}

func exitCode(err error) int {
	if err == nil {
		return 0
	}
	for i, e := range adminErrors {
		if e == err.Error() {
			return 20 + i
		}
	}
	return 1
}

// elevatedDo runs f here when there are rights, or the same thing in an
// elevated copy of the program.
func elevatedDo(f func() error, args ...string) error {
	if isElevated() {
		return f()
	}
	code, err := runElevated(args...)
	if err != nil {
		return err
	}
	if code == 0 {
		return nil
	}
	if code > 20 && code-20 < len(adminErrors) {
		return errors.New(adminErrors[code-20])
	}
	return errors.New("any")
}

// oldHomes are the folders where older copies kept their files.
func oldHomes() []string {
	var dirs []string
	add := func(exe string) {
		if exe == "" {
			return
		}
		d := filepath.Dir(exe)
		for _, x := range dirs {
			if samePath(x, d) {
				return
			}
		}
		if placesOf(d).Kind == kindSetup && (exists(filepath.Join(d, "config.ini")) || exists(filepath.Join(d, "state.json"))) {
			dirs = append(dirs, d)
		}
	}
	if h := runningWindow(); h != 0 {
		var pid uint32
		pGetWindowThreadPID.Call(h, uintptr(unsafe.Pointer(&pid)))
		add(procPath(pid))
	}
	exe, _ := os.Executable()
	add(exe)
	if v, ok := autostartValue(); ok {
		add(strings.Trim(v, `"`))
	}
	add(taskNow().Exe)
	add(filepath.Join(roaming(), appID, exeName))
	return dirs
}

// copyNewer copies a file with its time, unless the one in place is newer.
func copyNewer(from, to string) error {
	src, err := os.Stat(from)
	if err != nil {
		return err
	}
	if dst, err := os.Stat(to); err == nil && !src.ModTime().After(dst.ModTime()) {
		return nil
	}
	data, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(to, data, 0o644); err != nil {
		return err
	}
	return os.Chtimes(to, src.ModTime(), src.ModTime())
}

func fileNames(dir string) []string {
	var names []string
	list, _ := os.ReadDir(dir)
	for _, e := range list {
		if !e.IsDir() {
			names = append(names, e.Name())
		}
	}
	return names
}

// moveIn brings the settings and the history of old copies to the new
// place. The old files stay until the new copy has started from here.
func moveIn(homes []string, to places) error {
	for _, d := range []string{to.Data, to.Tables, to.Logs} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	for _, home := range homes {
		for _, m := range MovePlan(home, fileNames(home), to) {
			if m.To == "" {
				continue
			}
			if err := copyNewer(m.From, m.To); err != nil {
				return err
			}
		}
	}
	if len(homes) > 0 {
		data, _ := json.Marshal(homes)
		return os.WriteFile(filepath.Join(to.Data, cleanupName), data, 0o644)
	}
	return nil
}

// tidyUp runs a while after the start: the program works from its new
// place, so what older copies left behind goes to the recycle bin. Only
// files the program knows as its own are touched.
func tidyUp(log func(string, ...any)) {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	os.Remove(filepath.Join(filepath.Dir(exe), appID+".old.exe"))
	p := here()
	var gone []string
	mark := filepath.Join(p.Data, cleanupName)
	if data, err := os.ReadFile(mark); err == nil {
		var homes []string
		json.Unmarshal(data, &homes)
		for _, home := range homes {
			for _, m := range MovePlan(home, fileNames(home), p) {
				if (m.To == "" || exists(m.To)) && !samePath(m.From, exe) {
					gone = append(gone, m.From)
				}
			}
		}
	}
	if p.Kind == kindPortable {
		for _, n := range fileNames(filepath.Dir(exe)) {
			if f := filepath.Join(filepath.Dir(exe), n); ownVersionFile(n) && !samePath(f, exe) {
				gone = append(gone, f)
			}
		}
	}
	if len(gone) == 0 || toRecycleBin(gone) {
		os.Remove(mark)
	}
	if len(gone) > 0 {
		log("files of older versions moved to the recycle bin: %v", gone)
	}
}

// dressFolder gives the folder with the tables the icon of the program.
func dressFolder(dir, exe string) {
	ini := filepath.Join(dir, "desktop.ini")
	buf := []byte{0xFF, 0xFE}
	for _, c := range utf16.Encode([]rune("[.ShellClassInfo]\r\nIconResource=" + exe + ",0\r\nInfoTip=BlackoutMode: расход и отключения\r\n")) {
		buf = append(buf, byte(c), byte(c>>8))
	}
	pSetFileAttributes.Call(uintptr(unsafe.Pointer(u16(ini))), 0x80)
	if os.WriteFile(ini, buf, 0o644) != nil {
		return
	}
	pSetFileAttributes.Call(uintptr(unsafe.Pointer(u16(ini))), 0x2|0x4) // hidden, system
	pSetFileAttributes.Call(uintptr(unsafe.Pointer(u16(dir))), 0x1)     // Windows reads desktop.ini only in such folders
}

func shortcutPath(desktop bool) string {
	if desktop {
		return filepath.Join(knownDir(windows.FOLDERID_Desktop, "USERPROFILE"), appID+".lnk")
	}
	return filepath.Join(knownDir(windows.FOLDERID_Programs, "APPDATA"), appID+".lnk")
}

func makeShortcut(link, exe string) error {
	os.Setenv("BM_LINK", link)
	os.Setenv("BM_EXE", exe)
	os.Remove(link)
	if _, err := runPS(`$s=(New-Object -ComObject WScript.Shell).CreateShortcut($env:BM_LINK);$s.TargetPath=$env:BM_EXE;$s.WorkingDirectory=(Split-Path $env:BM_EXE);$s.Save()`); err != nil {
		return err
	}
	if !exists(link) {
		return errors.New("no shortcut")
	}
	return nil
}

// ---------------------------------------------------------------- list of installed programs

func regSet(h uintptr, name string, val any) {
	switch v := val.(type) {
	case string:
		u := append(utf16.Encode([]rune(v)), 0)
		pRegSetValueEx.Call(h, uintptr(unsafe.Pointer(u16(name))), 0, 1, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)*2))
	case uint32:
		pRegSetValueEx.Call(h, uintptr(unsafe.Pointer(u16(name))), 0, 4, uintptr(unsafe.Pointer(&v)), 4)
	}
}

func registerProgram(exe string) {
	var h uintptr
	if r, _, _ := pRegCreateKeyEx.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(u16(uninstallKey))), 0, 0, 0, 0x0002, 0, uintptr(unsafe.Pointer(&h)), 0); r != 0 {
		return
	}
	defer pRegCloseKey.Call(h)
	size := uint32(0)
	if fi, err := os.Stat(exe); err == nil {
		size = uint32(fi.Size() / 1024)
	}
	regSet(h, "DisplayName", appName)
	regSet(h, "DisplayVersion", version)
	regSet(h, "Publisher", "vkardin")
	regSet(h, "DisplayIcon", exe+",0")
	regSet(h, "InstallLocation", filepath.Dir(exe))
	regSet(h, "UninstallString", `"`+exe+`" --uninstall`)
	regSet(h, "URLInfoAbout", "https://github.com/"+defaultUpdateRepo)
	regSet(h, "EstimatedSize", size)
	regSet(h, "NoModify", uint32(1))
	regSet(h, "NoRepair", uint32(1))
}

// ---------------------------------------------------------------- setup

type setupOpts struct{ Admin, Auto, Desktop bool }

type setup struct {
	mu   sync.Mutex
	busy bool
	done string // "installed" or "portable" once ready
	err  string
}

func (s *setup) install(o setupOpts) error {
	homes := oldHomes()
	who := ""
	if u, err := user.Current(); err == nil {
		who = u.Username
	}
	exe := filepath.Join(userHome(), exeName)
	if o.Admin {
		exe = filepath.Join(adminHome(), exeName)
		auto := "0"
		if o.Auto {
			auto = "1"
		}
		if err := elevatedDo(func() error { return adminInstall(who, o.Auto) }, "--setup-admin", who, auto); err != nil {
			return err
		}
		if !waitWindow(false, 10*time.Second) {
			return errors.New("running")
		}
		dropProgram(userHome())
		setAutostart(false)
	} else {
		if !takeOver() {
			return errors.New("running")
		}
		if taskNow().Exists || exists(filepath.Join(adminHome(), exeName)) {
			if err := elevatedDo(adminRemove, "--uninstall-admin"); err != nil {
				return err
			}
		}
		data, err := selfData()
		if err != nil {
			return errors.New("files")
		}
		if _, err := putProgram(userHome(), data); err != nil {
			uiLog("setup: %v", err)
			return errors.New("files")
		}
		setAutostartTo(o.Auto, exe)
	}
	to := placesOf(filepath.Dir(exe))
	if !canWrite(to.Tables) {
		to.Tables = to.Data
	}
	if err := moveIn(homes, to); err != nil {
		uiLog("setup: moving the settings: %v", err)
		return errors.New("move")
	}
	if to.Tables != to.Data {
		dressFolder(to.Tables, exe)
	}
	registerProgram(exe)
	if err := makeShortcut(shortcutPath(false), exe); err != nil {
		uiLog("setup: start menu: %v", err)
	}
	if o.Desktop {
		if err := makeShortcut(shortcutPath(true), exe); err != nil {
			uiLog("setup: desktop: %v", err)
		}
	}
	return s.start(exe, o.Admin)
}

// start runs the new copy: with rights through the task, without them
// through Explorer, so that an elevated setup does not pass its own on.
func (s *setup) start(exe string, admin bool) error {
	if admin {
		if runTask() && waitWindow(true, 15*time.Second) {
			return nil
		}
		uiLog("setup: the task did not start the program, starting it directly")
		exec.Command(exe, "--task").Start()
	} else {
		exec.Command("explorer.exe", exe).Start()
	}
	if !waitWindow(true, 20*time.Second) {
		return errors.New("start")
	}
	return nil
}

// portable turns the folder of this file into a portable copy. A file from
// Downloads gets a folder of its own there.
func (s *setup) portable() error {
	homes := oldHomes()
	exe, err := os.Executable()
	if err != nil {
		return errors.New("files")
	}
	dir := filepath.Dir(exe)
	if len(homes) > 0 && !samePath(filepath.Join(roaming(), appID), homes[0]) {
		dir = homes[0]
	} else if !strings.EqualFold(filepath.Base(dir), appID) {
		dir = filepath.Join(dir, appID)
	}
	if !takeOver() {
		return errors.New("running")
	}
	data, err := selfData()
	if err != nil || !canWrite(dir) {
		return errors.New("files")
	}
	if _, err := putProgram(dir, data); err != nil {
		uiLog("portable: %v", err)
		return errors.New("files")
	}
	box := filepath.Join(dir, portableDir)
	if err := os.MkdirAll(box, 0o755); err != nil {
		return errors.New("files")
	}
	if err := os.WriteFile(filepath.Join(box, portableMark), []byte(portableNote), 0o644); err != nil {
		return errors.New("files")
	}
	if err := moveIn(homes, placesOf(dir)); err != nil {
		uiLog("portable: moving the settings: %v", err)
		return errors.New("move")
	}
	return s.start(filepath.Join(dir, exeName), false)
}

func (s *setup) Section(name string) (any, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch name {
	case "progress":
		return map[string]any{"busy": s.busy, "done": s.done, "err": s.err}, true
	case "setup":
		homes, t := oldHomes(), taskNow()
		v := map[string]any{"version": version, "from": "", "lang": "", "elevated": isElevated(),
			"installed": exists(filepath.Join(adminHome(), exeName)) || exists(filepath.Join(userHome(), exeName)),
			"admin":     true, "auto": true, "adminDir": adminHome(), "userDir": userHome()}
		if exists(filepath.Join(userHome(), exeName)) && !t.Exists {
			v["admin"] = false
		}
		_, run := autostartValue()
		if len(homes) > 0 || v["installed"] == true {
			v["auto"] = run || t.Exists && t.Logon
		}
		if len(homes) > 0 {
			v["from"] = homes[0]
			if data, err := os.ReadFile(filepath.Join(homes[0], "config.ini")); err == nil {
				v["lang"] = ParseConfig(string(data)).Lang
			}
		}
		return v, true
	}
	return nil, false
}

func (s *setup) Action(name string, arg map[string]string) (any, error) {
	var job func() error
	switch name {
	case "install":
		job = func() error {
			return s.install(setupOpts{Admin: arg["admin"] == "1", Auto: arg["auto"] == "1", Desktop: arg["desktop"] == "1"})
		}
	case "portable":
		job = s.portable
	default:
		return nil, errors.New("unknown")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.busy || s.done != "" {
		return nil, errors.New("busy")
	}
	s.busy, s.err = true, ""
	go func() {
		err := job()
		uiLog("setup: %s %v: %v", name, arg, err)
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.busy = false; err != nil {
			s.err = err.Error()
			return
		}
		s.done = name
	}()
	return nil, nil
}

func (s *setup) waitIdle() {
	for i := 0; i < 1500; i++ {
		s.mu.Lock()
		b := s.busy
		s.mu.Unlock()
		if !b {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func runSetup() {
	s := &setup{}
	exe, _ := os.Executable()
	if api, err := startAPI(s, 0); err == nil {
		link := fmt.Sprintf("http://127.0.0.1:%d/setup.html?t=%s", api.Port, api.Token)
		if err := exec.Command(exe, "--ui=setup", link).Run(); err == nil {
			s.waitIdle()
			return
		}
	}
	// no browser component: the same choice in a plain question
	s.waitIdle()
	if s.done != "" {
		return
	}
	var err error
	switch msgBox("Установить BlackoutMode?\n\nДа — установить: с правами администратора и автозапуском. Windows спросит разрешение один раз.\nНет — портативно, всё в одной папке.", mbYesNoCancel|mbIconQuestion) {
	case idYes:
		err = s.install(setupOpts{Admin: true, Auto: true})
	case idNo:
		err = s.portable()
	default:
		return
	}
	if err != nil {
		msgBox("Установить не получилось ("+err.Error()+"). Прежняя версия и настройки на месте. Подробности: "+filepath.Join(here().Logs, "BlackoutMode-setup.log"), mbIconWarning)
	}
}

// ---------------------------------------------------------------- removing

// onRemove is the answer of the running copy: it puts the laptop's settings
// back and quits.
func (a *app) onRemove() {
	a.post(func() {
		if a.st.Mode != modeNone {
			a.disable("the program is being removed")
		}
		a.shutdown()
		time.Sleep(4 * time.Second)
		pPostQuitMessage.Call(0)
	})
}

func runUninstall() {
	keep := true
	switch msgBox("Удалить BlackoutMode?\n\nДа — удалить вместе с настройками.\nНет — удалить, но настройки оставить.\n\nТаблицы в «Документах» останутся в любом случае.", mbYesNoCancel|mbIconQuestion) {
	case idYes:
		keep = false
	case idNo:
	default:
		return
	}
	if err := uninstall(keep); err != nil {
		why := map[string]string{"norights": "Windows не дала права администратора.", "running": "программа не закрылась."}[err.Error()]
		if why == "" {
			why = "подробности в журнале " + uiLogPath()
		}
		msgBox("Удалить не получилось: "+why, mbIconWarning)
		return
	}
	msgBox("BlackoutMode удалён.", mbIconInfo)
}

func uninstall(keep bool) error {
	p := here()
	if p.Kind != kindInstall {
		return errors.New("any")
	}
	exe, _ := os.Executable()
	admin := taskNow().Exists || samePath(filepath.Dir(exe), adminHome())
	if runningWindow() == 0 {
		// closed in the middle of an outage: started once more to put the settings back
		var st state
		if data, err := os.ReadFile(filepath.Join(p.Data, "state.json")); err == nil && json.Unmarshal(data, &st) == nil &&
			(st.Mode != modeNone || len(st.Schemes) > 0) {
			exec.Command(exe, "--task").Start()
			waitWindow(true, 15*time.Second)
			time.Sleep(time.Second)
		}
	}
	if h := runningWindow(); h != 0 {
		ask(h, msgNumber("Remove"), 0, 0)
		if !waitWindow(false, 40*time.Second) {
			return errors.New("running")
		}
		time.Sleep(time.Second)
	}
	if admin {
		if err := elevatedDo(adminRemove, "--uninstall-admin"); err != nil {
			return err
		}
	} else {
		removeHome(userHome())
	}
	setAutostart(false)
	os.Remove(shortcutPath(false))
	if l := shortcutPath(true); exists(l) {
		os.Remove(l)
	}
	pRegDeleteKey.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(u16(uninstallKey))))
	if local := knownDir(windows.FOLDERID_LocalAppData, "LOCALAPPDATA"); local != "" {
		os.RemoveAll(filepath.Join(local, appID)) // the cache of the window
	}
	if !keep && roaming() != "" {
		os.RemoveAll(filepath.Join(roaming(), appID))
	}
	if p.Tables != p.Data {
		os.Remove(filepath.Join(p.Tables, "desktop.ini"))
		os.Remove(p.Tables) // only when it is empty
	}
	return nil
}

const portableNote = "Портативная версия BlackoutMode: настройки, журналы и таблицы лежат в этой папке.\r\n" +
	"Portable copy of BlackoutMode: settings, logs and tables are kept in this folder.\r\n"
