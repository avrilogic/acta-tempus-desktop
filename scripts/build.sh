#!/usr/bin/env bash
# Baut ScreenDVR fuer Windows von Linux aus und legt alles in dist/ ab:
#
#   dist/ScreenDVR-Setup-<version>.exe      Installer (NSIS)
#   dist/ScreenDVR-Portable-<version>.zip   Ordner ScreenDVR/ mit der exe
#   dist/SHA256SUMS.txt
#
# Aufruf:  scripts/build.sh 1.2.3
# Braucht: go, zip, makensis   (Debian/Ubuntu: apt-get install nsis zip)
#
# Kein cgo noetig: modernc.org/sqlite ist reines Go, und Gio kommt fuer das
# Windows-Ziel ohne C-Abhaengigkeiten aus. Deshalb genuegt Linux ohne mingw.
set -euo pipefail

version="${1:-0.0.0-dev}"
# Windows-Versionsfelder sind vier Zahlen: 1.2.3-rc1 -> 1.2.3.0
numeric="${version%%[-+]*}"
case "$numeric" in
  *.*.*) ;;
  *) echo "Version muss mit X.Y.Z beginnen: $version" >&2; exit 1 ;;
esac

cd "$(dirname "$0")/.."
rm -rf dist
mkdir -p dist/portable/ScreenDVR

# Icon, Manifest und Versionsinfo als .syso neben main.go; go build linkt sie mit.
(cd cmd/screen-dvr && go tool go-winres make \
  --in ../../build/winres.json --out rsrc --arch amd64 \
  --product-version "$numeric" --file-version "$numeric")

# -H=windowsgui: kein Konsolenfenster. -s -w: ohne Debug-Symbole.
# -trimpath: keine Pfade der Build-Maschine in der exe.
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath \
  -ldflags "-H=windowsgui -s -w -X screen-dvr/internal/version.Version=${version}" \
  -o dist/ScreenDVR.exe ./cmd/screen-dvr

cp dist/ScreenDVR.exe dist/portable/ScreenDVR/
(cd dist/portable && zip -q -9 -r "../ScreenDVR-Portable-${version}.zip" ScreenDVR)

makensis -V2 -INPUTCHARSET UTF8 \
  -DVERSION="$version" -DVERSION4="${numeric}.0" \
  -DEXE="$PWD/dist/ScreenDVR.exe" \
  -DOUTFILE="$PWD/dist/ScreenDVR-Setup-${version}.exe" \
  build/installer.nsi

rm -rf dist/portable dist/ScreenDVR.exe
(cd dist && sha256sum ScreenDVR-* > SHA256SUMS.txt && ls -lh && cat SHA256SUMS.txt)
