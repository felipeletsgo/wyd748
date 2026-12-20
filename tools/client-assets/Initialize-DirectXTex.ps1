[CmdletBinding()]
param([ValidateSet('Debug','Release','Profile')][string]$Configuration = 'Release')

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
. "$PSScriptRoot/Initialize-ClientDependency.ps1"
Initialize-ClientDependency 'DirectXTex' 'may2026' $Configuration
