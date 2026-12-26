<p align="center"><img src="assets/logo-256.png" width="128" alt=""></p>

# ActaTempus DVR

Bildschirm-Rekorder und Zeiterfassung für Windows. Das Programm nimmt den
Bildschirm auf, merkt sich, welches Fenster vorn war, und macht daraus einen
Tag aus Zeitblöcken. Ein Klick bucht einen Block nach **ActaTempus**, der
Zeiterfassung, zu der es gehört. Es läuft als Symbol im Infobereich der
Taskleiste und ist in Go mit [Wails 3](https://wails.io) und SvelteKit
geschrieben.

Bis Version 1 hieß es ScreenDVR.

![Mein Tag](docu/img/mein-tag.jpg)

| Galerie | Statistik | Einstellungen |
| --- | --- | --- |
| ![Galerie](docu/img/galerie.jpg) | ![Statistik](docu/img/statistik.jpg) | ![Einstellungen](docu/img/einstellungen.jpg) |

## Funktionen

**Mein Tag**

- Misst die Zeit am Rechner sekundengenau nach dem Fenster im Vordergrund, ohne
  Pausen und ohne gesperrten Bildschirm.
- Fasst sie zu Blöcken zusammen, benannt nach dem Ordner im Editor, dem Projekt
  oder dem Programm.
- Bucht einen Block nach ActaTempus: Anfang und Ende anpassen, Projekt,
  Tätigkeit und Beschreibung wählen, *Buchen*. Eine Buchung von hier lässt sich
  zurücknehmen.
- Merkt sich auf Wunsch, welches Fenster zu welchem Projekt gehört, und schlägt
  es beim nächsten Mal vor.
- Zeigt, was in ActaTempus schon gebucht ist, und bietet diese Zeit nicht noch
  einmal an.
- Gibt Bilder mit, die in der Galerie für die Buchung gemerkt wurden, ganz oder
  nur einen Ausschnitt.

**Rekorder**

- Nimmt alle Monitore im Intervall auf (Standard 2 s), auf Wunsch zu einem Bild
  zusammengesetzt, und speichert nur, wenn sich sichtbar etwas geändert hat.
- Galerie über die ganze Fensterfläche: Zoom mit dem Mausrad, Verschieben mit der
  Maus, Abspielen mit 1 bis 30 Bildern pro Sekunde, Kalender zum Einklappen,
  Suche nach Fenstertitel und Programm. Die Zeitleiste zeigt in Farbe, welches
  Programm vorn war.
- Statistik: Stunden pro Tag, pro Projekt oder Ordner und pro Programm, mit den
  Symbolen der Programme.
- Pause über das Menü, die Seitenleiste oder
  <kbd>Strg</kbd>+<kbd>Umschalt</kbd>+<kbd>R</kbd>; Zeitplan nach Wochentag und
  Uhrzeit.
- Löscht alte Bilder und Zeiten nach einer einstellbaren Zahl von Tagen; ein
  Zeitraum lässt sich auch von Hand löschen. Exportiert alle Bilder als ZIP.

## Was den Rechner verlässt

Nichts, solange keine Verbindung zu ActaTempus eingerichtet ist. Danach gehen
nur Buchungen hinaus, und nur auf Klick: Anfang, Ende, Projekt, Tätigkeit, die
Beschreibung, die im Feld steht, und die Bilder, die am Block zu sehen sind. Das
sind nur solche, die in der Galerie für die Buchung gemerkt wurden. Alle anderen
Bilder, Fenstertitel und Programmnamen bleiben auf dem Rechner.

## Download

Jedes Release unter **Releases** enthält:

| Datei | Wofür |
| --- | --- |
| `ActaTempusDVR-Setup-<version>.exe` | Installer mit Eintrag im Startmenü, auf Wunsch Desktop-Verknüpfung und Autostart |
| `ActaTempusDVR-Portable-<version>.zip` | Ordner mit der exe, ohne Installation |
| `SHA256SUMS.txt` | SHA-256-Prüfsummen der beiden Dateien |

Die Oberfläche braucht die WebView2-Laufzeit von Microsoft. Windows 11 bringt
sie mit; unter Windows 10 ist sie meistens schon da, sonst gibt es sie
[bei Microsoft](https://developer.microsoft.com/microsoft-edge/webview2/).

## Installation

### Mit dem Installer

`ActaTempusDVR-Setup-<version>.exe` starten. Der Installer braucht keine
Adminrechte und installiert für den angemeldeten Benutzer nach
`%LOCALAPPDATA%\Programs\ActaTempus DVR`.

Für ein Update den neuen Installer über die alte Version laufen lassen;
Aufnahmen und Einstellungen bleiben erhalten. Eine Installation von ScreenDVR
bleibt in ihrem Ordner, nur Programm und Verknüpfungen bekommen den neuen Namen.
Läuft das Programm noch, bittet der Installer, es vorher über das Menü im
Infobereich zu beenden.

Deinstallieren über *Einstellungen → Apps* oder `Uninstall.exe` im
Installationsordner. Dabei kommt die Frage, ob auch Aufnahmen und Einstellungen
gelöscht werden sollen; ohne Ja bleiben sie liegen.

### Portabel

Die zip entpacken und `ActaTempusDVR\ActaTempusDVR.exe` starten. Alles, was das
Programm anlegt, bleibt in diesem Ordner, außer dem API-Schlüssel.

> **SmartScreen:** Die Dateien sind nicht signiert. Beim ersten Start kann
> Windows „Der Computer wurde durch Windows geschützt“ melden; über
> *Weitere Informationen → Trotzdem ausführen* startet das Programm.

### Wo die Daten liegen

Im Ordner der exe. Wer das Programm aus einem anderen Ordner startet, in dem
schon eine `config.yaml` oder Aufnahmen liegen, arbeitet mit diesen.

| Pfad | Inhalt |
| --- | --- |
| `config.yaml` | Einstellungen, geschrieben beim Speichern in *Einstellungen* |
| `screenshots\recorder.db` | Bilder, erfasste Zeiten, Regeln und eigene Buchungen |
| `screenshots\session-recorder.log` | Protokoll |
| `webview\` | Profil der Oberfläche; ohne Bilder, darf gelöscht werden |
| Windows-Anmeldeinformationsverwaltung | API-Schlüssel, Eintrag `ActaTempusDVR/api-key` |

## Mit ActaTempus verbinden

1. In ActaTempus unter *Profil → API-Schlüssel* einen Schlüssel mit dem Recht
   „Buchen“ anlegen.
2. In ActaTempus DVR unter *Einstellungen → ActaTempus* Adresse und Schlüssel
   eintragen und *Prüfen und verbinden* klicken.

## Bedienung

Ein Klick auf das Symbol im Infobereich öffnet das Fenster, ein Rechtsklick das
Menü. Der rote Punkt im Symbol heißt „nimmt auf“, gelbe Balken heißen, dass
gerade nichts aufgenommen wird; warum, steht im Tooltip. Das Fenster zu schließen
beendet die Aufnahme nicht.

In der Galerie blättern <kbd>←</kbd> und <kbd>→</kbd>, mit <kbd>Umschalt</kbd> um
zehn Bilder; die Leertaste spielt ab.

## Aus dem Quelltext bauen

Unter Windows (PowerShell, Go ab 1.27, Node ab 22.17):

```powershell
./scripts/build.ps1          # ActaTempusDVR.exe im Projektordner
```

Installer und portable zip baut `scripts/build.sh` unter Linux (braucht Go, Node,
`nsis` und `zip`), genauso wie der Release-Workflow. An der Oberfläche arbeiten
geht im Browser und ohne echte Aufnahmen, siehe
[docu/build-und-release.md](docu/build-und-release.md).

## Aufbau

```
cmd/screen-dvr/      Einstieg: Einstellungen laden, Rekorder und Fenster starten
cmd/dvr-dev/         Entwicklungsserver mit Demodaten und nachgebildetem ActaTempus
internal/capture/    Aufnahmeschleife und Änderungserkennung
internal/tracker/    misst, wie lange welches Fenster vorn war
internal/blocks/     fasst die Zeiten eines Tages zu Blöcken zusammen
internal/acta/       spricht mit ActaTempus (MCP-Dienst)
internal/api/        JSON-Schnittstelle der Oberfläche, ohne offenen Port
internal/desktop/    Fenster, Infobereich, Hotkey, Autostart (Wails)
internal/webui/      die gebaute Oberfläche, eingebettet
internal/db/         SQLite: Bilder, Zeiten, Regeln, Buchungen
internal/secret/     API-Schlüssel in der Windows-Anmeldeinformationsverwaltung
internal/state/      gemeinsamer Zustand: Einstellungen, Pause, Status
internal/winapi/     Windows-Aufrufe: eine Instanz, aktives Fenster, Leerlauf
internal/config/     config.yaml lesen, prüfen und schreiben
internal/eventlog/   Protokoll im Speicher und in der Datei
internal/export/     ZIP-Export
webui/               die Oberfläche: SvelteKit 3, Tailwind, shadcn-svelte
assets/              Logo und Icons, gezeichnet von tools/genicons
build/               Manifest, Ressourcen für go-winres, Installer (NSIS)
scripts/             build.ps1 (Windows), build.sh (Linux, CI), webui.sh
```

## Dokumentation

| Datei | Inhalt |
| --- | --- |
| [docu/zeiterfassung.md](docu/zeiterfassung.md) | Wie aus Fenstern Zeiten, Blöcke und Buchungen werden |
| [docu/oberflaeche.md](docu/oberflaeche.md) | Aufbau der Oberfläche, was aus ActaTempus stammt |
| [docu/build-und-release.md](docu/build-und-release.md) | Bauen, CI und Veröffentlichen |
| [docu/STATUS.md](docu/STATUS.md) | Implementierungsstand |
| [docu/FEATURES.md](docu/FEATURES.md) | Feature-Spezifikationen aus Version 1 |
