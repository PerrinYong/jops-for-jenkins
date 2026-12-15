[CmdletBinding(PositionalBinding = $false)]
param(
    [Parameter()]
    [string]$JenkinsUrl,

    [Parameter()]
    [string]$CredentialPath,

    [Parameter()]
    [string]$ConnectionFile,

    [Parameter(ValueFromRemainingArguments = $true)]
    [string[]]$JopsArguments
)

$ErrorActionPreference = "Stop"
Set-StrictMode -Version 2.0

$repositoryRoot = Split-Path $PSScriptRoot -Parent
if ([string]::IsNullOrWhiteSpace($ConnectionFile)) {
    $ConnectionFile = Join-Path $repositoryRoot ".local/jenkins-connection.psd1"
}

$connection = @{}
if (Test-Path -LiteralPath $ConnectionFile) {
    $connection = Import-PowerShellDataFile -LiteralPath $ConnectionFile
}

if ([string]::IsNullOrWhiteSpace($JenkinsUrl)) {
    $JenkinsUrl = if (-not [string]::IsNullOrWhiteSpace($env:JENKINS_URL)) {
        $env:JENKINS_URL
    }
    elseif ($connection.ContainsKey("JenkinsUrl")) {
        [string]$connection.JenkinsUrl
    }
    else {
        ""
    }
}

if ([string]::IsNullOrWhiteSpace($CredentialPath)) {
    $CredentialPath = if (-not [string]::IsNullOrWhiteSpace($env:JENKINS_CREDENTIAL_PATH)) {
        $env:JENKINS_CREDENTIAL_PATH
    }
    elseif ($connection.ContainsKey("CredentialPath")) {
        [string]$connection.CredentialPath
    }
    else {
        Join-Path $repositoryRoot ".local/jenkins-admin.credential.xml"
    }
}

if ([string]::IsNullOrWhiteSpace($JenkinsUrl)) {
    throw "Jenkins URL is required. Set -JenkinsUrl, JENKINS_URL, or JenkinsUrl in $ConnectionFile."
}
if (-not (Test-Path -LiteralPath $CredentialPath -PathType Leaf)) {
    throw "Protected Jenkins PSCredential file does not exist: $CredentialPath"
}
if ($null -eq $JopsArguments -or $JopsArguments.Count -eq 0) {
    throw "A jops command is required after --, for example: -- node list --no-proxy"
}
if ($JopsArguments[0] -eq "--") {
    $JopsArguments = @($JopsArguments | Select-Object -Skip 1)
}
if ($JopsArguments.Count -eq 0) {
    throw "A jops command is required after --."
}

$credential = Import-Clixml -LiteralPath $CredentialPath
if ($credential -isnot [System.Management.Automation.PSCredential]) {
    throw "Credential file must contain a PowerShell PSCredential exported with Export-Clixml."
}

$previousEnvironment = @{
    JENKINS_URL = $env:JENKINS_URL
    JENKINS_USER = $env:JENKINS_USER
    JENKINS_AUTH_SECRET = $env:JENKINS_AUTH_SECRET
    JENKINS_TOKEN = $env:JENKINS_TOKEN
}
$networkCredential = $null
$plainCredential = $null
$exitCode = 1
# go run collapses all non-zero program exits to 1. Compile before exposing
# credentials and keep concurrent invocations independent.
$buildDir = Join-Path $repositoryRoot '.local/build'
$executable = Join-Path $buildDir ("jops-" + [guid]::NewGuid().ToString('N') + ".exe")

try {
    New-Item -ItemType Directory -Force -Path $buildDir | Out-Null
    & go build -C $repositoryRoot -o $executable ./tools/jops
    if ($LASTEXITCODE -ne 0) { throw "Cannot build jops. No Jenkins request sent." }

    $networkCredential = $credential.GetNetworkCredential()
    $plainCredential = $networkCredential.Password
    $env:JENKINS_URL = $JenkinsUrl
    $env:JENKINS_USER = $credential.UserName
    $env:JENKINS_AUTH_SECRET = $plainCredential
    Remove-Item -LiteralPath "Env:JENKINS_TOKEN" -ErrorAction SilentlyContinue

    Push-Location $repositoryRoot
    try {
        & $executable @JopsArguments
        $exitCode = $LASTEXITCODE
    }
    finally {
        Pop-Location
    }
}
finally {
    foreach ($name in $previousEnvironment.Keys) {
        $previousValue = $previousEnvironment[$name]
        if ($null -eq $previousValue) {
            Remove-Item -LiteralPath "Env:$name" -ErrorAction SilentlyContinue
        }
        else {
            Set-Item -LiteralPath "Env:$name" -Value $previousValue
        }
    }
    $plainCredential = $null
    $networkCredential = $null
    $credential = $null
    if (Test-Path -LiteralPath $executable -PathType Leaf) {
        Remove-Item -LiteralPath $executable -ErrorAction SilentlyContinue
    }
}

exit $exitCode
