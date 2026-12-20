# Use the same pinned input set for MSBuild and direct bootstrap calls.
function Test-DependencyFiles($Root, $Files) {
    foreach ($entry in $Files.GetEnumerator()) {
        $path = Join-Path $Root $entry.Key
        if (![IO.File]::Exists($path) -or (Get-FileHash -LiteralPath $path).Hash -ne $entry.Value) {
            return $false
        }
    }
    return $true
}

function Initialize-ClientDependency($Name, $Version, $Configuration) {
    $manifest = Get-Content -LiteralPath "$PSScriptRoot/$Name-$Version.json" -Raw | ConvertFrom-Json -AsHashtable
    $repo = [IO.Path]::GetFullPath("$PSScriptRoot/../..")
    $parent = "$repo/SOURCE/CLIENT/TMProject748/Dependencies/$Name"
    $folder = if ($manifest.root) { $manifest.root.TrimEnd('/') } else { $Version }
    $target = Join-Path $parent $folder
    $mutex = [Threading.Mutex]::new($false, "WYD-$Name-$Version")
    $held = $false
    try {
        try { $held = $mutex.WaitOne(120000) }
        catch [Threading.AbandonedMutexException] { $held = $true }
        if (!$held) { throw "Timed out waiting for $Name." }
        $required = $manifest.files
        $invalidLibrary = $false
        if ($Name -eq 'DirectXTex') {
            $lib = "$target/DirectXTex/Bin/Desktop_2026/Win32/$Configuration/DirectXTex.lib"
            if ([IO.File]::Exists($lib) -and [IO.FileInfo]::new($lib).Length -gt 0) {
                $required = @{}
                foreach ($key in 'DirectXTex/DirectXTex.h','DirectXTex/DirectXTex.inl') {
                    $required[$key] = $manifest.files[$key]
                }
            } elseif (Test-Path -LiteralPath $lib) {
                $invalidLibrary = $true
            }
        }
        if (!$invalidLibrary -and (Test-DependencyFiles $target $required)) { return }

        $stage = "$repo/build/temporary/client-build/$Name-$([guid]::NewGuid().ToString('N'))"
        [IO.Directory]::CreateDirectory($stage) | Out-Null
        $archive = "$stage/package.zip"
        Invoke-WebRequest $manifest.url -OutFile $archive -TimeoutSec 90
        if ((Get-FileHash -LiteralPath $archive).Hash -ne $manifest.archiveSha256) {
            throw "$Name archive checksum mismatch."
        }
        [IO.Compression.ZipFile]::ExtractToDirectory($archive, "$stage/new")
        $source = "$stage/new/$($manifest.root)".TrimEnd('/')
        if (!(Test-DependencyFiles $source $manifest.files)) { throw "$Name extraction is incomplete." }
        [IO.Directory]::CreateDirectory($parent) | Out-Null
        $backup = "$stage/previous"
        if ([IO.Directory]::Exists($target)) { [IO.Directory]::Move($target, $backup) }
        try { [IO.Directory]::Move($source, $target) }
        catch {
            if ([IO.Directory]::Exists($backup)) { [IO.Directory]::Move($backup, $target) }
            throw
        }
    } finally {
        if ($held) { $mutex.ReleaseMutex() }
        $mutex.Dispose()
    }
}
