# Builds claimtag from this checkout and installs the three programs.
# Windows 10 version 1803 or newer. Needs Go 1.27.5 or newer; an older Go, from
# 1.21 on, fetches that version by itself. Asks for no admin rights.
#
#   powershell -ExecutionPolicy Bypass -File scripts\install.ps1
#   powershell -ExecutionPolicy Bypass -File scripts\install.ps1 -Prefix D:\tools\claimtag
param(
    [string]$Prefix = (Join-Path $env:LOCALAPPDATA 'Programs\claimtag')
)
$ErrorActionPreference = 'Stop'

if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    Write-Error 'Go is needed to build claimtag: 1.27.5 or newer, or an older one from 1.21 on, which fetches that version by itself. https://go.dev/dl/'
    exit 1
}

$repo = Split-Path -Parent $PSScriptRoot
New-Item -ItemType Directory -Force -Path $Prefix | Out-Null
Push-Location $repo
try {
    go build -trimpath -ldflags '-s -w' -o "$Prefix\" ./cmd/...
    if ($LASTEXITCODE -ne 0) { throw 'the build failed' }
}
finally {
    Pop-Location
}
Write-Host "Installed claimtag.exe, claimtagd.exe and claimtag-host.exe into $Prefix"

# Put the folder on your own PATH (not the machine's), if it is not there yet.
$userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
if (-not $userPath) { $userPath = '' }
if (($userPath -split ';') -notcontains $Prefix) {
    [Environment]::SetEnvironmentVariable('Path', ($userPath.TrimEnd(';') + ';' + $Prefix).TrimStart(';'), 'User')
    Write-Host "Added $Prefix to your PATH. Open a new terminal for it to take effect."
}

Write-Host ''
Write-Host 'Next:'
Write-Host '  claimtag service install     start the vault each time you sign in'
Write-Host '  claimtag init                create the vault and set its passphrase'
Write-Host '  claimtag add NAME            store a secret (the value is asked for, hidden)'
