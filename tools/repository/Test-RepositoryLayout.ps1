<#
.SYNOPSIS
Checks rule and skill entry points, documentation ownership, placement, links,
and the reproducible inventory.
#>
[CmdletBinding()]
param([switch]$UpdateMap, [string]$BaseRef, [switch]$AllowClientConfigChange)

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
$repoRoot = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '../..'))
$configPath = 'SOURCE/CLIENT/client748/config.txt'
$docsRoot = Join-Path $repoRoot 'DOCS'
$mapPath = Join-Path $docsRoot 'documentation-map.md'
$issues = [Collections.Generic.List[string]]::new()
foreach ($file in Get-ChildItem -LiteralPath $repoRoot -File) {
    if ($file.Extension -in @('.exe', '.dll', '.pdb', '.obj', '.lib', '.zip', '.7z', '.log', '.dmp', '.pyc', '.tmp', '.bak')) {
        $issues.Add("Artifact at repository root: $($file.Name). Use build/ for outputs or references/ for preserved inputs.")
    }
}
$documents = @(Get-ChildItem -LiteralPath $repoRoot -File -Filter '*.md')
foreach ($directory in @('DOCS', '.agents', '.claude')) {
    $documents += @(Get-ChildItem -LiteralPath (Join-Path $repoRoot $directory) -File -Recurse -Force -Filter '*.md')
}
# Another session's worktree is a separate checkout with its own check.
$worktreeRoot = [IO.Path]::GetFullPath((Join-Path $repoRoot '.claude/worktrees/'))
$documents = @($documents | Where-Object { -not $_.FullName.StartsWith($worktreeRoot, [StringComparison]::OrdinalIgnoreCase) } |
    Sort-Object FullName -Culture en-US)
$obsoletePath = '(?i)(?:clientgo748|(?:client-source|source-client|source-server)[/\\]|CLIENTS[/\\]WYD|(?:wyd-go-feature|wyd-dev-knowledge)[/\\])'
foreach ($directory in @('clientgo748', 'client-source', 'source-client', 'source-server', 'CLIENTS', 'tmproject', 'wydgo748')) {
    if (Test-Path -LiteralPath (Join-Path $repoRoot $directory)) {
        $issues.Add("Obsolete root present: $directory")
    }
}
$clientRoot = Join-Path $repoRoot 'SOURCE/CLIENT'
$clientProject = Join-Path $clientRoot 'TMProject748'
foreach ($generated in @('SOURCE/SERVER/web/portal/dist', 'SOURCE/SERVER/web/portal/src/data/catalog.generated.json')) {
    if (Test-Path -LiteralPath (Join-Path $repoRoot $generated)) {
        $issues.Add("Generated portal output belongs under build/temporary/server-portal/: $generated")
    }
}
foreach ($retired in @(
    'SOURCE/CLIENT/TMProject748/Dependencies/Directx',
    'SOURCE/CLIENT/client748/Shader',
    'tools/client-assets/Sync-SkinShaders.ps1',
    'tools/client-assets/Test-SkinShaders.ps1'
)) {
    if (Test-Path -LiteralPath (Join-Path $repoRoot $retired)) {
        $issues.Add("Legacy graphics input belongs under references/: $retired")
    }
}
if (Test-Path -LiteralPath (Join-Path $repoRoot 'SOURCE/CLIENT/WYDLauncher')) {
    $issues.Add('Retired launcher directory present: SOURCE/CLIENT/WYDLauncher. Use SOURCE/CLIENT/NativeLauncher/.')
}
$graphicsInputs = @(Get-ChildItem -LiteralPath $clientRoot, $clientProject -File)
$graphicsRoots = @(Get-ChildItem -LiteralPath $clientProject -Directory |
    Where-Object Name -ne 'Dependencies' | Select-Object -ExpandProperty FullName)
$graphicsRoots += @('SOURCE/CLIENT/NativeLauncher', 'tools/client-assets',
    'tools/deployment', '.github/workflows' | ForEach-Object { Join-Path $repoRoot $_ })
$graphicsInputs += @(Get-ChildItem -LiteralPath $graphicsRoots -File -Recurse)
$legacyGraphicsPath = '(?i)\b(?:Direct3DCreate9(?:Ex)?|IDirect3D\w+9|WYD_NATIVE_DX11(?:_TERRAIN)?|WydNativeDx11|WydDx11Compatibility|Dx9Reference' +
    '|d3d9(?:types|caps)?\.(?:dll|lib|h)|d3dx(?!12\.h\b)\w*\.(?:dll|lib|h)|dgvoodoo[\w-]*\.dll)\b'
foreach ($file in $graphicsInputs) {
    if ($file.Extension -notin @('.c', '.cpp', '.h', '.hpp', '.hlsl', '.hlsli', '.rc', '.vcxproj', '.filters', '.sln',
        '.ps1', '.psm1', '.props', '.targets', '.yml', '.yaml', '.py', '.sh', '.cmd', '.bat',
        '.js', '.mjs', '.ts', '.json', '.xml', '.manifest')) { continue }
    if (Select-String -LiteralPath $file.FullName -Pattern $legacyGraphicsPath -Quiet) {
        $issues.Add("Legacy graphics dependency in the active client: $([IO.Path]::GetRelativePath($repoRoot, $file.FullName))")
    }
}
foreach ($directory in @((Join-Path $clientRoot 'client748'), (Join-Path $repoRoot 'RELEASE/CLIENT'))) {
    if (!(Test-Path -LiteralPath $directory -PathType Container)) { continue }
    foreach ($file in Get-ChildItem -LiteralPath $directory -File -Recurse -Filter '*.dll') {
        if ($file.Name -match '^(?:d3d9|d3dx[^.]*|dgvoodoo[^.]*)\.dll$') {
            $issues.Add("Legacy graphics module in the client distribution tree: $([IO.Path]::GetRelativePath($repoRoot, $file.FullName))")
        }
    }
}
foreach ($directory in @('SOURCE/CLIENT', 'SOURCE/SERVER', 'tools', '.github')) {
    foreach ($file in Get-ChildItem -LiteralPath (Join-Path $repoRoot $directory) -Recurse -File -Filter '*.md') {
        # Vendored third-party sources, installed dependencies and build outputs
        # are not repository documentation.
        $relativeSource = [IO.Path]::GetRelativePath($repoRoot, $file.FullName).Replace('\', '/')
        if ($relativeSource -match '^(?:SOURCE/CLIENT/(?:build|bin|obj)/|SOURCE/CLIENT/TMProject748/Dependencies/(?:WebView2|DirectXTex)/|SOURCE/SERVER/web/portal/(?:node_modules|\.astro)/)') { continue }
        # Site news posts are product content rendered by the portal, not documentation.
        if ($relativeSource -match '^SOURCE/SERVER/web/portal/src/content/news/[a-z0-9-]+\.md$') { continue }
        $issues.Add("Documentation outside its canonical location: $($file.FullName)")
    }
}
# The root CLAUDE.md is a Claude Code import of AGENTS.md; it may hold nothing else.
$claudeShimPath = Join-Path $repoRoot 'CLAUDE.md'
$claudeShim = "<!-- Claude Code entry point: imports AGENTS.md, the single rules file. Add no rules here. -->`n@AGENTS.md"
foreach ($file in $documents) {
    if ($file.Name -notmatch '^(AGENTS|CLAUDE)(.*)\.md$' -or $file.FullName -eq (Join-Path $repoRoot 'AGENTS.md')) { continue }
    if ($file.FullName -eq $claudeShimPath) {
        if ([IO.File]::ReadAllText($file.FullName).Replace("`r`n", "`n").Trim() -cne $claudeShim) {
            $issues.Add("CLAUDE.md must contain only the AGENTS.md import shim: $($file.FullName)")
        }
        continue
    }
    $issues.Add("Duplicate rules file: $($file.FullName)")
}

# Each canonical skill needs Codex metadata and a Claude Code pointer with
# identical name and description.
function Get-SkillFrontmatter([string]$path) {
    $fields = @{}
    $text = [IO.File]::ReadAllText($path).Replace("`r`n", "`n")
    $match = [regex]::Match($text, '\A---\n(?<body>.*?)\n---\n', 'Singleline')
    if (-not $match.Success) { return $fields }
    foreach ($line in $match.Groups['body'].Value -split "`n") {
        if ($line -match '^(?<key>[a-z-]+):\s*(?<value>.*)$') { $fields[$Matches['key']] = $Matches['value'].Trim() }
    }
    return $fields
}
$canonicalSkills = @(Get-ChildItem -LiteralPath (Join-Path $repoRoot '.agents/skills') -Directory -Force | Where-Object { Test-Path -LiteralPath (Join-Path $_.FullName 'SKILL.md') })
if ($canonicalSkills.Count -eq 0) {
    $issues.Add('No canonical skills found in .agents/skills.')
}
$pointerRoot = Join-Path $repoRoot '.claude/skills'
foreach ($skill in $canonicalSkills) {
    $canonical = Get-SkillFrontmatter (Join-Path $skill.FullName 'SKILL.md')
    $metadataPath = Join-Path $skill.FullName 'agents/openai.yaml'
    if (-not (Test-Path -LiteralPath $metadataPath)) {
        $issues.Add("Missing Codex skill metadata: .agents/skills/$($skill.Name)/agents/openai.yaml")
    } else {
        $metadata = [IO.File]::ReadAllText($metadataPath)
        $metadataFields = @{
            interface = '(?m)^\s*interface\s*:\s*$'
            display_name = '(?m)^\s+display_name\s*:\s*.+$'
            short_description = '(?m)^\s+short_description\s*:\s*.+$'
            default_prompt = '(?m)^\s+default_prompt\s*:\s*.+$'
        }
        foreach ($field in $metadataFields.Keys) {
            if ($metadata -notmatch $metadataFields[$field]) {
                $issues.Add("Codex skill metadata lacks ${field}: .agents/skills/$($skill.Name)/agents/openai.yaml")
            }
        }
    }
    $pointerPath = Join-Path $pointerRoot "$($skill.Name)/SKILL.md"
    if (-not $canonical['name'] -or -not $canonical['description']) {
        $issues.Add("Skill without name/description frontmatter: .agents/skills/$($skill.Name)/SKILL.md")
    }
    if (-not (Test-Path -LiteralPath $pointerPath)) {
        $issues.Add("Missing Claude Code skill pointer: .claude/skills/$($skill.Name)/SKILL.md")
        continue
    }
    $pointer = Get-SkillFrontmatter $pointerPath
    foreach ($key in @('name', 'description')) {
        if ($pointer[$key] -cne $canonical[$key]) {
            $issues.Add("Claude Code skill pointer $key differs from canonical: .claude/skills/$($skill.Name)/SKILL.md")
        }
    }
    if (-not [IO.File]::ReadAllText($pointerPath).Contains("(../../../.agents/skills/$($skill.Name)/SKILL.md)")) {
        $issues.Add("Claude Code skill pointer does not link its canonical skill: .claude/skills/$($skill.Name)/SKILL.md")
    }
}
if (Test-Path -LiteralPath $pointerRoot) {
    foreach ($pointer in Get-ChildItem -LiteralPath $pointerRoot -Directory -Force) {
        if (-not (Test-Path -LiteralPath (Join-Path $repoRoot ".agents/skills/$($pointer.Name)/SKILL.md"))) {
            $issues.Add("Claude Code skill pointer without a canonical skill: .claude/skills/$($pointer.Name)")
        }
    }
}

. (Join-Path $PSScriptRoot 'DocumentationOrganization.ps1')
$docsPrefix = $docsRoot + [IO.Path]::DirectorySeparatorChar
$docsFiles = @($documents | Where-Object { $_.FullName.StartsWith($docsPrefix, [StringComparison]::Ordinal) })
$roles = Get-DocumentationRoles $docsRoot $docsFiles $issues

$lines = [Collections.Generic.List[string]]::new()
$lines.Add('# Documentation inventory')
$lines.Add('')
$lines.Add('Generated by `tools/repository/Test-RepositoryLayout.ps1 -UpdateMap`.')
$lines.Add('Canonical topics and historical routes come from the [topic catalog](documentation-catalog.json).')
$lines.Add('Use canonical documents for current guidance. Historical records link to their current owner.')
$lines.Add('Assets and binary dumps are not documents. Optional native evidence in `references/` is local-only and ignored by Git.')
$lines.Add('')
$lines.Add("Markdown documents: $($documents.Count).")
$lines.Add('')
$lines.Add('| Document | Type |')
$lines.Add('| --- | --- |')
foreach ($file in $documents) {
    $relative = [IO.Path]::GetRelativePath($repoRoot, $file.FullName).Replace('\', '/')
    $target = [IO.Path]::GetRelativePath((Split-Path $mapPath), $file.FullName).Replace('\', '/')
    $kind = if ($relative -like '.agents/skills/*/SKILL.md') { 'Active skill' }
        elseif ($relative -like '.agents/skills/*') { 'Operational reference' }
        elseif ($relative -like '.agents/research/*') { 'Research evidence' }
        elseif ($relative -like '.agents/handoffs/*') { 'Historical continuity' }
        elseif ($relative -like '.claude/skills/*/SKILL.md') { 'Claude Code skill pointer' }
        elseif ($relative -eq 'AGENTS.md') { 'Single rules file' }
        elseif ($relative -eq 'CLAUDE.md') { 'Claude Code import of AGENTS.md' }
        elseif ($relative.StartsWith('DOCS/') -and $roles.ContainsKey($target)) {
            $role = $roles[$target]
            switch ($role.Kind) {
                'Canonical' { "Canonical ($($role.Topic))" }
                'Historical record' {
                    if ($role.PSObject.Properties['Owner']) { "Historical record. [Current owner](<$($role.Owner)>)" }
                    else { 'Historical record' }
                }
                default { $role.Kind }
            }
        }
        else { 'Repository documentation' }
    $lines.Add("| [$relative](<$target>) | $kind |")
}
$lines.Add('')
$lines.Add('## Structured research catalogs')
$lines.Add('')
foreach ($file in Get-ChildItem -LiteralPath (Join-Path $repoRoot '.agents/research') -Recurse -File -Filter '*.tsv' | Sort-Object FullName) {
    $relative = [IO.Path]::GetRelativePath($repoRoot, $file.FullName).Replace('\', '/')
    $target = [IO.Path]::GetRelativePath((Split-Path $mapPath), $file.FullName).Replace('\', '/')
    $lines.Add("- [$relative](<$target>)")
}
$lines.Add('')
$lines.Add('## Local native server research')
$lines.Add('')
$lines.Add('The REA archive is local-only and ignored by Git. Read its index first for native server functions or logic.')
$lines.Add('')
$lines.Add('- [REA server research index](<../references/decompilacao server/dlls/rea-analysis/README.md>)')
$expected = ($lines -join "`n") + "`n"
if ($UpdateMap -and -not $issues.Count) {
    [IO.File]::WriteAllText($mapPath, $expected, [Text.UTF8Encoding]::new($false))
} elseif (-not $UpdateMap -and (-not (Test-Path -LiteralPath $mapPath) -or
    [IO.File]::ReadAllText($mapPath).Replace("`r`n", "`n") -cne $expected)) {
    $issues.Add('Inventory is outdated; run with -UpdateMap.')
}

# Check local paths and Markdown fragments outside fenced examples.
$fencePattern = '(?ms)^[ \t]{0,3}(\x60{3,}|~{3,})[^\r\n]*\r?\n.*?^[ \t]{0,3}\1[^\r\n]*'
$referencePrefix = (Join-Path $repoRoot 'references') + [IO.Path]::DirectorySeparatorChar
$anchorCache = @{}
function Get-MarkdownAnchors([string]$path) {
    $body = [regex]::Replace([IO.File]::ReadAllText($path), $fencePattern, '')
    $anchors = [Collections.Generic.HashSet[string]]::new([StringComparer]::Ordinal)
    $headings = [Collections.Generic.HashSet[string]]::new([StringComparer]::Ordinal)
    foreach ($match in [regex]::Matches($body, '(?i)<a\s+(?:id|name)=["''](?<id>[^"'']+)')) {
        [void]$anchors.Add($match.Groups['id'].Value)
    }
    foreach ($match in [regex]::Matches($body, '(?m)^[ \t]{0,3}#{1,6}[ \t]+(?<text>[^\r\n]+)')) {
        $heading = ($match.Groups['text'].Value -replace '\s+#+\s*$', '').Trim().ToLowerInvariant()
        $slug = ($heading -replace '<[^>]+>', '' -replace '[^\p{L}\p{M}\p{N}_ -]', '').Replace(' ', '-')
        $anchor = $slug
        for ($suffix = 1; -not $headings.Add($anchor); $suffix++) {
            $anchor = "$slug-$suffix"
        }
        [void]$anchors.Add($anchor)
    }
    return ,$anchors
}

$activeInstructionObsoletePath = '(?i)\b(?:tmproject|wydgo748)[/\\]'
$activeSkillScriptObsoleteRoot = '(?i)([''"])(?:tmproject|wydgo748)\1'
foreach ($skill in $canonicalSkills) {
    $scriptDirectory = Join-Path $skill.FullName 'scripts'
    if (-not (Test-Path -LiteralPath $scriptDirectory -PathType Container)) { continue }
    foreach ($script in (Get-ChildItem -LiteralPath $scriptDirectory -File -Recurse -Force)) {
        if ($script.Extension -notin @('.py', '.java', '.ps1', '.psm1', '.sh', '.cmd', '.bat', '.js', '.mjs', '.ts')) { continue }
        $scriptBody = [IO.File]::ReadAllText($script.FullName)
        if ($scriptBody -match $activeInstructionObsoletePath -or $scriptBody -match $activeSkillScriptObsoleteRoot) {
            $relativeScript = [IO.Path]::GetRelativePath($repoRoot, $script.FullName).Replace('\', '/')
            $issues.Add("Active skill script references a retired source root: $relativeScript")
        }
    }
}
foreach ($file in $documents) {
    $body = [IO.File]::ReadAllText($file.FullName)
    if ($body -match $obsoletePath) {
        $issues.Add("Reference to an obsolete project/path: $($file.FullName)")
    }
    $relativeDoc = [IO.Path]::GetRelativePath($repoRoot, $file.FullName).Replace('\', '/')
    if (($relativeDoc -eq 'AGENTS.md' -or $relativeDoc -like '.agents/skills/*' -or $relativeDoc -like '.claude/skills/*') -and
        $body -match $activeInstructionObsoletePath) {
        $issues.Add("Active rule or skill references retired root tmproject/ or wydgo748/: $relativeDoc")
    }
    $body = [regex]::Replace($body, $fencePattern, '')
    foreach ($match in [regex]::Matches($body, '\[[^\]\r\n]+\]\((?<target><[^>]+>|[^\s)]+)\)')) {
        $target = $match.Groups['target'].Value.Trim('<', '>')
        if ($target -match '^(?:[a-zA-Z][a-zA-Z0-9+.-]*:|/)') { continue }
        $path, $fragment = $target -split '#', 2
        $resolved = $file.FullName
        if ($path) {
            $resolved = [IO.Path]::GetFullPath((Join-Path $file.DirectoryName ([Uri]::UnescapeDataString($path))))
        }
        # Native evidence is optional and stays outside the tracked link inventory.
        if ($resolved.StartsWith($referencePrefix, [StringComparison]::OrdinalIgnoreCase)) { continue }
        $relativeSource = [IO.Path]::GetRelativePath($repoRoot, $file.FullName)
        if (-not (Test-Path -LiteralPath $resolved)) {
            $issues.Add("Missing link in $($relativeSource): $target")
        } elseif ($fragment -and [IO.Path]::GetExtension($resolved) -eq '.md') {
            if (-not $anchorCache.ContainsKey($resolved)) {
                $anchorCache[$resolved] = Get-MarkdownAnchors $resolved
            }
            if (-not $anchorCache[$resolved].Contains([Uri]::UnescapeDataString($fragment))) {
                $issues.Add("Missing Markdown fragment in $($relativeSource): $target")
            }
        }
    }
}

# The local Codex limit must cover the complete root rules document.
$projectDocLimit = 12288
$codexConfigPath = Join-Path $repoRoot '.codex/config.toml'
if (Test-Path -LiteralPath $codexConfigPath) {
    $codexConfig = [IO.File]::ReadAllText($codexConfigPath)
    $limitMatch = [regex]::Match($codexConfig, '(?m)^\s*project_doc_max_bytes\s*=\s*(\d+)\s*$')
    if ($limitMatch.Success) {
        $projectDocLimit = [int]::Parse($limitMatch.Groups[1].Value)
    } else {
        $issues.Add('Codex config does not define project_doc_max_bytes.')
    }
}
$agentsPath = Join-Path $repoRoot 'AGENTS.md'
if ((Get-Item -LiteralPath $agentsPath).Length -gt $projectDocLimit) {
    $issues.Add("AGENTS.md exceeds project_doc_max_bytes ($projectDocLimit bytes).")
}

# Current operational examples must follow the active server output and patch range.
$obsoleteServerOutput = '(?im)(?:SOURCE/SERVER[/\\]bin[/\\]|go\s+build\s+-o\s+(?:\.[/\\])?bin[/\\]|^\s*(?:&\s*)?\.[/\\]bin[/\\])'
foreach ($relativeBuildDocument in @('README.md', 'DOCS/build-and-integration.md', 'DOCS/server/operations.md')) {
    $buildDocumentPath = Join-Path $repoRoot $relativeBuildDocument
    $buildDocument = [IO.File]::ReadAllText($buildDocumentPath)
    if ($buildDocument -match $obsoleteServerOutput) {
        $issues.Add("Build documentation contains a forbidden bin output path: $relativeBuildDocument")
    }
    if ($buildDocument -notmatch '(?im)build[/\\]server[/\\]tm\.exe') {
        $issues.Add("Build documentation does not define the root build/server runtime path: $relativeBuildDocument")
    }
}

$launcherDocumentPath = Join-Path $repoRoot 'DOCS/client/launcher.md'
$launcherDocument = [IO.File]::ReadAllText($launcherDocumentPath)
$publishingSection = [regex]::Match($launcherDocument, '(?ms)^## Publishing a patch\r?\n(?<body>.*?)(?=^## |\z)')
if (-not $publishingSection.Success) {
    $issues.Add('Launcher documentation is missing the current Publishing a patch section.')
} else {
    $publishingBody = $publishingSection.Groups['body'].Value
    if ($publishingBody -match '(?im)-Version\s+100\d\d') {
        $issues.Add('Current launcher examples still use a retired 100xx patch version.')
    }
    if ($publishingBody -notmatch '(?im)48002\s*(?:through|\.\.)\s*49999') {
        $issues.Add('Current launcher documentation does not state the 48002..49999 patch range.')
    }
}

# Server data follows DOCS/server/data-layout.md: no loose files at the root.
$dataRoot = Join-Path $repoRoot 'SOURCE/SERVER/data'
$dataAreas = @('catalog', 'config', 'content', 'npcs', 'spawns', 'world')
foreach ($entry in @(Get-ChildItem -LiteralPath $dataRoot -Force)) {
    if (!$entry.PSIsContainer -or $entry.Name -notin $dataAreas) {
        $issues.Add("Unexpected entry in SOURCE/SERVER/data (see DOCS/server/data-layout.md): $($entry.Name)")
    }
}

# Generated output may live only in the sanctioned ignored locations below
# (AGENTS.md "Cleanup"). Anything else ignored by Git is leftover build,
# test or agent output and must be removed or moved under build/.
# Client crash evidence, the local client ZIP, and the legacy runtime log have
# explicit names and retention rules in DOCS/agent-environments.md.
$allowedIgnored = '^(?:references/|build/|RELEASE/|\.codex/|\.venv/|\.claude/settings\.local\.json$|\.claude/worktrees/' +
    '|SOURCE/CLIENT/TMProject748/Dependencies/(?:WebView2|DirectXTex)/' +
    '|SOURCE/CLIENT/client748/serverlist\.local\.bin$' +
    '|SOURCE/CLIENT/client748/(?:WYD\.exe|WYDLauncher\.exe|WYDLauncherLanguage\.dll$|WydCrashReporter\.dll$|\.wyd-install/|prerequisites/(?:vc_redist\.x86\.exe)?$|update\.dat|guilds\.txt|lang\.txt$|SkillData\.csv|screenshot/|dumps/(?:crash-monitor-p\d+\.log|client-crash-[^/]+\.dmp)$|[^/]+\.log$|client-crash-[^/]+\.dmp$)' +
    '|SOURCE/CLIENT/client748/dumps/$|SOURCE/CLIENT/client748\.zip$|SOURCE/CLIENT/WYD 7\.48 PORTUGUES/WYD\.log$' +
    '|SOURCE/SERVER/data/catalog/SkillData\.bin$|SOURCE/SERVER/runtime/' +
    '|SOURCE/SERVER/web/portal/(?:node_modules/|dist/|\.astro/|src/data/catalog\.generated\.json$|\.env))'
$ignored = @(& git -C $repoRoot ls-files --others --ignored --exclude-standard --directory)
if ($LASTEXITCODE -ne 0) { $issues.Add('Cannot list ignored files with git.') }
$dependencyPath = 'SOURCE/CLIENT/TMProject748/Dependencies/'
if ($dependencyPath -in $ignored) {
    $ignored = @($ignored | Where-Object { $_ -ne $dependencyPath })
    $ignored += @(& git -C $repoRoot ls-files --others --ignored --exclude-standard -- $dependencyPath)
    if ($LASTEXITCODE -ne 0) { $issues.Add('Cannot list ignored client dependencies with git.') }
}
foreach ($path in $ignored) {
    if ($path -notmatch $allowedIgnored) { $issues.Add("Generated artifact outside build/: $path") }
}

$forbiddenTracked = '^(?:build/|RELEASE/|SOURCE/CLIENT/(?:build/|TMProject748/(?:build|bin|obj)/)|SOURCE/SERVER/(?:build|bin|obj|runtime)/)' +
    '|^SOURCE/SERVER/web/portal/(?:dist/|src/data/catalog\.generated\.json$)' +
    '|(?:\.(?:coverprofile|prof|pprof)$|(?:^|/)(?:coverage\.out|cover\.out|\$CoverageProfile|\$pvpProfile)$)'
$tracked = @(& git -C $repoRoot -c core.quotepath=false ls-files --cached)
if ($LASTEXITCODE -ne 0) { $issues.Add('Cannot list tracked files with git.') }
foreach ($path in $tracked) {
    if ($path -match $forbiddenTracked) { $issues.Add("Generated artifact in Git: $path") }
}

$stagedConfig = @(& git -C $repoRoot diff --cached --name-only -- $configPath)
if ($LASTEXITCODE -ne 0) { $issues.Add('Cannot check staged client configuration.') }
if ($stagedConfig.Count -and -not $AllowClientConfigChange) {
    $issues.Add("Runtime configuration staged: $configPath. Verify an intentional template update with -AllowClientConfigChange.")
}
$localConfig = @(& git -C $repoRoot diff --name-only -- $configPath)
if ($LASTEXITCODE -ne 0) { $issues.Add('Cannot check local client configuration.') }
if ($localConfig.Count) { Write-Warning "Local runtime settings differ in $configPath. Review before staging." }
if ($BaseRef -and $BaseRef -notmatch '^0+$') {
    $committedConfig = @(& git -C $repoRoot diff --name-only $BaseRef HEAD -- $configPath)
    if ($LASTEXITCODE -ne 0) { $issues.Add('Cannot compare the client configuration with the validation base.') }
    if ($committedConfig.Count) { Write-Warning "Client settings template changed in $configPath. Confirm the distributed defaults were intended." }
}

if ($issues.Count) { throw ($issues -join "`n") }
Write-Output "Layout and local links OK; $($documents.Count) documents indexed."
