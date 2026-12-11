<#
.SYNOPSIS
Builds, validates, and installs the native Direct3D 11 x86 client locally.
.DESCRIPTION
Copies verified binaries into client748 for local testing. Use the release
tool to package them.
.PARAMETER Configuration
Selects Debug or Release; both use the solution's x86 configuration.
.PARAMETER Rebuild
Recompiles all objects instead of using an incremental build.
.PARAMETER MSBuildPath
Optional path to MSBuild.exe; defaults to the Visual Studio installation.
.PARAMETER NoDeploy
Builds and validates artifacts without installing them into client748.
#>
[CmdletBinding()]
param(
    [ValidateSet('Debug', 'Release')]
    [string]$Configuration = 'Release',
    [switch]$Rebuild,
    [switch]$NoDeploy,
    [string]$MSBuildPath
)

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest

$repositoryRoot = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
$temporaryRoot = Join-Path $repositoryRoot 'build\temporary\client-build'
# Resolve all paths from this script, regardless of the shell's working directory.
$solution = Join-Path $PSScriptRoot 'WYDESTINY.sln'
$wideItemCatalog = Join-Path $PSScriptRoot 'client748\ItemListWide.csv'
$targetName = if ($Configuration -eq 'Release') { 'WYD.exe' } else { 'WYDestiny.exe' }

# New source gaps fail the build; reviewed conditional gaps remain diagnostic.
& (Join-Path $repositoryRoot 'tools\client-assets\Audit-ClientAssets.ps1') -FailOnMissing
$solutionProperties = @("/p:WydBuildRoot=$temporaryRoot\")
$crashTestExecutable = Join-Path $temporaryRoot "tests\$Configuration\CrashCaptureTests.exe"
$artifact = Join-Path $temporaryRoot "TMProject748\$Configuration\$targetName"
$reporter = Join-Path (Split-Path $artifact -Parent) 'WydCrashReporter.dll'

if (-not (Test-Path -LiteralPath $wideItemCatalog -PathType Leaf)) {
    throw "Required client contract asset is missing: $wideItemCatalog"
}

if (-not $MSBuildPath) {
    $vswhere = Join-Path ${env:ProgramFiles(x86)} 'Microsoft Visual Studio\Installer\vswhere.exe'
    if (Test-Path -LiteralPath $vswhere) {
        $matches = @(& $vswhere -latest -products '*' -requires Microsoft.Component.MSBuild -find 'MSBuild\**\Bin\MSBuild.exe')
        if ($LASTEXITCODE -ne 0) { throw 'MSBuild discovery failed.' }
        if ($matches.Count -gt 0) { $MSBuildPath = $matches[0] }
    }
    if (-not $MSBuildPath) {
        $command = Get-Command MSBuild.exe -ErrorAction SilentlyContinue
        if ($command) { $MSBuildPath = $command.Source }
    }
}
if (-not $MSBuildPath -or -not (Test-Path -LiteralPath $MSBuildPath -PathType Leaf)) {
    throw 'MSBuild not found. Supply -MSBuildPath for an existing installation.'
}
$buildTarget = if ($Rebuild) { 'Rebuild' } else { 'Build' }
# The compiled table must match the manifest and cataloged assets.
& (Join-Path $repositoryRoot 'tools\client-assets\Export-CostumeTable.ps1') -Check
# Run the pure test gate before building or copying the client; a failure preserves the candidate.
$testProject = Join-Path $PSScriptRoot 'TMProject748\tests\ArchitectureTests.vcxproj'
& $MSBuildPath $testProject "/t:$buildTarget" "/p:Configuration=$Configuration" '/p:Platform=Win32' /m /nologo /v:minimal @solutionProperties
if ($LASTEXITCODE -ne 0) { throw 'Architecture tests failed to build; candidate not updated.' }
$testExecutable = Join-Path $temporaryRoot "tests\$Configuration\ArchitectureTests.exe"
if (-not (Test-Path -LiteralPath $testExecutable -PathType Leaf)) { throw 'Architecture test executable is missing.' }
& $testExecutable
if ($LASTEXITCODE -ne 0) { throw 'Architecture tests failed; candidate not updated.' }

# Exercise production socket framing against fragmented buffers and loopback TCP.
$socketTestProject = Join-Path $PSScriptRoot 'TMProject748\tests\SocketReceiveTests.vcxproj'
& $MSBuildPath $socketTestProject "/t:$buildTarget" "/p:Configuration=$Configuration" '/p:Platform=Win32' /m /nologo /v:minimal @solutionProperties
if ($LASTEXITCODE -ne 0) { throw 'Socket receive tests failed to build; candidate not updated.' }
$socketTestExecutable = Join-Path $temporaryRoot "tests\$Configuration\SocketReceiveTests.exe"
if (-not (Test-Path -LiteralPath $socketTestExecutable -PathType Leaf)) { throw 'Socket receive test executable is missing.' }
& $socketTestExecutable
if ($LASTEXITCODE -ne 0) { throw 'Socket receive tests failed; candidate not updated.' }

# Check WinINet and the missing-asset cache with loopback and temporary data.
$ioProbeProject = Join-Path $PSScriptRoot 'TMProject748/tests/ClientIoProbe.vcxproj'
& $MSBuildPath $ioProbeProject "/t:$buildTarget" "/p:Configuration=$Configuration" '/p:Platform=Win32' /m /nologo /v:minimal @solutionProperties
if ($LASTEXITCODE -ne 0) { throw 'Client I/O probe failed to build; candidate not updated.' }
$ioProbeExecutable = Join-Path $temporaryRoot "tests/$Configuration/ClientIoProbe.exe"
& python -B (Join-Path $PSScriptRoot 'TMProject748/tests/test_client_io_probe.py') $ioProbeExecutable
if ($LASTEXITCODE -ne 0) { throw 'Client I/O probe failed; candidate not updated.' }

# Crash only isolated console subprocesses; never launch the game for this gate.
$crashTestProject = Join-Path $PSScriptRoot 'TMProject748\tests\CrashCaptureTests.vcxproj'
& $MSBuildPath $crashTestProject "/t:$buildTarget" "/p:Configuration=$Configuration" '/p:Platform=Win32' /m /nologo /v:minimal @solutionProperties
if ($LASTEXITCODE -ne 0) { throw 'Crash capture tests failed to build; candidate not updated.' }
if (-not (Test-Path -LiteralPath $crashTestExecutable -PathType Leaf)) { throw 'Crash capture test executable is missing.' }
& $crashTestExecutable
if ($LASTEXITCODE -ne 0) { throw 'Crash capture tests failed; candidate not updated.' }

& $MSBuildPath $solution "/t:$buildTarget" "/p:Configuration=$Configuration" '/p:Platform=x86' /m /nologo /v:minimal @solutionProperties
if ($LASTEXITCODE -ne 0) { throw "MSBuild failed with exit code $LASTEXITCODE; candidate not updated." }
if (-not (Test-Path -LiteralPath $artifact -PathType Leaf)) { throw "Build artifact is missing: $artifact" }
if (-not (Test-Path -LiteralPath $reporter -PathType Leaf)) { throw "Crash reporter artifact is missing: $reporter" }

foreach ($graphicsTest in 'D3D11RenderTests', 'D3D11FieldSceneTests') {
    $project = Join-Path $PSScriptRoot "TMProject748/tests/$graphicsTest.vcxproj"
    & $MSBuildPath $project "/t:$buildTarget" "/p:Configuration=$Configuration" '/p:Platform=Win32' /m /nologo /v:minimal @solutionProperties
    if ($LASTEXITCODE -ne 0) { throw "$graphicsTest failed to build." }
}
$runtime = Join-Path $PSScriptRoot 'client748'
& (Join-Path $temporaryRoot "dx11/$Configuration/D3D11RenderTests.exe") $runtime warp
if ($LASTEXITCODE -ne 0) { throw "D3D11RenderTests failed with exit code $LASTEXITCODE." }
$fieldEvidence = Join-Path $temporaryRoot "dx11/$Configuration/native-field-gate"
& (Join-Path $temporaryRoot "dx11/$Configuration/D3D11FieldSceneTests.exe") $runtime $fieldEvidence warp
if ($LASTEXITCODE -ne 0) { throw "D3D11FieldSceneTests failed with exit code $LASTEXITCODE." }
$adapterProject = Join-Path $PSScriptRoot 'TMProject748/TMProject748.vcxproj'
& $MSBuildPath $adapterProject "/t:$buildTarget" '/p:Configuration=Release' '/p:Platform=Win32' `
    '/p:WydFrameRendererTests=true' /m /nologo /v:minimal @solutionProperties
if ($LASTEXITCODE -ne 0) { throw 'D3D11FrameRendererTests failed to build.' }
& (Join-Path $temporaryRoot 'dx11/Release/D3D11FrameRendererTests.exe') $runtime
if ($LASTEXITCODE -ne 0) { throw "D3D11FrameRendererTests failed with exit code $LASTEXITCODE." }
& python -B (Join-Path $PSScriptRoot 'TMProject748/tests/test_mounted_combat_receipts.py')
if ($LASTEXITCODE -ne 0) { throw 'Mounted combat evidence regression failed.' }

$result = [ordered]@{
    Configuration = $Configuration
    Artifact = $artifact
    SHA256 = (Get-FileHash -LiteralPath $artifact -Algorithm SHA256).Hash
    Reporter = $reporter
    ReporterSHA256 = (Get-FileHash -LiteralPath $reporter -Algorithm SHA256).Hash
    Validation = 'BUILD_VERIFIED; local installation and in-game testing pending'
}

if (-not $NoDeploy) {
    $installedClient = Join-Path $runtime 'WYD.exe'
    $installedReporter = Join-Path $runtime 'WydCrashReporter.dll'
    $files = @(
        @{ Source = $artifact; Destination = $installedClient; SHA256 = $result.SHA256 }
        @{ Source = $reporter; Destination = $installedReporter; SHA256 = $result.ReporterSHA256 }
    )
    $updates = foreach ($file in $files) {
        if (Test-Path -LiteralPath $file.Destination -PathType Leaf) {
            if ((Get-FileHash -LiteralPath $file.Destination -Algorithm SHA256).Hash -eq $file.SHA256) {
                continue
            }
            # Detect a locked destination before the first copy.
            $handle = [IO.File]::Open($file.Destination, 'Open', 'Write', 'None')
            $handle.Dispose()
        }
        $file
    }
    foreach ($file in $updates) {
        Copy-Item -LiteralPath $file.Source -Destination $file.Destination
        if ((Get-FileHash -LiteralPath $file.Destination -Algorithm SHA256).Hash -ne $file.SHA256) {
            throw "Installed file differs from the verified build: $($file.Destination)"
        }
    }
    $result.InstalledClient = $installedClient
    $result.InstalledReporter = $installedReporter
    $result.Validation = 'BUILD_AND_LOCAL_INSTALL_VERIFIED; in-game testing pending'
}
[pscustomobject]$result
