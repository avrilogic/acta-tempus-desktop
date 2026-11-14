<p align="center"><img src="assets/logo-256.png" width="128" alt=""></p>

# ScreenDVR

Ein Bildschirm-Rekorder für Windows. ScreenDVR nimmt den Bildschirm in festen
Abständen auf, legt die Bilder in einer SQLite-Datenbank ab und macht sie in
einer Galerie durchsuchbar: nach Tag, Uhrzeit, Fenstertitel und Programm. Es
läuft als Symbol im Infobereich der Taskleiste und ist in Go mit
[Gio](https://gioui.org) geschrieben.

![Galerie](docu/img/galerie.png)

| Statistiken | Einstellungen |
| --- | --- |
| ![Statistiken](docu/img/statistiken.png) | ![Einstellungen](docu/img/einstellungen.png) |
| **Aufräumen** | **Menü im Infobereich** |
| ![Aufräumen](docu/img/aufraeumen.png) | ![Tray-Menü](docu/img/tray-menue.png) |

## Funktionen

- Nimmt alle Monitore im Intervall auf (Standard 2 s), auf Wunsch zu einem Bild
  zusammengesetzt.
- Speichert nur, wenn sich der Bildschirm sichtbar geändert hat; Schwelle,
  JPEG-Qualität und Verkleinerung sind einstellbar.
- Merkt sich zu jedem Bild den Fenstertitel und das Programm im Vordergrund.
- Galerie mit Kalender, Zeitleiste, Abspielen, Zoom und Suche.
- Statistik: Zeit pro Programm für heute, die Woche oder insgesamt.
- Pause über das Menü, die Seitenleiste oder <kbd>Strg</kbd>+<kbd>Umschalt</kbd>+<kbd>R</kbd>;
  automatische Pause bei Inaktivität; Zeitplan nach Wochentag und Uhrzeit.
- Löscht alte Aufnahmen nach einer einstellbaren Zahl von Tagen; ein Zeitraum
  lässt sich auch von Hand löschen und die Datenbank verkleinern.
- Exportiert alle Bilder als ZIP.

## Download

Jedes Release unter **Releases** enthält:

| Datei | Wofür |
| --- | --- |
| `ScreenDVR-Setup-<version>.exe` | Installer mit Eintrag im Startmenü, auf Wunsch Desktop-Verknüpfung und Autostart |
| `ScreenDVR-Portable-<version>.zip` | Ordner mit der exe, ohne Installation |
| `SHA256SUMS.txt` | SHA-256-Prüfsummen der beiden Dateien |

## Installation

### Mit dem Installer

`ScreenDVR-Setup-<version>.exe` starten. Der Installer braucht keine
Adminrechte und installiert für den angemeldeten Benutzer nach
`%LOCALAPPDATA%\Programs\ScreenDVR`. Dazuwählen lassen sich eine Verknüpfung
auf dem Desktop und „Mit Windows starten“.

Für ein Update den neuen Installer über die alte Version laufen lassen;
Aufnahmen und Einstellungen bleiben erhalten. Läuft ScreenDVR noch, bittet der
Installer, es vorher über das Menü im Infobereich zu beenden.

Deinstallieren über *Einstellungen → Apps* oder `Uninstall.exe` im
Installationsordner. Dabei fragt ScreenDVR, ob auch Aufnahmen und Einstellungen
gelöscht werden sollen; ohne Ja bleiben sie liegen.

### Portabel

Die zip entpacken und `ScreenDVR\ScreenDVR.exe` starten. Alles, was ScreenDVR
anlegt, bleibt in diesem Ordner.

> **SmartScreen:** Die Dateien sind nicht signiert. Beim ersten Start kann
> Windows „Der Computer wurde durch Windows geschützt“ melden; über
> *Weitere Informationen → Trotzdem ausführen* startet ScreenDVR.

### Wo die Daten liegen

ScreenDVR arbeitet im Ordner, aus dem es gestartet wird (beim Installer: dem
Installationsordner):

| Pfad | Inhalt |
| --- | --- |
| `config.yaml` | Einstellungen, geschrieben beim Speichern in *Einstellungen* |
| `screenshots\recorder.db` | Alle Aufnahmen samt Fenstertitel und Programm |
| `screenshots\session-recorder.log` | Protokoll |

Den Ordner für Datenbank und Protokoll legt *Einstellungen → Ausgabe-Verzeichnis*
fest.

## Bedienung

Nach dem Start erscheint das Symbol im Infobereich, unter Umständen hinter dem
Pfeil ^. Ein Klick darauf öffnet das Menü mit Galerie, Statistiken,
Einstellungen, Logs, Pause, ZIP-Export und Beenden. Der rote Punkt im Symbol
heißt „nimmt auf“, gelbe Balken heißen „pausiert“.

## Aus dem Quelltext bauen

Unter Windows (PowerShell, Go ab 1.25):

```powershell
./scripts/build.ps1          # ScreenDVR.exe im Projektordner
```

Installer und portable zip baut `scripts/build.sh` unter Linux (braucht Go,
`nsis` und `zip`), genauso wie der Release-Workflow:

```bash
scripts/build.sh 1.2.3       # dist/ScreenDVR-Setup-1.2.3.exe, dist/ScreenDVR-Portable-1.2.3.zip
```

Mehr dazu, auch zum Veröffentlichen eines Releases, in
[docu/build-und-release.md](docu/build-und-release.md).

## Aufbau

```
cmd/screen-dvr/      Einstieg: Flags, Konfiguration laden, Tray starten
internal/capture/    Aufnahmeschleife, Änderungserkennung, Zeitplan
internal/db/         SQLite: Sitzungen, Bilder, Statistik, Aufräumen
internal/ui/         Hauptfenster (Gio): Galerie, Statistiken, Einstellungen, Aufräumen, Logs
internal/tray/       Symbol und Menü im Infobereich
internal/state/      gemeinsamer Zustand: Konfiguration, Pause, Kanäle zum Rekorder
internal/winapi/     Windows-Aufrufe: eine Instanz, aktives Fenster, Leerlauf, Hotkey
internal/config/     config.yaml lesen und schreiben
internal/eventlog/   Protokoll im Speicher und in der Datei
internal/export/     ZIP-Export
internal/version/    Name und Version
assets/              Logo und Icons, gezeichnet von tools/genicons
build/               Manifest, Ressourcen für go-winres, Installer (NSIS)
scripts/             build.ps1 (Windows), build.sh (Linux, CI)
```

## Dokumentation

| Datei | Inhalt |
| --- | --- |
| [docu/FEATURES.md](docu/FEATURES.md) | Feature-Spezifikationen |
| [docu/STATUS.md](docu/STATUS.md) | Implementierungsstand |
| [docu/build-und-release.md](docu/build-und-release.md) | Bauen, CI und Veröffentlichen |
