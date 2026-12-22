[CmdletBinding()]
param(
    [string]$Version = $(if ($env:SON_VERSION) { $env:SON_VERSION } else { 'latest' }),
    [string]$InstallDir = $(if ($env:SON_INSTALL_BIN) { $env:SON_INSTALL_BIN } else { Join-Path $HOME '.local\bin' }),
    [string]$Repo = $(if ($env:SON_REPO) { $env:SON_REPO } else { 'ygrip/son' }),
    [switch]$FromSource,
    [switch]$NoConfigure,
    [switch]$NoProfileUpdate
)

$ErrorActionPreference = 'Stop'

function Get-SonArch {
    $arch = $env:PROCESSOR_ARCHITECTURE
    if ($env:PROCESSOR_ARCHITEW6432) {
        $arch = $env:PROCESSOR_ARCHITEW6432
    }
    switch ($arch.ToUpperInvariant()) {
        'AMD64' { return 'amd64' }
        'ARM64' { return 'arm64' }
        default { throw "Unsupported Windows architecture: $arch" }
    }
}

New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
$targetExe = Join-Path $InstallDir 'son.exe'

if ($FromSource) {
    if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
        throw 'Go 1.25 or newer is required for -FromSource. Install Go, or rerun without -FromSource to install a prebuilt release binary.'
    }
    if (-not $PSScriptRoot) {
        throw '-FromSource must be run from a cloned repository checkout.'
    }
    $root = Split-Path -Parent $PSScriptRoot
    Push-Location $root
    try {
        go build -trimpath -ldflags='-s -w' -o $targetExe ./cmd/son
        if ($LASTEXITCODE -ne 0) { throw "go build failed with exit code $LASTEXITCODE" }
    }
    finally {
        Pop-Location
    }
} else {
    $arch = Get-SonArch
    $asset = "son-windows-$arch.exe"
    if ($Version -eq 'latest') {
        $baseUrl = "https://github.com/$Repo/releases/latest/download"
    } else {
        if (-not $Version.StartsWith('v')) { $Version = "v$Version" }
        $baseUrl = "https://github.com/$Repo/releases/download/$Version"
    }

    $tmpDir = Join-Path ([System.IO.Path]::GetTempPath()) ("son-install-" + [System.Guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Force -Path $tmpDir | Out-Null
    try {
        $tmpBin = Join-Path $tmpDir $asset
        $tmpSums = Join-Path $tmpDir 'checksums.txt'

        Write-Host "Downloading $asset ($Version)..."
        Invoke-WebRequest -UseBasicParsing -Uri "$baseUrl/$asset" -OutFile $tmpBin
        Invoke-WebRequest -UseBasicParsing -Uri "$baseUrl/checksums.txt" -OutFile $tmpSums

        $expectedLine = Get-Content -Path $tmpSums | Where-Object { $_ -match "\s+$([regex]::Escape($asset))$" } | Select-Object -First 1
        if (-not $expectedLine) {
            throw "Checksum entry for $asset not found in checksums.txt"
        }
        $expectedHash = ($expectedLine -split '\s+')[0].ToLowerInvariant()
        $actualHash = (Get-FileHash -Path $tmpBin -Algorithm SHA256).Hash.ToLowerInvariant()
        if ($actualHash -ne $expectedHash) {
            throw "Checksum mismatch for $asset (expected $expectedHash, got $actualHash)"
        }

        Move-Item -Force -Path $tmpBin -Destination $targetExe
    }
    finally {
        Remove-Item -Recurse -Force -Path $tmpDir -ErrorAction SilentlyContinue
    }
}

$env:Path = "$InstallDir;$env:Path"
if (-not $NoProfileUpdate) {
    $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
    $entries = @()
    if (-not [string]::IsNullOrWhiteSpace($userPath)) {
        $entries = $userPath -split ';' | Where-Object { -not [string]::IsNullOrWhiteSpace($_) }
    }
    if ($entries -notcontains $InstallDir) {
        $newPath = if ($entries.Count -gt 0) { "$InstallDir;$userPath" } else { $InstallDir }
        [Environment]::SetEnvironmentVariable('Path', $newPath, 'User')
    }
}

if (-not (Get-Command sonar-scanner -ErrorAction SilentlyContinue)) {
    Write-Warning 'SonarScanner is not installed. Generic projects cannot scan until it is available; Maven and Gradle projects can still use their build runners.'
    Write-Warning 'Install the official SonarScanner CLI, add its bin directory to PATH, then verify: sonar-scanner -h'
    Write-Warning 'https://docs.sonarsource.com/sonarqube-server/analyzing-source-code/scanners/sonarscanner/'
}

if (-not $NoConfigure) {
    try {
        & $targetExe mcp install --client auto
        if ($LASTEXITCODE -ne 0) { throw "exit code $LASTEXITCODE" }
    } catch {
        Write-Warning 'Son could not configure an MCP client automatically. Run: son mcp install --client auto'
    }

    try {
        & $targetExe skill install
        if ($LASTEXITCODE -ne 0) { throw "exit code $LASTEXITCODE" }
    } catch {
        Write-Warning 'Son could not install its agent skill. Run: son skill install'
    }
}

$installedVersion = & $targetExe version
Write-Host "Installed son $installedVersion to $targetExe"
Write-Host ''
Write-Host 'Next steps:'
Write-Host '  1. Restart PowerShell (or add the install directory to PATH for this session).'
Write-Host '  2. Configure an organization: son org setup work'
Write-Host '     (or set SONAR_HOST_URL and SONAR_TOKEN)'
Write-Host '  3. Verify setup in a repo:    son doctor'
