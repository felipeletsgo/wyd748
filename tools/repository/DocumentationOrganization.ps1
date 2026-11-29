function Get-DocumentationRoles {
    param(
        [string]$DocsRoot,
        [IO.FileInfo[]]$Documents,
        [Collections.Generic.List[string]]$Issues
    )

    $paths = [Collections.Generic.Dictionary[string, IO.FileInfo]]::new([StringComparer]::Ordinal)
    foreach ($file in $Documents) {
        $path = [IO.Path]::GetRelativePath($DocsRoot, $file.FullName).Replace('\', '/')
        $paths.Add($path, $file)
    }
    $roles = [Collections.Generic.Dictionary[string, object]]::new([StringComparer]::Ordinal)
    $owners = [Collections.Generic.Dictionary[string, string]]::new([StringComparer]::Ordinal)
    $catalogPath = Join-Path $DocsRoot 'documentation-catalog.json'
    try {
        $catalog = Get-Content -LiteralPath $catalogPath -Raw | ConvertFrom-Json -AsHashtable -ErrorAction Stop
    } catch {
        $Issues.Add('Cannot read DOCS/documentation-catalog.json as JSON.')
        return ,$roles
    }
    if ($catalog -isnot [Collections.IDictionary] -or $catalog.Keys.Count -ne 4 -or
        @('indexes', 'canonical', 'historical', 'external' | Where-Object { $catalog[$_] -isnot [Array] }).Count) {
        $Issues.Add('Documentation catalog must define indexes, canonical, historical, and external arrays.')
        return ,$roles
    }

    function Add-DocumentRole([string]$Path, [string]$Kind, [string]$Topic) {
        if (-not $paths.ContainsKey($Path)) {
            $Issues.Add("Documentation catalog names a missing path or mismatched capitalization: $Path")
        } elseif (-not $roles.TryAdd($Path, [pscustomobject]@{ Kind = $Kind; Topic = $Topic })) {
            $Issues.Add("Documentation path registered more than once: $Path")
        }
    }

    foreach ($path in $catalog['indexes']) { Add-DocumentRole $path 'Index' '' }
    foreach ($path in $catalog['external']) { Add-DocumentRole $path 'External reference' '' }
    foreach ($entry in $catalog['canonical']) {
        if ($entry -isnot [Collections.IDictionary] -or $entry.Count -ne 2 -or
            $entry['topic'] -cnotmatch '^[a-z0-9]+(?:-[a-z0-9]+)*$' -or $entry['path'] -isnot [string]) {
            $Issues.Add('Each canonical entry needs a path and a lowercase topic ID.')
            continue
        }
        $topic = $entry['topic']
        $path = $entry['path']
        if (-not $owners.TryAdd($topic, $path)) {
            $Issues.Add("Duplicate canonical topic '$topic': $($owners[$topic]) and $path")
        }
        Add-DocumentRole $path 'Canonical' $topic
    }
    foreach ($entry in $catalog['historical']) {
        if ($entry -isnot [Collections.IDictionary] -or $entry.Count -ne 2 -or
            $entry['topic'] -isnot [string] -or $entry['path'] -isnot [string]) {
            $Issues.Add('Each historical entry needs a path and its current topic ID.')
            continue
        }
        $topic = $entry['topic']
        $path = $entry['path']
        if (-not $owners.ContainsKey($topic)) {
            $Issues.Add("Historical document has no current owner for '$topic': $path")
        }
        Add-DocumentRole $path 'Historical record' $topic
    }

    $bodyOwners = [Collections.Generic.Dictionary[string, string]]::new([StringComparer]::Ordinal)
    $linkPattern = '\[[^\]\r\n]+\]\((?<target><[^>]+>|[^\s)]+)\)'
    foreach ($path in $paths.Keys) {
        if (-not $roles.ContainsKey($path)) {
            $Issues.Add("Unregistered documentation: $path. Update the owning document or register its distinct scope.")
            continue
        }
        $role = $roles[$path]
        $body = [IO.File]::ReadAllText($paths[$path].FullName)
        if ($role.Kind -eq 'Canonical' -and $role.Topic -eq 'release-and-launch-status') {
            $releases = [regex]::Matches($body, '(?m)^## Active release\b')
            if ($releases.Count -ne 1 -or $body -notmatch '(?m)^## Launch readiness\r?$') {
                $Issues.Add("Current state needs one active release and a Launch readiness section: $path")
            }
            if ($body -match '(?im)^#{2,6} (?:Previous (?:active )?release|Client patch \d)') {
                $Issues.Add("Move dated release entries out of current state: $path")
            }
        }
        if ($role.Kind -eq 'Historical record' -and $owners.ContainsKey($role.Topic)) {
            $owner = $owners[$role.Topic]
            $role | Add-Member -NotePropertyName Owner -NotePropertyValue $owner
            $notice = [regex]::Match($body, '\A\s*#[^\r\n]+\r?\n\s*(?<text>> Historical record\.[^\r\n]*)')
            $relativeOwner = [IO.Path]::GetRelativePath($paths[$path].DirectoryName,
                (Join-Path $DocsRoot $owner)).Replace('\', '/')
            $ownerLinks = @([regex]::Matches($notice.Groups['text'].Value, $linkPattern) | ForEach-Object {
                ($_.Groups['target'].Value.Trim('<', '>') -split '#', 2)[0]
            })
            if ($relativeOwner -cnotin $ownerLinks) {
                $Issues.Add("Historical document needs a leading notice linked to $($owner): $path")
            }
        }
        if ($role.Kind -ne 'Index') {
            $content = $body -replace '(?m)^#[^\r\n]*\r?\n', '' -replace '(?m)^> Historical record\.[^\r\n]*\r?\n', ''
            $content = ($content -replace '\s+', ' ').Trim()
            if ($content -and -not $bodyOwners.TryAdd($content, $path)) {
                $Issues.Add("Duplicate documentation body: $($bodyOwners[$content]) and $path")
            }
        }
        if ($path -ceq 'README.md') {
            $routes = [regex]::Match($body, '(?ms)^## Where to start\r?\n(?<body>.*?)(?=^## |\z)')
            if (-not $routes.Success) { $Issues.Add('DOCS/README.md needs a Where to start section.') }
            foreach ($link in [regex]::Matches($routes.Groups['body'].Value, $linkPattern)) {
                $target = ($link.Groups['target'].Value.Trim('<', '>') -split '#', 2)[0]
                if (-not $target -or $target -match '^[a-zA-Z][a-zA-Z0-9+.-]*:') { continue }
                $target = [IO.Path]::GetRelativePath($DocsRoot,
                    [IO.Path]::GetFullPath((Join-Path $DocsRoot ([Uri]::UnescapeDataString($target))))).Replace('\', '/')
                if ($roles.ContainsKey($target) -and $roles[$target].Kind -in @('Historical record', 'External reference')) {
                    $Issues.Add("DOCS/README.md routes current work to $($roles[$target].Kind): $target")
                }
            }
        }
    }

    if ($owners.ContainsKey('gameplay-bug-status')) {
        $bugPath = $owners['gameplay-bug-status']
        if ($paths.ContainsKey($bugPath)) {
            Test-DocumentationBugRows ([IO.File]::ReadAllText($paths[$bugPath].FullName)) $Issues
        }
    }
    return ,$roles
}

function Test-DocumentationBugRows([string]$Body, [Collections.Generic.List[string]]$Issues) {
    $ids = [Collections.Generic.HashSet[string]]::new([StringComparer]::Ordinal)
    foreach ($section in @('Queue', 'Closed reports')) {
        $block = [regex]::Match($Body, "(?ms)^## $section\r?\n(?<rows>.*?)(?=^## |\z)")
        if (-not $block.Success) { $Issues.Add("Bug register needs a $section section.") }
        $rows = [regex]::Matches($block.Groups['rows'].Value, '(?im)^\|\s*(?<id>BUG-\d{3,})\s*\|[^|\r\n]*\|[^|\r\n]*\|\s*(?<status>[^|\r\n]*)\|')
        foreach ($row in $rows) {
            $id = $row.Groups['id'].Value.ToUpperInvariant()
            $status = $row.Groups['status'].Value.Trim()
            if (-not $ids.Add($id)) { $Issues.Add("Duplicate status for $id in the bug register.") }
            if (-not $status -or ($status -match '^Closed\b') -ne ($section -eq 'Closed reports')) {
                $Issues.Add("Wrong disposition for $id in $section. Keep closed reports separate from pending checks.")
            }
        }
    }
}
