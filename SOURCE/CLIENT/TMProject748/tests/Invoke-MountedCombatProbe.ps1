#requires -Version 7.4
# Run two staged native DX11 clients against an isolated verbose loopback arena.
[CmdletBinding()]
param(
    [Parameter(Mandatory)][Alias('NativeStage')][string]$RiderStage,
    [Parameter(Mandatory)][Alias('NativeAccount')][ValidatePattern('^botdx[a-zA-Z0-9_]{1,10}$')][string]$RiderAccount,
    [Parameter(Mandatory)][string]$ObserverStage,
    [Parameter(Mandatory)][ValidatePattern('^botdx[a-zA-Z0-9_]{1,10}$')][string]$ObserverAccount,
    [Parameter(Mandatory)][ValidateSet('EN','PT')][string]$Language,
    [Parameter(Mandatory)][int]$ArenaProcessId,
    [Parameter(Mandatory)][string]$ServerLog,
    [Parameter(Mandatory)][string]$OutputDirectory
)

$ErrorActionPreference = 'Stop'
if (!$env:WYD_QA_RENDER_PASSWORD) { throw 'Set WYD_QA_RENDER_PASSWORD for the disposable arena accounts.' }
if ($RiderAccount -eq $ObserverAccount) { throw 'Use two different arena accounts.' }
$Language = $Language.ToUpperInvariant()
$stages = [ordered]@{ rider = (Resolve-Path -LiteralPath $RiderStage).Path
                      observer = (Resolve-Path -LiteralPath $ObserverStage).Path }
if ($stages.rider -eq $stages.observer) { throw 'Use separate client stages.' }
$accounts = @{ rider = $RiderAccount; observer = $ObserverAccount }
$clients = [ordered]@{}
foreach ($role in $stages.Keys) {
    $stage = $stages[$role]
    if ((Get-Content -LiteralPath "$stage/lang.txt" -Raw).Trim() -ne $Language) { throw "Wrong locale in $stage." }
    $clients[$role] = @{
        account = $accounts[$role]
        session = [Guid]::NewGuid().ToString('N')
        sha256 = (Get-FileHash -LiteralPath "$stage/WYD-CombatProbe.exe").Hash
    }
}
if ($clients.rider.sha256 -ne $clients.observer.sha256) { throw 'Stage the same probe build twice.' }
if (!(Get-NetTCPConnection -State Listen -LocalAddress 127.0.0.1 -LocalPort 55996 -OwningProcess $ArenaProcessId)) {
    throw 'The expected loopback arena is unavailable.'
}
$log = (Get-Item -LiteralPath $ServerLog).FullName
$offset = (Get-Item -LiteralPath $log).Length
$out = (New-Item -ItemType Directory -Path $OutputDirectory).FullName
$cleanupFailed = $false
$processes = @{}
$receipts = @{}
$run = [ordered]@{
    locale = $Language
    clients = $clients
    startTick = [Environment]::TickCount64
    startUtcMs = [DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()
}
try {
    foreach ($role in $stages.Keys) {
        $stage = $stages[$role]
        $dir = New-Item -ItemType Directory -Path "$out/$role-run"
        $session = $clients[$role].session
        $receipts[$role] = Join-Path $dir.FullName "RenderCombat-$session.tsv"
        $processes[$role] = Start-Process -FilePath "$stage/WYD-CombatProbe.exe" -WorkingDirectory $stage -ArgumentList '/w' -WindowStyle Hidden -PassThru -Environment @{
            WYD_QA_RENDER_ACCOUNT = $accounts[$role]
            WYD_QA_RENDER_COMBAT = '1'
            WYD_QA_RENDER_RECEIPT = $receipts[$role]
            WYD_QA_RENDER_SESSION = $session
        }
    }
    do {
        $finished = $true
        foreach ($role in $stages.Keys) {
            $process = $processes[$role]
            if ($process.HasExited) { throw "$role probe exited with $($process.ExitCode)." }
            $path = $receipts[$role]
            $text = if (Test-Path -LiteralPath $path) { Get-Content -LiteralPath $path -Raw }
            # Attempts bound capture time. Only the receipt matcher can establish damage.
            if (!$text -or [regex]::Matches($text, '(?m)^\d+\t(action|no-target)\t').Count -lt 20) { $finished = $false }
        }
        if ([Environment]::TickCount64 - $run.startTick -gt 100000) { throw 'Mounted combat capture timed out.' }
        Start-Sleep -Milliseconds 500
    } until ($finished)
    Start-Sleep -Seconds 2
    foreach ($role in $stages.Keys) {
        $modules = @(Get-Process -Id $processes[$role].Id -Module)
        $modules | Select-Object ModuleName,FileName | Export-Csv "$out/$role-run/modules.csv"
        if ($modules.ModuleName -match '^(?:d3d9|d3dx9.*|dgvoodoo.*)\.dll$' -or
            $modules.ModuleName -notcontains 'd3d11.dll' -or $modules.ModuleName -notcontains 'dxgi.dll') {
            throw "Unexpected graphics modules for $role."
        }
    }
} finally {
    foreach ($process in $processes.Values) {
        try {
            if (!$process.HasExited) {
                $null = $process.CloseMainWindow()
                if (!$process.WaitForExit(5000)) { $process.Kill(); $process.WaitForExit() }
            }
        } catch { Write-Warning $_; $cleanupFailed = $true }
        finally { $process.Dispose() }
    }
}
if ($cleanupFailed) { throw 'Probe shutdown failed.' }
$run.endTick = [Environment]::TickCount64
$run.endUtcMs = [DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()
$run | ConvertTo-Json -Depth 4 | Set-Content -LiteralPath "$out/session.json" -Encoding utf8NoBOM
$stream = [IO.File]::Open($log, 'Open', 'Read', 'ReadWrite')
try {
    if ($stream.Length -le $offset) { throw 'No new arena log data. Check gameplay_log=verbose.' }
    $stream.Position = $offset
    $snapshot = [IO.File]::Create("$out/server.log")
    try { $stream.CopyTo($snapshot) } finally { $snapshot.Dispose() }
} finally { $stream.Dispose() }

$rows = @(& python -B "$PSScriptRoot/mounted_combat_receipts.py" $out $Language $RiderAccount $ObserverAccount)
if ($LASTEXITCODE -ne 0 -or $rows.Count -lt 5) { throw "Combat verification failed ($LASTEXITCODE). Check both streams and gameplay_log=verbose." }
$rows | Set-Content -LiteralPath "$out/matched.tmp" -Encoding utf8NoBOM
[IO.File]::Move("$out/matched.tmp", "$out/matched.tsv")
$out | Set-Content -LiteralPath "$out/session-root.txt"
