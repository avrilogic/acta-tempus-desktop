# Oberfläche

`webui/` ist eine SvelteKit-3-App ohne Server (adapter-static). Der Build landet
in `internal/webui/dist` und wird in die exe eingebettet. Wails zeigt sie in
einem WebView2-Fenster und reicht ihre Anfragen im selben Prozess an
`internal/webui` und `internal/api` weiter; es ist kein Port offen.

## Warum JSON statt Wails-Bindings

`internal/api` ist ein gewöhnlicher `http.Handler` und kennt Wails nicht. Er
lässt sich deshalb mit `httptest` prüfen und für die Arbeit an der Oberfläche in
einem Browser starten (`cmd/dvr-dev`). Über Wails-Ereignisse kommen nur vier
Dinge: `navigate` (Menü im Infobereich öffnet eine Seite), `status` (Pause,
Fehler), `clock` (Stand der Uhr) und `problem` (was im Menü nicht ging). Dazu
fragt die Seite Status und Uhr alle 5 Sekunden ab.

## Fenster

- **Das große Fenster** hat keinen Rahmen von Windows. Die Titelleiste zeichnet
  `TitleBar.svelte`, die Seitenleiste geht bis an den oberen Rand. Was sich
  verschieben lässt, trägt die Klasse `window-drag` (`app-region: drag`):
  Verschieben, Andocken und Doppelklick macht weiter Windows. Der oberste
  Streifen bleibt frei, dort ändert man die Höhe.
- **Das kleine Fenster** am Infobereich (`internal/desktop/quick.go`, Seite
  `/quick`) entsteht beim ersten Klick auf das Symbol. Die Seite meldet mit dem
  Ereignis `fit`, wie hoch sie ist, erst dann erscheint das Fenster. Verliert es
  den Fokus, ist es nur versteckt und beim nächsten Klick sofort da; nach zehn
  Minuten schließt es sich ganz, damit kein Browser im Speicher bleibt. Links
  öffnen über das Ereignis `open` das große Fenster.
- Im Browser (`cmd/dvr-dev`) gibt es keine Titelleiste, `/quick` ist eine gewöhnliche
  Seite.

## Uhr und Kalender

- `clock.svelte.ts` hält den Stand der Uhr für alle Seiten. Er kommt fertig
  gerechnet vom Programm, mit allem, was noch zu übertragen ist; die Oberfläche
  zählt nur die Sekunden. `changes` steigt, wenn sich Buchungen geändert haben
  können, dann laden *Mein Tag* und *Kalender* neu.
- `signin.svelte.ts` hält, wie weit das Anmelden im Browser ist, und fragt nur
  währenddessen jede Sekunde nach. `SignIn.svelte` ist überall derselbe Knopf: in
  der Uhr, in *Mein Tag*, im Kalender und in den Einstellungen.
- `calendar.ts` rechnet Orte im Kalender. Jeder Tag hat 24 Zeilen, auch die beiden
  Tage der Zeitumstellung; es zählt die Uhrzeit, nicht die vergangene Zeit.

## Was aus ActaTempus stammt

Damit beide wie ein Produkt aussehen, sind diese Dateien aus ActaTempus kopiert
(Stand `ffdaea1`). Eine Änderung dort kommt von Hand herüber:

| Hier | Dort |
| --- | --- |
| `src/theme.css` | Farben, Abstände und Klassen aus `src/routes/layout.css` |
| `src/lib/components/ui/*` | `src/lib/components/ui/*`, `$lib` durch `#lib` ersetzt |
| `src/lib/components/ProjectCombobox.svelte` | gleicher Name, angepasst an die Projektliste des MCP-Dienstes |
| `src/lib/no-fill.ts`, `src/lib/utils.ts` | gleiche Namen, `utils.ts` gekürzt |

Ein gemeinsames Paket gibt es nicht: Für diese Handvoll Dateien lohnt ein Paket
mit eigenem Release nicht.

Was nur diese App braucht, steht in `src/app.css`. Die Schriften kommen aus
`@fontsource-variable`, nicht von Google.

## Galerie

- `zoom.ts` rechnet Zoom und Verschieben. Eine Ansicht ist nur ein Faktor und der
  Punkt des Bildes in der Mitte, deshalb bleibt sie beim Blättern, Abspielen und
  bei einer anderen Fenstergröße stehen.
- `pictures.ts` hält die letzten Bilder fertig dekodiert. Beim Ziehen über die
  Zeitleiste wird immer nur ein Bild geladen und danach das, das jetzt gewollt
  ist; beim Abspielen laden die nächsten fünf voraus. Kommt die Platte nicht nach,
  läuft es langsamer, statt Bilder auszulassen.
- `runs.ts` macht aus den Bildern die farbigen Stücke der Zeitleiste. Mehr als
  5 Minuten ohne Bild gelten als Pause, in einer Suche schon 30 Sekunden, weil
  dort Bilder fehlen.

Tasten: Pfeile (mit Umschalt zehn Bilder), Leertaste, Pos1 und Ende, `+`, `-`,
`0`, `m` zum Merken.

## Symbole und Farben der Programme

Der Rekorder liest das Symbol eines Programms aus dessen exe, sobald es zum
ersten Mal vorn ist (`internal/winapi/icon.go`), und legt es als PNG in die
Tabelle `icons`; nach 30 Tagen wird es erneuert. Die Oberfläche holt es über
`/api/programs/icon`. Für Programme aus älteren Aufnahmen kommt es, wenn sie das
nächste Mal laufen; bis dahin steht dort ihr erster Buchstabe.

Die acht Farben gehen an die Programme mit der meisten Zeit der letzten 30 Tage,
alle anderen sind grau. Eine vergebene Farbe bleibt (Tabelle `colors`), damit ein
Programm morgen nicht anders aussieht. Die Werte stehen in `src/app.css`; sie sind
so gewählt und geordnet, dass auch bei Farbenfehlsichtigkeit benachbarte zu
unterscheiden sind.

## Regeln

- Auswahllisten sind das Select von shadcn-svelte (`Choose.svelte`), nie ein
  natives `<select>`; `src/lib/forms.test.ts` schlägt sonst fehl.
- Jedes Eingabefeld hält Passwortmanager fern (`noFill`, in `ui/input`).
- Farbe allein unterscheidet nichts: Balken sind beschriftet, und zu den Farben
  der Programme gehört die Legende mit Symbol und Namen (`ProgramLegend.svelte`).
