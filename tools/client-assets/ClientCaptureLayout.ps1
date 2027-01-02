# Read only records appended by the current launch.
function Get-ClientCaptureScale {
    param([string]$Path, [long]$Offset, [int]$ProcessId, [int]$Width, [int]$Height)
    $stream = [IO.File]::Open($Path, 'Open', 'Read', 'ReadWrite')
    try {
        if ($stream.Length -le $Offset) { throw 'No new layout diagnostics.' }
        $stream.Position = $Offset
        $reader = [IO.StreamReader]::new($stream)
        try {
            $layout = $null
            while ($null -ne ($line = $reader.ReadLine())) {
                if ($line -match " pid=$ProcessId tid=\d+ elapsed_ms=\d+\] LAYOUT ") { $layout = $line }
            }
        } finally { $reader.Dispose() }
    } finally { $stream.Dispose() }
    if (!$layout -or $layout -notmatch 'LAYOUT screen=(\d+)x(\d+) scale=(\d+\.\d{2,4})$') {
        throw "Missing or invalid layout for process $ProcessId."
    }
    $scale = [double]::Parse($Matches[3], [Globalization.CultureInfo]::InvariantCulture)
    if ([int]$Matches[1] -ne $Width -or [int]$Matches[2] -ne $Height -or $scale -le 0) {
        throw "Layout does not match the current viewport. $layout"
    }
    return $scale
}

function ConvertTo-ClientCapturePoint {
    param([string]$Point, [int]$Width, [int]$Height, [double]$Scale)
    if ($Point -notmatch '^(\d+):(\d+)$') { throw "Invalid layout point $Point." }
    $x = [int]($Width / 2 + ([double]$Matches[1] - 400) * $Scale)
    $y = [int]($Height / 2 + ([double]$Matches[2] - 300) * $Scale)
    if ($x -lt 0 -or $x -ge $Width -or $y -lt 0 -or $y -ge $Height) {
        throw "Layout point $Point is outside the client area."
    }
    return [IntPtr](($y -shl 16) -bor ($x -band 0xFFFF))
}
