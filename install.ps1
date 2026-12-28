# Installs or updates apish on Windows, without admin rights:
#
#   irm https://raw.githubusercontent.com/PsydoV2/Apish/main/install.ps1 | iex
#
# Optional environment variables:
#   APISH_VERSION         version to install, e.g. 0.1.0 (default: latest)
#   APISH_INSTALL_DIR     target directory (default: %LOCALAPPDATA%\Programs\apish)
#   APISH_NO_MODIFY_PATH  set to 1 to leave PATH alone

# In a script block, so that no setting or variable leaks into the session.
& {
    $ErrorActionPreference = "Stop"
    $ProgressPreference = "SilentlyContinue" # the progress bar slows downloads down a lot
    [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

    $releases = "https://github.com/PsydoV2/Apish/releases"
    $dir = if ($env:APISH_INSTALL_DIR) { $env:APISH_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA "Programs\apish" }
    $base = if ($env:APISH_VERSION) { "$releases/download/v" + $env:APISH_VERSION.TrimStart("v") } else { "$releases/latest/download" }

    # PROCESSOR_ARCHITEW6432 is set if this is a 32-bit or emulated PowerShell.
    $cpu = if ($env:PROCESSOR_ARCHITEW6432) { $env:PROCESSOR_ARCHITEW6432 } else { $env:PROCESSOR_ARCHITECTURE }
    $arch = switch ($cpu) {
        "AMD64" { "amd64" }
        "ARM64" { "arm64" }
        default { throw "Unsupported architecture: $cpu" }
    }

    $tmp = Join-Path ([IO.Path]::GetTempPath()) ("apish-" + [Guid]::NewGuid())
    New-Item -ItemType Directory $tmp | Out-Null
    try {
        # The checksum file also tells the name, and thereby the version, of the archive.
        $sums = Join-Path $tmp "checksums.txt"
        Invoke-WebRequest "$base/checksums.txt" -OutFile $sums -UseBasicParsing
        $line = Get-Content $sums | Where-Object { $_ -like "*_windows_$arch.zip" } | Select-Object -First 1
        if (-not $line) { throw "No build for windows/$arch" }
        $want, $file = -split $line

        Write-Host "Downloading $file ..."
        $zip = Join-Path $tmp $file
        Invoke-WebRequest "$base/$file" -OutFile $zip -UseBasicParsing
        if ((Get-FileHash $zip -Algorithm SHA256).Hash -ne $want) { throw "Checksum of $file does not match" }
        Expand-Archive $zip $tmp

        New-Item -ItemType Directory -Force $dir | Out-Null
        $exe = Join-Path $dir "apish.exe"
        try {
            Copy-Item (Join-Path $tmp "apish.exe") $exe -Force
        } catch {
            throw "Cannot write $exe. If apish is running, close it and try again. ($_)"
        }
    } finally {
        Remove-Item $tmp -Recurse -Force
    }
    Write-Host "Installed to $exe"

    if ($env:APISH_NO_MODIFY_PATH -ne "1") {
        $path = [Environment]::GetEnvironmentVariable("PATH", "User")
        if (($path -split ";") -notcontains $dir) {
            $new = (@($path -split ";" | Where-Object { $_ }) + $dir) -join ";"
            [Environment]::SetEnvironmentVariable("PATH", $new, "User")
            Write-Host "Added $dir to your PATH. Other open terminals need a restart."
        }
        if (($env:PATH -split ";") -notcontains $dir) { $env:PATH += ";$dir" }
        Write-Host "Run: apish"
    }
}
