[CmdletBinding()]
param()
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
. "$PSScriptRoot/Initialize-ClientDependency.ps1"
Initialize-ClientDependency 'WebView2' '1.0.3856.49' $null
