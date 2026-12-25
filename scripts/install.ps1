<#
.SYNOPSIS
  Install kite-mcp on Windows dynamically from GitHub Releases (or Go source fallback).
.DESCRIPTION
  Queries the GitHub Releases/Tags API for the requested (or latest) release,
  downloads the matching Windows binary/archive, or falls back to cloning that
  GitHub ref and building with Go. Adds the install dir to User PATH and runs
  `kite-mcp doctor`.
.EXAMPLE
  irm https://raw.githubusercontent.com/bizbox-asia/kite/main/scripts/install.ps1 | iex
#>
param(
  [string]$Version = $(if ($env:KITE_VERSION) { $env:KITE_VERSION } else { 'latest' }),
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
$tmpDir = Join-Path $env:TEMP ("kite-install-" + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Force -Path $tmpDir | Out-Null

$headers = @{ 'Accept' = 'application/vnd.github+json'; 'User-Agent' = 'kite-installer' }
$tagName = $null
$assetUrl = $null

try {
  $apiUrl = if ($Version -eq 'latest') {
    "https://api.github.com/repos/$Repo/releases/latest"
  } else {
    "https://api.github.com/repos/$Repo/releases/tags/$Version"
  }
  try {
    $rel = Invoke-RestMethod -Uri $apiUrl -Headers $headers -ErrorAction Stop
    $tagName = $rel.tag_name
    if ($rel.assets) {
      $match = $rel.assets | Where-Object { $_.name -match "kite-mcp.*windows.*$arch" } | Select-Object -First 1
      if ($match) { $assetUrl = $match.browser_download_url }
    }
  } catch {
    if ($Version -eq 'latest') {
      try {
        $tags = Invoke-RestMethod -Uri "https://api.github.com/repos/$Repo/tags?per_page=1" -Headers $headers -ErrorAction Stop
        if ($tags -and $tags.Count -gt 0) { $tagName = $tags[0].name }
      } catch {}
    }
  }

  $installed = $false
  if (-not $FromSource -and $assetUrl) {
    $assetFile = Join-Path $tmpDir ([IO.Path]::GetFileName($assetUrl))
    Write-Host "Downloading $assetUrl ($tagName)..."
    try {
      Invoke-WebRequest -Uri $assetUrl -OutFile $assetFile -UseBasicParsing -ErrorAction Stop
      if ((Test-Path $assetFile) -and ((Get-Item $assetFile).Length -gt 0)) {
        if ($assetFile -like '*.zip') {
          Expand-Archive -Path $assetFile -DestinationPath $tmpDir -Force
          $extracted = Get-ChildItem -Path $tmpDir -Recurse -Filter 'kite-mcp.exe' | Select-Object -First 1
          if ($extracted) {
            Move-Item -Path $extracted.FullName -Destination $target -Force
            $installed = $true
          }
        } else {
          Move-Item -Path $assetFile -Destination $target -Force
          $installed = $true
        }
      }
    } catch {
      Write-Host "Download failed; falling back to GitHub Go source build..."
    }
  }

  if (-not $installed) {
    if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
      throw "No matching release asset found on GitHub and Go 1.27.5+ is not installed."
    }
    $ref = if ($Version -ne 'latest') { $Version } elseif ($tagName) { $tagName } else { 'main' }
    $srcDir = Join-Path $tmpDir 'src'
    Write-Host "No prebuilt asset for windows/$arch; cloning $Repo ($ref) from GitHub..."
    & git clone --depth 1 --branch $ref "https://github.com/$Repo.git" $srcDir
    if ($LASTEXITCODE -ne 0) { throw "git clone failed with exit code $LASTEXITCODE" }

    $prevCgo = $env:CGO_ENABLED
    $env:CGO_ENABLED = '0'
    Push-Location $srcDir
    try {
      & go build -trimpath -o $target ./cmd/kite-mcp
      if ($LASTEXITCODE -ne 0) { throw "go build failed with exit code $LASTEXITCODE" }
    } finally {
      Pop-Location
      $env:CGO_ENABLED = $prevCgo
    }
  }
} finally {
  if (Test-Path $tmpDir) { Remove-Item -Path $tmpDir -Recurse -Force -ErrorAction SilentlyContinue }
}

$label = if ($tagName) { $tagName } else { $Version }
Write-Host "Installed: $target ($label)"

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
