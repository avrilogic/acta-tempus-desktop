<p align="center"><img src="assets/logo-256.png" width="128" alt=""></p>

# ActaTempus Desktop

Die Windows-App zu **ActaTempus**, der Zeiterfassung: Uhr und Stempeluhr,
Kalender und Buchungen, auch ohne Internet. Dazu ein Bildschirm-Rekorder (DVR):
Er merkt sich, welches Fenster vorn war, und macht daraus einen Tag aus
Zeitblöcken, die ein Klick bucht. Das Programm läuft als Symbol im Infobereich
der Taskleiste und ist in Go mit [Wails 3](https://wails.io) und SvelteKit
geschrieben.

Bis Version 1 hieß es ScreenDVR, in Version 2.0 ActaTempus DVR.

![Mein Tag](docu/img/mein-tag.jpg)

| Kalender | Am Infobereich |
| --- | --- |
| ![Kalender](docu/img/kalender.jpg) | <img src="docu/img/uhr.jpg" width="360" alt="Kleines Fenster mit der laufenden Uhr"> |

| Galerie | Statistik | Einstellungen |
| --- | --- | --- |
| ![Galerie](docu/img/galerie.jpg) | ![Statistik](docu/img/statistik.jpg) | ![Einstellungen](docu/img/einstellungen.jpg) |

## Funktionen

**Uhr**

- Ein Klick auf das Symbol im Infobereich öffnet ein kleines Fenster mit der Uhr:
  starten, wechseln, anhalten, ein Klick daneben schließt es wieder.
- Dasselbe geht in der Seitenleiste, im Menü des Infobereichs und mit <kbd>Strg</kbd>+<kbd>Umschalt</kbd>+<kbd>U</kbd>.
  Was zuletzt lief, startet mit einem Klick; Beginn und Ende lassen sich
  nachtragen.
- Ein- und Ausstempeln, wenn die Organisation die Arbeitszeit mit der
  Stempeluhr erfasst.
- Geht auch ohne Verbindung. Was du unterwegs startest, stoppst, stempelst und
  buchst, merkt sich das Programm und überträgt es, sobald ActaTempus wieder
  erreichbar ist.

**Kalender**

- Tag oder Woche: neben der Zeit am Rechner steht, was gebucht ist.
- Ein Klick auf eine freie Stelle oder Ziehen mit der Maus bucht diese Zeit.

**Mein Tag**

- Misst die Zeit am Rechner sekundengenau nach dem Fenster im Vordergrund, ohne
  Pausen und ohne gesperrten Bildschirm.
- Fasst sie zu Blöcken zusammen, benannt nach dem Ordner im Editor, dem Projekt
  oder dem Programm.
- Bucht einen Block nach ActaTempus: Anfang und Ende anpassen, Projekt,
  Tätigkeit und Beschreibung wählen, *Buchen*. Eine Buchung von hier lässt sich
  zurücknehmen.
- Schlägt das Projekt vor, wenn frühere Buchungen passen, und sagt, woran es das
  erkennt: am Ordner, am Fenstertitel, am Programm oder an dem, was davor und danach
  gebucht ist. Gebucht wird erst auf deinen Klick; was nicht passt, bleibt „Unklar“.
- Regeln legen fest, welches Fenster zu welchem Projekt gehört, mit Ausnahmen und
  Vorrang. „Privat, nicht buchen“ hält Privates aus dem Tag und von Agenten fern.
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

Nichts, solange keine Verbindung zu ActaTempus eingerichtet ist. Beim Anmelden
geht der Name des Rechners mit, daran erkennst du die Verbindung in ActaTempus
wieder. Danach geht nur hinaus, was du selbst tust: Uhr und Stempeluhr mit ihren
Zeiten, und Buchungen mit Anfang, Ende, Projekt, Tätigkeit, der Beschreibung, die
im Feld steht, und den Bildern, die am Block zu sehen sind. Das sind nur solche,
die in der Galerie für die Buchung gemerkt wurden. Alle anderen Bilder bleiben auf
dem Rechner, Fenstertitel und Programmnamen auch, mit einer Ausnahme:

**Agenten dürfen meinen Tag lesen** (*Einstellungen → ActaTempus*) ist aus, bis du
es einschaltest oder die Frage danach mit Ja beantwortest. Dann kann ein Agent, der mit deinem ActaTempus verbunden ist, etwa
Claude, nach einem Tag fragen und bekommt dessen Blöcke: Anfang, Ende, Minuten am
Rechner, Programme und Fenstertitel, dazu Projekt, Tätigkeit und Beschreibung, wenn
eine deiner Regeln passt. Bilder und was eine Regel privat nennt, bekommt er nie. Die Antwort geht über den Server
von ActaTempus, der sie weitergibt und nicht speichert, und von dort zum Anbieter
des Agenten. Jede Abfrage steht im Protokoll, dieselbe höchstens einmal in der
Minute. Bei einer anderen Verbindung oder nach *Trennen* ist der Schalter wieder aus.

## Download

Jedes [Release](https://github.com/avrilogic/acta-tempus-desktop/releases) enthält:

| Datei | Wofür |
| --- | --- |
| `ActaTempusDesktop-Setup-<version>.exe` | Installer mit Eintrag im Startmenü, auf Wunsch Desktop-Verknüpfung und Autostart |
| `ActaTempusDesktop-Portable-<version>.zip` | Ordner mit der exe, ohne Installation |
| `SHA256SUMS.txt` | SHA-256-Prüfsummen der beiden Dateien |

Die Oberfläche braucht die WebView2-Laufzeit von Microsoft. Windows 11 bringt
sie mit; unter Windows 10 ist sie meistens schon da, sonst gibt es sie
[bei Microsoft](https://developer.microsoft.com/microsoft-edge/webview2/).

## Installation

### Mit dem Installer

`ActaTempusDesktop-Setup-<version>.exe` starten. Der Installer braucht keine
Adminrechte und installiert für den angemeldeten Benutzer nach
`%LOCALAPPDATA%\Programs\ActaTempus Desktop`.

Für ein Update den neuen Installer über die alte Version laufen lassen;
Aufnahmen, Einstellungen und die Verbindung bleiben erhalten. Eine Installation
von ScreenDVR oder ActaTempus DVR bleibt in ihrem Ordner, nur die Verknüpfungen
bekommen den neuen Namen.
Läuft das Programm noch, bittet der Installer, es vorher über das Menü im
Infobereich zu beenden.

Deinstallieren über *Einstellungen → Apps* oder `Uninstall.exe` im
Installationsordner. Dabei kommt die Frage, ob auch Aufnahmen und Einstellungen
gelöscht werden sollen; ohne Ja bleiben sie liegen.

### Portabel

Die zip entpacken und `ActaTempusDesktop\ActaTempusDVR.exe` starten. Alles, was das
Programm anlegt, bleibt in diesem Ordner, außer dem Zugang zu ActaTempus.

> **SmartScreen:** Die Dateien sind nicht signiert. Beim ersten Start kann
> Windows „Der Computer wurde durch Windows geschützt“ melden; über
> *Weitere Informationen → Trotzdem ausführen* startet das Programm.

### Wo die Daten liegen

Im Ordner der exe. Wer das Programm aus einem anderen Ordner startet, in dem
schon eine `config.yaml` oder Aufnahmen liegen, arbeitet mit diesen.

| Pfad | Inhalt |
| --- | --- |
| `config.yaml` | Einstellungen, geschrieben beim Speichern in *Einstellungen* |
| `screenshots\recorder.db` | Bilder, erfasste Zeiten, Regeln, eigene Buchungen und was noch zu übertragen ist |
| `screenshots\session-recorder.log` | Protokoll |
| `webview\` | Profil der Oberfläche; ohne Bilder, darf gelöscht werden |
| Windows-Anmeldeinformationsverwaltung | Zugang zu ActaTempus, Eintrag `ActaTempusDVR/api-key` |

## Mit ActaTempus verbinden

1. *Mit ActaTempus anmelden* klicken. Der Knopf steht in der Seitenleiste, in
   *Mein Tag* und unter *Einstellungen → ActaTempus*.
2. Der Browser öffnet sich. Wenn nötig, dort anmelden, dann *Erlauben* klicken.

Danach kommt das Programm wieder nach vorn und ist verbunden. *Trennen* in den
Einstellungen beendet den Zugang auch in ActaTempus.

**Eigener Server:** In den Einstellungen *Eigener Server oder API-Schlüssel*
aufklappen, die Adresse eintragen und daneben *Anmelden* klicken.

**Mit einem API-Schlüssel**, etwa weil der Server das Anmelden aus dem Programm
noch nicht kennt: in ActaTempus unter *Profil → API-Schlüssel* einen mit dem Recht
„Buchen“ anlegen, für die Stempeluhr auch mit „Stempeln“, und an derselben Stelle
eintragen. Einen solchen Schlüssel beendet *Trennen* nicht.

## Bedienung

Ein Klick auf das Symbol im Infobereich öffnet das kleine Fenster mit der Uhr, von
dort geht es mit *Öffnen* ins ganze Programm. Ein Rechtsklick zeigt das Menü. Der rote Punkt im Symbol heißt „nimmt auf“, gelbe Balken heißen, dass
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
internal/recorded/   liest die Zeiten eines Tages, für die Seite und für Agenten
internal/acta/       spricht mit ActaTempus (MCP-Dienst, Anmeldung)
internal/signin/     Anmelden im Browser, vom Klick bis zum Zugang
internal/share/      beantwortet Agenten, die nach einem Tag fragen dürfen
internal/clock/      Uhr, Stempeluhr und Warteschlange für die Zeit ohne Verbindung
internal/api/        JSON-Schnittstelle der Oberfläche, ohne offenen Port
internal/desktop/    Fenster, Infobereich, Tastenkürzel, Autostart (Wails)
internal/webui/      die gebaute Oberfläche, eingebettet
internal/db/         SQLite: Bilder, Zeiten, Regeln, Buchungen
internal/secret/     Zugang in der Windows-Anmeldeinformationsverwaltung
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
| [docu/uhr-und-offline.md](docu/uhr-und-offline.md) | Uhr, Stempeluhr, Arbeiten ohne Verbindung und Abgleich |
| [docu/zeiterfassung.md](docu/zeiterfassung.md) | Wie aus Fenstern Zeiten, Blöcke und Buchungen werden |
| [docu/oberflaeche.md](docu/oberflaeche.md) | Aufbau der Oberfläche, was aus ActaTempus stammt |
| [docu/build-und-release.md](docu/build-und-release.md) | Bauen, CI und Veröffentlichen |
| [docu/STATUS.md](docu/STATUS.md) | Implementierungsstand |
| [docu/FEATURES.md](docu/FEATURES.md) | Feature-Spezifikationen aus Version 1 |

## Lizenz

[Functional Source License 1.1, später Apache 2.0](LICENSE) (FSL-1.1-ALv2), wie der
[Server](https://github.com/avrilogic/acta-tempus-server). Kurz gesagt:

- Du darfst das Programm benutzen, den Quellcode lesen, ändern und weitergeben, privat und in
  Firmen, und dich für Hilfe bei anderen bezahlen lassen, die es unter dieser Lizenz benutzen.
- Du darfst es, oder etwas daraus Gebautes, anderen nicht als kommerzielles Produkt oder als
  Dienst anbieten, der mit ActaTempus konkurriert.
- Zwei Jahre nach der Veröffentlichung steht jede Version zusätzlich unter der Apache License 2.0.

Es gilt der Text in [LICENSE](LICENSE). Was vorher unter der AGPL-3.0 veröffentlicht wurde, auch die
Releases bis 2.2.0, bleibt unter ihr.
