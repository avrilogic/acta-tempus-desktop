# Implementierungsstatus

Zentrale Uebersicht aller Features. Detailspezifikationen: [FEATURES.md](FEATURES.md)

## Legende

| Symbol | Bedeutung |
|--------|-----------|
| `Idee` | Beschrieben, noch nicht begonnen |
| `Planung` | Technischer Ansatz festgelegt |
| `In Arbeit` | Implementierung laeuft |
| `Fertig` | Implementiert und getestet |
| `Zurueckgestellt` | Vorerst nicht priorisiert |

---

## Nach Version 2.1

Einzelheiten: [zeiterfassung.md](zeiterfassung.md).

| # | Feature | Status | Notizen |
|---|---------|--------|---------|
| V22-01 | Anmelden im Browser statt API-Schlüssel | `Fertig` | braucht ein ActaTempus mit Anmeldung für Programme; mit dem echten geprüft |
| V22-02 | Agenten lesen den Tag | `Fertig` | aus, bis man es einschaltet; braucht ein ActaTempus, das die Fragen weitergibt; mit dem echten geprüft |
| V22-03 | Frage nach der Freigabe für Agenten | `Fertig` | einmal je Verbindung auf „Mein Tag“ und in den Einstellungen |
| V22-04 | Projektvorschläge aus früheren Buchungen | `Fertig` | mit Gründen; Sicheres ist eingetragen, gebucht wird nur auf Klick |
| V22-05 | Regeln ändern, Ausnahmen, Vorrang, „Privat, nicht buchen“ | `Fertig` | Privates geht auch an keinen Agenten |

## Version 2.1: ActaTempus Desktop

Einzelheiten: [uhr-und-offline.md](uhr-und-offline.md).

| # | Feature | Status | Notizen |
|---|---------|--------|---------|
| V21-01 | Uhr starten, wechseln, stoppen, beschreiben | `Fertig` | Seitenleiste, Infobereich, Strg+Umschalt+U |
| V21-02 | Ein- und Ausstempeln | `Fertig` | braucht das Recht „Stempeln“ (ActaTempus ab 1.0.0) |
| V21-03 | Arbeiten ohne Verbindung mit Abgleich | `Fertig` | Warteschlange in `recorder.db` |
| V21-04 | Kalender mit Tag und Woche | `Fertig` | Buchen durch Klicken und Ziehen |
| V21-05 | Kleines Fenster mit der Uhr am Infobereich | `Fertig` | Klick auf das Symbol |
| V21-06 | Eigene Titelleiste | `Fertig` | Verschieben und Andocken wie gewohnt |
| V21-07 | Neuer Name | `Fertig` | Installation, Aufnahmen und Verbindung bleiben |

## Version 2: ActaTempus DVR

Neue Oberfläche mit Wails 3 und SvelteKit 3 statt Gio, Zeiterfassung und
Anbindung an ActaTempus. Einzelheiten: [zeiterfassung.md](zeiterfassung.md),
[oberflaeche.md](oberflaeche.md).

| # | Feature | Status | Notizen |
|---|---------|--------|---------|
| V2-01 | Oberfläche im Aussehen von ActaTempus | `Fertig` | Mein Tag, Galerie, Statistik, Einstellungen, Aufräumen, Protokoll |
| V2-02 | Zeiten nach Vordergrundfenster | `Fertig` | ersetzt „Bilder mal Intervall“ aus F-04 |
| V2-03 | Tag aus Zeitblöcken, Regeln für Projekte | `Fertig` | |
| V2-04 | Buchen nach ActaTempus, Zurücknehmen | `Fertig` | Verbindung mit dem echten Server steht seit 26.12.2026 |
| V2-05 | Umstieg von ScreenDVR im Installer | `Fertig` | in der Windows Sandbox geprüft: Update, Weigerung bei laufendem Programm, Deinstallation |
| V2-06 | Galerie über die ganze Fläche, Zoom mit dem Mausrad, Tempo als Schieber | `Fertig` | |
| V2-07 | Symbole und Farben der Programme | `Fertig` | Zeitleiste, Mein Tag, Statistik |
| V2-08 | Bilder zur Buchung | `Fertig` | braucht ein ActaTempus mit `/mcp/entries/{id}/documents` |

Die Tabellen darunter beschreiben Version 1. Die Funktionen gibt es weiter, die
Notizen zur Technik (Gio, `ui.…`) gelten nicht mehr.

---

## Galerie & Navigation

| # | Feature | Status | Prio | Notizen |
|---|---------|--------|------|---------|
| [F-01](FEATURES.md#f-01-kalender-picker) | Kalender-Picker | `Fertig` | Hoch | Monatsgitter in Galerie; Tage mit Daten blau; aktueller Tag rot |
| [F-02](FEATURES.md#f-02-timeline-scrubbar) | Timeline Scrubbar | `Fertig` | Hoch | Visuelle Leiste unterhalb Bild; Ticks pro Screenshot; aktueller rot |
| [F-03](FEATURES.md#f-03-suche-und-filter-in-der-galerie) | Suche / Filter | `Fertig` | Mittel | Live-Suchfeld oben in Galerie; db.ListFiltered via SQL LIKE |

## Auswertung

| # | Feature | Status | Prio | Notizen |
|---|---------|--------|------|---------|
| [F-04](FEATURES.md#f-04-aktivitaets-auswertung) | Aktivitaets-Auswertung | `Fertig` | Mittel | Eigenes Fenster; Balkendiagramm; Zeitraum Heute/Woche/Gesamt |
| [F-09](FEATURES.md#f-09-db-statistik-im-tooltip) | DB-Statistik im Tooltip | `Fertig` | Niedrig | db.Stats() nach jedem Save; ui.FormatBytes fuer lesbare Groesse |

## Recorder-Steuerung

| # | Feature | Status | Prio | Notizen |
|---|---------|--------|------|---------|
| [F-05](FEATURES.md#f-05-auto-pause-bei-idle) | Auto-Pause bei Idle | `Fertig` | Hoch | Win32 GetLastInputInfo; skip im Ticker-Loop |
| [F-06](FEATURES.md#f-06-aufnahme-zeitplan) | Aufnahme-Zeitplan | `Fertig` | Mittel | inSchedule im Ticker-Loop; Tage + Von/Bis in Einstellungen |
| [F-07](FEATURES.md#f-07-globaler-hotkey) | Globaler Hotkey | `Fertig` | Mittel | Win32 RegisterHotKey + GetMessageW; Ctrl+Shift+R |

## Daten-Verwaltung

| # | Feature | Status | Prio | Notizen |
|---|---------|--------|------|---------|
| [F-08](FEATURES.md#f-08-retention-policy) | Retention-Policy | `Fertig` | Hoch | db.Cleanup beim Start + nach Settings-Save; VACUUM |
| [F-10](FEATURES.md#f-10-video-export) | Video-Export | `Zurueckgestellt` | Niedrig | Erfordert ffmpeg; vorerst nicht priorisiert |
| [F-11](FEATURES.md#f-11-zip-export) | ZIP-Export | `Fertig` | Niedrig | Tray-Menuepunkt; exportiert alle Screenshots als ZIP in OutputDir |
| [F-12](FEATURES.md#f-12-bild-downscaling-vor-dem-speichern) | Bild-Downscaling | `Fertig` | - | Config: max_image_width; BiLinear; kein neues Dep |

---

## Bereits implementiert

| Feature | Commit | Notizen |
|---------|--------|---------|
| System-Tray-Icon (ICO-Fix) | `b0ff6ce` | Win32 LoadImage erwartet ICO; BGRA-DIB generiert |
| Multi-Monitor-Stitch | `b0ff6ce` | Tick wird uebersprungen bei Capture-Fehler |
| Change Detection (Fix) | `b0ff6ce` | prevSamples nur nach Save aktualisiert |
| SQLite-Speicherung | `b0ff6ce` | JPEG als BLOB + Metadaten in recorder.db |
| Fenstertitel + Prozess | `b0ff6ce` | Win32 GetForegroundWindow + QueryFullProcessImageName |
| Log-Viewer | `b0ff6ce` | Echtzeit-Logs im Gio-Fenster |
| Galerie mit Playback | `b0ff6ce` | Play/Pause/Speed; laedt aus DB |
| Einstellungen-Fenster | `0f1897c` | Gio immediate-mode GUI |
| YAML-Konfiguration | `e0a8fb5` | config.yaml; config.Save bei Aenderung |
