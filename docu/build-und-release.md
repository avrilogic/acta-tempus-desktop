# Bauen und veröffentlichen

## Kurz

| Was | Befehl |
| --- | --- |
| Lokal (Windows) | `./scripts/build.ps1 [version]`: `ActaTempusDVR.exe` im Projektordner |
| Lokal (Linux) | `scripts/build.sh 1.2.3`: Installer, portable zip und Prüfsummen in `dist/` |
| Nur die Oberfläche | `scripts/webui.sh`: baut `webui/` und legt sie nach `internal/webui/dist` |
| Veröffentlichen | Tag `vX.Y.Z` pushen oder in Gitea ein Release mit diesem Tag anlegen; den Rest erledigt der Release-Workflow |
| Icons neu zeichnen | `go run ./tools/genicons` (schreibt nach `assets/`) |

## Warum Linux die Windows-Datei bauen kann

Das Programm läuft nur unter Windows (`build/app.manifest`, `internal/winapi`),
lässt sich aber **ohne mingw** von Linux aus übersetzen: `modernc.org/sqlite`
ist reines Go, und Wails 3 spricht unter Windows ohne C mit WebView2. Das
Kommando `wails3` braucht es nicht, weil es keine generierten Bindings gibt.
Deshalb `CGO_ENABLED=0`. Den Installer baut `makensis` (Paket `nsis`), das es
auch für Linux gibt.

## An der Oberfläche arbeiten

```bash
go run ./cmd/dvr-dev -dir dev-data -demo -fake   # http://127.0.0.1:8830
cd webui && npm run dev                          # leitet /api/ dorthin weiter
```

`dvr-dev` nimmt nichts auf. `-demo` füllt eine leere Datenbank mit zwei Wochen
erfundener Arbeit (mit `-fake` bis vorgestern gebucht, damit es Vorschläge gibt), `-fake` bildet ActaTempus nach (Schlüssel `atk_test`).
`http://127.0.0.1:8830/api/dev?down=1` kappt dabei die Verbindung, `?clock=1`
erfasst die Arbeitszeit mit der Stempeluhr, ohne Angaben ist alles wie am Anfang.

Das Anmelden geht mit `-fake` auch: erst *Trennen*, dann *Mit ActaTempus anmelden*;
das nachgebildete ActaTempus erlaubt es sofort. `/api/dev?refuse=1` lehnt ab,
`?old=1` kennt das Anmelden nicht, `?forget=1` beendet, was angemeldet ist. Mit
`-browser=false` öffnet `dvr-dev` keinen Browser, die Oberfläche zeigt dann die
Adresse.

`/api/dev?ask=2026-12-27` fragt wie ein Agent nach einem Tag und zeigt die Antwort.
Vorher in den Einstellungen *Agenten dürfen meinen Tag lesen* einschalten.

Der Server hört nur auf 127.0.0.1 und gehört nicht ins Release. Prüfen: `npm run
check` und `npm test` in `webui/`, `go test ./...`.

## Was in die exe kommt

Die gebaute Oberfläche aus `internal/webui/dist`. Im Repo liegt dort nur
`.gitkeep`; ohne gebaute Oberfläche übersetzt Go trotzdem, das Fenster meldet dann,
dass sie fehlt.

Icon, Manifest und Versionsinfo beschreibt `build/winres.json`. Die Build-Skripte
erzeugen daraus mit [go-winres](https://github.com/tc-hib/go-winres) die Datei
`cmd/screen-dvr/rsrc_windows_amd64.syso`, die `go build` automatisch mitlinkt.
go-winres steht als Tool in `go.mod` (`go tool go-winres`), braucht also keine
eigene Installation. Die `.syso` ist eine Build-Ausgabe und steht nicht im Repo.

Ein einfaches `go build ./cmd/screen-dvr` ohne die Skripte funktioniert auch,
nur fehlen der exe dann Icon, Manifest und Versionsinfo.

Weitere Schalter:

- `-tags production` baut Wails ohne Entwicklerwerkzeuge.
- `-H=windowsgui` unterdrückt das Konsolenfenster.
- `-s -w` lassen die Debug-Symbole weg (rund ein Drittel kleiner).
- `-trimpath` hält Pfade der Build-Maschine aus der exe.
- `-X screen-dvr/internal/version.Version=…` setzt die Version, die die
  Einstellungen unter der Überschrift zeigen.

## Icons

`tools/genicons` zeichnet das Logo (Ring gegen den Uhrzeigersinn um einen roten
Aufnahmepunkt, auf dem Blau von ActaTempus) aus einer Handvoll Formen und schreibt:

| Datei | Wofür |
| --- | --- |
| `assets/logo.svg`, `assets/logo-256.png` | README |
| `webui/static/favicon.svg` | Seitenleiste |
| `assets/app.ico` | exe, Fenster, Installer (16 bis 256 px) |
| `assets/tray-recording.ico`, `assets/tray-paused.ico` | Infobereich, eingebettet über `assets/assets.go` |

Bis 32 px zeichnet es eine kräftigere Variante, damit der Ring auch bei 16 px
erkennbar bleibt. Die Tray-Icons bestehen nur aus dieser Variante, weil Windows
sie in Systemgröße lädt (32 bis 64 px) und dann auf 16 bis 32 px verkleinert.

## Der Installer

`build/installer.nsi` installiert pro Benutzer nach
`%LOCALAPPDATA%\Programs\ActaTempus Desktop`, ohne Adminrechte. `config.yaml`,
`screenshots\` und `webview\` liegen neben der exe. Läuft das Programm noch,
erkennt der Installer das an derselben Mutex, mit der es sich gegen einen zweiten
Start sperrt, und bittet ums Beenden.

**Umstieg von ScreenDVR und ActaTempus DVR:** Die Registry-Schlüssel und die
Mutex heißen weiter `ScreenDVR`. So findet das Update die alte Installation,
bleibt in ihrem Ordner (dort liegen die Aufnahmen) und ersetzt den Eintrag unter
*Apps*. Verknüpfungen mit einem alten Namen verschwinden; wer Desktop-Verknüpfung
oder Autostart hatte, bekommt sie unter dem neuen Namen. Die exe heißt weiter
`ActaTempusDVR.exe`: An ihrem Pfad hängen Autostart, angeheftete Symbole und
Firewall-Regeln. Aus demselben Grund bleiben der Name des Autostarts und des
API-Schlüssels (`ActaTempusDVR/api-key`).

**Autostart** ist ein Wert unter `HKCU\…\CurrentVersion\Run` mit dem Schalter
`--autostart` (kein Fenster). Installer und *Einstellungen → Mit Windows starten*
schreiben denselben Eintrag; Name und Schalter stehen in `installer.nsi` und
`internal/desktop` und müssen zusammenpassen.

Das Deinstallationsprogramm entfernt Programm, Verknüpfungen,
Registry-Einträge, das Profil der Oberfläche und den API-Schlüssel. Aufnahmen und
Einstellungen löscht es nur auf Nachfrage, still (`/S`) nie.

## Was die CI tut

`.gitea/workflows/ci.yml` bei **jedem Push**: `gofmt`, `go vet`, die Go-Tests der
Pakete ohne Windows-Aufrufe, `svelte-check` und Tests der Oberfläche und ein
vollständiger Windows-Build. Alles blockierend. `vet` läuft ausdrücklich mit
`GOOS=windows`: ein Linux-Lauf würde an den Windows-eigenen Aufrufen scheitern
und nichts beweisen.

`.gitea/workflows/release.yml` bei einem **Tag `v*`**: installiert Go, `nsis`
und `zip`, ruft `scripts/build.sh <version>` auf und hängt Installer, portable
zip und `SHA256SUMS.txt` an das Release zum Tag. Gibt es noch kein Release (etwa
weil nur ein Tag gepusht wurde), legt der Workflow eines an. Ein zweiter Lauf
ersetzt vorhandene Anhänge, statt sie zu verdoppeln. Von Hand gestartet baut er
nur und legt die Dateien als Artefakt ab.

Go wird im Job installiert; das Runner-Image `node:22` bringt nur Node mit. Die
Version ist in beiden Workflows als `GO_VERSION` festgeschrieben.

## Auf GitHub

Gebaut wird nur in Gitea. `.gitea/workflows/github.yml` bietet dasselbe Release danach auch
auf GitHub an (`scripts/github-release.mjs`): Es lädt die Dateien des Gitea-Releases, prüft
sie gegen `SHA256SUMS.txt`, bringt den Tag nach GitHub, falls er dort fehlt, und legt das
Release als Entwurf an. Öffentlich wird es erst, wenn alle Dateien da sind. Ein zweiter Lauf
ändert nur, was abweicht.

- **Text:** Er kommt aus dem Gitea-Release. Darum das Release in Gitea samt Text und Tag
  anlegen, dann ist er beim ersten Mal dabei. Später geändert: github.yml noch einmal starten.
- **Nachholen:** *Actions → github → Run workflow* mit dem Tag; `draft` lässt ein neues
  Release als Entwurf stehen.
- **Zugang:** Variable `GH_REPO` und Secret `GH_RELEASE_TOKEN`, siehe oben in github.yml. Ohne
  die Variable passiert auf GitHub nichts.

`github-code.yml` bringt den Code nach GitHub, nach jedem Push auf `main`: diesen Zweig und
die Tags, sonst nichts. Andere Zweige bleiben in Gitea. Ein Pull Request auf GitHub wird nie
dort gemergt, sonst laufen die beiden `main` auseinander und der nächste Lauf schlägt fehl.
Stattdessen in Gitea: `git fetch https://github.com/<owner>/<repo> pull/<n>/head`. Kommen
seine Commits so zurück, zeigt GitHub ihn als gemergt.
