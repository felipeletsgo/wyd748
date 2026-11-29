#requires -Version 7.0
<#
.SYNOPSIS
Builds an incremental client patch ZIP for WYDLauncher.exe.
.DESCRIPTION
Collects every file under SOURCE/CLIENT/client748 that was added or changed
between two Git revisions (never uncommitted working-tree edits) and writes
build/patch/patch-<Version>.zip with paths relative to the client folder.
WYDLauncher.exe extracts the ZIP over the client and records <Version> in
config.txt. Publish it with Publish-ClientPatch.ps1.

The launcher cannot delete files, cannot replace itself while running, and
must not overwrite player settings, so deletions are reported and
WYDLauncher.exe, WYDLauncherLanguage.dll, config.txt, ClientSettings.txt and
lang.txt are refused or skipped.
.PARAMETER From
Revision that players already have.
.PARAMETER To
Revision to publish. Defaults to HEAD.
.PARAMETER Version
New client version in the 7.48 release line (48002..49999; the launcher shows
48002 as 7.48.002), greater than every published version.
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory)] [string]$From,
    [string]$To = 'HEAD',
    [Parameter(Mandatory)] [ValidateRange(48002, 49999)] [int]$Version
)

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
Add-Type -AssemblyName System.IO.Compression, System.IO.Compression.FileSystem

$repo = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '../..'))
$prefix = 'SOURCE/CLIENT/client748/'
$requiredClientFiles = @('ItemListWide.csv')
$skipped = @('config.txt', 'ClientSettings.txt', 'lang.txt')
$refused = @('WYDLauncher.exe', 'WYDLauncherLanguage.dll', 'update.dat')

$fromCommit = git -C $repo rev-parse --verify --end-of-options "$From^{commit}"
if ($LASTEXITCODE -ne 0) { throw "Invalid base revision '$From'." }
$toCommit = git -C $repo rev-parse --verify --end-of-options "$To^{commit}"
if ($LASTEXITCODE -ne 0) { throw "Invalid target revision '$To'." }

foreach ($required in $requiredClientFiles) {
    & git -C $repo cat-file -e "${toCommit}:$prefix$required"
    if ($LASTEXITCODE -ne 0) {
        throw "Required client contract asset '$prefix$required' is not present in revision '$To'; commit it before building a patch."
    }
}

$changed = @(git -C $repo -c core.quotepath=off diff --name-only --diff-filter=ACMRT $fromCommit $toCommit -- $prefix)
if ($LASTEXITCODE -ne 0) { throw "git diff $From..$To failed." }
$deleted = @(git -C $repo -c core.quotepath=off diff --name-only --diff-filter=D $fromCommit $toCommit -- $prefix)
if ($LASTEXITCODE -ne 0) { throw "git diff $From..$To failed while checking deletions." }
foreach ($path in $deleted) { Write-Warning "Deleted in $To but left on players' disks: $path" }

$entries = [Collections.Generic.List[string]]::new()
$unique = [Collections.Generic.HashSet[string]]::new([StringComparer]::OrdinalIgnoreCase)
foreach ($path in $changed) {
    $relative = $path.Substring($prefix.Length)
    if ($refused -contains $relative) { throw "$relative cannot be patched by the running launcher; ship a new full client." }
    if ($skipped -contains $relative) { Write-Warning "Skipping player settings file: $relative"; continue }
    if ($relative -notmatch '^[A-Za-z0-9._ -]+(/[A-Za-z0-9._ -]+)*$') { throw "Unsupported path for the 7.4x unzipper: $relative" }
    if (-not $unique.Add($relative)) { throw "Duplicate Windows patch path: $relative" }
    $entries.Add($relative)
}
if ($entries.Count -eq 0) { throw "No client files changed between $From and $To." }

$outDir = Join-Path $repo 'build/patch'
New-Item -ItemType Directory -Path $outDir -Force | Out-Null
$zipPath = Join-Path $outDir "patch-$Version.zip"
if (Test-Path -LiteralPath $zipPath) { throw "Refusing to overwrite $zipPath." }

$partial = Join-Path $outDir "patch-$Version.$([guid]::NewGuid().ToString('N')).partial"
$expected = [Collections.Generic.Dictionary[string,object]]::new([StringComparer]::Ordinal)
$zip = [IO.Compression.ZipFile]::Open($partial, [IO.Compression.ZipArchiveMode]::Create)
try {
    try {
        foreach ($relative in $entries) {
            # Preserve the raw bytes and Windows checkout conversion from Git.
            $temp = [IO.Path]::GetTempFileName()
            try {
                $info = [Diagnostics.ProcessStartInfo]::new('git')
                $info.UseShellExecute = $false
                $info.RedirectStandardOutput = $true
                foreach ($arg in @('-C', $repo, '-c', 'core.autocrlf=true', 'cat-file', '--filters', "${toCommit}:$prefix$relative")) {
                    $info.ArgumentList.Add($arg)
                }
                $process = [Diagnostics.Process]::Start($info)
                try {
                    $output = [IO.File]::Create($temp)
                    try { $process.StandardOutput.BaseStream.CopyTo($output) } finally { $output.Dispose() }
                    $process.WaitForExit()
                    if ($process.ExitCode -ne 0) { throw "git cat-file $To`:$prefix$relative failed." }
                } finally { $process.Dispose() }
                $expected.Add($relative, @{
                    Length = (Get-Item -LiteralPath $temp).Length
                    Hash = (Get-FileHash -LiteralPath $temp -Algorithm SHA256).Hash
                })
                [void][IO.Compression.ZipFileExtensions]::CreateEntryFromFile(
                    $zip, $temp, $relative, [IO.Compression.CompressionLevel]::Optimal)
            } finally { Remove-Item -LiteralPath $temp -Force -ErrorAction SilentlyContinue }
        }
    } finally { $zip.Dispose() }

    $verification = [IO.Compression.ZipFile]::OpenRead($partial)
    try {
        if ($verification.Entries.Count -ne $expected.Count) { throw 'Patch archive entry count changed.' }
        foreach ($entry in $verification.Entries) {
            $metadata = $expected[$entry.FullName]
            $stream = $entry.Open()
            try { $hash = (Get-FileHash -InputStream $stream -Algorithm SHA256).Hash } finally { $stream.Dispose() }
            if ($entry.Length -ne $metadata.Length -or $hash -ne $metadata.Hash) {
                throw "Patch archive verification failed for '$($entry.FullName)'."
            }
            [void]$expected.Remove($entry.FullName)
        }
    } finally { $verification.Dispose() }
    [IO.File]::Move($partial, $zipPath)
} finally {
    [IO.File]::Delete($partial)
}

[pscustomobject]@{
    Version = $Version
    From = (git -C $repo rev-parse --short $fromCommit)
    To = (git -C $repo rev-parse --short $toCommit)
    Files = $entries.Count
    Zip = $zipPath
    KiB = [math]::Round((Get-Item -LiteralPath $zipPath).Length / 1KB, 1)
}
