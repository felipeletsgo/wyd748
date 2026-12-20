param(
    [Parameter(Mandatory)][string]$MSBuildPath,
    [Parameter(Mandatory)][string]$WydBuildRoot,
    [ValidateSet('Debug', 'Release')][string]$Configuration = 'Release',
    [string[]]$Name
)
$ErrorActionPreference = 'Stop'
$cases = @(
    'CelestialPromptTests'
    'FieldPresentationTests'
    'FieldPromptTests'
    'GuildMarkRefreshTests'
    'InventoryPromptTests'
    'ReelPrizeTests'
    'ReporterOwnershipTests'
    'TravelBoundaryTests'
)
foreach ($requested in $Name) {
    if ($requested -notin $cases) { throw "Unknown contract test $requested." }
}
if ($Name) { $cases = @($cases | Where-Object { $_ -in $Name }) }
$project = Join-Path $PSScriptRoot 'ContractTest.vcxproj'
$output = Join-Path $WydBuildRoot "tests/$Configuration"
$invalidPage = Join-Path $output "portal-$([Guid]::NewGuid()).txt"
$reelDirectory = Join-Path $output "reel-$([Guid]::NewGuid())"
$assets = Join-Path $PSScriptRoot '../../client748'

Push-Location -LiteralPath $assets
try {
    foreach ($case in $cases) {
        & $MSBuildPath $project /t:Build "/p:Configuration=$Configuration" /p:Platform=Win32 `
            "/p:WydBuildRoot=$WydBuildRoot" "/p:ContractTest=$case" /nologo /v:minimal
        if ($LASTEXITCODE -ne 0) { throw "Build failed for $case." }
        $exe = Join-Path $output "$case.exe"
        if ($case -eq 'TravelBoundaryTests') {
            & $exe 'UI/PotalPos.txt' 'EN/UI/PotalPos.txt' 'PT/UI/PotalPos.txt' $invalidPage
        } elseif ($case -eq 'ReelPrizeTests') {
            New-Item -Path $reelDirectory -ItemType Directory | Out-Null
            Push-Location -LiteralPath $reelDirectory
            try {
                & $exe
            } finally {
                Pop-Location
            }
        } else {
            & $exe
        }
        if ($LASTEXITCODE -ne 0) { throw "Test failed for $case." }
        Write-Output "$case passed."
    }
} finally {
    if (Test-Path -LiteralPath $invalidPage -PathType Leaf) {
        Remove-Item -LiteralPath $invalidPage
    }
    if (Test-Path -LiteralPath $reelDirectory -PathType Container) {
        $languageFile = Join-Path $reelDirectory 'lang.txt'
        if (Test-Path -LiteralPath $languageFile -PathType Leaf) {
            Remove-Item -LiteralPath $languageFile
        }
        Remove-Item -LiteralPath $reelDirectory
    }
    Pop-Location
}
