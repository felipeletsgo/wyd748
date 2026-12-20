param([string]$BuildRoot, [switch]$BuildOnly)
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
$repo = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '../..'))
$build = Join-Path $repo 'build/temporary/client-build/native-launcher'
if ($BuildRoot) { $build = $BuildRoot }
$output = Join-Path $build 'Release/'
$vswhere = Join-Path ${env:ProgramFiles(x86)} 'Microsoft Visual Studio/Installer/vswhere.exe'
$matches = @(& $vswhere -latest -products '*' -requires Microsoft.Component.MSBuild -find 'MSBuild\**\Bin\MSBuild.exe')
if ($LASTEXITCODE -ne 0 -or $matches.Count -eq 0) { throw 'MSBuild discovery failed.' }
$msbuild = $matches[0]
foreach ($project in @('LanguageExtension', 'LanguageExtensionTests')) {
    $obj = Join-Path $build "obj/$project/"
    & $msbuild (Join-Path $repo "SOURCE/CLIENT/NativeLauncher/$project.vcxproj") /p:Configuration=Release /p:Platform=Win32 "/p:IntDir=$obj" "/p:OutDir=$output" /nologo /v:minimal
    if ($LASTEXITCODE -ne 0) { throw "$project build failed; runtime was not changed." }
}
if ($BuildOnly) { return }
$library = Join-Path $build 'Release/WYDLauncherLanguage.dll'
& (Join-Path $build 'Release/NativeLauncherLanguageTests.exe') $library
if ($LASTEXITCODE -ne 0) { throw 'Native language control tests failed; runtime was not changed.' }
