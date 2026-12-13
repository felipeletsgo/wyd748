<#
.SYNOPSIS
Creates a WYD 7.48 server list with public and local test groups.
.DESCRIPTION
Keeps the public group and adds a second group with loopback game channels.
The ignored override uses the group order in the versioned sn.bin.
.PARAMETER SourcePath
Optional input table. Defaults to SOURCE/CLIENT/client748/serverlist.bin.
.PARAMETER DestinationPath
Optional output table. Defaults to SOURCE/CLIENT/client748/serverlist.local.bin.
.PARAMETER ChannelPorts
Optional test channel slot to port map. Defaults to the public channel ports.
.PARAMETER StatusUrl
Optional local population feed. The game can connect when the feed is absent.
.PARAMETER Force
Replace an existing local override if its contents differ.
#>
[CmdletBinding()]
param(
    [string]$SourcePath,
    [string]$DestinationPath,
    [hashtable]$ChannelPorts = @{},
    [string]$StatusUrl = 'http://127.0.0.1:8082/SrvCont.htm',
    [switch]$Force
)

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest

$assetRoot = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '../../SOURCE/CLIENT/client748'))
if (-not $SourcePath) { $SourcePath = Join-Path $assetRoot 'serverlist.bin' }
if (-not $DestinationPath) { $DestinationPath = Join-Path $assetRoot 'serverlist.local.bin' }
if ([string]::Equals([IO.Path]::GetFullPath($SourcePath), [IO.Path]::GetFullPath($DestinationPath),
        [StringComparison]::OrdinalIgnoreCase)) {
    throw 'The output must differ from the source table.'
}
& (Join-Path $PSScriptRoot 'Set-ServerListEndpoints.ps1') -AddTestGroup -Address '127.0.0.1' `
    -StatusUrl $StatusUrl -ChannelPorts $ChannelPorts `
    -SourcePath $SourcePath -DestinationPath $DestinationPath -Force:$Force
