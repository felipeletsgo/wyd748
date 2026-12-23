[CmdletBinding()]
param(
    [string]$ReleaseId = ('wyd-deploy-' + (Get-Date).ToUniversalTime().ToString('yyyyMMddTHHmmssZ')),
    [string[]]$AdditionalRuntimeData = @(),
    [ValidatePattern('^[0-9a-fA-F]{40}$')] [string]$SourceCommit,
    [switch]$GameOnly
)
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
if ($ReleaseId -notmatch '^wyd-deploy-[A-Za-z0-9-]+$') { throw 'Invalid release ID' }
$repo = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '../..'))
$revisionPaths = @(
    'SOURCE/SERVER/internal/wire/client_build.go',
    'SOURCE/CLIENT/TMProject748/internal/wire/ClientBuildContract.h'
)
if (!$SourceCommit) {
    $SourceCommit = & git -C $repo rev-parse HEAD
    if ($LASTEXITCODE -ne 0) { throw 'HEAD lookup failed' }
}
$commit = & git -C $repo rev-parse --verify "$SourceCommit^{commit}"
if ($LASTEXITCODE -ne 0 -or $commit -cnotmatch '^[0-9a-f]{40}$') { throw 'Invalid release source commit' }
$tree = & git -C $repo rev-parse --verify "$commit^{tree}"
if ($LASTEXITCODE -ne 0 -or $tree -cnotmatch '^[0-9a-f]{40}$') { throw 'Source tree lookup failed' }
$scopes = @('SOURCE/SERVER', 'tools/deployment', $revisionPaths[1])
$entries = @(& git -C $repo -c core.quotepath=false ls-tree -r --full-tree $commit -- @scopes)
if ($LASTEXITCODE -ne 0 -or !$entries.Count) { throw 'Source inventory failed' }
$blobs = @($entries | ForEach-Object {
    if ($_ -cnotmatch '^100(?:644|755) blob ([0-9a-f]{40})\t(.+)$') {
        throw 'The release source contains an unsupported entry'
    }
    [pscustomobject]@{ Path = $Matches[2]; Object = $Matches[1] }
})
$paths = @($blobs.Path)
$stage = Join-Path $repo "build/deploy/$ReleaseId"
if (Test-Path -LiteralPath $stage) { throw 'Release staging already exists; refusing overwrite' }
$source = Join-Path $stage 'source'
New-Item -ItemType Directory -Path $source | Out-Null
$sourceArchive = Join-Path $stage 'source.tar'
& git -C $repo -c core.autocrlf=false -c core.eol=lf archive --format=tar "--output=$sourceArchive" $commit -- @scopes
if ($LASTEXITCODE -ne 0) { throw 'Source archive failed' }
& tar -xf $sourceArchive -C $source
if ($LASTEXITCODE -ne 0) { throw 'Source extraction failed' }
$sourcePaths = @($paths | ForEach-Object { Join-Path $source $_ })
$extractedObjects = @($sourcePaths | & git -C $repo hash-object --no-filters --stdin-paths)
if ($LASTEXITCODE -ne 0 -or $extractedObjects.Count -ne $paths.Count) { throw 'Extracted source inventory failed' }
for ($i = 0; $i -lt $paths.Count; $i++) {
    if ($blobs[$i].Object -cne $extractedObjects[$i]) {
        throw "Extracted source differs from Git object: $($paths[$i])"
    }
}
$archivedBuilder = Join-Path $source 'tools/deployment/Build-VpsRelease.ps1'
if (!(Test-Path -LiteralPath $archivedBuilder -PathType Leaf)) {
    throw 'Run the release builder from the selected source commit'
}
$runnerText = (Get-Content -LiteralPath $PSCommandPath -Raw) -replace '\r\n', [string][char]10
$archivedRunner = (Get-Content -LiteralPath $archivedBuilder -Raw) -replace '\r\n', [string][char]10
if ($runnerText -cne $archivedRunner) { throw 'Run the release builder from the selected source commit' }
if ((Get-Content -Raw -LiteralPath (Join-Path $source 'SOURCE/SERVER/go.mod')) -cnotmatch '(?m)^go (\d+\.\d+\.\d+)\r?$') { throw 'go.mod has no exact Go version' }
$requiredGo = "go$($Matches[1])"
$currentGo = & go env GOVERSION
if ($LASTEXITCODE -ne 0 -or $currentGo -cne $requiredGo) { throw "The release requires $requiredGo; PATH has $currentGo" }
. (Join-Path $source 'tools/deployment/Get-VpsRuntimeInventory.ps1')
$inventory = Get-VpsRuntimeInventory -Repository $source -Launch -VersionedFiles $paths -AdditionalRuntimeData $AdditionalRuntimeData
function Get-InputRecords([string[]]$Paths, [string]$Root) {
    @($Paths | Sort-Object -Unique | ForEach-Object {
        $path = Join-Path $Root $_
        if (Test-Path -LiteralPath $path -PathType Leaf) {
            [ordered]@{ path = $_; size = (Get-Item -LiteralPath $path).Length; sha256 = (Get-FileHash -LiteralPath $path -Algorithm SHA256).Hash.ToLowerInvariant() }
        }
    })
}
$sourceRecords = @(Get-InputRecords $paths $source)
if ($sourceRecords.Count -ne $paths.Count) { throw 'A tracked source file is missing from the archive' }
$serverContract = Get-Content -Raw -LiteralPath (Join-Path $source $revisionPaths[0])
$clientContract = Get-Content -Raw -LiteralPath (Join-Path $source $revisionPaths[1])
if ($serverContract -notmatch 'MinimumClientBuildRevision\s+uint32\s*=\s*(\d+)' ) { throw 'Server build revision is missing' }
$revision = [uint32]$Matches[1]
if ($clientContract -notmatch 'Revision\s*=\s*(\d+)\s*;' -or [uint32]$Matches[1] -ne $revision) { throw 'Client build revision differs from the server minimum' }
if ($serverContract -notmatch 'ClientBuildPrefix\s+uint32\s*=\s*(0x[0-9a-f]+)' ) { throw 'Server build prefix is missing' }
$prefix = $Matches[1]
if ($clientContract -notmatch 'Prefix\s*=\s*(0x[0-9a-f]+)\s*;' -or $Matches[1] -ine $prefix) { throw 'Client build prefix differs from the server minimum' }
$release = Join-Path $stage 'release'
New-Item -ItemType Directory -Path "$release/game/data", "$release/web", "$stage/config" -Force | Out-Null
Copy-Item -LiteralPath "$source/tools/deployment/vps/data-layout.version" -Destination "$release/game/data-layout.version"
foreach ($file in $inventory.Files) {
    $relative = $file.Substring('SOURCE/SERVER/data/'.Length)
    $target = Join-Path "$release/game/data" $relative
    New-Item -ItemType Directory -Path (Split-Path $target) -Force | Out-Null
    Copy-Item -LiteralPath (Join-Path $source $file) -Destination $target
}
$partition = Join-Path $source 'tools/deployment/qa_partition.py'
& python -B $partition server "$source/SOURCE/SERVER/data" "$release/game/data"
if ($LASTEXITCODE -ne 0) { throw 'Launch content partition failed' }
$previousLaunchData = $env:WYD_LAUNCH_DATA
Push-Location (Join-Path $source 'SOURCE/SERVER')
try {
    $env:WYD_LAUNCH_DATA = "$release/game/data"
    & go test -mod=readonly -count=1 ./internal/data -run '^TestLaunchCatalogPartition$' -v
    if ($LASTEXITCODE -ne 0) { throw 'Launch loader checks failed' }
} finally {
    $env:WYD_LAUNCH_DATA = $previousLaunchData
    Pop-Location
}
$portalBuild = $null
if (!$GameOnly) {
    Push-Location (Join-Path $source 'SOURCE/SERVER/web/portal')
    try {
        & npm ci
        if ($LASTEXITCODE -ne 0) { throw 'Portal dependency installation failed' }
        & go run ../../cmd/web-export -data-dir "$release/game/data" -output ../../../../build/temporary/server-portal/catalog.generated.json
        if ($LASTEXITCODE -ne 0) { throw 'Launch catalog export failed' }
        & npm run build:staged
        if ($LASTEXITCODE -ne 0) { throw 'Portal build failed' }
    } finally { Pop-Location }
    $dist = Join-Path $source 'build/temporary/server-portal/dist'
    if (!(Test-Path -LiteralPath "$dist/register/index.html" -PathType Leaf)) { throw 'Missing public portal output' }
    if (!(Test-Path -LiteralPath "$dist/admin/index.html" -PathType Leaf)) { throw 'Missing admin panel output' }
    & python -B $partition portal "$release/game/data" $dist
    if ($LASTEXITCODE -ne 0) { throw 'Launch portal verification failed' }
    $nodeVersion = & node --version
    if ($LASTEXITCODE -ne 0) { throw 'Node version lookup failed' }
    $npmVersion = & npm --version
    if ($LASTEXITCODE -ne 0) { throw 'npm version lookup failed' }
    $portalBuild = [ordered]@{ node = $nodeVersion; npm = $npmVersion; command = 'npm run build:staged'; lockfile = 'SOURCE/SERVER/web/portal/package-lock.json' }
}
$priorGoOS, $priorGoArch, $priorCGO = $env:GOOS, $env:GOARCH, $env:CGO_ENABLED
try {
    $env:GOOS='linux'; $env:GOARCH='amd64'; $env:CGO_ENABLED='0'
    Push-Location (Join-Path $source 'SOURCE/SERVER')
    try {
        $goVersion = & go version
        if ($LASTEXITCODE -ne 0) { throw 'Go version lookup failed' }
        go build -mod=readonly -buildvcs=false -trimpath -o "$release/game/wyd-server" ./cmd/server
        if ($LASTEXITCODE -ne 0) { throw 'Game cross-build failed' }
        if (!$GameOnly) {
        go build -mod=readonly -buildvcs=false -trimpath -o "$release/game/wyd-player-api" ./cmd/player-api
        if ($LASTEXITCODE -ne 0) { throw 'Player API cross-build failed' }
        go build -mod=readonly -buildvcs=false -trimpath -o "$release/game/wyd-payment-api" ./cmd/payment-api
        if ($LASTEXITCODE -ne 0) { throw 'Payment API cross-build failed' }
        go build -mod=readonly -buildvcs=false -trimpath -o "$release/game/wyd-log-reader" ./cmd/log-reader
        if ($LASTEXITCODE -ne 0) { throw 'Log reader cross-build failed' }
        go test -mod=readonly -buildvcs=false -trimpath -c -o "$stage/playerportal.test" ./internal/playerportal
        if ($LASTEXITCODE -ne 0) { throw 'Database test cross-build failed' }
        }
    } finally { Pop-Location }
} finally {
    $env:GOOS=$priorGoOS; $env:GOARCH=$priorGoArch; $env:CGO_ENABLED=$priorCGO
}
if (!$GameOnly) {
foreach ($entry in Get-ChildItem -LiteralPath $dist) {
    if ($entry.Name -eq 'admin') { continue }
    Copy-Item -LiteralPath $entry.FullName -Destination "$release/web" -Recurse
}
# The staff panel is served only by the game's loopback listener (behind the
# authenticated /admin proxy), never from the public static root.
Copy-Item -LiteralPath $dist -Destination "$release/game/web" -Recurse
}
$configRoot = Join-Path $source 'tools/deployment/vps'
Get-ChildItem -LiteralPath $configRoot | Copy-Item -Destination "$stage/config" -Recurse
if ((ConvertTo-Json -InputObject $sourceRecords -Depth 4 -Compress) -cne
    (ConvertTo-Json -InputObject @(Get-InputRecords $paths $source) -Depth 4 -Compress)) {
    throw 'Release inputs changed during packaging; rebuild from a stable snapshot'
}
& python -B $partition verify "$release/game/data"
if ($LASTEXITCODE -ne 0) { throw 'Launch data verification failed' }
$archiveFlags = @()
if ($GameOnly) { $archiveFlags += '--game-only' }
$pythonVersion = & python -B --version
if ($LASTEXITCODE -ne 0) { throw 'Python version lookup failed' }
& python -B (Join-Path $source 'tools/deployment/create_release_archive.py') $release "$stage/release.tar.gz" @archiveFlags
if ($LASTEXITCODE -ne 0) { throw 'Release archive failed' }
$hash = (Get-FileHash -LiteralPath "$stage/release.tar.gz" -Algorithm SHA256).Hash.ToLowerInvariant()
# Generated checksum metadata is a mechanical artifact, not authored source.
[IO.File]::WriteAllText("$stage/release.sha256", "$hash  release.tar.gz`n", [Text.UTF8Encoding]::new($false))
$payloadPaths = @(Get-ChildItem -LiteralPath $release -File -Recurse | ForEach-Object { [IO.Path]::GetRelativePath($release, $_.FullName).Replace('\', '/') })
$configPaths = @(Get-ChildItem -LiteralPath "$stage/config" -File -Recurse | ForEach-Object {
    [IO.Path]::GetRelativePath($stage, $_.FullName).Replace([char]92, '/')
})
$databaseTest = $null
if (!$GameOnly) {
    $databaseTest = @(Get-InputRecords @('playerportal.test') $stage)[0]
}
$manifest = [ordered]@{
    version = 3; releaseId = $ReleaseId
    mode = 'committed-source'
    head = $commit; tree = $tree; gameOnly = [bool]$GameOnly
    client = [ordered]@{ prefix = $prefix; revision = $revision; contracts = @(Get-InputRecords $revisionPaths $source) }
    sourceArchive = [ordered]@{ path = 'source.tar'; sha256 = (Get-FileHash -LiteralPath $sourceArchive -Algorithm SHA256).Hash.ToLowerInvariant() }
    build = [ordered]@{ go = $goVersion; python = $pythonVersion; os = 'linux'; arch = 'amd64'; cgo = '0'; trimpath = $true; portal = $portalBuild }
    sources = $sourceRecords; removedRuntimeInputs = @($inventory.Removed)
    payload = @(Get-InputRecords $payloadPaths $release)
    configuration = @(Get-InputRecords $configPaths $stage)
    databaseTest = $databaseTest
    archive = [ordered]@{ path = 'release.tar.gz'; size = (Get-Item -LiteralPath "$stage/release.tar.gz").Length; sha256 = $hash }
}
[IO.File]::WriteAllText("$stage/release-manifest.json", (ConvertTo-Json -InputObject $manifest -Depth 8), [Text.UTF8Encoding]::new($false))
$manifestHash = (Get-FileHash -LiteralPath "$stage/release-manifest.json" -Algorithm SHA256).Hash.ToLowerInvariant()
$envBefore = $env:WYD_RELEASE_MANIFEST_SHA256
try {
    $env:WYD_RELEASE_MANIFEST_SHA256 = $manifestHash
    $mode = if ($GameOnly) { 'game-only' } else { 'full' }
    & python -I -B "$stage/config/verify-release.py" $stage $mode
    if ($LASTEXITCODE) { throw "Staged manifest verification failed ($LASTEXITCODE)" }
} finally {
    $env:WYD_RELEASE_MANIFEST_SHA256 = $envBefore
}
Write-Output "Release manifest SHA256: $manifestHash"
Write-Output "Release staging: $stage"
Write-Output "Release SHA256: $hash"
