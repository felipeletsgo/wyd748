[CmdletBinding()]
param()

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
$version = 'may2026'
$expected = '7BC5591F0FAEC970E71019775BB3AE1DD525E26895F022F39088C0EACF819436'
$repository = Split-Path (Split-Path $PSScriptRoot -Parent) -Parent
$destination = Join-Path $repository 'SOURCE/CLIENT/TMProject748/Dependencies/DirectXTex'
$project = Join-Path $destination "DirectXTex-$version/DirectXTex/DirectXTex_Desktop_2026.vcxproj"
if (Test-Path -LiteralPath $project -PathType Leaf) { return }

New-Item -ItemType Directory -Force -Path $destination | Out-Null
$archive = Join-Path $destination "$version.zip"
try {
    Invoke-WebRequest "https://codeload.github.com/microsoft/DirectXTex/zip/refs/tags/$version" -OutFile $archive
    if ((Get-FileHash -LiteralPath $archive -Algorithm SHA256).Hash -ne $expected) {
        throw 'DirectXTex source checksum mismatch.'
    }
    Expand-Archive -LiteralPath $archive -DestinationPath $destination -Force
    if (-not (Test-Path -LiteralPath $project -PathType Leaf)) { throw 'DirectXTex extraction is incomplete.' }
} finally {
    if (Test-Path -LiteralPath $archive) { Remove-Item -LiteralPath $archive }
}
