# Bauen und veröffentlichen

## Kurz

| Was              | Befehl                                                              |
| ---------------- | ------------------------------------------------------------------- |
| Lokal (Windows)  | `./build.ps1`                                                        |
| Lokal (Linux)    | `GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags "-H=windowsgui -s -w" -o session-recorder.exe .` |
| Veröffentlichen  | In Gitea ein Release mit Tag `vX.Y.Z` anlegen — der Rest läuft von selbst |

## Warum Linux die Windows-Datei bauen kann

Die Anwendung zielt ausschließlich auf Windows (`app.manifest`, `rsrc.syso`,
`winapi.go`), lässt sich aber **ohne mingw** von Linux aus übersetzen:
`modernc.org/sqlite` ist reines Go, und Gio kommt für das Windows-Ziel ohne
C-Abhängigkeiten aus. Deshalb `CGO_ENABLED=0`.

`rsrc.syso` liegt im Repo und wird von `go build` automatisch mitgelinkt —
Icon und Manifest stecken also ohne weiteres Zutun in der fertigen Datei.
`-H=windowsgui` unterdrückt das Konsolenfenster, `-s -w` lassen die
Debug-Symbole weg (rund ein Drittel weniger Größe).

## Was die CI tut

`.gitea/workflows/ci.yml` bei **jedem Push**: `gofmt`, `go vet` und ein
vollständiger Windows-Build. Alle drei blockierend — der Baum ist sauber, also
gibt es keinen Grund, einen davon nur anzeigen zu lassen. `vet` läuft
ausdrücklich mit `GOOS=windows`: ein Linux-Lauf würde an den
Windows-eigenen Aufrufen scheitern und nichts beweisen.

`.gitea/workflows/release.yml` bei einem **Tag `v*`**: baut die Binärdatei als
`session-recorder-<version>-windows-amd64.exe`, bildet eine SHA-256-Prüfsumme
und hängt beides an das Release. Gibt es zum Tag noch kein Release — etwa weil
nur ein Tag gepusht wurde — legt der Workflow eines an. Ein zweiter Lauf
ersetzt vorhandene Anhänge, statt sie zu verdoppeln.

Go wird im Job installiert; das Runner-Image `node:22` bringt keines mit. Die
Version ist in beiden Workflows als `GO_VERSION` festgeschrieben.

## Noch offen

Die Anwendung kennt ihre eigene Version nicht — es gibt keine Variable, in die
der Tag hineingeschrieben würde. Die Version steht bisher nur im Dateinamen.
Wer sie im Programm sehen will, braucht ein `var version = "dev"` und ein
`-X main.version=…` im `-ldflags`.
