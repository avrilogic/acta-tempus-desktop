# Feature-Spezifikationen aus Version 1

Geschrieben für ScreenDVR mit der alten Oberfläche (Gio). Was die Funktionen tun,
gilt weiter; die Abschnitte „Technisch“ und „UI“ nicht. Version 2 beschreiben
[zeiterfassung.md](zeiterfassung.md) und [oberflaeche.md](oberflaeche.md).

## F-12 Bild-Downscaling vor dem Speichern

**Ziel:** DB-Groesse reduzieren ohne JPEG-Qualitaet zu aendern - besonders bei stitched Dual-Monitor-Bildern (z.B. 3840px -> 1920px spart ~75% Speicher).

**UI:** Einstellungen-Fenster: "Max. Bildbreite px (0 = Original)"

**Verhalten:**
- 0 = deaktiviert, Originalbild wird gespeichert
- Bild ist schmaler als Limit = unveraendert
- Bild ist breiter = proportional auf maxWidth skaliert (BiLinear-Interpolation)
- Gilt fuer Stitch-Bilder und Einzelmonitor-Bilder gleichermassen

**Technisch:** `golang.org/x/image/draw.BiLinear.Scale` - bereits als transitive Abhaengigkeit vorhanden.

**Status: Fertig** (commit siehe STATUS.md)

---



Alle geplanten Features fuer ScreenDVR (frueher Session Recorder).
Status-Uebersicht: [STATUS.md](STATUS.md)

---

## F-01 Kalender-Picker

**Ziel:** Schnell zu einem bestimmten Tag navigieren ohne durch hunderte Bilder zu blaettern.

**UI:**
- Monatsgitter im Galerie-Fenster (Seitenleiste oder Popup)
- Tage mit mindestens einem Screenshot sind hervorgehoben (Punktmarkierung oder Faerbung nach Aufnahmedichte)
- Klick auf einen Tag springt zum ersten Screenshot dieses Tages

**Technisch:**
- SQL: `SELECT DISTINCT date(captured_at/1000, 'unixepoch', 'localtime') FROM screenshots ORDER BY 1`
- Gio-Widget: eigenes monatliches Grid-Layout, da kein DatePicker in Gio vorhanden
- In `galleryState`: `calendarOpen bool` + `dbDayIndex map[string]int` (Datum -> erster Index in `entries`)

**Abhaengigkeiten:** F-02 (Scrubbar sinnvoll kombinierbar)

---

## F-02 Timeline Scrubbar

**Ziel:** Innerhalb eines Tages wie bei einem Video-Scrubber auf eine bestimmte Uhrzeit springen.

**UI:**
- Horizontale Leiste unterhalb des Bildes, volle Fensterbreite
- Zeitachse von 00:00 bis 23:59 (oder erste bis letzte Aufnahme des gewaehlten Tages)
- Luecken (keine Aufnahme) sind visuell sichtbar (dunklere Segmente)
- Ziehen oder Klick springt sofort zum naechsten Screenshot an dieser Position
- Aktueller Zeitpunkt wird als Marker angezeigt

**Technisch:**
- Eigenes Gio-Widget: `layout.Custom` mit `pointer.InputOp` fuer Drag/Klick
- Normalisierung: `(capturedAt - dayStart) / dayDuration * barWidth`
- Effizient: nur Indizes der aktuellen Tag-Eintraege auswerten, kein DB-Query beim Dragging

**Abhaengigkeiten:** F-01 (Tag muss ausgewaehlt sein)

---

## F-03 Suche und Filter in der Galerie

**Ziel:** Schnell relevante Screenshots finden ohne den ganzen Tag durchzuscrollen.

**UI:**
- Suchfeld oben in der Galerie (Fenstertitel oder Prozessname)
- Filter-Chips: Zeitraum, Prozessname
- Live-Filterung der `entries`-Liste

**Technisch:**
- SQL: `WHERE window_title LIKE ? OR process_name LIKE ?` mit `captured_at BETWEEN ? AND ?`
- `dbListFiltered(query, from, to string)` als neue DB-Funktion
- Ergebnis ersetzt `g.entries`, kein Index-Sprung noetig

---

## F-04 Aktivitaets-Auswertung

**Ziel:** Sehen, wie lange man in welcher App gearbeitet hat (Tages- oder Wochenauswertung).

**UI:**
- Eigenes Fenster "Statistiken" im Tray-Menue
- Balkendiagramm: Prozessname vs. Bildanzahl (Proxy fuer Zeit)
- Zeitraum waehlbar (heute / diese Woche / gesamt)

**Technisch:**
- SQL: `SELECT process_name, COUNT(*) as cnt FROM screenshots WHERE captured_at > ? GROUP BY process_name ORDER BY cnt DESC`
- Gio-Balkendiagramm: `clip.Rect` + `paint.ColorOp` fuer Balken, keine externe Bibliothek noetig
- Zeit-Proxy: Anzahl Screenshots * Intervall-Sekunden = ungefaehre Nutzungszeit

---

## F-05 Auto-Pause bei Idle

**Ziel:** Aufnahme automatisch stoppen wenn der Rechner nicht benutzt wird (Mittagspause, Meeting ohne PC).

**Verhalten:**
- Wenn seit N Minuten keine Maus-/Tastatureingabe: Aufnahme pausieren
- Bei naechster Eingabe: automatisch fortsetzen
- Schwellwert konfigurierbar in Einstellungen (Standard: 5 Minuten)

**Technisch:**
- Win32: `GetLastInputInfo` gibt `LASTINPUTINFO.dwTime` (ms seit Systemstart) zurueck
- Differenz zu `GetTickCount()` = Idle-Zeit in ms
- Im Ticker-Loop pruefen: `if idleMs > cfg.IdleTimeoutMs { skip }`
- Kein separater Goroutine noetig, reicht im bestehenden `case t := <-ticker.C`

---

## F-06 Aufnahme-Zeitplan

**Ziel:** Nur zu konfigurierten Zeiten aufnehmen (z.B. Mo-Fr 08:00-18:00).

**UI:**
- In den Einstellungen: Wochentage (Checkboxen) + Von/Bis-Uhrzeiten

**Technisch:**
- Config-Felder: `ScheduleEnabled bool`, `ScheduleDays []int` (0=So..6=Sa), `ScheduleFrom`, `ScheduleTo string` ("08:00")
- Im Ticker-Loop: `time.Now()` gegen Schedule pruefen, Tick ueberspringen wenn ausserhalb
- Kein externer Scheduler noetig

---

## F-07 Globaler Hotkey

**Ziel:** Aufnahme mit einer Tastenkombination pausieren/fortsetzen ohne Tray-Klick.

**Technisch:**
- Win32: `RegisterHotKey(0, 1, MOD_CTRL|MOD_SHIFT, 'R')` in einem eigenen Goroutine
- Message-Loop: `GetMessage` lauscht auf `WM_HOTKEY`
- Sendet auf `pauseCh` - kein weiterer Code noetig
- Hotkey konfigurierbar (oder fest: Ctrl+Shift+R)

---

## F-08 Retention-Policy

**Ziel:** DB-Groesse kontrollieren; alte Screenshots automatisch loeschen.

**Verhalten:**
- Konfigurierbares Limit: Alter (z.B. 30 Tage) und/oder maximale DB-Groesse
- Hintergrundbereinigung beim Start und taeglich
- Log-Eintrag nach Bereinigung

**Technisch:**
- SQL: `DELETE FROM screenshots WHERE captured_at < ?` (Unix-Timestamp N Tage zurueck)
- Danach: `DELETE FROM sessions WHERE id NOT IN (SELECT DISTINCT session_id FROM screenshots)`
- `VACUUM` nach grossem Delete ausfuehren (blockiert kurz, nachts kein Problem)
- Config-Felder: `RetentionDays int` (0 = deaktiviert)

---

## F-09 DB-Statistik im Tooltip

**Ziel:** Auf einen Blick sehen wie viel aufgenommen wurde ohne ein Fenster zu oeffnen.

**Verhalten:**
- Tray-Tooltip zeigt: `ScreenDVR - 142 Screenshots | DB: 284 MB`
- Aktualisierung nach jedem Save

**Technisch:**
- SQL: `SELECT COUNT(*), COALESCE(SUM(LENGTH(jpeg_data)),0) FROM screenshots`
- `onUpdate`-Callback um DB-Statistik erweitern oder separater Aufruf nach Save
- `systray.SetTooltip(fmt.Sprintf(...))`

---

## F-10 Video-Export

**Ziel:** Eine Session als MP4 exportieren ("Tag im Zeitraffer").

**Technisch:**
- Bilder aus DB in Temp-Ordner schreiben, dann `ffmpeg -r 10 -i %06d.jpg output.mp4`
- Alternativ: direkter Pipe an ffmpeg stdin (`-f image2pipe`)
- ffmpeg muss installiert sein; Pruefung beim Start, Hinweis wenn fehlt
- Export-Dialog: Session waehlen, FPS waehlbar (1-30), Ausgabepfad

---

## F-11 ZIP-Export

**Ziel:** Gefilterte Screenshots als JPEG-Dateien exportieren.

**Technisch:**
- `archive/zip` aus der Standardbibliothek, kein externes Tool noetig
- Dateinamen: `YYYY-MM-DD_HH-MM-SS_ProcessName.jpg`
- Filter: Zeitraum + optionaler Prozessname-Filter (wiederverwendet F-03-Logik)
