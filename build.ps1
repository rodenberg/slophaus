# Builds Slophaus on Windows and installs it for the current user, replacing
# any copy already installed.
#
#   .\build.ps1                 build and install (x64, or ARM64 on an ARM PC)
#   .\build.ps1 -Arch arm64     build for a given architecture
#   .\build.ps1 -NoInstall      only build bin\windows\slophaus.exe
#   .\build.ps1 -Installer      also make bin\slophaus-<arch>-installer.exe (needs NSIS)
#
# If scripts are blocked, run it once with:
#   powershell -ExecutionPolicy Bypass -File .\build.ps1

param(
    [ValidateSet("amd64", "arm64")]
    [string]$Arch = $(if ($env:PROCESSOR_ARCHITECTURE -eq "ARM64") { "arm64" } else { "amd64" }),
    [switch]$NoInstall,
    [switch]$Installer
)

$ErrorActionPreference = "Stop"
$Root = $PSScriptRoot
$InstallDir = Join-Path $env:LOCALAPPDATA "Programs\Slophaus"

function Require($Tool, $Hint) {
    if (-not (Get-Command $Tool -ErrorAction SilentlyContinue)) {
        Write-Error "$Tool is not installed. $Hint"
    }
}

function Run($File, [string[]]$Arguments) {
    & $File @Arguments
    if ($LASTEXITCODE -ne 0) {
        throw "$File $($Arguments -join ' ') failed with exit code $LASTEXITCODE"
    }
}

Require "go" "Install Go from https://go.dev/dl/ or with: winget install GoLang.Go"
Require "npm" "Install Node.js from https://nodejs.org/ or with: winget install OpenJS.NodeJS.LTS"
Require "wails3" "Install it with: go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0"
Require "git" "Slophaus runs your installed Git. Install it with: winget install Git.Git"
if ($Installer) {
    Require "makensis" "Install NSIS with: winget install NSIS.NSIS (then reopen the terminal)"
}

Set-Location $Root

Write-Host "Building the frontend..."
Push-Location frontend
if (-not (Test-Path node_modules)) {
    Run "npm" @("ci")
}
Run "npx" @("ng", "build")
Pop-Location

Write-Host "Adding the icon, manifest and version information..."
$Syso = Join-Path $Root "wails_windows_$Arch.syso"
Push-Location build
Run "wails3" @("generate", "syso", "-arch", $Arch, "-icon", "windows/icon.ico", "-manifest", "windows/wails.exe.manifest",
    "-info", "windows/info.json", "-out", $Syso)
Pop-Location

Write-Host "Building slophaus.exe for $Arch..."
New-Item -ItemType Directory -Force -Path "bin\windows" | Out-Null
$env:GOOS = "windows"
$env:GOARCH = $Arch
$env:CGO_ENABLED = "0"
try {
    Run "go" @("build", "-tags", "production", "-trimpath", "-buildvcs=false", "-ldflags=-w -s -H windowsgui",
        "-o", "bin\windows\slophaus.exe", ".")
}
finally {
    Remove-Item $Syso -ErrorAction SilentlyContinue
    Remove-Item Env:GOOS, Env:GOARCH, Env:CGO_ENABLED -ErrorAction SilentlyContinue
}
Write-Host "Built: $Root\bin\windows\slophaus.exe"

if ($Installer) {
    Write-Host "Making the installer..."
    Run "wails3" @("generate", "webview2bootstrapper", "-dir", (Join-Path $Root "build\windows\nsis"))
    $ArchFlag = if ($Arch -eq "arm64") { "ARM64" } else { "AMD64" }
    Push-Location build\windows\nsis
    Run "makensis" @("-DARG_WAILS_${ArchFlag}_BINARY=$Root\bin\windows\slophaus.exe", "project.nsi")
    Pop-Location
    Write-Host "Built: $Root\bin\slophaus-$Arch-installer.exe"
}

if ($NoInstall) {
    return
}

Write-Host "Installing to $InstallDir..."
if (Get-Process -Name slophaus -ErrorAction SilentlyContinue | Where-Object { $_.Path -like "$InstallDir*" }) {
    Write-Error "Slophaus is running. Close it, then run this script again."
}
New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
Copy-Item -Force "bin\windows\slophaus.exe" (Join-Path $InstallDir "slophaus.exe")

# A Start menu shortcut, like the installer makes.
$StartMenu = Join-Path $env:APPDATA "Microsoft\Windows\Start Menu\Programs"
$Shell = New-Object -ComObject WScript.Shell
$Shortcut = $Shell.CreateShortcut((Join-Path $StartMenu "Slophaus.lnk"))
$Shortcut.TargetPath = Join-Path $InstallDir "slophaus.exe"
$Shortcut.WorkingDirectory = $InstallDir
$Shortcut.Save()

Write-Host "Done: $InstallDir\slophaus.exe (also in the Start menu)"
