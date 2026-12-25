<#
.SYNOPSIS
  Install kite-mcp on Windows.
.DESCRIPTION
  Downloads the latest prebuilt kite-mcp binary from GitHub Releases or falls
  back to building from local/cloned Go source, adds the install directory to
  the user PATH, and runs `kite-mcp doctor`.
.EXAMPLE
  irm https://raw.githubusercontent.com/bizbox-asia/kite/main/scripts/install.ps1 | iex
#>
param(
  [string]$InstallDir = $(if ($env:KITE_INSTALL_DIR) { $env:KITE_INSTALL_DIR } else { Join-Path $env:USERPROFILE '.local\bin' }),
  [switch]$NoDoctor,
  [switch]$NoPath,
  [switch]$FromSource
)

$ErrorActionPreference = 'Stop'
$Repo = if ($env:KITE_REPO) { $env:KITE_REPO } else { 'bizbox-asia/kite' }

$arch = switch ($env:PROCESSOR_ARCHITECTURE) {
  'ARM64' { 'arm64' }
  default { 'amd64' }
}

New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
$target = Join-Path $InstallDir 'kite-mcp.exe'
$installed = $false

if (-not $FromSource) {
  $assetUrl = "https://github.com/$Repo/releases/latest/download/kite-mcp-windows-$arch.exe"
  $tmpBin = Join-Path $env:TEMP ("kite-mcp-" + [guid]::NewGuid().ToString('N') + '.exe')
  Write-Host "Downloading kite-mcp (windows/$arch) from GitHub Releases..."
  try {
    Invoke-WebRequest -Uri $assetUrl -OutFile $tmpBin -UseBasicParsing -ErrorAction Stop
    if ((Test-Path $tmpBin) -and ((Get-Item $tmpBin).Length -gt 0)) {
      Move-Item -Path $tmpBin -Destination $target -Force
      $installed = $true
    }
  } catch {
    if (Test-Path $tmpBin) { Remove-Item -Path $tmpBin -Force -ErrorAction SilentlyContinue }
    Write-Host "Release binary not found; falling back to Go build..."
  }
}

if (-not $installed) {
  if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    throw "Go 1.27.5+ is required when no prebuilt release binary is available."
  }
  $prevCgo = $env:CGO_ENABLED
  $env:CGO_ENABLED = '0'
  try {
    if ((Test-Path 'go.mod') -and (Test-Path 'cmd\kite-mcp')) {
      Write-Host "Building kite-mcp from local source..."
      & go build -trimpath -o $target ./cmd/kite-mcp
      if ($LASTEXITCODE -ne 0) { throw "go build failed with exit code $LASTEXITCODE" }
    } else {
      $tmpSrc = Join-Path $env:TEMP ("kite-src-" + [guid]::NewGuid().ToString('N'))
      Write-Host "Cloning https://github.com/$Repo.git and building kite-mcp..."
      & git clone --depth 1 "https://github.com/$Repo.git" $tmpSrc
      if ($LASTEXITCODE -ne 0) { throw "git clone failed with exit code $LASTEXITCODE" }
      try {
        Push-Location $tmpSrc
        & go build -trimpath -o $target ./cmd/kite-mcp
        if ($LASTEXITCODE -ne 0) { throw "go build failed with exit code $LASTEXITCODE" }
      } finally {
        Pop-Location
        Remove-Item -Path $tmpSrc -Recurse -Force -ErrorAction SilentlyContinue
      }
    }
  } finally {
    $env:CGO_ENABLED = $prevCgo
  }
}

Write-Host "Installed: $target"

if (-not $NoPath) {
  $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
  $parts = if ($userPath) { $userPath -split ';' | Where-Object { $_ -ne '' } } else { @() }
  if ($parts -notcontains $InstallDir) {
    $newPath = ($parts + $InstallDir) -join ';'
    [Environment]::SetEnvironmentVariable('Path', $newPath, 'User')
    $env:Path = "$InstallDir;$env:Path"
    Write-Host "Added $InstallDir to User PATH (restart terminal if needed)."
  }
}

if (-not $NoDoctor) {
  Write-Host "`nRunning kite-mcp doctor..."
  & $target doctor
}
