# Baut ScreenDVR.exe fuer den eigenen Gebrauch in den Projektordner.
#
#   ./scripts/build.ps1            # Version "dev"
#   ./scripts/build.ps1 1.2.3
#
# Die exe landet im Projektordner, weil ScreenDVR config.yaml und den Ordner
# screenshots\ im Arbeitsverzeichnis anlegt: so findet ein Start von hier die
# vorhandenen Aufnahmen. Installer und portable zip baut scripts/build.sh
# (Linux, CI).
param([string]$Version = "dev")
$ErrorActionPreference = "Stop"
Set-Location (Join-Path $PSScriptRoot "..")

# Windows-Versionsfelder sind vier Zahlen; "dev" wird zu 0.0.0.
$numeric = if ($Version -match '^\d+\.\d+\.\d+') { $Matches[0] } else { "0.0.0" }

Push-Location cmd/screen-dvr
try {
    go tool go-winres make --in ../../build/winres.json --out rsrc --arch amd64 `
        --product-version $numeric --file-version $numeric
    if ($LASTEXITCODE) { throw "go-winres fehlgeschlagen" }
} finally { Pop-Location }

$env:GOOS = "windows"; $env:GOARCH = "amd64"; $env:CGO_ENABLED = "0"
go build -trimpath -ldflags "-H=windowsgui -s -w -X screen-dvr/internal/version.Version=$Version" `
    -o ScreenDVR.exe ./cmd/screen-dvr
if ($LASTEXITCODE) { throw "go build fehlgeschlagen" }
Get-Item ScreenDVR.exe | Select-Object Name, Length, LastWriteTime
