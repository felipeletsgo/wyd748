<#
.SYNOPSIS
Builds and locally installs the HTTPS and language extension for the native launcher.
.DESCRIPTION
Preserves the native update.htm/ZIP protocol; routes downloads through validated HTTPS. Does not
publish, restart services, start the game, or execute the native update flow.
The source-built extension and disposable bootstrap fixture are tested first.
.PARAMETER BaseLauncher
Optional pinned native executable. The first verified input seeds the local reference.
.PARAMETER NoDeploy
Validate candidates without installing them into client748.
#>
[CmdletBinding()]
param([string]$BaseLauncher, [switch]$NoDeploy)
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
$repo = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '../..'))
$build = Join-Path $repo 'build/temporary/client-build/native-launcher'
$expected = 'A60DCA35B68DBE36ECE57541917A433F48282518561E2F7E89282C50F3E2E901'
$defaultBase = Join-Path $repo 'references/client748/native-launcher/WYDLauncher.exe'
if (-not $BaseLauncher) { $BaseLauncher = $defaultBase }
if (-not (Test-Path -LiteralPath $BaseLauncher -PathType Leaf)) {
    throw "Missing pinned launcher. Supply -BaseLauncher or place the verified original at $defaultBase"
}
$BaseLauncher = (Resolve-Path -LiteralPath $BaseLauncher).Path
if ((Get-FileHash -LiteralPath $BaseLauncher -Algorithm SHA256).Hash -ne $expected) {
    throw 'Base launcher SHA-256 differs from the verified operational native executable.'
}
if (-not (Test-Path -LiteralPath $defaultBase)) {
    New-Item -ItemType Directory -Force -Path (Split-Path $defaultBase -Parent) | Out-Null
    [IO.File]::Copy($BaseLauncher, $defaultBase, $false)
    if ((Get-FileHash -LiteralPath $defaultBase).Hash -ne $expected) { throw 'Preserved launcher verification failed.' }
    [IO.FileInfo]::new($defaultBase).IsReadOnly = $true
}
$build = Join-Path $build ([guid]::NewGuid().ToString('N'))
$candidate = Join-Path $build 'Release/WYDLauncher.exe'
$library = Join-Path $build 'Release/WYDLauncherLanguage.dll'
& (Join-Path $PSScriptRoot 'Test-NativeLauncherOffline.ps1') -BuildRoot $build -BuildOnly
& python -B (Join-Path $PSScriptRoot 'build_native_launcher_language.py') --source $BaseLauncher --output $candidate
if ($LASTEXITCODE -ne 0) { throw 'Native launcher adaptation failed; runtime was not changed.' }
$handles = @()
try {
    foreach ($path in @($candidate, $library, $BaseLauncher)) {
        $handles += [IO.File]::Open($path, 'Open', 'Read', 'Read')
    }
    $exeHash = (Get-FileHash -LiteralPath $candidate).Hash
    $dllHash = (Get-FileHash -LiteralPath $library).Hash
    $record = Get-Content -LiteralPath ([IO.Path]::ChangeExtension($candidate, 'json')) -Raw | ConvertFrom-Json
    if ($record.output_sha256 -ne $exeHash -or $record.source_sha256 -ne $expected -or
        (Get-FileHash -LiteralPath $BaseLauncher).Hash -ne $expected) { throw 'Launcher build receipt mismatch.' }
    & (Join-Path $build 'Release/NativeLauncherLanguageTests.exe') $library
    if ($LASTEXITCODE) { throw "Native language control tests failed ($LASTEXITCODE)." }
    & python -B (Join-Path $PSScriptRoot 'test_native_launcher_language.py') --source $BaseLauncher --candidate $candidate --dll $library
    if ($LASTEXITCODE) { throw "Native PE/bootstrap validation failed ($LASTEXITCODE)." }
    if (-not $NoDeploy) {
        if (Get-Process -Name WYDLauncher -ErrorAction SilentlyContinue) { throw 'Close WYDLauncher before installation.' }
        & python -B (Join-Path $PSScriptRoot 'install_client_pair.py') launcher $library $dllHash $candidate $exeHash
        if ($LASTEXITCODE) { throw "Launcher pair installation failed ($LASTEXITCODE)." }
    }
} finally {
    foreach ($handle in $handles) { $handle.Dispose() }
}
[pscustomobject]@{
    Executable = $candidate
    SHA256 = $exeHash
    LibrarySHA256 = $dllHash
    Installed = -not $NoDeploy
    Validation = 'BUILD_AND_AUTOMATED_TESTS_VERIFIED; native update UI and gameplay pending'
}
