param([switch]$Audit, [string]$Source, [string]$LevelId, [string]$OutputDirectory)
$ErrorActionPreference='Stop'
Add-Type -AssemblyName System.Drawing
$root=Split-Path $PSScriptRoot -Parent
if(-not $Source){$Source=Join-Path $root 'resources'}
if(-not $OutputDirectory){$OutputDirectory=Join-Path $root 'docs/previews'}
New-Item -ItemType Directory -Force -Path $OutputDirectory | Out-Null
$manifest=Get-Content (Join-Path $Source 'levels.json') -Raw | ConvertFrom-Json
$all=@();$badLabels=0
function Make-Path([string]$data) {
 $tokens=[regex]::Matches($data,'[MLHVCAZ]|[-+]?(?:\d*\.\d+|\d+)') | ForEach-Object {$_.Value}
 $path=[Drawing.Drawing2D.GraphicsPath]::new();$index=0;$x=0.0;$y=0.0;$command=''
 while($index -lt $tokens.Count) {
  if($tokens[$index] -match '^[A-Z]$'){$command=$tokens[$index];$index++}
  if($command -eq 'Z'){$path.CloseFigure();continue}
  $count=@{M=2;L=2;H=1;V=1;C=6;A=7}[$command];$v=@()
  for($j=0;$j -lt $count;$j++){$v += [double]::Parse($tokens[$index++],[Globalization.CultureInfo]::InvariantCulture)}
  switch($command){
   'M' {$path.StartFigure();$x=$v[0];$y=$v[1]}
   'L' {$path.AddLine([single]$x,[single]$y,[single]$v[0],[single]$v[1]);$x=$v[0];$y=$v[1]}
   'H' {$path.AddLine([single]$x,[single]$y,[single]$v[0],[single]$y);$x=$v[0]}
   'V' {$path.AddLine([single]$x,[single]$y,[single]$x,[single]$v[0]);$y=$v[0]}
   'C' {$path.AddBezier([single]$x,[single]$y,[single]$v[0],[single]$v[1],[single]$v[2],[single]$v[3],[single]$v[4],[single]$v[5]);$x=$v[4];$y=$v[5]}
   'A' {$cx=($x+$v[5])/2;$cy=($y+$v[6])/2;$start=[Math]::Atan2($y-$cy,$x-$cx)*180/[Math]::PI;$sweep=if($v[4] -eq 1){180.0}else{-180.0};$path.AddArc([single]($cx-$v[0]),[single]($cy-$v[1]),[single](2*$v[0]),[single](2*$v[1]),[single]$start,[single]$sweep);$x=$v[5];$y=$v[6]}
  }
 }
 return $path
}
foreach($level in $manifest.levels) {
 if($LevelId -and $level.id -ne $LevelId){continue}
 $image=Get-Content (Join-Path $Source $level.image.url) -Raw | ConvertFrom-Json
 $bitmap=[Drawing.Bitmap]::new(1000,1000);$g=[Drawing.Graphics]::FromImage($bitmap);$g.SmoothingMode='AntiAlias'
 $colors=@{};foreach($color in $level.colors){foreach($id in $color.regions){$colors[$id]=[Drawing.ColorTranslator]::FromHtml($color.target)}}
 foreach($region in $image.regions){$path=Make-Path $region.d;$brush=[Drawing.SolidBrush]::new($colors[$region.id]);$g.FillPath($brush,$path);$brush.Dispose();$path.Dispose()}
 $out=Join-Path $OutputDirectory ($level.id+'.png');$bitmap.Save($out,[Drawing.Imaging.ImageFormat]::Png)
 if($Audit){
  foreach($region in $image.regions){if($null -ne $region.label){
   $x=[int]$region.label[0];$y=[int]$region.label[1]
   if($x -lt 0 -or $x -gt 999 -or $y -lt 0 -or $y -gt 999){$badLabels++;Write-Output "LABEL OUTSIDE: $($level.id)/$($region.id) [$x,$y]";continue}
   $pixel=$bitmap.GetPixel($x,$y);$want=$colors[$region.id]
   if([Math]::Abs($pixel.R-$want.R)+[Math]::Abs($pixel.G-$want.G)+[Math]::Abs($pixel.B-$want.B) -gt 12){$badLabels++;Write-Output "LABEL HIDDEN: $($level.id)/$($region.id) [$x,$y]"}
  }}
 }
 $g.Dispose();$all+=@{number=$level.number;id=$level.id;bitmap=$bitmap}
}
if($all.Count -eq 0){throw 'No levels selected for rendering'}
if(-not $LevelId -and $all.Count -ge 5){
$sheet=[Drawing.Bitmap]::new(1500,1600);$g=[Drawing.Graphics]::FromImage($sheet);$g.Clear([Drawing.ColorTranslator]::FromHtml('#F1EEE8'))
$font=[Drawing.Font]::new('Arial',22);$brush=[Drawing.SolidBrush]::new([Drawing.ColorTranslator]::FromHtml('#273842'))
$i=0;foreach($entry in $all | Where-Object {$_.number -ge 2}){
 $x=($i%2)*750;$y=[Math]::Floor($i/2)*800
 $g.DrawString(('#'+$entry.number+'  '+$entry.id),$font,$brush,[single]($x+25),[single]($y+14))
 $g.DrawImage($entry.bitmap,[int]($x+15),[int]($y+60),720,720);$i++
}
$sheet.Save((Join-Path $OutputDirectory 'levels_002_005.png'),[Drawing.Imaging.ImageFormat]::Png)
$g.Dispose();$sheet.Dispose();$font.Dispose();$brush.Dispose();}
foreach($entry in $all){$entry.bitmap.Dispose()}

if($Audit){if($badLabels -gt 0){throw "$badLabels hidden or invalid labels"};Write-Output "PASS: all authored labels are visible in the final game colours"}
