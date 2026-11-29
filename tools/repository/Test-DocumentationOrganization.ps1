[CmdletBinding()]
param()

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
. (Join-Path $PSScriptRoot 'DocumentationOrganization.ps1')

$tempParent = [IO.Path]::GetFullPath([IO.Path]::GetTempPath())
$docsRoot = Join-Path $tempParent ('wyd-docs-' + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $docsRoot | Out-Null

function Write-Fixture([string]$Path, [string]$Body) {
    [IO.File]::WriteAllText((Join-Path $docsRoot $Path), $Body)
}

function Assert-DocumentationIssues([string]$Case, [string[]]$Expected = @()) {
    Write-Fixture 'documentation-catalog.json' ($catalog | ConvertTo-Json -Depth 5)
    $files = @(Get-ChildItem -LiteralPath $docsRoot -File -Filter '*.md')
    $issues = [Collections.Generic.List[string]]::new()
    $roles = Get-DocumentationRoles $docsRoot $files $issues
    if (-not $Expected.Count -and ($issues.Count -or $roles['past.md'].Owner -cne 'owner.md')) {
        throw "${Case}: valid documentation failed validation: $($issues -join ', ')"
    }
    foreach ($part in $Expected) {
        if (-not ($issues | Where-Object { $_.Contains($part) })) {
            throw "${Case}: expected '$part'; got $($issues -join ', ')"
        }
    }
}

try {
    $catalog = @{
        indexes = @('README.md')
        canonical = @(
            @{ topic = 'feature'; path = 'owner.md' },
            @{ topic = 'gameplay-bug-status'; path = 'bugs.md' },
            @{ topic = 'release-and-launch-status'; path = 'state.md' }
        )
        historical = @(@{ path = 'past.md'; topic = 'feature' })
        external = @('reference.md')
    }
    $routes = "# Index`n`n## Where to start`n`n- [Owner](owner.md)`n`n## Historical records`n`n- [Past](past.md)`n"
    $history = "# Original scope`n`n> Historical record. Use [the owner](owner.md) for current guidance.`n`nA dated record.`n"
    $bugRows = "# Bugs`n`n## Queue`n`n| BUG-001 | P1 | Report | Client acceptance pending. |`n`n## Closed reports`n`n| BUG-002 | P1 | Previous report | Closed: verified. |`n"
    $state = "# State`n`n## Active release 7.48.117`n`nReceipt.`n`n## Launch readiness`n`nPending.`n"
    Write-Fixture 'README.md' $routes
    Write-Fixture 'owner.md' "# Feature`n`nCurrent guidance.`n"
    Write-Fixture 'past.md' $history
    Write-Fixture 'reference.md' "# External guide`n`nExternal evidence.`n"
    Write-Fixture 'bugs.md' $bugRows
    Write-Fixture 'state.md' $state
    Assert-DocumentationIssues 'valid catalog'

    Write-Fixture 'copy.md' "# Renamed feature`n`nCurrent    guidance.`n"
    Assert-DocumentationIssues 'unregistered file' @('Unregistered documentation: copy.md')
    $catalog.canonical += @{ topic = 'feature'; path = 'copy.md' }
    Assert-DocumentationIssues 'duplicate topic and body' @('Duplicate canonical topic', 'Duplicate documentation body')
    $catalog.canonical[-1] = @{ topic = 'alias'; path = 'copy.md' }
    Assert-DocumentationIssues 'copy under another topic' @('Duplicate documentation body')
    $catalog.canonical = $catalog.canonical[0..2]
    Remove-Item -LiteralPath (Join-Path $docsRoot 'copy.md')

    $catalog.external += 'owner.md'
    Assert-DocumentationIssues 'conflicting roles' @('Documentation path registered more than once: owner.md')
    $catalog.external = @('reference.md')

    Write-Fixture 'past.md' ($history.Replace('(owner.md)', '(reference.md)'))
    Assert-DocumentationIssues 'historical notice linked elsewhere' @('Historical document needs a leading notice linked to owner.md')
    Write-Fixture 'past.md' $history
    $catalog.historical[0].topic = 'missing'
    Assert-DocumentationIssues 'historical record without an owner' @('Historical document has no current owner')
    $catalog.historical[0].topic = 'feature'

    Write-Fixture 'README.md' ($routes.Replace('[Owner](owner.md)', '[Past](./past.md) and [Reference](reference.md)'))
    Assert-DocumentationIssues 'active routes select evidence' @('routes current work to Historical record', 'routes current work to External reference')
    Write-Fixture 'README.md' $routes

    Write-Fixture 'bugs.md' ($bugRows.Replace('BUG-002', 'BUG-001').Replace('Closed: verified.', 'Pending.'))
    Assert-DocumentationIssues 'duplicate status and false closure' @('Duplicate status for BUG-001', 'Wrong disposition for BUG-001')
    Write-Fixture 'bugs.md' $bugRows

    Write-Fixture 'state.md' ($state + "`n## Previous release 7.48.116`n`nOld receipt.`n## Active release 7.48.116`n")
    Assert-DocumentationIssues 'release history in current state' @('Current state needs one active release', 'Move dated release entries out of current state')
    Write-Fixture 'state.md' $state
    Assert-DocumentationIssues 'restored valid catalog'
    Write-Output 'Documentation organization cases passed.'
} finally {
    $resolved = (Resolve-Path -LiteralPath $docsRoot).Path
    if ($resolved -eq [IO.Path]::GetFullPath($docsRoot) -and
        [IO.Path]::GetDirectoryName($resolved) -eq $tempParent.TrimEnd([IO.Path]::DirectorySeparatorChar)) {
        Remove-Item -LiteralPath $resolved -Recurse
    }
}
