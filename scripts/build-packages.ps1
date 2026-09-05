param([string]$Version = 'dev')
$ErrorActionPreference='Stop'
if ($Version -notmatch '^[A-Za-z0-9._-]+$') { throw 'Invalid version label' }
$repo=Split-Path $PSScriptRoot -Parent
$targetRoot=Join-Path $repo "dist/$Version"
if (Test-Path -LiteralPath $targetRoot) { throw 'Output directory exists; choose a new version label' }
New-Item -ItemType Directory -Path $targetRoot | Out-Null
$priorOS=$env:GOOS
$priorArch=$env:GOARCH
Push-Location $repo
try {
    foreach ($platform in @('windows-amd64','linux-amd64','darwin-arm64')) {
        $parts=$platform.Split('-');$env:GOOS=$parts[0];$env:GOARCH=$parts[1]
        $folder=Join-Path $targetRoot "jops-$platform"
        New-Item -ItemType Directory -Path $folder | Out-Null
        $name='jops';if ($env:GOOS -eq 'windows') {$name='jops.exe'}
        go build -trimpath -ldflags "-X main.version=$Version" -o (Join-Path $folder $name) ./cmd/jops
        if ($LASTEXITCODE -ne 0) { throw "Build failed: $platform" }
        Copy-Item -LiteralPath (Join-Path $repo 'skills') -Destination $folder -Recurse
        Copy-Item -LiteralPath (Join-Path $repo 'README.md') -Destination $folder
        Copy-Item -LiteralPath (Join-Path $repo 'docs') -Destination $folder -Recurse
        Copy-Item -LiteralPath (Join-Path $repo 'schemas') -Destination $folder -Recurse
        if (Test-Path -LiteralPath (Join-Path $repo 'LICENSE')) { Copy-Item -LiteralPath (Join-Path $repo 'LICENSE') -Destination $folder }
        $archive=Join-Path $targetRoot "jops-$platform.zip"
        Compress-Archive -LiteralPath $folder -DestinationPath $archive
        Get-FileHash -LiteralPath $archive -Algorithm SHA256 | Select-Object Hash,Path
    }
} finally {
    Pop-Location
    $env:GOOS=$priorOS
    $env:GOARCH=$priorArch
}
