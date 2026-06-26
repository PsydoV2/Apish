$ErrorActionPreference = "Stop"

$Repo = "PsydoV2/Apish"
$Binary = "apish"

# Detect arch
$Arch = if ([System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture -eq "Arm64") { "arm64" } else { "amd64" }

# Get latest release version
$Release = Invoke-RestMethod "https://api.github.com/repos/$Repo/releases/latest"
$Version = $Release.tag_name
$VersionNum = $Version.TrimStart("v")

$ZipName = "${Binary}_${VersionNum}_windows_${Arch}.zip"
$Url = "https://github.com/$Repo/releases/download/$Version/$ZipName"

Write-Host "Installing apish $Version for windows/$Arch..."

$Tmp = Join-Path $env:TEMP "apish_install"
New-Item -ItemType Directory -Force -Path $Tmp | Out-Null

$ZipPath = Join-Path $Tmp $ZipName
Invoke-WebRequest -Uri $Url -OutFile $ZipPath -UseBasicParsing
Expand-Archive -Path $ZipPath -DestinationPath $Tmp -Force

# Install to %LOCALAPPDATA%\apish — no admin rights needed
$InstallDir = Join-Path $env:LOCALAPPDATA "apish"
New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
Copy-Item (Join-Path $Tmp "$Binary.exe") (Join-Path $InstallDir "$Binary.exe") -Force

# Add to user PATH if not already there
$UserPath = [Environment]::GetEnvironmentVariable("PATH", "User")
if ($UserPath -notlike "*$InstallDir*") {
    [Environment]::SetEnvironmentVariable("PATH", "$UserPath;$InstallDir", "User")
    Write-Host ""
    Write-Host "Added $InstallDir to your PATH."
    Write-Host "Restart your terminal, then run: apish"
} else {
    Write-Host ""
    Write-Host "apish $Version installed successfully."
    Write-Host "Run: apish"
}

Remove-Item -Recurse -Force $Tmp
