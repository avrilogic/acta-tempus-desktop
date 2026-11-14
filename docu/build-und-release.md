# Bauen und veröffentlichen

## Kurz

| Was | Befehl |
| --- | --- |
| Lokal (Windows) | `./scripts/build.ps1 [version]`: `ScreenDVR.exe` im Projektordner |
| Lokal (Linux) | `scripts/build.sh 1.2.3`: Installer, portable zip und Prüfsummen in `dist/` |
| Veröffentlichen | Tag `vX.Y.Z` pushen oder in Gitea ein Release mit diesem Tag anlegen; den Rest erledigt der Release-Workflow |
| Icons neu zeichnen | `go run ./tools/genicons` (schreibt nach `assets/`) |

## Warum Linux die Windows-Datei bauen kann

ScreenDVR läuft nur unter Windows (`build/app.manifest`, `internal/winapi`),
lässt sich aber **ohne mingw** von Linux aus übersetzen: `modernc.org/sqlite`
ist reines Go, und Gio kommt für das Windows-Ziel ohne C-Abhängigkeiten aus.
Deshalb `CGO_ENABLED=0`. Den Installer baut `makensis` (Paket `nsis`), das es
auch für Linux gibt.

## Was in die exe kommt

Icon, Manifest und Versionsinfo beschreibt `build/winres.json`. Die Build-Skripte
erzeugen daraus mit [go-winres](https://github.com/tc-hib/go-winres) die Datei
`cmd/screen-dvr/rsrc_windows_amd64.syso`, die `go build` automatisch mitlinkt.
go-winres steht als Tool in `go.mod` (`go tool go-winres`), braucht also keine
eigene Installation. Die `.syso` ist eine Build-Ausgabe und steht nicht im Repo.

Ein einfaches `go build ./cmd/screen-dvr` ohne die Skripte funktioniert auch,
nur fehlen der exe dann Icon, Manifest und Versionsinfo.

Weitere Schalter:

- `-H=windowsgui` unterdrückt das Konsolenfenster.
- `-s -w` lassen die Debug-Symbole weg (rund ein Drittel kleiner).
- `-trimpath` hält Pfade der Build-Maschine aus der exe.
- `-X screen-dvr/internal/version.Version=…` setzt die Version, die die
  Seitenleiste unter dem Namen zeigt.

## Icons

`tools/genicons` zeichnet das Logo (Ring gegen den Uhrzeigersinn um einen roten
Aufnahmepunkt) aus einer Handvoll Formen und schreibt:

| Datei | Wofür |
| --- | --- |
| `assets/logo.svg`, `assets/logo-256.png` | README |
| `assets/app.ico` | exe, Fenster, Installer (16 bis 256 px) |
| `assets/tray-recording.ico`, `assets/tray-paused.ico` | Infobereich, eingebettet über `assets/assets.go` |

Bis 32 px zeichnet es eine kräftigere Variante, damit der Ring auch bei 16 px
erkennbar bleibt. Die Tray-Icons bestehen nur aus dieser Variante, weil Windows
sie in Systemgröße lädt (32 bis 64 px) und dann auf 16 bis 32 px verkleinert.

## Der Installer

`build/installer.nsi` installiert pro Benutzer nach
`%LOCALAPPDATA%\Programs\ScreenDVR`, ohne Adminrechte. ScreenDVR legt
`config.yaml` und `screenshots\` im Arbeitsverzeichnis an; jede Verknüpfung
(Startmenü, optional Desktop und Autostart) startet deshalb im
Installationsordner. Läuft ScreenDVR beim Installieren oder Deinstallieren noch,
erkennt der Installer das an derselben Mutex, mit der sich die App gegen einen
zweiten Start sperrt, und bittet ums Beenden.

Das Deinstallationsprogramm entfernt Programm, Verknüpfungen und
Registry-Einträge. Aufnahmen und Einstellungen löscht es nur auf Nachfrage,
still (`/S`) nie.

## Was die CI tut

`.gitea/workflows/ci.yml` bei **jedem Push**: `gofmt`, `go vet` und ein
vollständiger Windows-Build. Alle drei blockierend. `vet` läuft ausdrücklich mit
`GOOS=windows`: ein Linux-Lauf würde an den Windows-eigenen Aufrufen scheitern
und nichts beweisen.

`.gitea/workflows/release.yml` bei einem **Tag `v*`**: installiert Go, `nsis`
und `zip`, ruft `scripts/build.sh <version>` auf und hängt Installer, portable
zip und `SHA256SUMS.txt` an das Release zum Tag. Gibt es noch kein Release (etwa
weil nur ein Tag gepusht wurde), legt der Workflow eines an. Ein zweiter Lauf
ersetzt vorhandene Anhänge, statt sie zu verdoppeln. Von Hand gestartet baut er
nur und legt die Dateien als Artefakt ab.

Go wird im Job installiert; das Runner-Image `node:22` bringt keines mit. Die
Version ist in beiden Workflows als `GO_VERSION` festgeschrieben.
