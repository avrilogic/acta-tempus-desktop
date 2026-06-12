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

## Galerie & Navigation

| # | Feature | Status | Prio | Notizen |
|---|---------|--------|------|---------|
| [F-01](FEATURES.md#f-01-kalender-picker) | Kalender-Picker | `Idee` | Hoch | Tag-Auswahl im Galerie-Fenster; Tage mit Aufnahmen hervorheben |
| [F-02](FEATURES.md#f-02-timeline-scrubbar) | Timeline Scrubbar | `Idee` | Hoch | Horizontale Leiste mit Luecken-Visualisierung; sinnvoll mit F-01 kombinieren |
| [F-03](FEATURES.md#f-03-suche-und-filter-in-der-galerie) | Suche / Filter | `Idee` | Mittel | Fenstertitel- und Prozessfilter; live via SQL |

## Auswertung

| # | Feature | Status | Prio | Notizen |
|---|---------|--------|------|---------|
| [F-04](FEATURES.md#f-04-aktivitaets-auswertung) | Aktivitaets-Auswertung | `Idee` | Mittel | App-Nutzungszeit als Balkendiagramm; Screenshot-Anzahl als Zeit-Proxy |
| [F-09](FEATURES.md#f-09-db-statistik-im-tooltip) | DB-Statistik im Tooltip | `Idee` | Niedrig | Einfach; Anzahl + DB-Groesse im Tray-Tooltip |

## Recorder-Steuerung

| # | Feature | Status | Prio | Notizen |
|---|---------|--------|------|---------|
| [F-05](FEATURES.md#f-05-auto-pause-bei-idle) | Auto-Pause bei Idle | `Idee` | Hoch | Win32 GetLastInputInfo; kein neuer Goroutine noetig |
| [F-06](FEATURES.md#f-06-aufnahme-zeitplan) | Aufnahme-Zeitplan | `Idee` | Mittel | Mo-Fr 08-18 Uhr; Pruefung im bestehenden Ticker-Loop |
| [F-07](FEATURES.md#f-07-globaler-hotkey) | Globaler Hotkey | `Idee` | Mittel | Win32 RegisterHotKey; Ctrl+Shift+R zum Pausieren |

## Daten-Verwaltung

| # | Feature | Status | Prio | Notizen |
|---|---------|--------|------|---------|
| [F-08](FEATURES.md#f-08-retention-policy) | Retention-Policy | `Idee` | Hoch | Ohne Limit waechst DB unbegrenzt; Config-Feld RetentionDays |
| [F-10](FEATURES.md#f-10-video-export) | Video-Export | `Idee` | Niedrig | Abhaengig von ffmpeg; Zeitraffer einer Session |
| [F-11](FEATURES.md#f-11-zip-export) | ZIP-Export | `Idee` | Niedrig | Standardbibliothek; keine externe Abhaengigkeit |
| [F-12](FEATURES.md#f-12-bild-downscaling-vor-dem-speichern) | Bild-Downscaling | `Fertig` | - | Config: max_image_width; BiLinear; kein neues Dep |

---

## Bereits implementiert

| Feature | Commit | Notizen |
|---------|--------|---------|
| System-Tray-Icon (ICO-Fix) | `3c9ee2a` | Win32 LoadImage erwartet ICO; BGRA-DIB generiert |
| Multi-Monitor-Stitch | `3c9ee2a` | Tick wird uebersprungen bei Capture-Fehler |
| Change Detection (Fix) | `3c9ee2a` | prevSamples nur nach Save aktualisiert |
| SQLite-Speicherung | `3c9ee2a` | JPEG als BLOB + Metadaten in recorder.db |
| Fenstertitel + Prozess | `3c9ee2a` | Win32 GetForegroundWindow + QueryFullProcessImageName |
| Log-Viewer | `3c9ee2a` | Echtzeit-Logs im Gio-Fenster |
| Galerie mit Playback | `3c9ee2a` | Play/Pause/Speed; laedt aus DB |
| Einstellungen-Fenster | `e88b528` | Gio immediate-mode GUI |
| YAML-Konfiguration | `c4f4179` | config.yaml; SaveConfig bei Aenderung |
