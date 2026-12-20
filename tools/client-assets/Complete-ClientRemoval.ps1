# Run as the installing user after a managed removal. Never remove a client folder here.
[CmdletBinding(SupportsShouldProcess)]
param(
    [Parameter(Mandatory)][string]$InstallDirectory,
    [switch]$RemovalCompleted
)
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest

function Complete-ReporterRemoval($ReporterKey, $OwnerKey, [string]$Module, [bool]$Removed,
                                  [bool]$FolderPresent, [bool]$Running) {
    if (!$Removed) { return 'Unmanaged move or unconfirmed removal. Registration retained.' }
    if ($Running -or $FolderPresent) { return 'Client still present or open. Registration retained.' }
    if (!$OwnerKey -or $OwnerKey.GetValue($Module) -isnot [int] -or $OwnerKey.GetValue($Module) -ne 1) {
        return 'No owned registration. Existing values retained.'
    }
    if ($ReporterKey) {
        $value = $ReporterKey.GetValue($Module)
        if ($null -ne $value) {
            if ($value -isnot [int] -or $value -ne 0) { return 'Registration changed. Existing values retained.' }
            $ReporterKey.DeleteValue($Module, $true)
        }
    }
    $OwnerKey.DeleteValue($Module, $true)
    return 'Retired the recorded reporter for this installation.'
}

if (![IO.Path]::IsPathFullyQualified($InstallDirectory)) { throw 'Supply the original absolute installation path.' }
$directory = [IO.Path]::TrimEndingDirectorySeparator([IO.Path]::GetFullPath($InstallDirectory))
$module = [IO.Path]::Combine($directory, 'WydCrashReporter.dll')
if (!$RemovalCompleted) { return 'Unmanaged move or unconfirmed removal. Registration retained.' }
if (!$PSCmdlet.ShouldProcess($module, 'Retire the recorded per-user crash reporter after removal')) { return }
$running = $false
foreach ($process in Get-Process | Where-Object { $_.ProcessName -in 'WYD','WYDestiny' }) {
    if (!$process.Path -or [IO.Path]::GetDirectoryName($process.Path) -eq $directory) {
        $running = $true
        break
    }
}
# Refuse an inaccessible path. Only an absent local directory proves removal.
$present = $true
try { [void][IO.File]::GetAttributes($directory) }
catch [IO.DirectoryNotFoundException], [IO.FileNotFoundException] { $present = $false }
if (![IO.Directory]::Exists([IO.Path]::GetPathRoot($directory))) { throw 'Installation volume unavailable.' }
$base = [Microsoft.Win32.RegistryKey]::OpenBaseKey('CurrentUser', 'Registry32')
$owners = $reporters = $null
try {
    $owners = $base.OpenSubKey('Software\WYD-Go\CrashReporterOwners', $true)
    $reporters = $base.OpenSubKey('Software\Microsoft\Windows\Windows Error Reporting\RuntimeExceptionHelperModules', $true)
    Complete-ReporterRemoval $reporters $owners $module $RemovalCompleted.IsPresent $present $running
} finally {
    if ($reporters) { $reporters.Dispose() }
    if ($owners) { $owners.Dispose() }
    $base.Dispose()
}
