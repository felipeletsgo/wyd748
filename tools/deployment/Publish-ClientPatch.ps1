<#
.SYNOPSIS
Publishes a patch ZIP from Build-ClientPatch.ps1 to the VPS launcher feed.
.DESCRIPTION
Uploads a ZIP and its expected digest to a unique staging directory.
The VPS validates the upload, installs the ZIP and appends the feed under a lock.
Retry the same version with the same archive after an interrupted transfer.
.PARAMETER Version
Version passed to Build-ClientPatch.ps1.
.PARAMETER SshTarget
user@host with passwordless sudo.
.PARAMETER IdentityFile
Optional SSH private key.
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory)] [ValidateRange(48002, 49999)] [int]$Version,
    [Parameter(Mandatory)] [string]$SshTarget,
    [string]$IdentityFile
)

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest

$repo = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '../..'))
$zipName = "patch-$Version.zip"
$zipPath = Join-Path $repo "build/patch/$zipName"
if (-not (Test-Path -LiteralPath $zipPath -PathType Leaf)) { throw "Build $zipName first." }

$digest = & python -B (Join-Path $PSScriptRoot 'qa_partition.py') verify-client $zipPath
if ($LASTEXITCODE -ne 0 -or $digest -isnot [string] -or $digest -cnotmatch '^[a-f0-9]{64}$') {
    throw "Launch catalog validation failed for $zipName. Build it with the default client patch profile."
}

$options = @('-o', 'BatchMode=yes', '-o', 'ConnectTimeout=15', '-o', 'StrictHostKeyChecking=yes',
    '-o', 'ServerAliveInterval=5', '-o', 'ServerAliveCountMax=2')
if ($IdentityFile) { $options += @('-o', 'IdentitiesOnly=yes', '-i', $IdentityFile) }

$remote = "/tmp/wyd-patch-$Version-$([guid]::NewGuid().ToString('N'))"
try {
    & ssh @options -- $SshTarget "mkdir -m 700 -- '$remote'"
    if ($LASTEXITCODE -ne 0) { throw "Cannot create remote staging '$remote'." }
    & scp @options -- $zipPath (Join-Path $PSScriptRoot 'vps/publish-patch.sh') (Join-Path $PSScriptRoot 'vps/publish-patch.py') "${SshTarget}:$remote/"
    if ($LASTEXITCODE -ne 0) { throw 'Upload failed.' }
    & ssh @options -- $SshTarget "sudo -n bash '$remote/publish-patch.sh' '$remote' '$zipName' '$digest'"
    if ($LASTEXITCODE -ne 0) { throw "Publication was not confirmed. Retry version $Version with this archive (SHA-256 $digest)." }
} finally {
    try {
        & ssh @options -- $SshTarget "if [ -d '$remote' ]; then rm -f -- '$remote/$zipName' '$remote/publish-patch.sh' '$remote/publish-patch.py' && rmdir -- '$remote'; fi"
        if ($LASTEXITCODE -ne 0) { Write-Warning "Could not clean remote staging '$remote'." }
    } catch {
        Write-Warning "Could not clean remote staging '$remote'."
    }
}
