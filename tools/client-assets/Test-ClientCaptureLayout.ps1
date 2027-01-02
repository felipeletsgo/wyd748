# Validate the automation coordinates without starting the client.
$ErrorActionPreference = 'Stop'
. "$PSScriptRoot/ClientCaptureLayout.ps1"
$dir = New-Item -ItemType Directory -Force "$PSScriptRoot/../../build/temporary/client-build/capture-tests"
$log = Join-Path $dir.FullName "$([guid]::NewGuid()).log"
$prefix = '[2026-12-16T00:00:00.000Z pid=42 tid=3 elapsed_ms=1] LAYOUT'
"$prefix screen=800x600 scale=1.00" | Set-Content $log
$offset = (Get-Item $log).Length
function Assert-LayoutRefusal {
    try { $null = Get-ClientCaptureScale $log $offset 42 800 600 }
    catch { return }
    throw 'Accepted stale, foreign or mismatched layout metadata.'
}
Assert-LayoutRefusal
$prefix.Replace('pid=42','pid=52') + ' screen=800x600 scale=1.00' | Add-Content $log
Assert-LayoutRefusal
"$prefix screen=1024x768 scale=1.25" | Add-Content $log
Assert-LayoutRefusal
"$prefix screen=800x600 scale=0.00" | Add-Content $log
Assert-LayoutRefusal

# Expected automatic scales from ResolveUIScale in resolution table order.
$sizes = @(
    (640,480,1.00), (800,600,1.00), (1024,768,1.28), (1280,720,1.20),
    (1280,800,1.3333), (1280,960,1.60), (1280,1024,1.60), (1440,900,1.50),
    (1600,900,1.50), (1600,1024,1.7067), (1600,1080,1.80)
)
foreach ($size in $sizes) {
    $width,$height,$auto = $size
    foreach ($scale in $auto,1.45) {
        $number = $scale.ToString('F4', [Globalization.CultureInfo]::InvariantCulture)
        "$prefix screen=$($width)x$height scale=$number" | Add-Content $log
        $actual = Get-ClientCaptureScale $log $offset 42 $width $height
        if ($actual -ne $scale) { throw "Wrong scale for $width x $height." }
        foreach ($dx in -160,0,160) {
            foreach ($dy in -100,0,100) {
                $point = '{0}:{1}' -f (400+$dx),(300+$dy)
                $value = (ConvertTo-ClientCapturePoint $point $width $height $actual).ToInt32()
                if (($value -band 65535) -ne [int]($width/2+$dx*$scale) -or
                    ($value -shr 16) -ne [int]($height/2+$dy*$scale)) { throw "Misplaced $point at $scale." }
            }
        }
    }
}
'Passed 198 mappings and four layout refusals.'
