<#
.SYNOPSIS
Starts the built client at one or more resolutions and saves a screenshot of
its window, optionally after simulated clicks or keys.

.DESCRIPTION
UI layout check for SOURCE/CLIENT/client748. For each [RES] index the script
writes it into config.txt, starts WYD.exe, waits, sends the requested
input, captures the client area with PrintWindow and closes the client. The
original config.txt is always restored. Clicks are given in 800x600 layout
coordinates and are mapped through the centre of the window with the same
uniform scale reported by the client layout probe for this launch.

.EXAMPLE
pwsh -File tools/client-assets/Capture-ClientScreens.ps1 -Res 2,3 -Tag login
pwsh -File tools/client-assets/Capture-ClientScreens.ps1 -Res 3 -Tag connect -Clicks 343:299,310:472
#>
#requires -Version 7.4
param(
    # Comma-separated config.txt [RES] indexes, e.g. 2,3 (2 = 800x600, 3 = 1024x768).
    [string]$Res = '2,3',
    [int]$WaitSeconds = 12,
    [string]$Tag = 'shot',
    [string[]]$Clicks = @(),
    # Comma-separated virtual-key codes, e.g. 13 for Enter.
    [string]$Keys = '',
    [string]$OutDir = (Join-Path ([System.IO.Path]::GetTempPath()) 'wyd-client-shots')
)

$ErrorActionPreference = 'Stop'
. "$PSScriptRoot/ClientCaptureLayout.ps1"
$client = Join-Path $PSScriptRoot '..\..\SOURCE\CLIENT\client748' | Resolve-Path
New-Item -ItemType Directory -Force $OutDir | Out-Null

Add-Type -AssemblyName System.Drawing
Add-Type @'
using System;
using System.Runtime.InteropServices;
public static class WydCapture {
  [StructLayout(LayoutKind.Sequential)] public struct RECT { public int L, T, R, B; }
  [DllImport("user32.dll")] public static extern bool GetClientRect(IntPtr h, out RECT r);
  [DllImport("user32.dll")] public static extern bool PrintWindow(IntPtr h, IntPtr dc, uint flags);
  [DllImport("user32.dll")] public static extern bool SetForegroundWindow(IntPtr h);
  [DllImport("user32.dll")] public static extern bool PostMessage(IntPtr h, uint m, IntPtr w, IntPtr l);
}
'@

$configPath = Join-Path $client 'config.txt'
$executable = Join-Path $client 'WYD.exe'
if (-not (Test-Path -LiteralPath $executable -PathType Leaf)) { throw "Client executable is missing: $executable" }
$original = [System.IO.File]::ReadAllBytes($configPath)
try {
    $resolutions = ($Res -split '[,; ]+' | Where-Object { $_ }) | ForEach-Object { [int]$_ }
    $keyCodes = @($Keys -split '[,; ]+' | Where-Object { $_ } | ForEach-Object { [int]$_ })
    foreach ($r in $resolutions) {
        $text = [System.Text.Encoding]::Latin1.GetString($original) -replace '\[RES\] \d+', "[RES] $r"
        [System.IO.File]::WriteAllBytes($configPath, [System.Text.Encoding]::Latin1.GetBytes($text))
        $log = Join-Path $client 'client-debug.log'
        # The client moves a log of 1 MB or more aside and starts a new one.
        $offset = if (Test-Path -LiteralPath $log) { (Get-Item -LiteralPath $log).Length } else { 0 }
        if ($offset -ge 1MB) { $offset = 0 }
        $process = Start-Process -FilePath $executable -WorkingDirectory $client -PassThru -Environment @{ WYD748_LAYOUT_PROBE = '1' }
        try {
            $hwnd = [IntPtr]::Zero
            for ($t = 0; $t -lt 900 -and $hwnd -eq [IntPtr]::Zero; $t++) {
                Start-Sleep -Milliseconds 100
                $process.Refresh()
                if ($process.HasExited) { throw "client exited (code $($process.ExitCode))" }
                $hwnd = $process.MainWindowHandle
            }
            if ($hwnd -eq [IntPtr]::Zero) { throw 'client window not found' }
            Start-Sleep -Seconds $WaitSeconds
            [void][WydCapture]::SetForegroundWindow($hwnd)

            $rect = New-Object WydCapture+RECT
            if (-not [WydCapture]::GetClientRect($hwnd, [ref]$rect)) { throw 'Cannot read client window bounds' }
            $width = $rect.R - $rect.L; $height = $rect.B - $rect.T
            if ($width -le 0 -or $height -le 0) { throw 'Client window has no capture area' }
            function Get-CurrentCaptureScale {
                if ($process.HasExited -or ![WydCapture]::GetClientRect($hwnd, [ref]$rect) -or
                    $rect.R - $rect.L -ne $width -or $rect.B - $rect.T -ne $height) {
                    throw 'Client viewport changed during capture.'
                }
                Get-ClientCaptureScale $log $offset $process.Id $width $height
            }
            # "x:y" pairs separated by commas or spaces (pwsh -File passes one string).
            $pairs = (($Clicks -join ',') -replace '[''"]', '') -split '[,; ]+' | Where-Object { $_ }
            foreach ($click in $pairs) {
                $lParam = ConvertTo-ClientCapturePoint $click $width $height (Get-CurrentCaptureScale)
                [void][WydCapture]::PostMessage($hwnd, 0x0200, [IntPtr]0, $lParam)   # WM_MOUSEMOVE
                Start-Sleep -Milliseconds 150
                [void][WydCapture]::PostMessage($hwnd, 0x0201, [IntPtr]1, $lParam)   # WM_LBUTTONDOWN
                Start-Sleep -Milliseconds 120
                [void][WydCapture]::PostMessage($hwnd, 0x0202, [IntPtr]0, $lParam)   # WM_LBUTTONUP
                Start-Sleep -Milliseconds 2500
            }
            foreach ($key in $keyCodes) {
                $null = Get-CurrentCaptureScale
                [void][WydCapture]::PostMessage($hwnd, 0x0100, [IntPtr]$key, [IntPtr]0)   # WM_KEYDOWN
                [void][WydCapture]::PostMessage($hwnd, 0x0102, [IntPtr]$key, [IntPtr]0)   # WM_CHAR
                [void][WydCapture]::PostMessage($hwnd, 0x0101, [IntPtr]$key, [IntPtr]0)   # WM_KEYUP
                Start-Sleep -Milliseconds 800
            }
            Start-Sleep -Seconds 1
            if ($process.HasExited) { throw "Client exited before the capture (code $($process.ExitCode))" }

            $bitmap = New-Object System.Drawing.Bitmap $width, $height
            try {
                $graphics = [System.Drawing.Graphics]::FromImage($bitmap)
                try {
                    $dc = $graphics.GetHdc()
                    try {
                        # PW_CLIENTONLY | PW_RENDERFULLCONTENT
                        if (-not [WydCapture]::PrintWindow($hwnd, $dc, 3)) { throw 'Client window capture failed' }
                    }
                    finally { $graphics.ReleaseHdc($dc) }
                }
                finally { $graphics.Dispose() }
                $file = Join-Path $OutDir "$Tag-res$r-${width}x$height.png"
                $bitmap.Save($file, [System.Drawing.Imaging.ImageFormat]::Png)
                "saved $file"
            }
            finally { $bitmap.Dispose() }
        }
        finally {
            try {
                if (-not $process.HasExited) {
                    [void]$process.CloseMainWindow()
                    if (-not $process.WaitForExit(2000)) {
                        try { $process.Kill() }
                        catch { if (-not $process.HasExited) { throw } }
                        if (-not $process.WaitForExit(5000)) { throw 'Client did not exit after termination' }
                    }
                }
            }
            finally { $process.Dispose() }
        }
    }
}
finally {
    [System.IO.File]::WriteAllBytes($configPath, $original)
}
