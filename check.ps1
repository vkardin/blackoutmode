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

function Api($do){$p=Get-CimInstance Win32_Process -Filter "Name like 'BlackoutMode%'"|?{$_.CommandLine -match '--ui='}|select -First 1
 $m=[regex]::Match($p.CommandLine,'(http://127\.0\.0\.1:\d+)/\S*?t=([0-9a-f]+)');$h=@{'X-Token'=$m.Groups[2].Value}
 if($do -eq 'state'){Invoke-RestMethod "$($m.Groups[1].Value)/api/get/state" -Headers $h}else{Invoke-RestMethod "$($m.Groups[1].Value)/api/do/$do" -Method Post -Headers $h -Body '{}' -ContentType 'application/json'}}
function Update(){for($i=0;$i -lt 40;$i++){try{$s=Api 'state'}catch{$s=$null};if($s.update){break};Start-Sleep 2};"offered: $($s.version) -> $($s.update)"|Tee-Object -Append shots\report.txt;Api 'update'|Out-Null}
$docs=[Environment]::GetFolderPath('MyDocuments')+'\BlackoutMode';New-Item -ItemType Directory $docs -Force|Out-Null
gh release download v3.2.1 -R vkardin/blackoutmode -p '*.exe' -D $docs
Start-Process "$docs\BlackoutMode-3.2.1.exe";Win 'BlackoutMode' 40|Out-Null;Start-Sleep 8
Update;$h=Win 'BlackoutMode setup' 60;Start-Sleep 7;Shot 'from-3.2.1';Ok 'the button of 3.2.1 brings the setup window of 3.3.0' ($h -ne [IntPtr]::Zero)
$r=[W]::Rect($h);[W]::Click([int](($r.L+$r.Rt)/2+60),$r.B-52)
for($i=0;$i -lt 60;$i++){$t=Trays|?{$_.ExecutablePath -like "$env:ProgramFiles*"};if($t){break};Start-Sleep 1};Ok 'installed from it' ([bool]$t);Start-Sleep 5;Shot 'done'
Trays|%{Stop-Process -Id $_.ProcessId -Force};Get-Process BlackoutMode* -ea 0|Stop-Process -Force;Start-Sleep 2
# 3.2.9 with the new way of updating, a portable copy
$p="$env:TEMP\port\BlackoutMode";New-Item -ItemType Directory "$p\data" -Force|Out-Null;'x'|Set-Content "$p\data\portable.txt";Copy-Item dist\BlackoutMode.exe $p
Start-Process "$p\BlackoutMode.exe";Win 'BlackoutMode' 40|Out-Null;Start-Sleep 8;Update
for($i=0;$i -lt 60;$i++){Start-Sleep 1;if((Get-Content "$p\data\logs\log.txt" -Raw) -match 'BlackoutMode 3\.3\.0 started'){break}}
Ok 'portable updated itself' ($i -lt 60);Start-Sleep 28;Ok 'one file under the same name' ((gci $p -File).Name -join ',' -eq 'BlackoutMode.exe');Ok 'one copy runs' (@(Trays).Count -eq 1);Shot 'portable'
# and the installed one
Trays|%{Stop-Process -Id $_.ProcessId -Force};Get-Process BlackoutMode* -ea 0|Stop-Process -Force;Start-Sleep 2
$pf="$env:ProgramFiles\BlackoutMode";Copy-Item dist\BlackoutMode.exe "$pf\BlackoutMode.exe" -Force;schtasks /Run /TN BlackoutMode|Out-Null;Start-Sleep 5;if(-not (Win 'BlackoutMode' 3)){};Start-Process "$pf\BlackoutMode.exe";Win 'BlackoutMode' 20|Out-Null;Start-Sleep 6;Update
$l="$env:APPDATA\BlackoutMode\logs\log.txt";for($i=0;$i -lt 60;$i++){Start-Sleep 1;if((Get-Content $l -Tail 40|sls 'BlackoutMode 3\.3\.0 started')){break}}
Ok 'installed copy updated itself' ($i -lt 60);Start-Sleep 28;Ok 'Program Files holds one file' ((gci $pf).Name -join ',' -eq 'BlackoutMode.exe');Ok 'the task is still there' ((schtasks /Query /TN BlackoutMode /XML) -join '' -match 'HighestAvailable')
if($script:bad){exit 1};exit 0
