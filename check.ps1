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
[DllImport("user32.dll")]public static extern IntPtr SendMessage(IntPtr h,uint m,IntPtr w,IntPtr l);
[DllImport("user32.dll",CharSet=CharSet.Unicode)]public static extern bool SetWindowText(IntPtr h,string t);
[DllImport("user32.dll")]public static extern bool PostMessage(IntPtr h,uint m,IntPtr w,IntPtr l);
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
# light pixels in the right part of the title bar: our glyphs are thin, the old grey buttons are not
function Grey($h){$r=[W]::Rect($h);$i=New-Object System.Drawing.Bitmap 150,32;$g=[System.Drawing.Graphics]::FromImage($i);$g.CopyFromScreen($r.Rt-152,$r.T+2,0,0,$i.Size);$n=0;for($x=0;$x -lt 150;$x++){for($y=0;$y -lt 32;$y++){$c=$i.GetPixel($x,$y);if($c.R -gt 185 -and $c.G -gt 185 -and $c.B -gt 185){$n++}}};$n}
function Provoke($h,$tag){
$top=0
foreach($step in 'hover','settext','ncpaint','caption','frame','activate','leave','restore','sysmove'){
switch($step){
'hover'{$r=[W]::Rect($h);foreach($d in 22,76,122,300){[W]::SetCursorPos($r.Rt-$d,$r.T+17)|Out-Null;Start-Sleep -Milliseconds 250}}
'settext'{[W]::SetWindowText($h,'BlackoutMode')|Out-Null;[W]::SendMessage($h,0x80,[IntPtr]0,[IntPtr]0)|Out-Null}
'ncpaint'{[W]::SendMessage($h,0x85,[IntPtr]1,[IntPtr]0)|Out-Null}
'caption'{[W]::SendMessage($h,0xAE,[IntPtr]0x1000,[IntPtr]0)|Out-Null}
'frame'{[W]::SendMessage($h,0xAF,[IntPtr]0x1000,[IntPtr]0)|Out-Null}
'activate'{[W]::SendMessage($h,0x86,[IntPtr]0,[IntPtr]0)|Out-Null;[W]::SendMessage($h,0x86,[IntPtr]1,[IntPtr]0)|Out-Null}
'leave'{[W]::SendMessage($h,0x2A2,[IntPtr]0,[IntPtr]0)|Out-Null}
'restore'{[W]::ShowWindow($h,6)|Out-Null;Start-Sleep 1;[W]::ShowWindow($h,9)|Out-Null;Start-Sleep 1}
'sysmove'{[W]::PostMessage($h,0x112,[IntPtr]0xF010,[IntPtr]0)|Out-Null;Start-Sleep -Milliseconds 500;[System.Windows.Forms.SendKeys]::SendWait('{ESC}')}}
Start-Sleep -Milliseconds 350;$n=Grey $h;"     $tag after ${step}: $n light pixels"|Tee-Object -Append shots\report.txt|Out-Host
if($n -gt $top){$top=$n};if($n -gt 250){Shot "$tag-$step"}}
$top}
function Portable($zip,$dir){Expand-Archive $zip $dir -Force;Start-Process "$dir\BlackoutMode\BlackoutMode.exe";Win $null 20 'BlackoutModeWindow'|Out-Null;Start-Sleep 5;Start-Process "$dir\BlackoutMode\BlackoutMode.exe";$h=Win 'BlackoutMode' 30;Start-Sleep 8;[W]::SetForegroundWindow($h)|Out-Null;$h}
function StopAll(){Get-CimInstance Win32_Process -Filter "Name like 'BlackoutMode%'"|%{Stop-Process -Id $_.ProcessId -Force -ea 0};Start-Sleep 3}
function Mouse($f){[W]::mouse_event($f,0,0,0,[IntPtr]::Zero)}
gh release download v3.4.1 -R vkardin/blackoutmode -p '*portable.zip' -D old
$h=Portable (gci old\*.zip)[0].FullName "$env:TEMP\old";Shot 'old'
$a=Provoke $h 'old';"     3.4.1: most light pixels $a"|Tee-Object -Append shots\report.txt
StopAll
$dir="$env:TEMP\new";$h=Portable (gci dist\*portable.zip)[0].FullName $dir
Ok 'the window opens' ($h -ne [IntPtr]::Zero);Shot 'new'
$b=Provoke $h 'new';Ok "no grey buttons ($b, was $a)" ($b -lt 250);Shot 'new-after'
$r=[W]::Rect($h);[W]::Click($r.Rt-76,$r.T+17);Ok 'maximize' ([W]::IsZoomed($h));Start-Sleep 1;Shot 'max'
$z=[W]::Rect($h);[W]::Click($z.Rt-76,$z.T+25);Ok 'restore' (-not [W]::IsZoomed($h))
Start-Sleep 1;$r=[W]::Rect($h);[W]::SetCursorPos($r.L+400,$r.T+17)|Out-Null;Start-Sleep -Milliseconds 300;Mouse 2;Mouse 4;Start-Sleep -Milliseconds 60;Mouse 2;Mouse 4;Start-Sleep 1;Ok 'double click on the title bar maximizes' ([W]::IsZoomed($h));[W]::ShowWindow($h,9)|Out-Null;Start-Sleep 1
$r=[W]::Rect($h);[W]::Click($r.Rt-122,$r.T+17);Ok 'minimize' ([W]::IsIconic($h));[W]::ShowWindow($h,9)|Out-Null;Start-Sleep 1
$r=[W]::Rect($h);[W]::SetCursorPos($r.L+400,$r.T+17)|Out-Null;Mouse 2;Start-Sleep -Milliseconds 200;foreach($d in 10,30,60){[W]::SetCursorPos($r.L+400-$d,$r.T+17+$d)|Out-Null;Start-Sleep -Milliseconds 100};Mouse 4;Start-Sleep 1
$q=[W]::Rect($h);Ok "drag by the title bar ($($q.L-$r.L),$($q.T-$r.T))" ($q.T -ne $r.T)
[W]::MoveWindow($h,90,30,900,640,$true)|Out-Null;Start-Sleep 1;$r=[W]::Rect($h);$y=[int](($r.T+$r.B)/2);[W]::SetCursorPos($r.L-4,$y)|Out-Null;Mouse 2;Start-Sleep -Milliseconds 200;foreach($d in 10,30,60){[W]::SetCursorPos($r.L-4+$d,$y)|Out-Null;Start-Sleep -Milliseconds 100};Mouse 4;Start-Sleep 1
$q=[W]::Rect($h);Ok 'resize by the edge' (($q.Rt-$q.L) -ne ($r.Rt-$r.L))
[W]::MoveWindow($h,20,20,980,700,$true)|Out-Null;Start-Sleep 1
$w=[W]::Rect($h);[W]::Click($w.L+60,$w.T+34+325);Start-Sleep 2;Shot 'settings'
[W]::SetForegroundWindow($h)|Out-Null;[System.Windows.Forms.SendKeys]::SendWait('%{F4}');Ok 'Alt+F4 closes the window' (Gone 'BlackoutMode')
Ok 'the program itself keeps running' ((Trays).Count -eq 1)
Start-Process "$dir\BlackoutMode\BlackoutMode.exe";$h=Win 'BlackoutMode' 20;Start-Sleep 5;[W]::SetForegroundWindow($h)|Out-Null;$r=[W]::Rect($h);[W]::Click($r.Rt-22,$r.T+17);Ok 'the close button' (Gone 'BlackoutMode')
$log=Get-Content "$dir\BlackoutMode\data\logs\log.txt" -Raw
Ok 'no failures in the log' ($log -notmatch 'PANIC|FAILED');Ok 'it is 3.5.0' ($log -match 'BlackoutMode 3\.5\.0 started')
Copy-Item "$dir\BlackoutMode\data\logs" shots\logs -Recurse -Force
StopAll
Get-Content shots\report.txt
if($script:bad){exit 1}
