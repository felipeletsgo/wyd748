[CmdletBinding()]
param()
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
. (Join-Path $PSScriptRoot 'Get-VpsRuntimeInventory.ps1')
$repo = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '../..'))
$fixture = Join-Path $repo ('build/tests/vps-runtime-inventory-' + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $fixture -Force | Out-Null
function Get-FixturePath([string]$Path) {
    $target = [IO.Path]::GetFullPath((Join-Path $fixture $Path))
    $prefix = [IO.Path]::GetFullPath($fixture) + [IO.Path]::DirectorySeparatorChar
    if (!$target.StartsWith($prefix, [StringComparison]::Ordinal)) { throw "Fixture path escaped its root: $Path" }
    $target
}
function Write-Fixture([string]$Path) {
    $target = Get-FixturePath $Path
    New-Item -ItemType Directory -Path (Split-Path $target) -Force | Out-Null
    [IO.File]::WriteAllText($target, 'fixture')
}
function Expect-Rejection([scriptblock]$Action, [string]$Message) {
    $actual = $null
    try { & $Action | Out-Null } catch { $actual = $_.Exception.Message }
    if ($null -eq $actual -or $actual -notmatch $Message) { throw "Expected rejection: $Message; received: $actual" }
}
& git init --quiet $fixture
if ($LASTEXITCODE -ne 0) { throw 'Fixture Git initialization failed' }
$required = @(
    'spawns/NPCGener.txt', 'spawns/areas/index.txt', 'spawns/areas/armia/NPCGener.txt',
    'world/teleports.ini', 'world/init_items.csv',
    'spawns/instances/RuneTrack0.txt', 'spawns/instances/RuneTrack1.txt',
    'spawns/instances/RuneTrack2.txt', 'spawns/instances/RuneTrack3.txt',
    'spawns/instances/RuneTrack4.txt', 'spawns/instances/RuneTrack5.txt', 'spawns/instances/RuneTrack6.txt',
    'catalog/itemlist.csv', 'catalog/Itemname.csv', 'catalog/ItemEffect.h', 'catalog/SkillData.csv',
    'content/quest_zones.json', 'content/quests.json', 'content/droprate.json', 'content/volatiles.json',
    'content/instances.json', 'content/repliction.json', 'content/npc-roles.json', 'content/mounts.json', 'content/character_templates.json',
    'content/corrupted_crystal.json',
    'content/language/en.txt', 'content/language/pt.txt',
    'config/network_admission.json', 'config/client_integrity.json', 'world/maps/HeightMap.dat', 'world/maps/AttributeMap.dat'
)
foreach ($file in $required) { Write-Fixture "SOURCE/SERVER/data/$file" }
[IO.File]::WriteAllText((Get-FixturePath 'SOURCE/SERVER/data/spawns/areas/index.txt'), "# public areas`narmia`n")
Write-Fixture 'SOURCE/SERVER/data/npcs/Existing.json'
Write-Fixture 'SOURCE/SERVER/data/npcs/Removed.json'
& git -C $fixture add -- SOURCE/SERVER/data
if ($LASTEXITCODE -ne 0) { throw 'Fixture index setup failed' }
Write-Fixture 'SOURCE/SERVER/data/npcs/New.json'
Write-Fixture 'SOURCE/SERVER/data/npcs/New.json.bak'
Write-Fixture 'SOURCE/SERVER/data/npcs/error.log'
Write-Fixture 'SOURCE/SERVER/data/content/language/en.txt.bak'
Write-Fixture 'SOURCE/SERVER/data/content/language/fr.txt'
Write-Fixture 'SOURCE/SERVER/data/config/game.env'
Write-Fixture 'SOURCE/SERVER/data/config/server.txt'
Write-Fixture 'SOURCE/SERVER/data/config/staff.json'
Write-Fixture 'SOURCE/SERVER/data/content/boss/New.lua'
Write-Fixture 'SOURCE/SERVER/data/npcs/Ignored.json'
[IO.File]::WriteAllText((Join-Path $fixture '.gitignore'), "SOURCE/SERVER/data/npcs/Ignored.json`n")
$tracked = Get-VpsRuntimeInventory -Repository $fixture
if ($tracked.Files -contains 'SOURCE/SERVER/data/npcs/New.json' -or $tracked.Files.Count -ne ($required.Count + 2)) { throw 'Tracked mode included untracked input' }
$areaIndex = Get-FixturePath 'SOURCE/SERVER/data/spawns/areas/index.txt'
[IO.File]::AppendAllText($areaIndex, "missing-area`n")
Expect-Rejection { Get-VpsRuntimeInventory -Repository $fixture -WorkingTree } 'Missing runtime data: SOURCE/SERVER/data/spawns/areas/missing-area/NPCGener.txt'
[IO.File]::WriteAllText($areaIndex, "# public areas`narmia`n")
$explicit = Get-VpsRuntimeInventory -Repository $fixture -AdditionalRuntimeData @('SOURCE/SERVER/data/npcs/New.json')
if ($explicit.Files -notcontains 'SOURCE/SERVER/data/npcs/New.json') { throw 'Explicit runtime input was omitted' }
$duplicates = Get-VpsRuntimeInventory -Repository $fixture -AdditionalRuntimeData @(
    'SOURCE/SERVER/data/npcs/New.json', 'SOURCE/SERVER/data/npcs/Existing.json', 'SOURCE/SERVER/data/npcs/New.json')
if ($duplicates.Files.Count -ne $explicit.Files.Count -or
    ($duplicates.Files -join "`n") -cne ($explicit.Files -join "`n")) { throw 'Explicit duplicates changed the inventory or its order' }
$ignored = Get-VpsRuntimeInventory -Repository $fixture -AdditionalRuntimeData @('SOURCE/SERVER/data/npcs/Ignored.json')
if ($ignored.Files -notcontains 'SOURCE/SERVER/data/npcs/Ignored.json') { throw 'Explicit ignored input was omitted' }
$forbidden = @('SOURCE/SERVER/data/config/server.txt', 'SOURCE/SERVER/data/config/staff.json', 'SOURCE/SERVER/data/config/game.env',
    'SOURCE/SERVER/data/npcs/New.json.bak', 'SOURCE/SERVER/data/npcs/error.log',
    'SOURCE/SERVER/data/content/language/en.txt.bak', 'SOURCE/SERVER/data/content/language/fr.txt')
& git -C $fixture add -- @forbidden
if ($LASTEXITCODE -ne 0) { throw 'Forbidden fixture tracking failed' }
$filtered = Get-VpsRuntimeInventory -Repository $fixture
foreach ($path in $forbidden) {
    if ($filtered.Files -contains $path) { throw "Tracked forbidden input was included: $path" }
}
Remove-Item -LiteralPath (Get-FixturePath 'SOURCE/SERVER/data/npcs/Removed.json')
Expect-Rejection { Get-VpsRuntimeInventory -Repository $fixture } 'Tracked runtime input is missing'
$current = Get-VpsRuntimeInventory -Repository $fixture -WorkingTree
foreach ($path in @('SOURCE/SERVER/data/npcs/Existing.json', 'SOURCE/SERVER/data/npcs/New.json', 'SOURCE/SERVER/data/content/boss/New.lua',
    'SOURCE/SERVER/data/content/language/en.txt', 'SOURCE/SERVER/data/content/language/pt.txt')) {
    if ($current.Files -notcontains $path) { throw "Working tree omitted $path" }
}
foreach ($path in @('SOURCE/SERVER/data/npcs/Removed.json', 'SOURCE/SERVER/data/npcs/Ignored.json') + $forbidden) {
    if ($current.Files -contains $path) { throw "Working tree included forbidden input $path" }
}
if ($current.Removed.Count -ne 1 -or $current.Removed[0] -ne 'SOURCE/SERVER/data/npcs/Removed.json') { throw 'Removed input provenance was lost' }
foreach ($path in @('', 'SOURCE/SERVER/data/npcs/../config/server.txt', 'SOURCE/SERVER/data/npcs/..\config\staff.json',
    'SOURCE/SERVER/data/config/server.txt', 'SOURCE/SERVER/data/npcs/error.log', 'SOURCE\SERVER\data\npcs\New.json',
    'SOURCE/SERVER/data/content/language/fr.txt', 'SOURCE/SERVER/data/content/language/en.txt.bak',
    'SOURCE/SERVER/data/content/language/EN.txt', 'SOURCE/SERVER/data/npcs/Missing.json',
    (Get-FixturePath 'SOURCE/SERVER/data/npcs/Existing.json'))) {
    Expect-Rejection { Get-VpsRuntimeInventory -Repository $fixture -WorkingTree -AdditionalRuntimeData @($path) } 'Invalid additional runtime input'
}
New-Item -ItemType Directory -Path (Get-FixturePath 'SOURCE/SERVER/data/npcs/Directory.json') | Out-Null
Expect-Rejection { Get-VpsRuntimeInventory -Repository $fixture -AdditionalRuntimeData @('SOURCE/SERVER/data/npcs/Directory.json') } 'Invalid additional runtime input'
Write-Fixture 'SOURCE/SERVER/data/npcs/Removed.json'
foreach ($name in @('en.txt', 'pt.txt')) {
    $relative = "SOURCE/SERVER/data/content/language/$name"
    $missing = [regex]::Escape("Missing runtime data: content/language/$name")
    Remove-Item -LiteralPath (Get-FixturePath $relative)
    Expect-Rejection { Get-VpsRuntimeInventory -Repository $fixture } 'Tracked runtime input is missing'
    Expect-Rejection { Get-VpsRuntimeInventory -Repository $fixture -WorkingTree } $missing
    Write-Fixture $relative
    & git -C $fixture update-index --force-remove -- $relative
    if ($LASTEXITCODE -ne 0) { throw 'Language fixture index removal failed' }
    Expect-Rejection { Get-VpsRuntimeInventory -Repository $fixture } $missing
    $untracked = Get-VpsRuntimeInventory -Repository $fixture -WorkingTree
    if ($untracked.Files -cnotcontains $relative) { throw "Working tree omitted untracked $name" }
    $selected = Get-VpsRuntimeInventory -Repository $fixture -AdditionalRuntimeData @($relative, $relative)
    if (@($selected.Files | Where-Object { $_ -ceq $relative }).Count -ne 1) { throw "Explicit $name was missing or duplicated" }
    [IO.File]::WriteAllText((Join-Path $fixture '.gitignore'), "SOURCE/SERVER/data/npcs/Ignored.json`n$relative`n")
    Expect-Rejection { Get-VpsRuntimeInventory -Repository $fixture -WorkingTree } $missing
    $selected = Get-VpsRuntimeInventory -Repository $fixture -AdditionalRuntimeData @($relative)
    if ($selected.Files -cnotcontains $relative) { throw "Explicit ignored $name was omitted" }
    [IO.File]::WriteAllText((Join-Path $fixture '.gitignore'), "SOURCE/SERVER/data/npcs/Ignored.json`n")
    & git -C $fixture add -- $relative
    if ($LASTEXITCODE -ne 0) { throw 'Language fixture index restore failed' }
}
Remove-Item -LiteralPath (Get-FixturePath 'SOURCE/SERVER/data/catalog/itemlist.csv')
Expect-Rejection { Get-VpsRuntimeInventory -Repository $fixture -WorkingTree } 'Missing runtime data: catalog/itemlist.csv'
Write-Fixture 'SOURCE/SERVER/data/catalog/itemlist.csv'
# Check file links before the final parent-directory link case.
$linkedFile = Get-FixturePath 'SOURCE/SERVER/data/npcs/Linked.json'
$ignoredLink = Get-FixturePath 'SOURCE/SERVER/data/npcs/Linked.tmp'
$fileLinkCreated = $false
try {
    New-Item -ItemType SymbolicLink -Path $linkedFile -Target (Get-FixturePath 'SOURCE/SERVER/data/npcs/Existing.json') | Out-Null
    $fileLinkCreated = $true
} catch {
    if (!$IsWindows -or $_.Exception.Message -notmatch 'Administrator privilege required') { throw }
    Write-Warning 'Skipped file-symbolic-link checks: Windows requires administrator privilege or Developer Mode.'
}
if ($fileLinkCreated) {
    Expect-Rejection { Get-VpsRuntimeInventory -Repository $fixture -WorkingTree } 'Linked runtime input is not allowed'
    Expect-Rejection { Get-VpsRuntimeInventory -Repository $fixture -AdditionalRuntimeData @('SOURCE/SERVER/data/npcs/Linked.json') } 'Linked runtime input is not allowed'
    Rename-Item -LiteralPath $linkedFile -NewName (Split-Path $ignoredLink -Leaf)
}
# All rename and link targets stay inside this disposable fixture.
$languageDirectory = Get-FixturePath 'SOURCE/SERVER/data/content/language'
$languageSource = Get-FixturePath 'SOURCE/SERVER/data/content/language-source'
Rename-Item -LiteralPath $languageDirectory -NewName (Split-Path $languageSource -Leaf)
$linkType = if ($IsWindows) { 'Junction' } else { 'SymbolicLink' }
New-Item -ItemType $linkType -Path $languageDirectory -Target $languageSource | Out-Null
Expect-Rejection { Get-VpsRuntimeInventory -Repository $fixture } 'Linked runtime input is not allowed'
Expect-Rejection { Get-VpsRuntimeInventory -Repository $fixture -WorkingTree } 'Linked runtime input is not allowed'
Expect-Rejection { Get-VpsRuntimeInventory -Repository $fixture -AdditionalRuntimeData @('SOURCE/SERVER/data/content/language/en.txt') } 'Linked runtime input is not allowed'
# A linked data root must fail even when each file's immediate directory is regular.
$dataDirectory = Get-FixturePath 'SOURCE/SERVER/data'
$dataSource = Get-FixturePath 'SOURCE/SERVER/data-source'
Rename-Item -LiteralPath $dataDirectory -NewName (Split-Path $dataSource -Leaf)
New-Item -ItemType $linkType -Path $dataDirectory -Target $dataSource | Out-Null
Expect-Rejection { Get-VpsRuntimeInventory -Repository $fixture } 'Linked runtime input is not allowed'
Expect-Rejection { Get-VpsRuntimeInventory -Repository $fixture -WorkingTree } 'Linked runtime input is not allowed'
Expect-Rejection { Get-VpsRuntimeInventory -Repository $fixture -AdditionalRuntimeData @('SOURCE/SERVER/data/content/language/pt.txt') } 'Linked runtime input is not allowed'
Write-Output "VPS runtime inventory checks passed: language loss, tracking, ignores, explicit recovery, deduplication, forbidden files, unsafe paths, directories and linked ancestors. File-symbolic-link checks executed: $fileLinkCreated."
