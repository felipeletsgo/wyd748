# Run the native DX11 mounted-combat probe in an isolated arena.
[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$NativeStage,
    [Parameter(Mandatory)][string]$NativeAccount,
    [Parameter(Mandatory)][ValidateSet('EN','PT')][string]$Language,
    [Parameter(Mandatory)][int]$ArenaProcessId,
    [Parameter(Mandatory)][string]$ServerLog,
    [Parameter(Mandatory)][string]$OutputDirectory
)

$ErrorActionPreference = 'Stop'
if (!$env:WYD_QA_RENDER_PASSWORD) { throw 'Set WYD_QA_RENDER_PASSWORD for the disposable account.' }
$null = Get-NetTCPConnection -State Listen -LocalAddress 127.0.0.1 -LocalPort 55996 -OwningProcess $ArenaProcessId
$startLine = @(Get-Content -LiteralPath $ServerLog).Count
$out = (New-Item -ItemType Directory -Path $OutputDirectory).FullName
$stage = (Resolve-Path $NativeStage).Path
if ((Get-Content -LiteralPath "$stage/lang.txt" -Raw).Trim() -ne $Language) { throw "Wrong locale in $stage." }
$exe = Join-Path $stage 'WYD-CombatProbe.exe'
$dir = New-Item -ItemType Directory -Path "$out/native-run"
$session = [Guid]::NewGuid().ToString('N')
$receipt = Join-Path $dir.FullName "RenderCombat-$session.tsv"
$process = Start-Process -FilePath $exe -WorkingDirectory $stage -ArgumentList '/w' -WindowStyle Normal -PassThru -Environment @{
    WYD_QA_RENDER_ACCOUNT = $NativeAccount
    WYD_QA_RENDER_COMBAT = '1'
    WYD_QA_RENDER_RECEIPT = $receipt
    WYD_QA_RENDER_SESSION = $session
}
try {
    $timer = [Diagnostics.Stopwatch]::StartNew()
    do {
        if ($process.HasExited) { throw "Native combat probe exited with $($process.ExitCode)." }
        $count = if (Test-Path -LiteralPath $receipt) { [regex]::Matches((Get-Content $receipt -Raw), '(?m)^\d+\t(action|no-target)\t').Count } else { 0 }
        if ($count -ge 20) { break }
        if ($timer.Elapsed.TotalSeconds -ge 100) { throw 'Timed out waiting for native mounted-combat actions.' }
        Start-Sleep -Milliseconds 500
    } while ($true)
    $modules = @(Get-Process -Id $process.Id -Module)
    $modules | Select-Object ModuleName,FileName | Export-Csv "$out/native-modules.csv" -NoTypeInformation
    if ($modules.ModuleName -match '^(?:d3d9|d3dx9.*|dgvoodoo.*)\.dll$' -or
        $modules.ModuleName -notcontains 'd3d11.dll' -or $modules.ModuleName -notcontains 'dxgi.dll') {
        throw 'Unexpected graphics modules in the native probe.'
    }
    (Get-FileHash -LiteralPath $exe).Hash | Set-Content "$out/native-sha256.txt"
} finally {
    if (!$process.HasExited) {
        $null = $process.CloseMainWindow()
        if (!$process.WaitForExit(5000)) { $process.Kill(); $process.WaitForExit() }
    }
    $process.Dispose()
}
$out | Set-Content "$out/session-root.txt"
Get-Content -LiteralPath $ServerLog | Select-Object -Skip $startLine | Set-Content "$out/server.log"
