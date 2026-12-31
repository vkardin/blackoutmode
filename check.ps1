$ErrorActionPreference='Continue'
Add-Type -AssemblyName System.Windows.Forms,System.Drawing
Add-Type @'
using System;using System.Runtime.InteropServices;using System.Text;
public class W{
[DllImport("user32.dll",CharSet=CharSet.Unicode)]public static extern IntPtr FindWindow(string c,string t);
[DllImport("user32.dll")]public static extern bool GetWindowRect(IntPtr h,out R r);
[DllImport("user32.dll")]public static extern bool SetCursorPos(int x,int y);
[DllImport("user32.dll")]public static extern void mouse_event(uint f,uint x,uint y,uint d,IntPtr e);
[DllImport("user32.dll")]public static extern bool IsZoomed(IntPtr h);
[DllImport("user32.dll")]public static extern bool MoveWindow(IntPtr h,int x,int y,int w,int t,bool r);
[DllImport("user32.dll")]public static extern bool IsIconic(IntPtr h);
[DllImport("user32.dll")]public static extern bool ShowWindow(IntPtr h,int c);
[DllImport("user32.dll")]public static extern bool SetForegroundWindow(IntPtr h);
[DllImport("user32.dll")]public static extern bool SetProcessDPIAware();
public struct R{public int L,T,Rt,B;}
public static R Rect(IntPtr h){R r;GetWindowRect(h,out r);return r;}
public static void Click(int x,int y){SetCursorPos(x,y);System.Threading.Thread.Sleep(150);mouse_event(2,0,0,0,IntPtr.Zero);System.Threading.Thread.Sleep(80);mouse_event(4,0,0,0,IntPtr.Zero);System.Threading.Thread.Sleep(700);}
}
'@
[W]::SetProcessDPIAware()|Out-Null
New-Item -ItemType Directory shots -Force|Out-Null
$script:n=0;$script:bad=0;$report=@()
function Shot($name){$script:n++;$b=[System.Windows.Forms.Screen]::PrimaryScreen.Bounds;$i=New-Object System.Drawing.Bitmap $b.Width,$b.Height;$g=[System.Drawing.Graphics]::FromImage($i);try{$g.CopyFromScreen(0,0,0,0,$i.Size)}catch{};$i.Save("$pwd\shots\$('{0:d2}' -f $script:n)-$name.png")}
function Ok($what,$c){$s=if($c){'ok  '}else{$script:bad++;'FAIL'};"$s $what"|Tee-Object -Append shots\report.txt}
function Win($t,$sec=30,$cls='BlackoutModeUI'){for($i=0;$i -lt $sec*5;$i++){$h=[W]::FindWindow($cls,$t);if($h -ne [IntPtr]::Zero){return $h};Start-Sleep -Milliseconds 200};[IntPtr]::Zero}
function Gone($t,$sec=10,$cls='BlackoutModeUI'){for($i=0;$i -lt $sec*5;$i++){if([W]::FindWindow($cls,$t) -eq [IntPtr]::Zero){return $true};Start-Sleep -Milliseconds 200};$false}
function Trays(){@(Get-CimInstance Win32_Process -Filter "Name like 'BlackoutMode%'"|?{$_.CommandLine -notmatch '--ui='})}
$repo=$pwd.Path
$new=(gci dist\BlackoutMode-*.exe)[0].FullName;$ver=[regex]::Match($new,'-(\d+\.\d+\.\d+)\.exe').Groups[1].Value
$docs=[Environment]::GetFolderPath('MyDocuments')+'\BlackoutMode'
New-Item -ItemType Directory $docs -Force|Out-Null
gh release download v3.2.1 -R vkardin/blackoutmode -p '*.exe' -D $docs
'my notes'|Set-Content "$docs\bt-report.txt";'x'|Set-Content "$docs\BlackoutMode-3.0.1.exe.sha256"
"time;mode`r`n"|Set-Content "$docs\outages.csv"
Start-Process "$docs\BlackoutMode-3.2.1.exe"
Win $null 20 'BlackoutModeWindow'|Out-Null;Start-Sleep 6
$cfg=Get-Content "$docs\config.ini" -Raw;($cfg -replace 'powerbank_wh = \d+','powerbank_wh = 150')|Set-Content "$docs\config.ini" -NoNewline;Start-Sleep 7
Shot 'old'
Copy-Item $new "$docs\BlackoutMode-$ver.exe"
Start-Process "$docs\BlackoutMode-$ver.exe"
$h=Win 'BlackoutMode setup' 40;Ok 'setup window opens' ($h -ne [IntPtr]::Zero);Start-Sleep 8;Shot 'setup'
$r=[W]::Rect($h);[W]::Click($r.L+41,$r.T+291);Shot 'boxes';[W]::Click([int](($r.L+$r.Rt)/2+60),$r.B-52);Start-Sleep 1;Shot 'setup-busy'
$pf="$env:ProgramFiles\BlackoutMode";$app="$env:APPDATA\BlackoutMode"
for($i=0;$i -lt 60;$i++){$t=Trays|?{$_.ExecutablePath -like "$pf*"};if($t){break};Start-Sleep 1}
Start-Sleep 6;Shot 'installed'
Ok 'runs from Program Files' ([bool]$t);Ok 'the task started it' ((Trays).CommandLine -match '--task')
Ok 'old copy has quit' (-not (Trays|?{$_.ExecutablePath -like "$docs*3.2.1*"}))
Ok 'settings moved' ((Get-Content "$app\config.ini" -Raw) -match 'powerbank_wh = 150')
$x=(schtasks /Query /TN BlackoutMode /XML) -join "`n"
Ok 'task: rights and logon' (($x -match 'HighestAvailable') -and ($x -match 'LogonTrigger'))
$u=Get-ItemProperty HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\BlackoutMode -ea 0
Ok "in the list of programs: $($u.DisplayVersion)" ($u.DisplayVersion -eq $ver)
Ok 'start menu' (Test-Path "$env:APPDATA\Microsoft\Windows\Start Menu\Programs\BlackoutMode.lnk")
$s=Win 'BlackoutMode setup' 1;if($s -ne [IntPtr]::Zero){[W]::SetForegroundWindow($s)|Out-Null;$r=[W]::Rect($s);[W]::Click($r.Rt-22,$r.T+17)};Ok 'setup closes by its button' (Gone 'BlackoutMode setup')
Start-Sleep 28
"--- Documents";gci $docs -Force|select -Expand Name|Tee-Object -Append shots\report.txt
Ok 'Documents: old files gone, foreign ones and tables stay' ((Test-Path "$docs\bt-report.txt") -and (Test-Path "$docs\outages.csv") -and -not (Test-Path "$docs\config.ini") -and -not (Test-Path "$docs\BlackoutMode-3.2.1.exe") -and -not (Test-Path "$docs\BlackoutMode-3.0.1.exe.sha256") -and -not (Test-Path "$docs\BlackoutMode-$ver.exe"))
Ok 'Program Files holds one file' ((gci $pf).Name -join ',' -eq 'BlackoutMode.exe')
# second start opens the window of the running copy
$m=[W]::FindWindow('BlackoutModeUI','BlackoutMode');if($m -ne [IntPtr]::Zero){[W]::SetForegroundWindow($m)|Out-Null;$r=[W]::Rect($m);[W]::Click($r.Rt-30,$r.T+17);Gone 'BlackoutMode'|Out-Null}
$before=(Trays).ProcessId;Start-Process "$pf\BlackoutMode.exe"
$m=Win 'BlackoutMode' 30;Start-Sleep 7;Ok 'second start opens the window' ($m -ne [IntPtr]::Zero);Ok 'and does not restart the program' ("$((Trays).ProcessId)" -eq "$before");Shot 'main'
[W]::SetForegroundWindow($m)|Out-Null
$r=[W]::Rect($m);[W]::SetCursorPos($r.Rt-76,$r.T+17)|Out-Null;Start-Sleep 1;Shot 'hover'
[W]::Click($r.Rt-76,$r.T+17);Ok 'maximize' ([W]::IsZoomed($m));Start-Sleep 1;Shot 'max'
$z=[W]::Rect($m);[W]::Click($z.Rt-76,$z.T+25);Ok 'restore' (-not [W]::IsZoomed($m))
$r=[W]::Rect($m);[W]::Click($r.Rt-122,$r.T+17);Ok 'minimize' ([W]::IsIconic($m));[W]::ShowWindow($m,9)|Out-Null;Start-Sleep 1
$r=[W]::Rect($m);[W]::SetCursorPos($r.L+400,$r.T+17)|Out-Null;[W]::mouse_event(2,0,0,0,0);Start-Sleep -Milliseconds 200;foreach($d in 10,30,60){[W]::SetCursorPos($r.L+400-$d,$r.T+17+$d)|Out-Null;Start-Sleep -Milliseconds 100};[W]::mouse_event(4,0,0,0,0);Start-Sleep 1
$q=[W]::Rect($m);Ok "drag by the title bar ($($q.L-$r.L),$($q.T-$r.T))" ($q.L -ne $r.L)
[W]::MoveWindow($m,90,30,900,640,$true)|Out-Null;Start-Sleep 1;$r=[W]::Rect($m);$y=[int](($r.T+$r.B)/2);[W]::SetCursorPos($r.L-4,$y)|Out-Null;[W]::mouse_event(2,0,0,0,0);Start-Sleep -Milliseconds 200;foreach($d in 10,30,60){[W]::SetCursorPos($r.L-4+$d,$y)|Out-Null;Start-Sleep -Milliseconds 100};[W]::mouse_event(4,0,0,0,0);Start-Sleep 1
$q=[W]::Rect($m);Ok "resize by the edge ($($q.Rt-$q.L-$r.Rt+$r.L))" (($q.Rt-$q.L) -ne ($r.Rt-$r.L))
[W]::MoveWindow($m,20,20,900,640,$true)|Out-Null;Start-Sleep 1
# the window process dies: it comes back as our own window
Get-CimInstance Win32_Process -Filter "Name='BlackoutMode.exe'"|?{$_.CommandLine -match '--ui='}|%{Stop-Process -Id $_.ProcessId -Force}
Start-Sleep 3;$m=Win 'BlackoutMode' 30;Start-Sleep 5;Ok 'a crashed window comes back' ($m -ne [IntPtr]::Zero);Shot 'after-crash'
# the page dies, the window stays: buttons work and the page recovers
Get-CimInstance Win32_Process -Filter "Name='msedgewebview2.exe'"|?{$_.CommandLine -match 'type=renderer'}|%{Stop-Process -Id $_.ProcessId -Force}
Start-Sleep 2;Shot 'page-dead';[W]::SetForegroundWindow($m)|Out-Null;$r=[W]::Rect($m);[W]::Click($r.Rt-76,$r.T+17);Ok 'maximize with a dead page' ([W]::IsZoomed($m));$z=[W]::Rect($m);[W]::Click($z.Rt-76,$z.T+25)
Start-Sleep 32;Shot 'page-back'
$m=Win 'BlackoutMode' 1;[W]::SetForegroundWindow($m)|Out-Null;$r=[W]::Rect($m);[W]::Click($r.Rt-22,$r.T+17);Ok 'close' (Gone 'BlackoutMode')
Start-Process "$pf\BlackoutMode.exe";$m=Win 'BlackoutMode' 20;Start-Sleep 4;$q=[W]::Rect($m);$a=[System.Windows.Forms.Screen]::PrimaryScreen.WorkingArea;Ok "opens at its size, all on the screen ($($q.L),$($q.T) $($q.Rt-$q.L)x$($q.B-$q.T))" (($q.Rt-$q.L) -eq ($r.Rt-$r.L) -and $q.L -ge 0 -and $q.Rt -le $a.Right -and $q.B -le $a.Bottom);Shot 'round'
$w=[W]::Rect($m);[W]::SetForegroundWindow($m)|Out-Null;[W]::Click($w.L+60,$w.T+34+325);Start-Sleep 2;Shot 'settings';[W]::Click($w.Rt-100,$w.T+34+80);Start-Sleep 4;Shot 'update-check';[W]::Click($w.Rt-22,$w.T+17);Gone 'BlackoutMode'|Out-Null
Copy-Item "$app\logs" shots\logs -Recurse -Force
# a start without rights: the task gives them, no question
Trays|%{Stop-Process -Id $_.ProcessId -Force};Start-Sleep 2
runas /trustlevel:0x20000 "`"$pf\BlackoutMode.exe`"";Start-Sleep 14
$t=Trays;Ok "started without rights, runs by the task: $($t.CommandLine)" (@($t).Count -eq 1 -and "$($t.CommandLine)" -match '--task')
Ok 'and has them' ((Get-Content "$app\logs\log.txt" -Tail 60 | sls 'started, administrator' | select -Last 1) -match 'administrator=true')
$m=Win 'BlackoutMode' 3;if($m -ne [IntPtr]::Zero){[W]::SetForegroundWindow($m)|Out-Null;$w=[W]::Rect($m);[W]::Click($w.Rt-22,$w.T+17)};Ok 'window closed' (Gone 'BlackoutMode')
$before="$((Trays).ProcessId)";runas /trustlevel:0x20000 "`"$pf\BlackoutMode.exe`"";$m=Win 'BlackoutMode' 20;Start-Sleep 6;Ok 'a click without rights opens the window of the running copy' ($m -ne [IntPtr]::Zero -and "$((Trays).ProcessId)" -eq $before);Shot 'click'
# removing
$k=[W]::FindWindow('BlackoutModeUI','BlackoutMode');Start-Process "$pf\BlackoutMode.exe" '--uninstall';Start-Sleep 3;Shot 'uninstall'
[System.Windows.Forms.SendKeys]::SendWait('{ENTER}');Start-Sleep 22;Shot 'uninstalled';[System.Windows.Forms.SendKeys]::SendWait('{ENTER}');Start-Sleep 9
Ok 'program removed' (-not (Test-Path $pf));schtasks /Query /TN BlackoutMode 2>$null|Out-Null;Ok 'task removed' ($LASTEXITCODE -ne 0)
Ok 'settings removed, tables stay' (-not (Test-Path $app) -and (Test-Path "$docs\outages.csv"))
Ok 'not in the list of programs' (-not (Test-Path HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\BlackoutMode));Ok 'nothing runs' ((Trays).Count -eq 0)
# ordinary install, no administrator box
Copy-Item $new "$env:TEMP\bm.exe" -Force;runas /trustlevel:0x20000 "$env:TEMP\bm.exe";$h=Win 'BlackoutMode setup' 30;Start-Sleep 7
[W]::SetForegroundWindow($h)|Out-Null;$r=[W]::Rect($h);[W]::Click($r.L+41,$r.T+209);Shot 'user-setup';[W]::Click([int](($r.L+$r.Rt)/2+60),$r.B-52)
$ul="$env:LOCALAPPDATA\Programs\BlackoutMode";for($i=0;$i -lt 40;$i++){$t=Trays|?{$_.ExecutablePath -like "$ul*"};if($t){break};Start-Sleep 1};Start-Sleep 4;Shot 'user-installed'
Ok 'ordinary install runs from AppData' ([bool]$t);schtasks /Query /TN BlackoutMode 2>$null|Out-Null;Ok 'without a task' ($LASTEXITCODE -ne 0)
Ok 'autostart in the registry' ((Get-ItemProperty HKCU:\Software\Microsoft\Windows\CurrentVersion\Run).BlackoutMode -eq "`"$ul\BlackoutMode.exe`"")
Start-Process "$ul\BlackoutMode.exe" '--uninstall';Start-Sleep 3;[System.Windows.Forms.SendKeys]::SendWait('{ENTER}');Start-Sleep 14;[System.Windows.Forms.SendKeys]::SendWait('{ENTER}');Start-Sleep 9
Ok 'ordinary copy removed' (-not (Test-Path $ul) -and (Trays).Count -eq 0)
$s=Win 'BlackoutMode setup' 1;if($s -ne [IntPtr]::Zero){$r=[W]::Rect($s);[W]::SetForegroundWindow($s)|Out-Null;[W]::Click($r.Rt-22,$r.T+17)}
# portable
Expand-Archive (gci dist\*portable.zip)[0].FullName "$env:TEMP\Флешка" -Force;$p="$env:TEMP\Флешка\BlackoutMode"
Start-Process "$p\BlackoutMode.exe";Win $null 20 'BlackoutModeWindow'|Out-Null;Start-Sleep 8;Shot 'portable'
Ok 'portable: data inside' ((Test-Path "$p\data\config.ini") -and (Test-Path "$p\data\logs\log.txt") -and -not (Test-Path $app));gci $p -Recurse|select -Expand FullName|Add-Content shots\report.txt
Copy-Item "$p\data\logs" shots\logs-portable -Recurse -Force
Copy-Item "$env:TEMP\BlackoutMode-setup.log" shots -ea 0
Get-Content shots\report.txt
if($script:bad){exit 1}
