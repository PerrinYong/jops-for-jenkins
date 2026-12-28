param(
    [Parameter(Mandatory=$true)][string]$Destination,
    [string]$Version = '2.568.3',
    [ValidateSet('repository','archive')][string]$Source = 'repository',
    [switch]$ExercisePluginInstall
)
$ErrorActionPreference = 'Stop'
$repo = Split-Path (Split-Path $PSScriptRoot -Parent) -Parent
$lock = Get-Content -LiteralPath (Join-Path $PSScriptRoot 'plugins.lock.json') -Raw | ConvertFrom-Json
if ($lock.core -ne $Version -or $lock.schemaVersion -ne 1 -or $lock.plugins.Count -eq 0) { throw 'Fixture plugin lock does not match Core' }
$destinationPath = [IO.Path]::GetFullPath($Destination)
$fixtureRoot = [IO.Path]::GetFullPath((Join-Path $repo '.local')) + [IO.Path]::DirectorySeparatorChar
if (-not $destinationPath.StartsWith($fixtureRoot, [StringComparison]::OrdinalIgnoreCase)) { throw 'Plugins may only be installed in the repository .local fixture' }
if (Test-Path -LiteralPath $destinationPath) { throw 'Fixture plugin destination already exists' }
$cache = Join-Path $repo '.local/plugin-cache'
New-Item -ItemType Directory -Force -Path $cache | Out-Null
$downloads = @()
$configuration = @('parallel','parallel-max = 6','fail','location','silent','show-error','connect-timeout = 15','max-time = 600','speed-limit = 1024','speed-time = 60','retry = 2','continue-at = "-"')
foreach ($plugin in $lock.plugins) {
    if ($plugin.name -notmatch '^[a-z0-9-]+$' -or $plugin.version -notmatch '^[A-Za-z0-9._-]+$' -or $plugin.sha256 -notmatch '^[a-f0-9]{64}$') { throw 'Invalid plugin lock entry' }
    $expectedURL = 'https://archives.jenkins.io/plugins/' + $plugin.name + '/' + $plugin.version + '/' + $plugin.name + '.hpi'
    if ($plugin.url -ne $expectedURL) { throw 'Only official Jenkins archive URLs are accepted' }
    $coordinate = $plugin.gav.Split(':')
    if ($coordinate.Count -ne 3 -or $coordinate[0] -notmatch '^[A-Za-z0-9_.-]+$' -or $coordinate[1] -ne $plugin.name -or $coordinate[2] -ne $plugin.version) { throw 'Invalid official plugin coordinates' }
    $downloadURL = $plugin.url
    if ($Source -eq 'repository') {
        $downloadURL = 'https://repo.jenkins-ci.org/releases/' + $coordinate[0].Replace('.','/') + '/' + $plugin.name + '/' + $plugin.version + '/' + $plugin.name + '-' + $plugin.version + '.hpi'
    }
    $artifact = Join-Path $cache ($plugin.sha256 + '.jpi')
    if (Test-Path -LiteralPath $artifact) {
        if ((Get-FileHash -LiteralPath $artifact -Algorithm SHA256).Hash.ToLower() -ne $plugin.sha256) { throw 'Cached plugin checksum mismatch; inspect cache before retrying' }
        continue
    }
    # Resume only this digest's partial archive, then verify the WHOLE file.
    # Partial contents are never installed or trusted as a successful download.
    $previous = Get-ChildItem -LiteralPath $cache -File -Filter ($plugin.sha256 + '.jpi.*.part') | Sort-Object Length -Descending | Select-Object -First 1
    $partial = if ($previous) { $previous.FullName } else { $artifact + '.' + [guid]::NewGuid().ToString('N') + '.part' }
    $downloads += [pscustomobject]@{Plugin=$plugin;Artifact=$artifact;Partial=$partial}
    $configuration += 'url = "' + $downloadURL + '"'
    $configuration += 'output = "' + $partial.Replace('\','/') + '"'
}
if ($downloads.Count -gt 0) {
    # Generated download input contains no authentication data. curl consumes
    # standard proxy environment variables; every archive is checked below.
    $configPath = Join-Path $cache ([guid]::NewGuid().ToString('N') + '.curl')
    [IO.File]::WriteAllLines($configPath, $configuration, [Text.UTF8Encoding]::new($false))
    Write-Output "Fetching $($downloads.Count) locked fixture plugins"
    & curl.exe --config $configPath
    $downloadExit = $LASTEXITCODE
    foreach ($download in $downloads) {
        if ((Test-Path -LiteralPath $download.Partial) -and (Get-FileHash -LiteralPath $download.Partial -Algorithm SHA256).Hash.ToLower() -eq $download.Plugin.sha256) {
            # Both exact paths are beneath the validated cache; no overwrite.
            Move-Item -LiteralPath $download.Partial -Destination $download.Artifact
        }
    }
    if ($downloadExit -ne 0) { throw 'Some plugin downloads failed; verified cache is retained for retry' }
}
New-Item -ItemType Directory -Path $destinationPath | Out-Null
foreach ($plugin in $lock.plugins) {
    $artifact = Join-Path $cache ($plugin.sha256 + '.jpi')
    if (-not (Test-Path -LiteralPath $artifact) -or (Get-FileHash -LiteralPath $artifact -Algorithm SHA256).Hash.ToLower() -ne $plugin.sha256) { throw ('Plugin checksum verification failed: ' + $plugin.name) }
    if ($ExercisePluginInstall -and $plugin.name -eq 'pipeline-rest-api') {
        # Keep the real, verified binary out of plugins/ until the approved CLI request.
        $homeDir = Split-Path -Parent $destinationPath
        $updates = New-Item -ItemType Directory -Path (Join-Path $homeDir 'updates')
        $digest = [Convert]::ToBase64String(([Security.Cryptography.SHA256]::Create()).ComputeHash([IO.File]::ReadAllBytes($artifact)))
        $entry = @{name=$plugin.name; version=$plugin.version; url=([uri]$artifact).AbsoluteUri; sha256=$digest; dependencies=@(); title='Pipeline REST API'}
        $catalog = @{id='fixture'; updateCenterVersion=1; plugins=@{'pipeline-rest-api'=$entry}; connectionCheckUrl=$entry.url}
        [IO.File]::WriteAllText((Join-Path $updates.FullName 'fixture.json'), ($catalog | ConvertTo-Json -Depth 6), [Text.UTF8Encoding]::new($false))
        continue
    }
    Copy-Item -LiteralPath $artifact -Destination (Join-Path $destinationPath ($plugin.name + '.jpi'))
}
Write-Output "Verified $($lock.plugins.Count) fixture plugins against the checked-in lock"
