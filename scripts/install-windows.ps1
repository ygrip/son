[CmdletBinding()]
param([switch]$NoProfileUpdate)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$envDirectory = Join-Path $HOME '.son'
$envFile = Join-Path $envDirectory 'env.ps1'

if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    throw 'Go 1.25 or newer is required. Install Go, then rerun this script.'
}

$goBin = go env GOBIN
if ([string]::IsNullOrWhiteSpace($goBin)) { $goBin = Join-Path (go env GOPATH) 'bin' }
$env:Path = "$goBin;$env:Path"

if (-not (Get-Command sonar-scanner -ErrorAction SilentlyContinue)) {
    Write-Warning 'SonarScanner is not installed. Generic projects cannot scan until it is available; Maven and Gradle projects can still use their build runners.'
    Write-Warning 'Install the official SonarScanner CLI, add its bin directory to PATH, then verify: sonar-scanner -h'
    Write-Warning 'https://docs.sonarsource.com/sonarqube-server/analyzing-source-code/scanners/sonarscanner/'
}

if (Test-Path $envFile) {
    . $envFile
}

function Read-RequiredValue([string]$Name, [switch]$Secret) {
    $existing = [Environment]::GetEnvironmentVariable($Name, 'Process')
    if (-not [string]::IsNullOrWhiteSpace($existing)) { return $existing }
    if ($Secret) {
        $secure = Read-Host -Prompt $Name -AsSecureString
        $pointer = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($secure)
        try { $value = [Runtime.InteropServices.Marshal]::PtrToStringBSTR($pointer) }
        finally { [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($pointer) }
    } else {
        $value = Read-Host -Prompt $Name
    }
    if ([string]::IsNullOrWhiteSpace($value)) { throw "$Name is required." }
    return $value
}

$hostUrl = Read-RequiredValue 'SONAR_HOST_URL'
$token = Read-RequiredValue 'SONAR_TOKEN' -Secret
$organization = [Environment]::GetEnvironmentVariable('SONAR_ORGANIZATION', 'Process')
if ($hostUrl.TrimEnd('/') -in @('https://sonarcloud.io', 'https://sonarqube.us')) {
    if ([string]::IsNullOrWhiteSpace($organization)) { $organization = Read-RequiredValue 'SONAR_ORGANIZATION' }
}

New-Item -ItemType Directory -Force -Path $envDirectory | Out-Null
function Quote-PowerShell([string]$Value) { return $Value.Replace("'", "''") }
$lines = @(
    "`$env:SONAR_HOST_URL = '$(Quote-PowerShell $hostUrl)'",
    "`$env:SONAR_TOKEN = '$(Quote-PowerShell $token)'",
    "`$env:Path = '$(Quote-PowerShell $goBin);' + `$env:Path"
)
if (-not [string]::IsNullOrWhiteSpace($organization)) {
    $lines += "`$env:SONAR_ORGANIZATION = '$(Quote-PowerShell $organization)'"
}
Set-Content -Path $envFile -Value $lines -Encoding utf8 -NoNewline

# Persist for future terminals without exposing values in terminal output.
[Environment]::SetEnvironmentVariable('SONAR_HOST_URL', $hostUrl, 'User')
[Environment]::SetEnvironmentVariable('SONAR_TOKEN', $token, 'User')
if (-not [string]::IsNullOrWhiteSpace($organization)) {
    [Environment]::SetEnvironmentVariable('SONAR_ORGANIZATION', $organization, 'User')
}
$userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
if (($userPath -split ';') -notcontains $goBin) {
    [Environment]::SetEnvironmentVariable('Path', "$goBin;$userPath", 'User')
}

if (-not $NoProfileUpdate) {
    $profileDirectory = Split-Path -Parent $PROFILE.CurrentUserAllHosts
    New-Item -ItemType Directory -Force -Path $profileDirectory | Out-Null
    $sourceLine = ". '$envFile'"
    if (-not (Test-Path $PROFILE.CurrentUserAllHosts)) { New-Item -ItemType File -Path $PROFILE.CurrentUserAllHosts | Out-Null }
    if (-not (Select-String -LiteralPath $PROFILE.CurrentUserAllHosts -SimpleMatch $sourceLine -Quiet)) {
        Add-Content -LiteralPath $PROFILE.CurrentUserAllHosts -Value "`n# Son configuration`n$sourceLine"
    }
}

Push-Location $root
try { go install ./cmd/son }
finally { Pop-Location }

try {
    & (Join-Path $goBin 'son.exe') mcp install --client auto
} catch {
    Write-Warning 'Son could not configure an MCP client automatically. Run: son mcp install --client auto'
}

try {
    & (Join-Path $goBin 'son.exe') skill install
    if ($LASTEXITCODE -ne 0) { throw "exit code $LASTEXITCODE" }
} catch {
    Write-Warning 'Son could not install its agent skill. Run: son skill install'
}

Write-Host "Installed son in $goBin"
Write-Host "Run in current PowerShell: . '$envFile'; son doctor"
Write-Host 'Restart PowerShell to load persisted Son environment variables and PATH.'
