# Exercise the runner and real matcher with local stand-ins for the arena and the two processes.
$ErrorActionPreference = 'Stop'
$work = Join-Path $PSScriptRoot '../../../../build/temporary/client-build/mounted-probes'
$work = (New-Item -ItemType Directory -Path (Join-Path $work ([guid]::NewGuid().ToString('N'))) -Force).FullName
$log = Join-Path $work 'arena.log'
$oldPassword = $env:WYD_QA_RENDER_PASSWORD
$fixtureCapture = @{ PollCount = 0; Receipts = @{} }
function Get-NetTCPConnection { return $true }
function Start-Sleep {
    ++$fixtureCapture.PollCount
    if ($fixtureCapture.PollCount -gt 2) { return }
    foreach ($entry in $fixtureCapture.Receipts.GetEnumerator()) {
        if ($fixtureCapture.PollCount -eq 1) {
            [IO.File]::WriteAllText($entry.Key, '')
        } else {
            $entry.Value | Set-Content -LiteralPath $entry.Key
        }
    }
}
function Get-Process {
    [pscustomobject]@{ ModuleName = 'd3d11.dll' }
    [pscustomobject]@{ ModuleName = 'dxgi.dll' }
}
function Start-Process {
    param($FilePath,$WorkingDirectory,$ArgumentList,$WindowStyle,[switch]$PassThru,$Environment)
    $account = $Environment.WYD_QA_RENDER_ACCOUNT
    $actor = if ($account -eq 'botdx1') { 1 } else { 2 }
    $peer = 3 - $actor
    $stamp = (Get-Date).ToString('yyyy/MM/dd HH:mm:ss', [Globalization.CultureInfo]::InvariantCulture)
    $tick = [Environment]::TickCount64
    $session = $Environment.WYD_QA_RENDER_SESSION
    $lines = @("session`t$session", "$tick`tfield`t-10`t$actor`t0`t1`t1")
    $prefix = "$stamp [#$actor]"
    Add-Content -LiteralPath $log -Value @("$prefix LOGIN account=""$account""", "$prefix ENTER-WORLD Test id=$actor @(1,1)")
    for ($i = 0; $i -lt 20; $i++) {
        $lines += "$tick`tno-target`t-1`t$actor`t0`t0`t1"
    }
    foreach ($skill in -1,33) {
        $lines += "$tick`tobserver`t$skill`t$peer`t1000`t50`t1"
        if ($actor -eq 2 -and $case -eq 'missing') { continue }
        $lines += "$tick`toutgoing`t$skill`t$actor`t1000`t50`t1"
        if ($skill -eq -1) { Add-Content $log "$prefix attacked mob id=1000 Boar dmg=50 hp=100/500" }
        else { Add-Content $log "$prefix skill=33 Spell mob=1000 dmg=50 magic=true" }
    }
    $fixtureCapture.Receipts[$Environment.WYD_QA_RENDER_RECEIPT] = $lines
    $process = [pscustomobject]@{ Id = $actor; HasExited = $false }
    $process | Add-Member ScriptMethod CloseMainWindow { $this.HasExited = $true }
    $process | Add-Member ScriptMethod WaitForExit { return $true }
    $process | Add-Member ScriptMethod Dispose { }
    return $process
}
try {
    $env:WYD_QA_RENDER_PASSWORD = 'fixture'
    foreach ($stage in 'a','b') {
        $dir = New-Item -ItemType Directory -Path "$work/$stage"
        'PT' | Set-Content "$dir/lang.txt"
        'fixture' | Set-Content "$dir/WYD-CombatProbe.exe"
    }
    foreach ($case in 'complete','missing') {
        'old log' | Set-Content $log
        $fixtureCapture.PollCount = 0
        $fixtureCapture.Receipts.Clear()
        $output = "$work/$case"
        $failed = $false
        try {
            & "$PSScriptRoot/Invoke-MountedCombatProbe.ps1" -RiderStage "$work/a" -ObserverStage "$work/b" -RiderAccount botdx1 -ObserverAccount botdx2 -Language PT -ArenaProcessId 123 -ServerLog $log -OutputDirectory $output 2> "$work/$case.err"
        } catch {
            if ($case -ne 'missing' -or $_.Exception.Message -notlike 'Combat verification failed*') { throw }
            $failed = $true
        }
        if ($case -eq 'missing') {
            if (!$failed -or (Test-Path "$output/matched.tsv")) { throw 'Incomplete run emitted results.' }
            $raw = @(& python -B "$PSScriptRoot/mounted_combat_receipts.py" $output PT botdx1 botdx2 2> "$work/direct.err")
            if (!$LASTEXITCODE -or $raw.Count -or !(Select-String -Path "$work/direct.err" -SimpleMatch 'damage for observer')) {
                throw 'Expected observer failure with empty standard output.'
            }
        } else {
            $rows = Import-Csv -Delimiter "`t" -LiteralPath "$output/matched.tsv"
            if ($rows.Count -ne 4 -or (Get-Content "$output/server.log" -First 1) -eq 'old log') { throw 'Invalid matched evidence.' }
        }
    }
    'Mounted capture workflow passed.'
} finally { $env:WYD_QA_RENDER_PASSWORD = $oldPassword }
