# Exercise the actual cleanup function against in-memory keys only.
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
$source = Join-Path $PSScriptRoot 'Complete-ClientRemoval.ps1'
$errors = $null
$tree = [Management.Automation.Language.Parser]::ParseFile($source, [ref]$null, [ref]$errors)
if ($errors) { throw $errors }
$definition = $tree.Find({param($node) $node -is [Management.Automation.Language.FunctionDefinitionAst] -and
    $node.Name -eq 'Complete-ReporterRemoval'}, $true)
. ([scriptblock]::Create($definition.Extent.Text))

class MemoryKey {
    [hashtable]$Values = @{}
    [object] GetValue([string]$name) { return $this.Values[$name] }
    [void] DeleteValue([string]$name, [bool]$required) {
        if ($required -and !$this.Values.ContainsKey($name)) { throw 'unexpected removal' }
        $this.Values.Remove($name)
    }
}
$path = 'C:\Client\WydCrashReporter.dll'
$other = 'C:\Other\WydCrashReporter.dll'
foreach ($case in 'removed','moved','incomplete','open','prior','modified','different-type','missing') {
    $reporters = [MemoryKey]::new()
    $owners = [MemoryKey]::new()
    $reporters.Values[$other] = 0
    $owners.Values[$other] = 1
    if ($case -ne 'prior') { $owners.Values[$path] = 1 }
    if ($case -ne 'missing') { $reporters.Values[$path] = 0 }
    if ($case -eq 'modified') { $reporters.Values[$path] = 2 }
    if ($case -eq 'different-type') { $reporters.Values[$path] = '0' }
    $result = Complete-ReporterRemoval $reporters $owners $path ($case -ne 'moved') ($case -eq 'incomplete') ($case -eq 'open')
    $retired = $case -in 'removed','missing'
    if ($reporters.Values.ContainsKey($path) -eq $retired -or
        $owners.Values.ContainsKey($path) -ne (!$retired -and $case -ne 'prior') -or
        !$reporters.Values.ContainsKey($other) -or !$owners.Values.ContainsKey($other)) { throw "Failed $case" }
    "$case - $result"
}
