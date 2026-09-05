# Session Recorder

Windows-Desktop-Anwendung, die den Bildschirm in Intervallen aufzeichnet, die
Bilder in einer SQLite-Datenbank ablegt und sie in einer Galerie durchsuchbar
macht. Geschrieben in Go mit [Gio](https://gioui.org) als Oberfläche, läuft
als Symbol im Infobereich.

## Installieren

Die fertige `.exe` hängt an jedem Release unter *Releases*. Herunterladen,
starten — es gibt keine Installation und keine Laufzeitumgebung, die daneben
liegen müsste.

```
session-recorder-<version>-windows-amd64.exe
SHA256SUMS.txt
```

## Aus dem Quelltext

```powershell
./build.ps1
```

Von Linux aus geht es genauso (Cross-Kompilierung ohne mingw), siehe
[`docu/build-und-release.md`](docu/build-und-release.md).

## Dokumentation

| Datei                                                | Inhalt                              |
| ---------------------------------------------------- | ----------------------------------- |
| [docu/FEATURES.md](docu/FEATURES.md)                 | Feature-Spezifikationen             |
| [docu/STATUS.md](docu/STATUS.md)                     | Implementierungsstand               |
| [docu/build-und-release.md](docu/build-und-release.md) | Bauen, CI und Veröffentlichen       |
