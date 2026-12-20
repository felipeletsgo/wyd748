# Run after the client SDK bootstrap. Use only disposable copies.
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
$repo = [IO.Path]::GetFullPath("$PSScriptRoot/../..")
$fixture = "$repo/build/temporary/client-build/sdk-$([guid]::NewGuid().ToString('N'))"
$scripts = "$fixture/tools/client-assets"
[IO.Directory]::CreateDirectory($scripts) | Out-Null
Copy-Item "$PSScriptRoot/Initialize-ClientDependency.ps1" $scripts
function Invoke-WebRequest { throw 'Offline repair requested' }
function Assert-Repair($Script) {
    try { & $Script }
    catch {
        if ($_.Exception.Message -eq 'Offline repair requested') { return }
        throw
    }
    throw "Incomplete cache accepted for $Script."
}
foreach ($name in 'DirectXTex','WebView2') {
    $script = "$scripts/Initialize-$name.ps1"
    Copy-Item "$PSScriptRoot/Initialize-$name.ps1" $script
    $pin = Get-Item "$PSScriptRoot/$name-*.json"
    Copy-Item $pin.FullName $scripts
    $manifest = Get-Content $pin.FullName -Raw | ConvertFrom-Json -AsHashtable
    $version = $pin.BaseName.Substring($name.Length + 1)
    $folder = if ($manifest.root) { $manifest.root.TrimEnd('/') } else { $version }
    $path = "SOURCE/CLIENT/TMProject748/Dependencies/$name/$folder"
    $root = "$fixture/$path"
    foreach ($key in $manifest.files.Keys) {
        [IO.Directory]::CreateDirectory((Split-Path "$root/$key")) | Out-Null
        Copy-Item -LiteralPath "$repo/$path/$key" "$root/$key"
    }
    & $script
    foreach ($key in $manifest.files.Keys) {
        $file = "$root/$key"
        [IO.File]::Move($file, "$file.saved")
        Assert-Repair $script
        if ($name -eq 'WebView2') {
            [IO.Directory]::CreateDirectory($file) | Out-Null
            Assert-Repair $script
            [IO.Directory]::Delete($file)
            $bytes = [IO.File]::ReadAllBytes("$file.saved")
            [IO.File]::WriteAllBytes($file, [byte[]]@())
            Assert-Repair $script
            [IO.File]::WriteAllBytes($file, $bytes[0..15])
            Assert-Repair $script
            $bytes[0] = $bytes[0] -bxor 1
            [IO.File]::WriteAllBytes($file, $bytes)
            Assert-Repair $script
        }
        [IO.File]::Move("$file.saved", $file, $true)
    }
    if ($name -eq 'DirectXTex') {
        $lib = "$root/DirectXTex/Bin/Desktop_2026/Win32/Release"
        [IO.Directory]::CreateDirectory($lib) | Out-Null
        Copy-Item "$repo/$path/DirectXTex/Bin/Desktop_2026/Win32/Release/DirectXTex.lib" $lib
        $project = "$root/DirectXTex/DirectXTex_Desktop_2026.vcxproj"
        [IO.File]::Move($project, "$project.saved")
        & $script
        foreach ($ext in 'h','inl') {
            $file = "$root/DirectXTex/DirectXTex.$ext"
            [IO.File]::Move($file, "$file.saved")
            Assert-Repair $script
            [IO.File]::Move("$file.saved", $file)
        }
    }
    & $script
    Write-Output "$name offline cache checks passed."
}
