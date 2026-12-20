<#
.SYNOPSIS
Package the operational native launcher and client. Do not publish or install.
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory)] [ValidatePattern('^[A-Za-z0-9._-]{1,64}$')] [string]$Release,
    [Parameter(Mandatory)] [ValidateRange(48001,49999)] [int]$Version,
    [Parameter(Mandatory)] [string]$OutputDirectory,
    [Parameter(Mandatory)] [string]$CaptureReceipt
)
$ErrorActionPreference = 'Stop'
$repo = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '../..'))
$output = [IO.Path]::GetFullPath($OutputDirectory)
$buildRoot = [IO.Path]::GetFullPath((Join-Path $repo 'build')) + [IO.Path]::DirectorySeparatorChar
if (-not $output.StartsWith($buildRoot, [StringComparison]::OrdinalIgnoreCase) -or (Test-Path -LiteralPath $output)) {
    throw 'Use a new output directory under root build/.'
}
. (Join-Path $repo 'SOURCE/CLIENT/Read-CrashCaptureEvidence.ps1')
$runtime = Join-Path $repo 'SOURCE/CLIENT/client748'
$clientHash = (Get-FileHash -LiteralPath "$runtime/WYD.exe" -Algorithm SHA256).Hash
$reporterHash = (Get-FileHash -LiteralPath "$runtime/WydCrashReporter.dll" -Algorithm SHA256).Hash
Assert-ClientCrashCaptureReceipt $CaptureReceipt $clientHash $reporterHash
$vswhere = Join-Path ${env:ProgramFiles(x86)} 'Microsoft Visual Studio/Installer/vswhere.exe'
$dumpbinPaths = @(& $vswhere -latest -products '*' -requires Microsoft.VisualStudio.Component.VC.Tools.x86.x64 `
    -find 'VC\Tools\MSVC\**\bin\Host*\x86\dumpbin.exe')
if ($LASTEXITCODE -ne 0 -or !$dumpbinPaths.Count) { throw 'Visual Studio C++ tools with dumpbin are required.' }
& (Join-Path $PSScriptRoot 'Stage-ClientRuntime.ps1') -OutputDirectory "$output-runtime" | Out-Null
& python -B (Join-Path $PSScriptRoot 'build_native_client_release.py') build --release $Release --version $Version `
    --output $output --dumpbin $dumpbinPaths[0] --runtime-receipt (Join-Path "$output-runtime" 'runtime-receipt.json') `
    --client-sha256 $clientHash --reporter-sha256 $reporterHash
if ($LASTEXITCODE -ne 0) { throw 'Native client packaging failed.' }
